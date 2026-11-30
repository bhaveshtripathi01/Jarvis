package resume

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"time"
)

func (s *Service) Run(ctx context.Context, logger *slog.Logger) {
	start, cancel := context.WithTimeout(ctx, 10*time.Second)
	if err := s.cleanup(start, true); err != nil && ctx.Err() == nil {
		logger.Warn("resume startup cleanup deferred")
	}
	cancel()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Minute)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := s.processNext(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("resume processing state update failed")
			}
		case <-cleanup.C:
			operation, cancel := context.WithTimeout(ctx, 5*time.Second)
			if err := s.cleanup(operation, false); err != nil && ctx.Err() == nil {
				logger.Warn("resume file cleanup deferred")
			}
			cancel()
		}
	}
}

func (s *Service) processNext(ctx context.Context) error {
	claim, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var id, mime string
	var started time.Time
	err := s.db.QueryRowContext(claim, `
		UPDATE resume_versions SET status='processing',started_at=clock_timestamp(),error_code=''
		WHERE id=(SELECT id FROM resume_versions
		WHERE status='pending' OR (status='processing' AND started_at<now()-interval '2 minutes')
		ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id,mime,started_at`).Scan(&id, &mime, &started)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	cancel()
	work, stop := context.WithTimeout(ctx, 45*time.Second)
	p, err := s.extract(work, id, mime)
	stop()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	finish, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	tx, dbErr := s.db.BeginTx(finish, nil)
	if dbErr != nil {
		return dbErr
	}
	defer tx.Rollback()
	status, code := "ready", ""
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		status, code = "failed", "PROCESSING_TIMEOUT"
	case errors.Is(err, malformed), errors.Is(err, encrypted), errors.Is(err, unsupported), errors.Is(err, lowQuality), errors.Is(err, unavailable):
		status, code = "failed", err.Error()
	case err != nil:
		status, code = "failed", "PROCESSING_FAILED"
	}
	result, dbErr := tx.ExecContext(finish, "UPDATE resume_versions SET status=$1,error_code=$2,started_at=NULL WHERE id=$3 AND started_at=$4", status, code, id, started)
	if dbErr != nil {
		return dbErr
	}
	count, dbErr := result.RowsAffected()
	if dbErr != nil || count == 0 {
		return dbErr
	}
	if err == nil {
		p.Revision = 1
		if dbErr = saveProfile(finish, tx, id, p); dbErr != nil {
			return dbErr
		}
	}
	return tx.Commit()
}

func (s *Service) extract(ctx context.Context, id, mime string) (Profile, error) {
	if err := ctx.Err(); err != nil {
		return Profile{}, err
	}
	var sources []Source
	var err error
	method := "docx"
	if mime == docx {
		f, err := s.root.Open(id)
		if err != nil {
			return Profile{}, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 20<<20))
		if err != nil {
			return Profile{}, err
		}
		sources, err = extractWord(data)
		if err != nil {
			return Profile{}, err
		}
	} else {
		method = "pdf_text"
		var ocr bool
		sources, ocr, err = extractPDF(ctx, filepath.Join(s.dir, id))
		if err != nil {
			return Profile{}, err
		}
		if ocr {
			method = "pdf_ocr"
		}
	}
	if err := ctx.Err(); err != nil {
		return Profile{}, err
	}
	letters := 0
	for _, source := range sources {
		letters += letterCount(source.Text)
	}
	if letters < 15 {
		return Profile{}, lowQuality
	}
	p := infer(sources, method, time.Now().UTC())
	if method == "pdf_ocr" {
		p.Warnings = append(p.Warnings, "OCR was used. Verify reading order and character accuracy.")
	}
	if len(p.Claims) < 4 {
		p.Quality = "limited"
		p.Warnings = append(p.Warnings, "Few claims could be extracted. Review the original document.")
	}
	return p, nil
}
