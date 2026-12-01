package matching

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"careerpilot/internal/resume"
)

const batchSize = 24
const maxRetries = 3

const pendingFilter = ` WHERE NOT EXISTS(
 SELECT 1 FROM matching_results m WHERE m.job_id=o.job_id AND m.job_revision=o.matching_revision AND
 m.profile_version=$1 AND m.profile_revision=$2 AND m.preference_id=$3 AND m.config_id=$4 AND m.extractor=$5)`

func (s *Service) plan(ctx context.Context, manual bool) (Run, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback()
	i, paused, err := current(ctx, tx, true)
	if err != nil {
		return Run{}, err
	}
	if !i.valid() {
		if manual {
			return Run{}, errNoProfile
		}
		return Run{}, tx.Commit()
	}
	if paused {
		if !manual {
			return Run{}, tx.Commit()
		}
		if _, err = tx.ExecContext(ctx, "UPDATE matching_settings SET paused=false WHERE singleton"); err != nil {
			return Run{}, err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE matching_runs SET status='canceled',lease_until=NULL,lease_token=NULL,finished_at=now()
 WHERE status IN ('queued','running') AND (profile_version,profile_revision,preference_id,config_id)<>($1,$2,$3,$4)`, i.args()...)
	if err != nil {
		return Run{}, err
	}
	active, err := scanRun(tx.QueryRowContext(ctx, `SELECT `+runFields+` FROM matching_runs WHERE status IN ('queued','running')`))
	if err == nil {
		return active, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Run{}, err
	}
	var pending bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM matching_open_jobs o"+pendingFilter+")", append(i.args(), extractorVersion)...).Scan(&pending); err != nil {
		return Run{}, err
	}
	if !manual {
		if !pending {
			return Run{}, tx.Commit()
		}
		var cooling bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM matching_runs
 WHERE (profile_version,profile_revision,preference_id,config_id)=($1,$2,$3,$4)
 AND status='failed' AND finished_at>now()-interval '5 minutes')`, i.args()...).Scan(&cooling)
		if err != nil {
			return Run{}, err
		}
		if cooling {
			return Run{}, tx.Commit()
		}
	}
	status := "queued"
	if !pending {
		status = "completed"
	}
	r, err := scanRun(tx.QueryRowContext(ctx, `INSERT INTO matching_runs(profile_version,profile_revision,preference_id,config_id,status,finished_at)
 VALUES($1,$2,$3,$4,$5,CASE WHEN $5='completed' THEN now() ELSE NULL END) RETURNING `+runFields, append(i.args(), status)...))
	if err != nil {
		return Run{}, err
	}
	return r, tx.Commit()
}

func (s *Service) cancel(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, _, err = current(ctx, tx, true); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE matching_runs SET status='canceled',lease_token=NULL,lease_until=NULL,finished_at=now()
 WHERE id=$1 AND status IN ('queued','running')`, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, "UPDATE matching_settings SET paused=true WHERE singleton"); err != nil {
		return err
	}
	return tx.Commit()
}

type lease struct {
	Run
	token string
}

func (s *Service) claim(ctx context.Context) (lease, error) {
	var l lease
	_, err := s.db.ExecContext(ctx, `UPDATE matching_runs SET status='failed',error_code='WORKER_INTERRUPTED',lease_until=NULL,
 lease_token=NULL,finished_at=now() WHERE status='running' AND lease_until<=now() AND retries>=$1`, maxRetries)
	if err != nil {
		return l, err
	}
	err = s.db.QueryRowContext(ctx, `UPDATE matching_runs SET status='running',lease_token=gen_random_uuid(),lease_until=now()+interval '30 seconds',
 retries=retries+CASE WHEN status='running' THEN 1 ELSE 0 END
 WHERE id=(SELECT id FROM matching_runs WHERE available_at<=now()
 AND (status='queued' OR (status='running' AND lease_until<=now() AND retries<$1))
 ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING `+runFields+`,lease_token`, maxRetries).Scan(&l.ID, &l.Version, &l.Revision, &l.PreferenceID, &l.ConfigID,
		&l.Status, &l.Processed, &l.Retries, &l.Error, &l.Created, &l.Finished, &l.token)
	return l, err
}

func (s *Service) Run(ctx context.Context, logger *slog.Logger) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := s.tick(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("matching state update failed")
			}
		}
	}
}

func (s *Service) tick(ctx context.Context) error {
	work, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if _, err := s.plan(work, false); err != nil {
		return err
	}
	l, err := s.claim(work)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = s.batch(work, l); err == nil || ctx.Err() != nil {
		return err
	}
	retry, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	delay := 5*(1<<min(l.Retries, 3)) + rand.IntN(5)
	_, retryErr := s.db.ExecContext(retry, `UPDATE matching_runs SET retries=retries+1,
 status=CASE WHEN retries+1>=$3 THEN 'failed' ELSE 'queued' END,
 finished_at=CASE WHEN retries+1>=$3 THEN now() ELSE NULL END,
 error_code='MATCH_BATCH_FAILED',available_at=now()+make_interval(secs=>$4),lease_until=NULL,lease_token=NULL
 WHERE id=$1 AND lease_token=$2`, l.ID, l.token, maxRetries, delay)
	return errors.Join(err, retryErr)
}

type rowJob struct {
	id, revision string
	job          Job
	reqRaw       []byte
}

func (s *Service) batch(ctx context.Context, l lease) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state string
	err = tx.QueryRowContext(ctx, `SELECT status FROM matching_runs WHERE id=$1 AND lease_token=$2 AND lease_until>now() FOR UPDATE`, l.ID, l.token).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	i, paused, err := current(ctx, tx, false)
	if err != nil {
		return err
	}
	if paused || i != l.identity {
		_, err = tx.ExecContext(ctx, `UPDATE matching_runs SET status='canceled',finished_at=now(),lease_until=NULL,lease_token=NULL WHERE id=$1`, l.ID)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	pref, weights, version, err := loadConfig(ctx, tx, l.identity)
	if err != nil {
		return err
	}
	if version != algorithm {
		return errors.New("unsupported matching configuration")
	}
	var raw []byte
	if err = tx.QueryRowContext(ctx, `SELECT profile FROM resume_profiles WHERE version_id=$1 AND revision=$2`, l.Version, l.Revision).Scan(&raw); err != nil {
		return err
	}
	var profile resume.Profile
	if err = json.Unmarshal(raw, &profile); err != nil {
		return err
	}
	// Give a few recent jobs an early turn while reserving the rest of each
	// batch for the oldest pending jobs. A new import need not wait behind
	// the initial catalog, and sustained discovery cannot starve the backlog.
	rows, err := tx.QueryContext(ctx, `WITH recent AS MATERIALIZED (
 SELECT o.job_id,o.matching_revision FROM matching_open_jobs o JOIN jobs seen ON seen.id=o.job_id`+pendingFilter+`
 AND seen.first_seen_at>=now()-interval '2 minutes'
 ORDER BY seen.first_seen_at DESC,o.job_id LIMIT 4
 ), older AS (
 SELECT o.job_id,o.matching_revision FROM matching_open_jobs o JOIN jobs seen ON seen.id=o.job_id`+pendingFilter+`
 AND NOT EXISTS (SELECT 1 FROM recent WHERE recent.job_id=o.job_id)
 ORDER BY seen.first_seen_at,o.job_id LIMIT ($6-(SELECT count(*) FROM recent))
 ), pending AS (SELECT * FROM recent UNION ALL SELECT * FROM older)
 SELECT p.job_id,p.matching_revision,j.document,r.document FROM pending p JOIN matching_job_revisions j ON j.id=p.matching_revision
 LEFT JOIN matching_requirements r ON r.job_revision=p.matching_revision AND r.extractor=$5 ORDER BY p.job_id`,
		append(l.args(), extractorVersion, batchSize)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var pending []rowJob
	for rows.Next() {
		var item rowJob
		var raw []byte
		if err = rows.Scan(&item.id, &item.revision, &raw, &item.reqRaw); err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &item.job); err != nil {
			return err
		}
		pending = append(pending, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, j := range pending {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var requirements Requirements
		if j.reqRaw == nil {
			requirements = extract(j.job)
			raw, err := json.Marshal(requirements)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO matching_requirements(job_revision,extractor,document) VALUES($1,$2,$3::jsonb)
 ON CONFLICT DO NOTHING`, j.revision, extractorVersion, string(raw)); err != nil {
				return err
			}
		} else if err = json.Unmarshal(j.reqRaw, &requirements); err != nil {
			return err
		}
		result := score(profile, j.job, requirements, pref, weights)
		raw, err := json.Marshal(result)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO matching_results(job_id,job_revision,extractor,profile_version,profile_revision,
 preference_id,config_id,score,confidence,eligibility,result) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)
 ON CONFLICT DO NOTHING`, j.id, j.revision, extractorVersion, l.Version, l.Revision, l.PreferenceID, l.ConfigID, result.Score, result.Confidence, result.Eligibility, string(raw))
		if err != nil {
			return err
		}
	}
	status := "queued"
	if len(pending) < batchSize {
		status = "completed"
	}
	_, err = tx.ExecContext(ctx, `UPDATE matching_runs SET processed=processed+$2,status=$3,retries=0,error_code=NULL,lease_token=NULL,lease_until=NULL,
 available_at=now(),finished_at=CASE WHEN $3='completed' THEN now() ELSE NULL END WHERE id=$1`, l.ID, len(pending), status)
	if err != nil {
		return err
	}
	return tx.Commit()
}
