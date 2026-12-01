package jobs

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// ReviewedDuplicate looks for exact URLs or the existing conservative
// company/title/location and description match. The URL is never visited.
func ReviewedDuplicate(ctx context.Context, db queryRower, listing Listing) (string, error) {
	if err := normalizeListing(&listing, true); err != nil {
		return "", err
	}
	return reviewedDuplicate(ctx, db, listing)
}

func reviewedDuplicate(ctx context.Context, db queryRower, j Listing) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `SELECT l.job_id FROM job_listings l
 WHERE ($1<>'' AND l.canonical_url=$1) OR
 ($2<>'' AND l.fingerprint=$2 AND $3<>'' AND l.description=$3 AND l.closed_at IS NULL AND (l.expires_at IS NULL OR l.expires_at>now()))
 ORDER BY (l.canonical_url=$1 AND $1<>'') DESC, (l.closed_at IS NULL AND (l.expires_at IS NULL OR l.expires_at>now())) DESC,
 l.first_seen_at,l.job_id LIMIT 1`, j.Canonical, j.Fingerprint, j.Description).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// ImportReviewed joins the caller's transaction so the canonical job and its
// private review provenance commit together. Existing listings are preserved.
// key is an opaque, server-generated identifier for the reviewed listing.
func ImportReviewed(ctx context.Context, tx *sql.Tx, listing Listing, key string) (string, error) {
	if key == "" {
		return "", errInvalid
	}
	if err := normalizeListing(&listing, true); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(24013605)"); err != nil {
		return "", err
	}
	if id, err := reviewedDuplicate(ctx, tx, listing); err != nil || id != "" {
		return id, err
	}
	var source string
	if err := tx.QueryRowContext(ctx, "SELECT id FROM job_sources WHERE provider='manual' AND board='local'").Scan(&source); err != nil {
		return "", err
	}
	listing.Key = key
	if listing.Canonical != "" {
		listing.Key = listing.Canonical
	}
	return upsert(ctx, tx, source, listing, time.Now().UTC())
}
