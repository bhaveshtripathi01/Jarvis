package matching

import (
	"context"
	"crypto/rand"
	"database/sql"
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

func matchingTestDB(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("CAREERPILOT_TEST_MATCHING_DB") != "1" {
		t.Skip("opt-in isolated PostgreSQL verification")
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
	schema := "matchtest_" + strings.ToLower(rand.Text())
	if _, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("could not remove match test schema")
		}
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	query.Set("search_path", schema+",public")
	u.RawQuery = query.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dir := os.Getenv("CAREERPILOT_TEST_MIGRATIONS")
	if dir == "" {
		dir = "../../migrations"
	}
	for _, file := range []string{"000002_resumes.sql", "000003_jobs.sql", "000004_matching.sql"} {
		raw, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(raw), "-- +goose Down")
		if _, err = db.ExecContext(t.Context(), up); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestPostgresMatching(t *testing.T) {
	db := matchingTestDB(t)
	ctx := t.Context()
	exec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	makeID := func(q string, a ...any) string {
		t.Helper()
		var id string
		if err := db.QueryRowContext(ctx, q, a...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	service := New(db)
	tick := func() {
		t.Helper()
		if err := service.tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	ranked := func() []Ranked {
		t.Helper()
		out, err := service.ranked(ctx, filters{limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if _, err := service.plan(ctx, true); !errors.Is(err, errNoProfile) {
		t.Fatal("run allowed without selected profile")
	}
	resumeID := makeID("INSERT INTO resumes DEFAULT VALUES RETURNING id")
	version := makeID(`INSERT INTO resume_versions(id,resume_id,number,filename,mime,bytes,sha256,status)
 VALUES(gen_random_uuid(),$1,1,'synthetic.pdf','application/pdf',1,repeat('a',64),'ready') RETURNING id`, resumeID)
	profile := `{"reviewed":true,"claims":[{"section":"skills","value":"Go","origin":"user"},{"section":"projects","value":"Backend payments processing","origin":"user"}]}`
	exec(`INSERT INTO resume_profiles(version_id,revision,profile,embedding) VALUES($1,1,$2::jsonb,array_fill(0::real,ARRAY[128])::vector)`, version, profile)
	settings := settingsInput{ProfileVersion: version, Preferences: Preferences{Workplaces: Choice{[]string{"remote"}, true}}, Weights: defaultWeights[:]}
	configured, err := service.update(ctx, settings)
	if err != nil || configured.Revision != 1 || configured.Version != version {
		t.Fatalf("settings failed: %v", err)
	}
	source := makeID("SELECT id FROM job_sources WHERE provider='manual'")
	addJob := func(key, desc string) string {
		id := makeID("INSERT INTO jobs DEFAULT VALUES RETURNING id")
		exec(`INSERT INTO job_listings(source_id,source_key,job_id,company,title,location,workplace,description,source_url,apply_url,canonical_url,fingerprint,skills)
 VALUES($1,$2,$3,'Synthetic Co','Backend Engineer','Example City','remote',$4,$5,$5,$5,'','[]')`, source, key, id, desc, "https://example.org/jobs/"+key)
		return id
	}
	first := addJob("one", "Requirements\nGo or Java\nResponsibilities\nBackend payments processing")
	second := addJob("two", "Requirements\nPython\nResponsibilities\nData models")
	run, err := service.plan(ctx, true)
	if err != nil || run.Status != "queued" {
		t.Fatalf("initial run not queued: %v", err)
	}
	var wg sync.WaitGroup
	var winning lease
	start := make(chan struct{})
	claimed := make(chan lease, 2)
	fail := make(chan error, 2)
	for range 2 {
		wg.Go(func() {
			<-start
			x, e := service.claim(ctx)
			if e == nil {
				claimed <- x
			} else if !errors.Is(e, sql.ErrNoRows) {
				fail <- e
			}
		})
	}
	close(start)
	wg.Wait()
	close(claimed)
	close(fail)
	for e := range fail {
		t.Fatal(e)
	}
	attempts := 0
	for l := range claimed {
		winning = l
		attempts++
	}
	if attempts != 1 || winning.ID != run.ID {
		t.Fatalf("concurrent claim count %d", attempts)
	}
	// A process exits while holding a lease. A newly constructed worker resumes it.
	exec("UPDATE matching_runs SET lease_until=now()-interval '1 second' WHERE id=$1", run.ID)
	service = New(db)
	tick()
	rows := ranked()
	if len(rows) != 2 || rows[0].JobID != first || rows[0].Revision != 1 || rows[0].Result.Eligibility != "eligible" {
		t.Fatalf("ranking or recovery mismatch: %#v", rows)
	}
	runs, err := service.runs(ctx, run.ID)
	if err != nil || len(runs) != 1 || runs[0].Status != "completed" || runs[0].Processed != 2 {
		t.Fatal("run not completed after recovery", err)
	}
	old := rows[0].JobRevision
	noop, err := service.plan(ctx, true)
	if err != nil || noop.Status != "completed" || noop.Processed != 0 {
		t.Fatal("manual reuse should do no extra work")
	}
	if err = service.saveJob(ctx, first, true); err != nil {
		t.Fatal(err)
	}
	saved, err := service.ranked(ctx, filters{limit: 20, saved: true, ids: []string{first, second}})
	if err != nil || len(saved) != 1 || saved[0].JobID != first {
		t.Fatal("save or filter failed", err)
	}
	// Observation changes keep identity; content changes hide the old recommendation immediately.
	exec("UPDATE job_listings SET last_seen_at=now() WHERE job_id=$1", first)
	if len(ranked()) != 2 {
		t.Fatal("observation-only update invalidated a match")
	}
	exec("UPDATE job_listings SET description='Requirements' || chr(10) || 'Rust' WHERE job_id=$1", first)
	if len(ranked()) != 1 {
		t.Fatal("stale job result leaked")
	}
	tick()
	rows = ranked()
	if len(rows) != 2 {
		t.Fatal("changed job was not rematched")
	}
	for _, r := range rows {
		if r.JobID == first && r.JobRevision == old {
			t.Fatal("job revision did not change")
		}
	}
	exec(`INSERT INTO resume_profiles(version_id,revision,profile,embedding) VALUES($1,2,$2::jsonb,array_fill(0::real,ARRAY[128])::vector)`, version, profile)
	if len(ranked()) != 0 {
		t.Fatal("stale profile result leaked")
	}
	tick()
	if rows = ranked(); len(rows) != 2 || rows[0].Revision != 2 {
		t.Fatal("profile correction not reflected")
	}
	settings.Preferences.Workplaces = Choice{[]string{"onsite"}, true}
	settings.Weights = []int{36, 14, 20, 15, 5, 10}
	next, err := service.update(ctx, settings)
	if err != nil || next.ConfigID == configured.ConfigID || next.PreferenceID == configured.PreferenceID || len(ranked()) != 0 {
		t.Fatal("settings did not invalidate ranks", err)
	}
	tick()
	if rows = ranked(); len(rows) != 2 || rows[0].Result.Eligibility != "confirmed_mismatch" {
		t.Fatal("preferences did not affect matches")
	}
	third := addJob("three", "Requirements\nGo")
	fourth := addJob("four", "Requirements\nGo and Java")
	pending, err := service.plan(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.cancel(ctx, pending.ID); err != nil {
		t.Fatal(err)
	}
	tick()
	if len(ranked()) != 2 {
		t.Fatal("pause did not cancel pending work")
	}
	pending, err = service.plan(ctx, true)
	if err != nil || pending.Status != "queued" {
		t.Fatal("canceled matching did not restart", err)
	}
	leased, err := service.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The second insert is blocked regardless of UUID allocation order.
	bad := max(third, fourth)
	exec("ALTER TABLE matching_results ADD CONSTRAINT synthetic_reject CHECK (job_id <> '" + bad + "'::uuid)")
	if err = service.batch(ctx, leased); err == nil {
		t.Fatal("test constraint did not fail batch")
	}
	if len(ranked()) != 2 {
		t.Fatal("partial batch committed after error")
	}
	exec("ALTER TABLE matching_results DROP CONSTRAINT synthetic_reject")
	exec("UPDATE matching_runs SET lease_until=now()-interval '1 second' WHERE id=$1", leased.ID)
	tick()
	if len(ranked()) != 4 {
		t.Fatal("rollback/recovery failed")
	}
	exec("DELETE FROM resumes WHERE id=$1", resumeID)
	var count int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM matching_results").Scan(&count); err != nil || count != 0 || len(ranked()) != 0 {
		t.Fatal("resume deletion left derivative results", err)
	}
}
