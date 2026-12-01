package screenshots

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"careerpilot/internal/jobs"
	"careerpilot/internal/matching"

	"github.com/jackc/pgx/v5/pgconn"
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
var duplicate = errors.New("DUPLICATE_SCREENSHOT")
var conflict = errors.New("SCREENSHOT_STATE_CONFLICT")
var stale = errors.New("SCREENSHOT_REVISION_CONFLICT")
var unconfirmed = errors.New("SCREENSHOT_CONFIRMATION_REQUIRED")
var capped = errors.New("SCREENSHOT_RETRY_LIMIT")
var storage = errors.New("SCREENSHOT_STORAGE_UNAVAILABLE")

const storageLock = "SELECT pg_advisory_xact_lock(24013606)"

type Service struct {
	db         *sql.DB
	matches    *matching.Service
	root       *os.Root
	limits     Limits
	imageSlots chan struct{}
	recognize  func(context.Context, image.Image) (OCR, string, error)
}

type Asset struct {
	ID        string    `json:"id"`
	MIME      string    `json:"mime"`
	Bytes     int       `json:"bytes"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	CreatedAt time.Time `json:"createdAt"`
	Status    string    `json:"status"`
	Run       int       `json:"run"`
	Attempts  int       `json:"attempts"`
	ErrorCode string    `json:"errorCode,omitempty"`
}

func New(db *sql.DB, matches *matching.Service) (*Service, error) {
	dir := os.Getenv("SCREENSHOT_STORAGE_DIR")
	if dir == "" {
		dir = "private-screenshots"
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		return nil, storage
	}
	maxBytes, err := envNumber(os.Getenv("SCREENSHOT_MAX_BYTES"), 5<<20, 1024, 10<<20)
	if err != nil {
		return nil, err
	}
	maxDimension, err := envNumber(os.Getenv("SCREENSHOT_MAX_DIMENSION"), 4096, 256, 4096)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(path, 0700); err != nil {
		return nil, storage
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, storage
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, storage
	}
	return &Service{db: db, matches: matches, root: root, limits: Limits{int64(maxBytes), maxDimension, maxPixels},
		imageSlots: make(chan struct{}, 2), recognize: recognize}, nil
}

func (s *Service) Close() error { return s.root.Close() }

const assetSelect = `SELECT a.id,a.mime,a.byte_count,a.width,a.height,a.created_at,
 CASE WHEN r.state='extracted' THEN
   CASE WHEN COALESCE(review.all_imported,false) THEN 'imported'
        WHEN COALESCE(review.all_confirmed,false) THEN 'confirmed' ELSE 'review_required' END
   ELSE COALESCE(r.state,'uploaded') END,
 COALESCE(r.run,0),COALESCE(r.attempts,0),COALESCE(r.error_code,'')
 FROM screenshot_assets a
 LEFT JOIN LATERAL (SELECT state,run,attempts,error_code FROM screenshot_runs WHERE asset_id=a.id ORDER BY run DESC LIMIT 1) r ON true
 LEFT JOIN LATERAL (
   SELECT bool_and(v.confirmed_at IS NOT NULL) AS all_confirmed,bool_and(v.imported_at IS NOT NULL) AS all_imported
   FROM (
     SELECT DISTINCT ON (x.opportunity) y.confirmed_at,y.imported_at
     FROM screenshot_revisions x LEFT JOIN screenshot_reviews y USING(asset_id,opportunity,revision)
     WHERE x.asset_id=a.id ORDER BY x.opportunity,x.revision DESC
   ) v
 ) review ON r.state='extracted'`

type scanner interface{ Scan(...any) error }

func scanAsset(row scanner) (Asset, error) {
	var a Asset
	err := row.Scan(&a.ID, &a.MIME, &a.Bytes, &a.Width, &a.Height, &a.CreatedAt, &a.Status, &a.Run, &a.Attempts, &a.ErrorCode)
	return a, err
}

func (s *Service) asset(ctx context.Context, id string) (Asset, error) {
	return scanAsset(s.db.QueryRowContext(ctx, assetSelect+" WHERE a.id=$1", id))
}

func (s *Service) list(ctx context.Context, limit, offset int) ([]Asset, error) {
	rows, err := s.db.QueryContext(ctx, assetSelect+" ORDER BY a.created_at DESC,a.id DESC LIMIT $1 OFFSET $2", limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Asset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func writeOriginal(root *os.Root, id string, data []byte) error {
	f, err := root.OpenFile(id, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0400)
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return syncDir(root)
}

func syncDir(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func (s *Service) upload(ctx context.Context, data []byte) (Asset, error) {
	cfg, mime, err := inspect(data, s.limits)
	if err != nil {
		return Asset{}, err
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Asset{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, storageLock); err != nil {
		return Asset{}, err
	}
	var a Asset
	a.MIME, a.Bytes, a.Width, a.Height, a.Status, a.Run = mime, len(data), cfg.Width, cfg.Height, "queued", 1
	err = tx.QueryRowContext(ctx, `INSERT INTO screenshot_assets(id,sha256,mime,byte_count,width,height)
 VALUES(gen_random_uuid(),$1,$2,$3,$4,$5) RETURNING id,created_at`, digest, mime, len(data), cfg.Width, cfg.Height).Scan(&a.ID, &a.CreatedAt)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			// The failed INSERT aborted the transaction. Read the existing asset after rollback.
			_ = tx.Rollback()
			candidate, readErr := scanAsset(s.db.QueryRowContext(ctx, assetSelect+" WHERE a.sha256=$1", digest))
			if readErr != nil {
				return Asset{}, readErr
			}
			return candidate, duplicate
		}
		return Asset{}, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO screenshot_runs(asset_id,run,state) VALUES($1,1,'queued')", a.ID); err != nil {
		return Asset{}, err
	}
	if err = writeOriginal(s.root, a.ID, data); err != nil {
		if !os.IsExist(err) {
			_ = s.root.Remove(a.ID)
		}
		return Asset{}, storage
	}
	// After an ambiguous commit failure keep the file. Reconciliation can
	// determine whether PostgreSQL committed, whereas immediate unlink cannot.
	return a, tx.Commit()
}

func (s *Service) readImage(id string) (image.Image, error) {
	if !idPattern.MatchString(id) {
		return nil, invalid
	}
	f, err := s.root.Open(id)
	if err != nil {
		return nil, storage
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (10<<20)+1))
	if err != nil || len(data) > 10<<20 {
		return nil, storage
	}
	cfg, fmt, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (fmt != "jpeg" && fmt != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 ||
		int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, invalidImage
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalidImage
	}
	return img, nil
}

func lockAsset(ctx context.Context, tx *sql.Tx, id string) error {
	var current string
	return tx.QueryRowContext(ctx, "SELECT id FROM screenshot_assets WHERE id=$1 FOR UPDATE", id).Scan(&current)
}

func (s *Service) changeRun(ctx context.Context, id string, retry bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockAsset(ctx, tx, id); err != nil {
		return err
	}
	var run int
	var state string
	if err = tx.QueryRowContext(ctx, "SELECT run,state FROM screenshot_runs WHERE asset_id=$1 ORDER BY run DESC LIMIT 1 FOR UPDATE", id).Scan(&run, &state); err != nil {
		return err
	}
	switch {
	case retry && (state == "failed" || state == "cancelled"):
		if run >= 20 {
			return capped
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO screenshot_runs(asset_id,run,state) VALUES($1,$2,'queued')", id, run+1)
	case !retry && (state == "queued" || state == "processing"):
		_, err = tx.ExecContext(ctx, `UPDATE screenshot_runs SET state='cancelled',lease_token=NULL,lease_until=NULL,finished_at=now(),error_code=''
 WHERE asset_id=$1 AND run=$2`, id, run)
	case !retry && state == "cancelled":
		return nil
	default:
		return conflict
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) remove(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, storageLock); err != nil {
		return err
	}
	if err = lockAsset(ctx, tx, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO screenshot_file_cleanup(id) VALUES($1) ON CONFLICT DO NOTHING`, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM screenshot_assets WHERE id=$1", id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	// The original is unreachable through HTTP as soon as the transaction commits.
	// The worker retries the unlink if storage is temporarily unavailable.
	_ = s.cleanupFiles(ctx, false)
	return nil
}

func (s *Service) cleanupFiles(ctx context.Context, reconcile bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, storageLock); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM screenshot_file_cleanup ORDER BY created_at LIMIT 50")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	removed := false
	for _, id := range ids {
		if !idPattern.MatchString(id) {
			continue
		}
		if err = s.root.Remove(id); err != nil && !os.IsNotExist(err) {
			continue
		}
		removed = true
		if _, err = tx.ExecContext(ctx, "DELETE FROM screenshot_file_cleanup WHERE id=$1", id); err != nil {
			return err
		}
	}
	if reconcile {
		dir, err := s.root.Open(".")
		if err != nil {
			return err
		}
		defer dir.Close()
		for {
			entries, end := dir.ReadDir(100)
			for _, entry := range entries {
				id := entry.Name()
				if !idPattern.MatchString(id) || entry.IsDir() {
					continue
				}
				var exists bool
				if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM screenshot_assets WHERE id=$1)", id).Scan(&exists); err != nil {
					return err
				}
				if !exists && s.root.Remove(id) == nil {
					removed = true
				}
			}
			if errors.Is(end, io.EOF) {
				break
			}
			if end != nil {
				return end
			}
		}
	}
	if removed {
		if err = syncDir(s.root); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type Review struct {
	Opportunity    int           `json:"opportunity"`
	Revision       int           `json:"revision"`
	Origin         string        `json:"origin"`
	Status         string        `json:"status"`
	Extraction     Opportunity   `json:"extraction"`
	Skills         []jobs.Skill  `json:"skills"`
	DuplicateJobID string        `json:"duplicateJobId,omitempty"`
	JobID          string        `json:"jobId,omitempty"`
	CatalogPreview *jobs.Listing `json:"catalogPreview,omitempty"`
}

const reviewColumns = `x.opportunity,x.revision,x.origin,x.document,y.confirmed_at,y.imported_at,y.job_id`

func scanReview(row scanner) (Review, error) {
	var r Review
	var raw []byte
	var confirmed, imported *time.Time
	var id *string
	if err := row.Scan(&r.Opportunity, &r.Revision, &r.Origin, &raw, &confirmed, &imported, &id); err != nil {
		return r, err
	}
	if err := json.Unmarshal(raw, &r.Extraction); err != nil {
		return r, err
	}
	r.Status = "review_required"
	if confirmed != nil {
		r.Status = "confirmed"
	}
	if imported != nil {
		r.Status = "imported"
	}
	if id != nil {
		r.JobID = *id
	}
	r.Extraction = verify(r.Extraction, time.Now().UTC())
	r.Skills = selectedSkills(r.Extraction)
	return r, nil
}

func (s *Service) reviews(ctx context.Context, id string) ([]Review, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT ON (x.opportunity) `+reviewColumns+`
 FROM screenshot_revisions x LEFT JOIN screenshot_reviews y USING(asset_id,opportunity,revision)
 WHERE x.asset_id=$1 ORDER BY x.opportunity,x.revision DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Review{}
	for rows.Next() {
		r, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range items {
		r := &items[i]
		j, err := catalog(r.Extraction)
		if err != nil {
			continue
		}
		r.CatalogPreview = &j
		if r.Status != "imported" {
			r.DuplicateJobID, err = jobs.ReviewedDuplicate(ctx, s.db, j)
			if err != nil {
				return nil, err
			}
		}
	}
	return items, nil
}

func currentReview(ctx context.Context, tx *sql.Tx, id string, opportunity int) (Review, error) {
	return scanReview(tx.QueryRowContext(ctx, `SELECT `+reviewColumns+` FROM screenshot_revisions x
 LEFT JOIN screenshot_reviews y USING(asset_id,opportunity,revision)
 WHERE x.asset_id=$1 AND x.opportunity=$2 ORDER BY x.revision DESC LIMIT 1`, id, opportunity))
}

func saveRevision(ctx context.Context, tx *sql.Tx, id string, opportunity, revision int, origin string, item Opportunity) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO screenshot_revisions(asset_id,opportunity,revision,origin,document)
 VALUES($1,$2,$3,$4,$5::jsonb)`, id, opportunity, revision, origin, string(raw))
	return err
}

func (s *Service) review(ctx context.Context, id string, opportunity, revision int, action string, values map[string]*string) (Review, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Review{}, err
	}
	defer tx.Rollback()
	if err = lockAsset(ctx, tx, id); err != nil {
		return Review{}, err
	}
	r, err := currentReview(ctx, tx, id, opportunity)
	if err != nil {
		return Review{}, err
	}
	if r.Revision != revision {
		return Review{}, stale
	}
	switch action {
	case "edit":
		if r.Status == "imported" {
			return Review{}, conflict
		}
		if revision >= 100 {
			return Review{}, capped
		}
		item, err := edited(r.Extraction, values)
		if err != nil {
			return Review{}, err
		}
		if err = saveRevision(ctx, tx, id, opportunity, revision+1, "user", item); err != nil {
			return Review{}, err
		}
	case "confirm":
		if _, err := catalog(r.Extraction); err != nil {
			return Review{}, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO screenshot_reviews(asset_id,opportunity,revision)
 VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, id, opportunity, revision); err != nil {
			return Review{}, err
		}
	case "import":
		if r.Status == "imported" {
			return r, nil
		}
		if r.Status != "confirmed" {
			return Review{}, unconfirmed
		}
		listing, err := catalog(r.Extraction)
		if err != nil {
			return Review{}, err
		}
		var key string
		if err = tx.QueryRowContext(ctx, "SELECT gen_random_uuid()").Scan(&key); err != nil {
			return Review{}, err
		}
		job, err := jobs.ImportReviewed(ctx, tx, listing, "reviewed:"+key)
		if err != nil {
			return Review{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE screenshot_reviews SET job_id=$4,imported_at=now()
 WHERE asset_id=$1 AND opportunity=$2 AND revision=$3`, id, opportunity, revision, job); err != nil {
			return Review{}, err
		}
	default:
		return Review{}, invalid
	}
	r, err = currentReview(ctx, tx, id, opportunity)
	if err != nil {
		return Review{}, err
	}
	return r, tx.Commit()
}
