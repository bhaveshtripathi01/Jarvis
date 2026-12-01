package jobs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"careerpilot/internal/config"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func testDatabase(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("CAREERPILOT_TEST_JOBS_DB") != "1" {
		t.Skip("opt-in isolated PostgreSQL schema")
	}
	dsn, err := config.DatabaseURL()
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := "phase4_test_" + hex.EncodeToString([]byte(rand.Text()))
	if _, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("could not remove synthetic test schema")
		}
	})
	databaseURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := databaseURL.Query()
	query.Set("search_path", schema+",public")
	databaseURL.RawQuery = query.Encode()
	db, err := sql.Open("pgx", databaseURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	migration := os.Getenv("CAREERPILOT_JOBS_MIGRATION")
	if migration == "" {
		migration = "../../migrations/000003_jobs.sql"
	}
	migrationDir := filepath.Dir(migration)
	paths := []string{filepath.Join(migrationDir, "000002_resumes.sql"), migration,
		filepath.Join(migrationDir, "000004_matching.sql"), filepath.Join(migrationDir, "000005_live_discovery.sql")}
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		up, _, _ := strings.Cut(string(raw), "-- +goose Down")
		if _, err = db.ExecContext(t.Context(), up); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestPostgresDiscoveryLifecycle(t *testing.T) {
	db := testDatabase(t)
	ctx := t.Context()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	a := Listing{Key: "a", Title: "Synthetic Platform Developer", Company: "Fixture Co", Location: "Example City",
		Description: "Requirements\nDocker and PostgreSQL\nPreferred skills\nTerraform", URL: "https://jobs.example.org/role?utm_campaign=fixture"}
	if err := normalize(&a); err != nil {
		t.Fatal(err)
	}
	var list []Listing
	var fetchErr error
	fetches := 0
	service := Service{db: db, fetch: func(context.Context, Source) ([]Listing, error) {
		fetches++
		return list, fetchErr
	}}
	save := func(provider, board string) Source {
		t.Helper()
		s, err := service.saveSource(ctx, Source{Provider: provider, Board: board, Company: "Fixture Co", Enabled: true, Interval: 30})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	tick := func() {
		t.Helper()
		if err := service.tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	getRuns := func(id string) []Run {
		t.Helper()
		r, err := service.runs(ctx, id)
		if err != nil || len(r) == 0 {
			t.Fatalf("missing run: %v", err)
		}
		return r
	}
	lookup := func(query, status, freshness string) []Job {
		t.Helper()
		list, err := service.list(ctx, query, status, freshness, 25, 0)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	due := func(id string) { exec("UPDATE job_sources SET next_sync_at=now()-interval '1 second' WHERE id=$1", id) }
	s := save("greenhouse", "synthetic-a")
	registered, err := service.sources(ctx)
	foundSource := false
	for _, item := range registered {
		if item.ID == s.ID {
			foundSource = item.Latest == nil && item.EndpointURL != ""
		}
	}
	if err != nil || !foundSource {
		t.Fatalf("source catalog failed before its first sync: found=%v err=%v", foundSource, err)
	}
	list = []Listing{a}
	var concurrentClaims sync.WaitGroup
	for range 4 {
		concurrentClaims.Go(func() {
			if err := service.tick(ctx); err != nil {
				t.Errorf("concurrent sync failed: %v", err)
			}
		})
	}
	concurrentClaims.Wait()
	r := getRuns(s.ID)[0]
	if r.Status != "succeeded" || *r.Count != 1 || fetches != 1 {
		t.Fatal("scheduled fetch did not publish")
	}
	rows := lookup("PostgreSQL Docker", "open", "unknown")
	if len(rows) != 1 || rows[0].Posted != nil || rows[0].Freshness != "unknown" || len(rows[0].Skills) != 3 {
		t.Fatalf("search, date or skills mismatch: %v", rows)
	}
	if len(lookup("", "open", "recent")) != 0 {
		t.Fatal("unknown publication treated as recent")
	}
	first := rows[0].FirstSeen
	jobID := rows[0].ID
	original, err := service.enqueue(ctx, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	again, err := service.enqueue(ctx, s.ID)
	if err != nil || again.ID != original.ID {
		t.Fatal("manual enqueue was not idempotent")
	}
	var concurrent sync.WaitGroup
	for range 8 {
		concurrent.Go(func() {
			run, err := service.enqueue(ctx, s.ID)
			if err != nil || run.ID != original.ID {
				t.Errorf("concurrent enqueue returned a different run: %v", err)
			}
		})
	}
	concurrent.Wait()
	tick()
	if fetches != 1 {
		t.Fatal("manual request bypassed cooldown")
	}
	exec("UPDATE job_sync_runs SET available_at=now() WHERE id=$1", original.ID)
	fetchErr = upstreamError{status: 429, retry: 30 * time.Second}
	tick()
	if run := getRuns(s.ID)[0]; run.Status != "queued" || run.Attempts != 1 || *run.Error != "PROVIDER_RATE_LIMITED" {
		t.Fatal("429 retry state was not persisted")
	}
	tick()
	if fetches != 2 {
		t.Fatal("429 cooldown was bypassed")
	}
	exec("UPDATE job_sync_runs SET status='running',lease_until=now()-interval '1 second',available_at=now() WHERE id=$1", original.ID)
	fetchErr = errFormat
	tick()
	if run := getRuns(s.ID)[0]; run.Status != "failed" || run.Attempts != 2 {
		t.Fatal("expired lease did not resume or invalid snapshot retried")
	}
	if len(lookup("PostgreSQL", "open", "")) != 1 {
		t.Fatal("failed snapshot closed listing")
	}
	fetchErr = nil
	list = nil
	due(s.ID)
	tick()
	if row := lookup("PostgreSQL", "open", ""); len(row) != 1 || row[0].Verification != "not_currently_confirmed" {
		t.Fatal("one omission closed the listing")
	}
	due(s.ID)
	tick()
	if len(lookup("PostgreSQL", "open", "")) != 0 || len(lookup("PostgreSQL", "closed", "")) != 1 {
		t.Fatal("second complete omission did not close")
	}
	due(s.ID)
	list = []Listing{a}
	tick()
	if row := lookup("PostgreSQL", "open", ""); len(row) != 1 || row[0].ID != jobID || !row[0].FirstSeen.Equal(first) {
		t.Fatal("reappearance lost identity")
	}
	b := a
	b.Key = "b"
	b.URL = "https://jobs.example.com/another-board-role"
	now := time.Now().UTC().Add(-time.Hour)
	b.Posted = &now
	if err := normalize(&b); err != nil {
		t.Fatal(err)
	}
	second := save("ashby", "synthetic-b")
	list = []Listing{b}
	tick()
	if len(lookup("PostgreSQL", "open", "recent")) != 1 {
		t.Fatal("known recent publication was lost")
	}
	provenance, err := service.provenance(ctx, jobID)
	if err != nil || len(provenance) != 2 {
		t.Fatalf("fingerprint did not preserve both sources: %v", err)
	}
	different := a
	different.Description = "Requirements\nKubernetes"
	different.URL = "https://jobs.example.org/different-opening"
	if distinct, err := service.importJob(ctx, different); err != nil || distinct == jobID {
		t.Fatalf("same company, title and location incorrectly merged a different opening: %v", err)
	}
	c := a
	c.URL = "https://jobs.example.org/role?utm_source=manual"
	if id, err := service.importJob(ctx, c); err != nil || id != jobID {
		t.Fatalf("canonical URL dedup failed: %v", err)
	}
	if id, err := service.importJob(ctx, c); err != nil || id != jobID {
		t.Fatal("manual import was not idempotent")
	}
	if provenance, err = service.provenance(ctx, jobID); err != nil || len(provenance) != 3 {
		t.Fatal("incorrect provenance after import")
	}
	d := Listing{Title: "Expired synthetic", Company: "Fixture Co", URL: "https://jobs.example.org/expired", Expires: &now}
	if _, err = service.importJob(ctx, d); err != nil {
		t.Fatal(err)
	}
	if len(lookup("Expired", "open", "")) != 0 || len(lookup("Expired", "closed", "")) != 1 {
		t.Fatal("explicit expiry misclassified")
	}
	fail := b
	fail.Key = "failure"
	fail.URL = "https://jobs.example.com/failure"
	fail.Canonical = fail.URL
	fail.Skills = nil // Violates the database's JSON-array constraint after the first insert.
	run, err := service.enqueue(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE job_sync_runs SET available_at=now() WHERE id=$1", run.ID)
	x := b
	x.Key = "rollback"
	x.Title = "Rollback unique listing"
	x.URL = "https://jobs.example.com/rollback"
	if err := normalize(&x); err != nil {
		t.Fatal(err)
	}
	list = []Listing{x, fail}
	if err = service.tick(ctx); err == nil {
		t.Fatal("invalid storage write did not fail")
	}
	if len(lookup("rollback", "all", "")) != 0 {
		t.Fatal("snapshot committed partially")
	}
	fetchErr = incompleteSnapshotError{}
	list = []Listing{x}
	due(s.ID)
	tick()
	partialRun := getRuns(s.ID)[0]
	if partialRun.Status != "succeeded" || partialRun.Complete || partialRun.Error == nil || *partialRun.Error != "PROVIDER_SNAPSHOT_INCOMPLETE" || len(lookup("PostgreSQL", "open", "")) == 0 {
		t.Fatal("partial source snapshot closed existing jobs or lost its incomplete status")
	}
	fetchErr = nil
	exec("UPDATE job_sync_runs SET attempts=3,lease_until=now()-interval '2 seconds' WHERE id=$1", run.ID)
	list = nil
	tick()
	last := getRuns(second.ID)[0]
	if last.Status != "failed" || last.Error == nil || *last.Error != "WORKER_INTERRUPTED" {
		t.Fatal("terminal expired lease was left active")
	}
	second.Enabled = false
	if _, err = service.saveSource(ctx, second); err != nil {
		t.Fatal(err)
	}
	if _, err = service.enqueue(ctx, second.ID); err == nil || err.Error() != "SOURCE_DISABLED" {
		t.Fatal("disabled board accepted sync")
	}
	if _, err = service.provenance(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("unknown job did not return not-found")
	}
}
