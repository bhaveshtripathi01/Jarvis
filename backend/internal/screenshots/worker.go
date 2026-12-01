package screenshots

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"time"
)

type lease struct {
	id    string
	run   int
	token string
}

func (s *Service) Run(ctx context.Context, logger *slog.Logger) {
	start, stop := context.WithTimeout(ctx, 10*time.Second)
	if err := s.cleanupFiles(start, true); err != nil && ctx.Err() == nil {
		logger.Warn("screenshot startup cleanup deferred")
	}
	stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	clean := time.NewTicker(time.Minute)
	defer clean.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := s.processNext(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("screenshot worker state update deferred")
			}
		case <-clean.C:
			work, stop := context.WithTimeout(ctx, 5*time.Second)
			if err := s.cleanupFiles(work, false); err != nil && ctx.Err() == nil {
				logger.Warn("screenshot file cleanup deferred")
			}
			stop()
		}
	}
}

func (s *Service) claim(ctx context.Context) (lease, error) {
	var l lease
	_, err := s.db.ExecContext(ctx, `UPDATE screenshot_runs SET state='failed',error_code='WORKER_INTERRUPTED',
 lease_token=NULL,lease_until=NULL,finished_at=now() WHERE state='processing' AND lease_until<=now() AND attempts>=3`)
	if err != nil {
		return l, err
	}
	err = s.db.QueryRowContext(ctx, `WITH choice AS (
 SELECT asset_id,run FROM screenshot_runs
 WHERE attempts<3 AND available_at<=now() AND (state='queued' OR (state='processing' AND lease_until<=now()))
 ORDER BY available_at,asset_id LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE screenshot_runs r SET state='processing',attempts=r.attempts+1,
 lease_token=gen_random_uuid(),lease_until=now()+interval '60 seconds',error_code=''
 FROM choice c WHERE (r.asset_id,r.run)=(c.asset_id,c.run) RETURNING r.asset_id,r.run,r.lease_token`).
		Scan(&l.id, &l.run, &l.token)
	return l, err
}

func (s *Service) processNext(ctx context.Context) error {
	claimCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	l, err := s.claim(claimCtx)
	stop()
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, 25*time.Second)
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		poll := time.NewTicker(400 * time.Millisecond)
		defer poll.Stop()
		for {
			select {
			case <-work.Done():
				return
			case <-poll.C:
				var active bool
				lookup, end := context.WithTimeout(work, time.Second)
				err := s.db.QueryRowContext(lookup, `SELECT EXISTS(SELECT 1 FROM screenshot_runs WHERE asset_id=$1 AND run=$2
 AND state='processing' AND lease_token=$3)`, l.id, l.run, l.token).Scan(&active)
				end()
				if err == nil && !active {
					cancel()
					return
				}
			}
		}
	}()
	var output OCR
	var raw string
	image, workErr := s.readImage(l.id)
	if workErr == nil {
		output, raw, workErr = s.recognize(work, image)
	}
	if work.Err() != nil {
		workErr = work.Err()
	}
	cancel()
	<-watchDone
	if ctx.Err() != nil {
		return ctx.Err()
	}
	finish, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	return s.finish(finish, l, output, raw, workErr)
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "OCR_TIMEOUT"
	case errors.Is(err, ocrUnavailable), errors.Is(err, ocrFailed), errors.Is(err, ocrLimit),
		errors.Is(err, invalidImage), errors.Is(err, storage):
		return err.Error()
	default:
		return "OCR_FAILED"
	}
}

func (s *Service) finish(ctx context.Context, l lease, ocr OCR, raw string, workErr error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockAsset(ctx, tx, l.id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	state, code := "extracted", ""
	if workErr != nil {
		state, code = "failed", errorCode(workErr)
	}
	result, err := tx.ExecContext(ctx, `UPDATE screenshot_runs SET state=$4,error_code=$5,
 lease_token=NULL,lease_until=NULL,finished_at=now()
 WHERE asset_id=$1 AND run=$2 AND lease_token=$3 AND state='processing' AND lease_until>now()`, l.id, l.run, l.token, state, code)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	if workErr == nil {
		data, err := json.Marshal(ocr)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO screenshot_ocr(asset_id,run,raw_tsv,document)
 VALUES($1,$2,$3,$4::jsonb)`, l.id, l.run, raw, string(data)); err != nil {
			return err
		}
		for i, item := range detect(ocr, time.Now().UTC()) {
			if err = saveRevision(ctx, tx, l.id, i+1, 1, "ocr", item); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
