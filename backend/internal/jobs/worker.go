package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"
)

const maxAttempts = 3

func (s *Service) Run(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.tick(ctx); err != nil && ctx.Err() == nil {
				var sqlError interface{ SQLState() string }
				if errors.As(err, &sqlError) {
					logger.Warn("job sync state update failed", "sql_state", sqlError.SQLState())
				} else {
					logger.Warn("job sync state update failed", "error_type", fmt.Sprintf("%T", err))
				}
			}
		}
	}
}

func (s *Service) tick(ctx context.Context) error {
	dbCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if err := s.schedule(dbCtx); err != nil {
		return err
	}
	var id string
	var attempt int
	var src Source
	err := s.db.QueryRowContext(dbCtx, `
	UPDATE job_sync_runs r SET status='running',attempts=r.attempts+1,lease_until=now()+interval '4 minutes'
	FROM job_sources s
	WHERE r.source_id=s.id AND r.id=(
	 SELECT a.id FROM job_sync_runs a JOIN job_sources b ON b.id=a.source_id
	 WHERE b.enabled AND a.attempts<$1 AND a.available_at<=now()
	  AND (a.status='queued' OR (a.status='running' AND a.lease_until<=now()))
	 ORDER BY a.available_at,a.created_at LIMIT 1 FOR UPDATE OF a SKIP LOCKED)
	RETURNING r.id,r.attempts,s.id,s.provider,s.board,s.company,s.interval_minutes`, maxAttempts).
		Scan(&id, &attempt, &src.ID, &src.Provider, &src.Board, &src.Company, &src.Interval)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, _ = s.db.ExecContext(dbCtx, `UPDATE job_sources SET last_attempt_at=now() WHERE id=$1`, src.ID)
	stop()
	started := time.Now()
	fetchCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	list, fetchErr := s.fetch(fetchCtx, src)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	writeCtx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	return s.finish(writeCtx, src, id, attempt, list, fetchErr, time.Since(started))
}

func (s *Service) schedule(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Retire a crashed final attempt. Its source cooldown is already set when the attempt is started by the scheduler.
	_, err = tx.ExecContext(ctx, `UPDATE job_sync_runs SET status='failed',lease_until=NULL,error_code='WORKER_INTERRUPTED',finished_at=now()
	WHERE status='running' AND lease_until<=now() AND attempts >= $1`, maxAttempts)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `WITH due AS (
	 SELECT id FROM job_sources s WHERE s.enabled AND s.next_sync_at<=now()
	 AND NOT EXISTS(SELECT 1 FROM job_sync_runs r WHERE r.source_id=s.id AND r.status IN ('queued','running'))
	 ORDER BY s.next_sync_at,s.id LIMIT 10 FOR UPDATE SKIP LOCKED
	), enqueued AS (
	 INSERT INTO job_sync_runs(source_id) SELECT id FROM due ON CONFLICT DO NOTHING RETURNING source_id
	) UPDATE job_sources s SET next_sync_at=now()+make_interval(mins=>s.interval_minutes)
	 FROM enqueued WHERE s.id=enqueued.source_id`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func nextRetry(err error, attempt int) (time.Duration, bool) {
	var e upstreamError
	if errors.As(err, &e) {
		if e.status != 408 && e.status != 429 && e.status < 500 {
			return 0, false
		}
		if e.retry > 0 {
			return e.retry + time.Duration(rand.IntN(4))*time.Second, true
		}
		if e.status == 429 {
			return time.Minute + time.Duration(rand.IntN(10))*time.Second, true
		}
	}
	if !errors.Is(err, errNetwork) && e.status == 0 {
		return 0, false
	}
	return time.Duration(15*(1<<min(attempt-1, 2))+rand.IntN(8)) * time.Second, true
}

func (s *Service) finish(ctx context.Context, src Source, id string, attempt int, list []Listing, result error, elapsed time.Duration) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var interval int
	var enabled bool
	if err = tx.QueryRowContext(ctx, "SELECT interval_minutes,enabled FROM job_sources WHERE id=$1 FOR UPDATE", src.ID).Scan(&interval, &enabled); err != nil {
		return err
	}
	var current string
	var attempts int
	if err = tx.QueryRowContext(ctx, "SELECT status,attempts FROM job_sync_runs WHERE id=$1 FOR UPDATE", id).Scan(&current, &attempts); err != nil {
		return err
	}
	if !enabled || current != "running" || attempts != attempt {
		return nil
	}
	var partial incompleteSnapshotError
	complete := result == nil
	var warning *string
	if errors.As(result, &partial) {
		code := partial.Error()
		warning = &code
	} else if result != nil {
		delay, retry := nextRetry(result, attempt)
		status := "failed"
		if retry && attempt < maxAttempts {
			status = "queued"
		}
		until := time.Now().UTC().Add(delay)
		_, err = tx.ExecContext(ctx, `UPDATE job_sync_runs SET status=$2,error_code=$3,lease_until=NULL,available_at=$4,duration_ms=$5,
		 finished_at=CASE WHEN $2='failed' THEN now() ELSE NULL END WHERE id=$1`, id, status, result.Error(), until, elapsed.Milliseconds())
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE job_sources SET next_sync_at=GREATEST(next_sync_at,$2,now()+make_interval(mins=>interval_minutes)),
		 failure_count=failure_count+1,last_error=$3,last_duration_ms=$4 WHERE id=$1`, src.ID, until, result.Error(), elapsed.Milliseconds())
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(24013605)"); err != nil {
		return err
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	stats, err := applySnapshot(ctx, tx, src.ID, list, at, complete)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE job_sync_runs SET status='succeeded',job_count=$2,fetched_count=$2,inserted_count=$3,
	 updated_count=$4,closed_count=$5,duration_ms=$6,complete=$7,error_code=$8,lease_until=NULL,finished_at=now() WHERE id=$1`,
		id, len(list), stats.inserted, stats.updated, stats.closed, elapsed.Milliseconds(), complete, warning); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE job_sources SET next_sync_at=now()+make_interval(mins=>$2),last_success_at=now(),
	 failure_count=0,last_error=$8,last_fetched_count=$3,last_inserted_count=$4,last_updated_count=$5,last_closed_count=$6,last_duration_ms=$7
	 WHERE id=$1`, src.ID, interval, len(list), stats.inserted, stats.updated, stats.closed, elapsed.Milliseconds(), warning); err != nil {
		return err
	}
	return tx.Commit()
}

type snapshotStats struct{ inserted, updated, closed int }

func applySnapshot(ctx context.Context, tx *sql.Tx, source string, list []Listing, at time.Time, complete bool) (snapshotStats, error) {
	stats := snapshotStats{}
	keys := make([]string, 0, len(list))
	old := make(map[string]string, len(list))
	rows, err := tx.QueryContext(ctx, `SELECT source_key,content_hash FROM job_listings WHERE source_id=$1 AND source_key=ANY($2::text[])`, source, listingKeys(list))
	if err != nil {
		return stats, err
	}
	for rows.Next() {
		var key, hash string
		if err = rows.Scan(&key, &hash); err != nil {
			rows.Close()
			return stats, err
		}
		old[key] = hash
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return stats, err
	}
	rows.Close()
	for _, j := range list {
		if _, err := upsert(ctx, tx, source, j, at); err != nil {
			return stats, err
		}
		hash, err := listingHash(j)
		if err != nil {
			return stats, err
		}
		if previous, exists := old[j.Key]; !exists {
			stats.inserted++
		} else if previous != hash {
			stats.updated++
		}
		keys = append(keys, j.Key)
	}
	if !complete {
		return stats, nil
	}
	rows, err = tx.QueryContext(ctx, `UPDATE job_listings SET missing_count=missing_count+1,last_checked_at=$2,
	 closed_at=CASE WHEN missing_count>=1 THEN $2::timestamptz ELSE NULL END
	 WHERE source_id=$1 AND NOT (source_key=ANY($3::text[])) AND closed_at IS NULL RETURNING (missing_count>=1)`, source, at, keys)
	if err != nil {
		return stats, err
	}
	for rows.Next() {
		var closed bool
		if err = rows.Scan(&closed); err != nil {
			rows.Close()
			return stats, err
		}
		if closed {
			stats.closed++
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return stats, err
	}
	rows.Close()
	return stats, nil
}

func listingKeys(list []Listing) []string {
	keys := make([]string, 0, len(list))
	for _, item := range list {
		keys = append(keys, item.Key)
	}
	return keys
}
