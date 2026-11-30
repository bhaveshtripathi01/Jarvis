package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Service struct {
	db    *sql.DB
	fetch func(context.Context, Source) ([]Listing, error)
}

func New(db *sql.DB) *Service { return &Service{db: db, fetch: NewProvider().Fetch} }

type Run struct {
	ID       string     `json:"id"`
	Status   string     `json:"status"`
	Attempts int        `json:"attempts"`
	Count    *int       `json:"jobCount"`
	Error    *string    `json:"errorCode"`
	Created  time.Time  `json:"createdAt"`
	Finished *time.Time `json:"finishedAt"`
}

const runColumns = "id,status,attempts,job_count,error_code,created_at,finished_at"

type scanner interface{ Scan(...any) error }

func scanRun(row scanner) (Run, error) {
	var r Run
	err := row.Scan(&r.ID, &r.Status, &r.Attempts, &r.Count, &r.Error, &r.Created, &r.Finished)
	return r, err
}

func (s *Service) sources(ctx context.Context) ([]Source, error) {
	rows, err := s.db.QueryContext(ctx, `
	SELECT s.id,s.provider,s.board,s.company,s.enabled,s.interval_minutes,s.next_sync_at,
	       r.id,r.status,r.attempts,r.job_count,r.error_code,r.created_at,r.finished_at
	  FROM job_sources s
	  LEFT JOIN LATERAL (SELECT * FROM job_sync_runs WHERE source_id=s.id ORDER BY created_at DESC,id DESC LIMIT 1) r ON true
	 WHERE s.provider<>'manual' ORDER BY s.company,s.provider,s.board`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Source{}
	for rows.Next() {
		var src Source
		var r Run
		var id, status *string
		var attempts *int
		var created *time.Time
		err = rows.Scan(&src.ID, &src.Provider, &src.Board, &src.Company, &src.Enabled, &src.Interval, &src.Next, &id, &status, &attempts, &r.Count, &r.Error, &created, &r.Finished)
		if err != nil {
			return nil, err
		}
		if id != nil {
			r.ID, r.Status, r.Attempts, r.Created = *id, *status, *attempts, *created
			src.Latest = &r
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

func (s *Service) saveSource(ctx context.Context, src Source) (Source, error) {
	src.Company = clean(src.Company, 200, false)
	if _, err := endpoint(src.Provider, src.Board); err != nil || src.Company == "" || src.Interval < 15 || src.Interval > 10080 {
		return Source{}, errInvalid
	}
	// An advisory lock bounds registry growth even with concurrent edits.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Source{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(24013604)"); err != nil {
		return Source{}, err
	}
	err = tx.QueryRowContext(ctx, `
	INSERT INTO job_sources(provider,board,company,enabled,interval_minutes)
	SELECT $1,$2,$3,$4,$5 WHERE
	 (SELECT count(*) FROM job_sources WHERE provider<>'manual')<50 OR EXISTS
	 (SELECT 1 FROM job_sources WHERE provider=$1 AND board=$2)
	ON CONFLICT(provider,board) DO UPDATE SET company=excluded.company,enabled=excluded.enabled,interval_minutes=excluded.interval_minutes,
	 next_sync_at=CASE WHEN excluded.enabled AND NOT job_sources.enabled THEN GREATEST(now(),job_sources.next_sync_at) ELSE job_sources.next_sync_at END
	RETURNING id,next_sync_at`, src.Provider, src.Board, src.Company, src.Enabled, src.Interval).Scan(&src.ID, &src.Next)
	if errors.Is(err, sql.ErrNoRows) {
		return Source{}, errors.New("SOURCE_LIMIT")
	}
	if err != nil {
		return Source{}, err
	}
	if !src.Enabled {
		_, err = tx.ExecContext(ctx, `UPDATE job_sync_runs SET status='failed',error_code='SOURCE_DISABLED',lease_until=NULL,finished_at=now()
		 WHERE source_id=$1 AND status IN ('queued','running')`, src.ID)
		if err != nil {
			return Source{}, err
		}
	}
	return src, tx.Commit()
}

func (s *Service) enqueue(ctx context.Context, id string) (Run, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback()
	var enabled bool
	if err = tx.QueryRowContext(ctx, "SELECT enabled FROM job_sources WHERE id=$1 AND provider<>'manual' FOR UPDATE", id).Scan(&enabled); err != nil {
		return Run{}, err
	}
	if !enabled {
		return Run{}, errors.New("SOURCE_DISABLED")
	}
	r, err := scanRun(tx.QueryRowContext(ctx, `SELECT `+runColumns+` FROM job_sync_runs WHERE source_id=$1 AND status IN ('queued','running')`, id))
	if errors.Is(err, sql.ErrNoRows) {
		// Manual refresh has its own minimum cadence and still honors provider backoff.
		r, err = scanRun(tx.QueryRowContext(ctx, `INSERT INTO job_sync_runs(source_id,available_at)
		 SELECT s.id,GREATEST(now(),last.available_at,last.finished_at+interval '1 minute')
         FROM job_sources s LEFT JOIN LATERAL (
           SELECT available_at,finished_at FROM job_sync_runs WHERE source_id=s.id
           ORDER BY created_at DESC,id DESC LIMIT 1
         ) last ON true WHERE s.id=$1 RETURNING `+runColumns, id))
	}
	if err != nil {
		return Run{}, err
	}
	return r, tx.Commit()
}

func upsert(ctx context.Context, tx *sql.Tx, source string, j Listing, at time.Time) (string, error) {
	var job string
	err := tx.QueryRowContext(ctx, `SELECT job_id FROM job_listings WHERE source_id=$1 AND source_key=$2`, source, j.Key).Scan(&job)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `SELECT l.job_id FROM job_listings l
		 WHERE l.canonical_url=$1 OR ($2<>'' AND l.fingerprint=$2 AND l.source_id<>$3
		  AND l.closed_at IS NULL AND (l.expires_at IS NULL OR l.expires_at > $4))
		 ORDER BY (l.canonical_url=$1) DESC,l.first_seen_at,l.job_id LIMIT 1`, j.Canonical, j.Fingerprint, source, at).Scan(&job)
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `INSERT INTO jobs(first_seen_at) VALUES($1) RETURNING id`, at).Scan(&job)
	}
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(j.Skills)
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO job_listings
	(source_id,source_key,job_id,company,title,location,workplace,description,source_url,apply_url,canonical_url,fingerprint,
	 posted_at,updated_at,expires_at,first_seen_at,last_checked_at,last_seen_at,skills)
	VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$16,$16,$17::jsonb)
	ON CONFLICT(source_id,source_key) DO UPDATE SET
	 company=excluded.company,title=excluded.title,location=excluded.location,workplace=excluded.workplace,description=excluded.description,
	 source_url=excluded.source_url,apply_url=excluded.apply_url,canonical_url=excluded.canonical_url,fingerprint=excluded.fingerprint,
	 posted_at=COALESCE(excluded.posted_at,job_listings.posted_at),updated_at=COALESCE(excluded.updated_at,job_listings.updated_at),
	 expires_at=excluded.expires_at,last_checked_at=excluded.last_checked_at,last_seen_at=excluded.last_seen_at,
	 missing_count=0,closed_at=NULL,skills=excluded.skills`, source, j.Key, job, j.Company, j.Title, j.Location, j.Workplace, j.Description, j.URL, j.Apply, j.Canonical, j.Fingerprint, j.Posted, j.Updated, j.Expires, at, string(raw))
	return job, err
}

func (s *Service) importJob(ctx context.Context, j Listing) (string, error) {
	if normalize(&j) != nil || (j.Expires != nil && j.Posted != nil && j.Expires.Before(*j.Posted)) {
		return "", errInvalid
	}
	j.Key = j.Canonical
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(24013605)"); err != nil {
		return "", err
	}
	var source string
	if err = tx.QueryRowContext(ctx, `SELECT id FROM job_sources WHERE provider='manual' AND board='local'`).Scan(&source); err != nil {
		return "", err
	}
	id, err := upsert(ctx, tx, source, j, time.Now().UTC())
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

type Job struct {
	Listing
	SourceKey    string    `json:"sourceKey"`
	ID           string    `json:"id"`
	Provider     string    `json:"provider"`
	Board        string    `json:"board"`
	Status       string    `json:"status"`
	Verification string    `json:"verification"`
	FirstSeen    time.Time `json:"firstSeenAt"`
	LastChecked  time.Time `json:"lastCheckedAt"`
	Freshness    string    `json:"freshness"`
}

const openSQL = "l.closed_at IS NULL AND (l.expires_at IS NULL OR l.expires_at>now())"
const canonicalOpenSQL = `EXISTS (SELECT 1 FROM job_listings other WHERE other.job_id=l.job_id
       AND other.closed_at IS NULL AND (other.expires_at IS NULL OR other.expires_at>now()))`
const jobFields = `j.id,s.provider,s.board,l.source_key,l.company,l.title,l.location,l.workplace,l.description,l.source_url,l.apply_url,
 l.posted_at,l.updated_at,l.expires_at,j.first_seen_at,l.last_checked_at,l.skills,`

func scanJob(row scanner, extra ...any) (Job, error) {
	var j Job
	var raw []byte
	var open, enabled bool
	var missing int
	err := row.Scan(append([]any{&j.ID, &j.Provider, &j.Board, &j.SourceKey, &j.Company, &j.Title, &j.Location, &j.Workplace, &j.Description, &j.URL, &j.Apply, &j.Posted, &j.Updated, &j.Expires, &j.FirstSeen, &j.LastChecked, &raw, &open, &enabled, &missing}, extra...)...)
	if err != nil {
		return j, err
	}
	if err = json.Unmarshal(raw, &j.Skills); err != nil {
		return j, err
	}
	j.Status = "closed"
	if open {
		j.Status = "open"
	}
	j.Verification = "board_listed"
	switch {
	case j.Provider == "manual":
		j.Verification = "unverified"
	case !enabled || missing > 0 || !open:
		j.Verification = "not_currently_confirmed"
	}
	j.Freshness = "unknown"
	if j.Posted != nil {
		j.Freshness = "older"
		age := time.Since(*j.Posted)
		if age < 0 {
			j.Freshness = "unknown"
		} else if age <= 24*time.Hour {
			j.Freshness = "recent"
		}
	}
	return j, nil
}

func (s *Service) list(ctx context.Context, q, status, freshness string, limit, offset int) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, `WITH selected AS (
	 SELECT DISTINCT ON(l.job_id) `+jobFields+canonicalOpenSQL+` AS is_open,(s.enabled AND (`+openSQL+`)),l.missing_count
	 FROM job_listings l JOIN jobs j ON j.id=l.job_id JOIN job_sources s ON s.id=l.source_id
	 WHERE ($1='' OR l.search @@ websearch_to_tsquery('simple',$1))
	 AND ($3<>'recent' OR l.posted_at BETWEEN now()-interval '24 hours' AND now())
	 AND ($3<>'unknown' OR l.posted_at IS NULL OR l.posted_at>now())
	 AND ($2<>'open' OR (`+openSQL+`))
	 AND ($2<>'closed' OR NOT (`+canonicalOpenSQL+`))
	 ORDER BY l.job_id,(`+openSQL+`) DESC,(s.provider<>'manual' AND s.enabled AND l.missing_count=0) DESC,l.posted_at DESC NULLS LAST,l.last_seen_at DESC,l.source_id,l.source_key
	) SELECT * FROM selected ORDER BY posted_at DESC NULLS LAST,first_seen_at DESC,id DESC LIMIT $4 OFFSET $5`, q, status, freshness, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectJobs(rows)
}

func collectJobs(rows *sql.Rows) ([]Job, error) {
	out := []Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Service) provenance(ctx context.Context, id string) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobFields+openSQL+`,s.enabled,l.missing_count FROM job_listings l JOIN jobs j ON j.id=l.job_id
	 JOIN job_sources s ON s.id=l.source_id WHERE j.id=$1 ORDER BY (`+openSQL+`) DESC,s.provider,s.board,l.source_key`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, err := collectJobs(rows)
	if err == nil && len(out) == 0 {
		return nil, sql.ErrNoRows
	}
	return out, err
}

func (s *Service) runs(ctx context.Context, id string) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM job_sync_runs WHERE source_id=$1 ORDER BY created_at DESC,id DESC LIMIT 20`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func parseDate(raw string) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	t := stamp(raw)
	if t == nil {
		return nil, errInvalid
	}
	return t, nil
}
