package matching

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

var errInvalid = errors.New("INVALID_REQUEST")
var errNoProfile = errors.New("PROFILE_REQUIRED")
var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type Service struct{ db *sql.DB }

func New(db *sql.DB) *Service { return &Service{db: db} }

type identity struct {
	Version      string `json:"profileVersion"`
	Revision     int    `json:"profileRevision"`
	PreferenceID int64  `json:"preferenceVersion"`
	ConfigID     int64  `json:"scoringVersion"`
}

func (i identity) args() []any { return []any{i.Version, i.Revision, i.PreferenceID, i.ConfigID} }

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const settingsIdentity = `SELECT COALESCE(s.profile_version::text,''),COALESCE(p.revision,0),s.preference_id,s.config_id,s.paused
 FROM matching_settings s
 LEFT JOIN LATERAL (SELECT revision FROM resume_profiles WHERE version_id=s.profile_version ORDER BY revision DESC LIMIT 1) p ON true
 WHERE singleton`

func current(ctx context.Context, q queryer, lock bool) (identity, bool, error) {
	var i identity
	var paused bool
	query := settingsIdentity
	if lock {
		query += " FOR UPDATE OF s"
	}
	err := q.QueryRowContext(ctx, query).Scan(&i.Version, &i.Revision, &i.PreferenceID, &i.ConfigID, &paused)
	return i, paused, err
}

type ProfileOption struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Number   int    `json:"number"`
	Revision int    `json:"revision"`
}
type Settings struct {
	identity
	Paused      bool            `json:"paused"`
	Preferences Preferences     `json:"preferences"`
	Weights     Weights         `json:"weights"`
	Algorithm   string          `json:"algorithm"`
	Profiles    []ProfileOption `json:"profiles"`
}

func (s *Service) settings(ctx context.Context) (Settings, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	out := Settings{Profiles: []ProfileOption{}}
	out.identity, out.Paused, err = current(ctx, tx, false)
	if err != nil {
		return out, err
	}
	out.Preferences, out.Weights, out.Algorithm, err = loadConfig(ctx, tx, out.identity)
	if err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT v.id,v.filename,v.number,p.revision FROM resume_versions v
 JOIN LATERAL (SELECT revision FROM resume_profiles WHERE version_id=v.id ORDER BY revision DESC LIMIT 1) p ON true
 ORDER BY v.created_at DESC,v.id LIMIT 100`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProfileOption
		if err = rows.Scan(&p.ID, &p.Filename, &p.Number, &p.Revision); err != nil {
			return out, err
		}
		out.Profiles = append(out.Profiles, p)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func loadConfig(ctx context.Context, db queryer, i identity) (Preferences, Weights, string, error) {
	var pref Preferences
	var weights Weights
	var rawPref, rawWeights []byte
	var version string
	err := db.QueryRowContext(ctx, `SELECT p.document,c.weights,c.algorithm FROM matching_preferences p CROSS JOIN matching_configs c
 WHERE p.id=$1 AND c.id=$2`, i.PreferenceID, i.ConfigID).Scan(&rawPref, &rawWeights, &version)
	if err == nil {
		err = json.Unmarshal(rawPref, &pref)
	}
	if err == nil {
		err = json.Unmarshal(rawWeights, &weights)
	}
	return pref, weights, version, err
}

type settingsInput struct {
	ProfileVersion string      `json:"profileVersion"`
	Preferences    Preferences `json:"preferences"`
	Weights        []int       `json:"weights"`
}

func validate(in *settingsInput) error {
	if in.ProfileVersion != "" && !uuidPattern.MatchString(in.ProfileVersion) {
		return errInvalid
	}
	if len(in.Weights) != 6 {
		return errInvalid
	}
	total := 0
	for _, w := range in.Weights {
		if w < 1 || w > 100 {
			return errInvalid
		}
		total += w
	}
	if total != 100 {
		return errInvalid
	}
	p := &in.Preferences
	tidy := func(values []string, allowed []string) ([]string, error) {
		if len(values) > 20 {
			return nil, errInvalid
		}
		out := []string{}
		for _, item := range values {
			n := normalized(item)
			if n == "" || len(n) > 150 || strings.ContainsRune(n, 0) || len(allowed) > 0 && !slices.Contains(allowed, n) {
				return nil, errInvalid
			}
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
		slices.Sort(out)
		return out, nil
	}
	for _, item := range []struct {
		choice  *Choice
		allowed []string
	}{
		{&p.Titles, nil}, {&p.Technologies, nil}, {&p.Locations, nil}, {&p.Companies, nil},
		{&p.Levels, []string{"intern", "junior", "mid", "senior", "principal"}},
		{&p.Workplaces, []string{"remote", "hybrid", "onsite"}},
		{&p.Employment, []string{"full-time", "part-time", "contract", "internship"}},
	} {
		var err error
		if item.choice.Values, err = tidy(item.choice.Values, item.allowed); err != nil {
			return err
		}
		if len(item.choice.Values) == 0 {
			item.choice.Strict = false
		}
	}
	var err error
	if p.ExcludedCompanies, err = tidy(p.ExcludedCompanies, nil); err != nil {
		return err
	}
	p.CurrentLocation = normalized(p.CurrentLocation)
	p.SalaryCurrency = strings.ToUpper(strings.TrimSpace(p.SalaryCurrency))
	if len(p.CurrentLocation) > 150 || strings.ContainsRune(p.CurrentLocation, 0) || p.SalaryMin < 0 || p.SalaryMin > 100_000_000 {
		return errInvalid
	}
	if p.SalaryMin == 0 {
		p.SalaryCurrency = ""
		p.SalaryStrict = false
	}
	if p.SalaryMin > 0 && !slices.Contains([]string{"USD", "EUR", "GBP", "CAD", "INR"}, p.SalaryCurrency) {
		return errInvalid
	}
	if p.ConfirmedExperienceMonths != nil && (*p.ConfirmedExperienceMonths < 0 || *p.ConfirmedExperienceMonths > 960) {
		return errInvalid
	}
	return nil
}

func (s *Service) update(ctx context.Context, in settingsInput) (Settings, error) {
	if err := validate(&in); err != nil {
		return Settings{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	i, _, err := current(ctx, tx, true)
	if err != nil {
		return Settings{}, err
	}
	if in.ProfileVersion != "" {
		var exists bool
		err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resume_profiles WHERE version_id=$1)", in.ProfileVersion).Scan(&exists)
		if err != nil {
			return Settings{}, err
		}
		if !exists {
			return Settings{}, errNoProfile
		}
	}
	pref, _ := json.Marshal(in.Preferences)
	weights, _ := json.Marshal(in.Weights)
	var prefSame, weightsSame bool
	err = tx.QueryRowContext(ctx, `SELECT p.document=$3::jsonb,c.weights=$4::jsonb AND c.algorithm=$5 FROM matching_preferences p
 CROSS JOIN matching_configs c WHERE p.id=$1 AND c.id=$2`, i.PreferenceID, i.ConfigID, string(pref), string(weights), algorithm).Scan(&prefSame, &weightsSame)
	if err != nil {
		return Settings{}, err
	}
	if !prefSame {
		err = tx.QueryRowContext(ctx, "INSERT INTO matching_preferences(document) VALUES($1::jsonb) RETURNING id", string(pref)).Scan(&i.PreferenceID)
		if err != nil {
			return Settings{}, err
		}
	}
	if !weightsSame {
		err = tx.QueryRowContext(ctx, "INSERT INTO matching_configs(algorithm,weights) VALUES($1,$2::jsonb) RETURNING id", algorithm, string(weights)).Scan(&i.ConfigID)
		if err != nil {
			return Settings{}, err
		}
	}
	if !prefSame || !weightsSame || i.Version != in.ProfileVersion {
		_, err = tx.ExecContext(ctx, `UPDATE matching_settings SET profile_version=NULLIF($1,'')::uuid,preference_id=$2,config_id=$3,paused=false
 WHERE singleton`, in.ProfileVersion, i.PreferenceID, i.ConfigID)
		if err != nil {
			return Settings{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Settings{}, err
	}
	return s.settings(ctx)
}

type Ranked struct {
	Employment   string        `json:"employment,omitempty"`
	Skills       []string      `json:"skills"`
	Requirements *Requirements `json:"requirements,omitempty"`
	JobID        string        `json:"jobId"`
	JobRevision  string        `json:"jobRevision"`
	Extractor    string        `json:"extractor"`
	identity
	Job    Job    `json:"job"`
	Result Result `json:"match"`
	Saved  bool   `json:"saved"`
}
type filters struct {
	summary                             bool
	eligibility                         string
	confidence, minScore, limit, offset int
	saved                               bool
	ids                                 []string
}

const currentResults = ` FROM matching_results m JOIN matching_open_jobs o ON o.job_id=m.job_id AND o.matching_revision=m.job_revision
 JOIN matching_job_revisions j ON j.id=m.job_revision JOIN matching_requirements req ON req.job_revision=m.job_revision AND req.extractor=m.extractor LEFT JOIN matching_saved_jobs saved ON saved.job_id=m.job_id
 JOIN matching_settings s ON s.singleton AND s.profile_version=m.profile_version AND s.preference_id=m.preference_id AND s.config_id=m.config_id
 WHERE m.profile_revision=(SELECT max(revision) FROM resume_profiles WHERE version_id=s.profile_version) AND m.extractor=$1
 AND EXISTS(SELECT 1 FROM matching_configs c WHERE c.id=m.config_id AND c.algorithm=$2)`

func (s *Service) ranked(ctx context.Context, f filters) ([]Ranked, error) {
	ids := f.ids
	if ids == nil {
		ids = []string{}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.job_id,m.job_revision,m.extractor,m.profile_version,m.profile_revision,m.preference_id,m.config_id,
 CASE WHEN $10 THEN j.document-'description' ELSE j.document END,
 CASE WHEN $10 THEN m.result-'findings' ELSE m.result END,(saved.job_id IS NOT NULL),
 req.document`+currentResults+`
 AND ($3='' OR m.eligibility=$3) AND m.confidence>=$4 AND m.score>=$5 AND (NOT $6 OR saved.job_id IS NOT NULL)
 AND (cardinality($7::text[])=0 OR m.job_id::text=ANY($7::text[]))
 ORDER BY CASE m.result->>'priority' WHEN 'high' THEN 0 WHEN 'review' THEN 1 ELSE 2 END,
 m.score DESC,m.confidence DESC,m.job_id LIMIT $8 OFFSET $9`,
		extractorVersion, algorithm, f.eligibility, f.confidence, f.minScore, f.saved, ids, f.limit, f.offset, f.summary)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ranked{}
	for rows.Next() {
		var r Ranked
		var j, m, req []byte
		if err = rows.Scan(&r.JobID, &r.JobRevision, &r.Extractor, &r.Version, &r.Revision, &r.PreferenceID, &r.ConfigID, &j, &m, &r.Saved, &req); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(j, &r.Job); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(m, &r.Result); err != nil {
			return nil, err
		}
		var requirements Requirements
		if err = json.Unmarshal(req, &requirements); err != nil {
			return nil, err
		}
		r.Employment = requirements.Employment
		r.Skills = []string{}
		for _, item := range requirements.Items {
			if item.Kind != "skill" || (item.Mode != "mandatory" && item.Mode != "preferred") {
				continue
			}
			for _, option := range item.Options {
				if len(r.Skills) < 8 && !slices.Contains(r.Skills, option) {
					r.Skills = append(r.Skills, option)
				}
			}
		}
		if !f.summary {
			r.Requirements = &requirements
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type Run struct {
	ID string `json:"id"`
	identity
	Status    string     `json:"status"`
	Processed int        `json:"processed"`
	Retries   int        `json:"retries"`
	Error     *string    `json:"errorCode"`
	Created   time.Time  `json:"createdAt"`
	Finished  *time.Time `json:"finishedAt"`
}

const runFields = "id,profile_version,profile_revision,preference_id,config_id,status,processed,retries,error_code,created_at,finished_at"

type scanner interface{ Scan(...any) error }

func scanRun(row scanner) (Run, error) {
	var r Run
	err := row.Scan(&r.ID, &r.Version, &r.Revision, &r.PreferenceID, &r.ConfigID, &r.Status, &r.Processed, &r.Retries, &r.Error, &r.Created, &r.Finished)
	return r, err
}
func (s *Service) runs(ctx context.Context, id string) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runFields+` FROM matching_runs WHERE ($1='' OR id=NULLIF($1,'')::uuid)
 ORDER BY created_at DESC,id DESC LIMIT 20`, id)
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
func (s *Service) saveJob(ctx context.Context, id string, saved bool) error {
	if saved {
		var exists bool
		err := s.db.QueryRowContext(ctx, `WITH inserted AS (
          INSERT INTO matching_saved_jobs(job_id) SELECT id FROM jobs WHERE id=$1 ON CONFLICT DO NOTHING
        ) SELECT EXISTS(SELECT 1 FROM jobs WHERE id=$1)`, id).Scan(&exists)
		if err == nil && !exists {
			return sql.ErrNoRows
		}
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM matching_saved_jobs WHERE job_id=$1", id)
	return err
}

func (i identity) valid() bool { return i.Version != "" && i.Revision > 0 }
