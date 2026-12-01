package screenshots

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"careerpilot/internal/config"
	"careerpilot/internal/matching"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func syntheticPNG(w, h int, value uint8) []byte {
	img := image.NewGray(image.Rect(0, 0, w, h))
	img.SetGray(0, 0, color.Gray{Y: value})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		panic(err)
	}
	return out.Bytes()
}

func sampleOCR(lines ...string) OCR {
	out := OCR{Confidence: 95}
	for _, line := range lines {
		out.Lines = append(out.Lines, Line{Text: line, Confidence: 95})
	}
	return out
}

func TestImageIntake(t *testing.T) {
	l := Limits{4096, 256, maxPixels}
	data := syntheticPNG(32, 32, 255)
	if cfg, mime, err := inspect(data, l); err != nil || mime != "image/png" || cfg.Width != 32 {
		t.Fatalf("valid PNG rejected: %v", err)
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 32, 32)), nil); err != nil {
		t.Fatal(err)
	}
	if _, mime, err := inspect(jpg.Bytes(), l); err != nil || mime != "image/jpeg" {
		t.Fatalf("valid JPEG rejected: %v", err)
	}
	for _, tc := range []struct {
		blob []byte
		want error
	}{
		{[]byte("some content"), unsupported}, {data[:len(data)-12], invalidImage},
		{syntheticPNG(512, 8, 255), imageTooLarge}, {make([]byte, l.MaxBytes+1), fileTooLarge},
	} {
		if _, _, err := inspect(tc.blob, l); !errors.Is(err, tc.want) {
			t.Fatalf("intake error %v, want %v", err, tc.want)
		}
	}
}

func TestExtractionAndPrivateProjection(t *testing.T) {
	ocr := sampleOCR(
		"Company: Northstar Fixtures", "Job title: Backend Engineer", "Job ID: ENG-040",
		"Recruiter: Taylor Fixture", "Email: first@example.org", "Email: second@example.org",
		"Location: Pune, India", "Work mode: Remote", "Employment type: Full Time",
		"Experience: 0-2 years", "Required skills: Go and PostgreSQL", "Preferred skills: Redis",
		"Education: Bachelor's degree", "Salary: USD 60000-80000", "Application deadline: 2020-10-18",
		"Description: Work with Taylor Fixture at first@example.org. Call +1 202 555 0145.",
		"Application instructions: Send resume with reference ENG-040. Pay registration fee.",
		"Provide bank account details.", "Application URL: https://jobs.example.org/ENG-040",
		"Company: Southbank Fixtures", "Job title: Data Engineer", "Email: broken @ example.org",
	)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	items := detect(ocr, now)
	if len(items) != 2 {
		t.Fatalf("wanted two roles, got %d", len(items))
	}
	first, second := items[0], items[1]
	if first.Fields["jobId"].Value != "ENG-040" || first.Fields["title"].Lines[0] != 1 ||
		first.Fields["education"].Value == "" || first.Fields["instructions"].Value == "" || first.Fields["email"].Value != "" || len(first.Emails) != 2 {
		t.Fatal("facts, evidence, or ambiguous addresses misclassified")
	}
	if second.Fields["company"].Value != "Southbank Fixtures" || len(second.Emails) != 0 || second.Fields["email"].Value != "" {
		t.Fatal("roles or uncertain addresses not separated")
	}
	found := strings.Join(first.Warnings, ",")
	for _, warning := range []string{"MULTIPLE_RECIPIENTS", "RECRUITMENT_FEE_REQUEST", "FINANCIAL_INFORMATION_REQUEST", "EXPIRED_DEADLINE"} {
		if !strings.Contains(found, warning) {
			t.Fatalf("missing %s", warning)
		}
	}
	j, err := catalog(first)
	if err != nil || j.SalaryMin == nil || *j.SalaryMin != 60000 || j.ExperienceMin == nil || *j.ExperienceMin != 0 ||
		!strings.Contains(j.Description, "Go and PostgreSQL") || !strings.Contains(j.Description, "Preferred skills") {
		t.Fatalf("catalog facts not preserved: %v", err)
	}
	for _, private := range []string{"Taylor Fixture", "first@example.org", "202 555", "reference", "registration fee", "bank account"} {
		if strings.Contains(j.Description, private) {
			t.Fatalf("catalog text copied private or instruction content")
		}
	}
	bad := "https://jobs.example.org/?token=private"
	if _, err := edited(first, map[string]*string{"applicationUrl": &bad}); !errors.Is(err, invalidFields) {
		t.Fatal("unsafe application link accepted")
	}
}

func TestURLPolicy(t *testing.T) {
	for _, value := range []string{
		"javascript:alert(1)", "http://jobs.example.org", "https://127.0.0.1", "https://[::1]", "https://0x7f000001",
		"https://example.local", "https://user@jobs.example.org", "https://jobs.example.org:9090", "https://xn--plicant.example.org",
		"https://jobs.example.org/?redirect=https%3A%2F%2Flocalhost", "https://jobs.example.org/?email=x%40example.org",
	} {
		if usableURL(value) {
			t.Fatalf("accepted unsafe link: %s", value)
		}
	}
	if !usableURL("https://jobs.example.org/board?job=123") {
		t.Fatal("valid application link rejected")
	}
}

func TestOCRCoordinates(t *testing.T) {
	raw := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"5\t1\t1\t1\t1\t1\t10\t20\t30\t40\t87.5\tCompany:\n" +
		"5\t1\t1\t1\t1\t2\t40\t20\t10\t40\t92.5\tFixtures\n"
	o, err := parseTSV(raw, 100, 100, 90)
	if err != nil || o.Confidence != 90 || len(o.Lines) != 1 || o.Text != "Company: Fixtures" || o.Lines[0].Words[0].Box.X != 0.2 || o.Lines[0].Words[0].Box.W != 0.4 {
		t.Fatalf("word evidence or coordinates incorrect: %v", err)
	}
}

func TestOCRStreamCap(t *testing.T) {
	var target cappedBuffer
	src := io.LimitReader(bytes.NewReader(make([]byte, maxOCRBytes+4096)), maxOCRBytes+1)
	if _, err := io.Copy(&target, src); !errors.Is(err, ocrLimit) || target.data.Len() > maxOCRBytes {
		t.Fatalf("oversized OCR output accepted: %v", err)
	}
}

func isolatedDB(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("CAREERPILOT_TEST_SCREENSHOTS_DB") != "1" {
		t.Skip("opt-in isolated PostgreSQL fixture")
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
	schema := "screenshot_test_" + strings.ToLower(rand.Text())
	if _, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	q.Set("search_path", schema+",public")
	parsed.RawQuery = q.Encode()
	db, err := sql.Open("pgx", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, name := range []string{"000002_resumes.sql", "000003_jobs.sql", "000004_matching.sql", "000005_live_discovery.sql", "000006_screenshots.sql"} {
		raw, err := os.ReadFile(filepath.Join("../../migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(raw), "-- +goose Down")
		if _, err = db.ExecContext(t.Context(), up); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return db
}

func TestPostgresScreenshotWorkflow(t *testing.T) {
	db := isolatedDB(t)
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SCREENSHOT_STORAGE_DIR", dir)
	s, err := New(db, matching.New(db))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	data := syntheticPNG(48, 48, 10)
	a, err := s.upload(ctx, data)
	if err != nil || a.Status != "queued" {
		t.Fatalf("upload: %v", err)
	}
	got, err := s.root.ReadFile(a.ID)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("original modified")
	}
	info, err := s.root.Stat(a.ID)
	if err != nil || info.Mode().Perm() != 0400 {
		t.Fatal("original not owner-read-only")
	}
	dupe, err := s.upload(ctx, data)
	if !errors.Is(err, duplicate) || dupe.ID != a.ID {
		t.Fatal("duplicate created a new asset")
	}
	first, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.claim(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("worker claimed active asset twice")
	}
	if _, err = db.ExecContext(ctx, "UPDATE screenshot_runs SET lease_until=now()-interval '1 second' WHERE asset_id=$1", a.ID); err != nil {
		t.Fatal(err)
	}
	recovered, err := s.claim(ctx)
	if err != nil || recovered.token == first.token {
		t.Fatalf("expired lease not recovered: %v", err)
	}
	ocr := sampleOCR("Company: Phase Six Fixtures", "Job title: Backend Engineer", "Recruiter: Taylor Sample", "Recruiter email: private@example.org", "Required skills: Go and PostgreSQL", "Location: Example City")
	if err = s.finish(ctx, first, ocr, "stale", nil); err != nil {
		t.Fatal(err)
	}
	state, err := s.asset(ctx, a.ID)
	if err != nil || state.Status != "processing" || state.Attempts != 2 {
		t.Fatal("stale worker altered state")
	}
	if err = s.finish(ctx, recovered, ocr, "fixture TSV", nil); err != nil {
		t.Fatal(err)
	}
	views, err := s.reviews(ctx, a.ID)
	if err != nil || len(views) != 1 || views[0].Status != "review_required" || views[0].Extraction.Fields["email"].Value != "private@example.org" {
		t.Fatalf("review missing: %v", err)
	}
	if _, err = s.review(ctx, a.ID, 1, 1, "import", nil); !errors.Is(err, unconfirmed) {
		t.Fatal("import allowed without confirmation")
	}
	if _, err = s.review(ctx, a.ID, 1, 1, "confirm", nil); err != nil {
		t.Fatal(err)
	}
	correct := "Platform Engineer"
	if _, err = s.review(ctx, a.ID, 1, 1, "edit", map[string]*string{"title": &correct}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.review(ctx, a.ID, 1, 1, "import", nil); !errors.Is(err, stale) {
		t.Fatal("stale approval accepted")
	}
	if _, err = s.review(ctx, a.ID, 1, 2, "import", nil); !errors.Is(err, unconfirmed) {
		t.Fatal("an edit carried forward an older approval")
	}
	if _, err = s.review(ctx, a.ID, 1, 2, "confirm", nil); err != nil {
		t.Fatal(err)
	}
	var attempts sync.WaitGroup
	var results [3]string
	for i := range results {
		attempts.Go(func() {
			r, err := s.review(ctx, a.ID, 1, 2, "import", nil)
			if err != nil {
				t.Error(err)
			}
			results[i] = r.JobID
		})
	}
	attempts.Wait()
	if results[0] == "" || results[0] != results[1] || results[1] != results[2] {
		t.Fatal("concurrent imports did not converge")
	}
	var title, text, apply string
	if err = db.QueryRowContext(ctx, "SELECT title,description,apply_url FROM job_listings WHERE job_id=$1", results[0]).Scan(&title, &text, &apply); err != nil {
		t.Fatal(err)
	}
	if title != "Platform Engineer" || !strings.Contains(text, "PostgreSQL") || strings.Contains(text, "private@example") || apply != "" {
		t.Fatal("reviewed import did not preserve the approved projection")
	}
	if err = s.remove(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.root.Stat(a.ID); !os.IsNotExist(err) {
		t.Fatal("private file not removed")
	}
	var retained, revisions, queued int
	err = db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM jobs WHERE id=$1),(SELECT count(*) FROM screenshot_revisions),(SELECT count(*) FROM screenshot_file_cleanup)`, results[0]).Scan(&retained, &revisions, &queued)
	if err != nil || retained != 1 || revisions != 0 || queued != 0 {
		t.Fatal("deletion removed the catalog record or retained private provenance")
	}

	b, err := s.upload(ctx, syntheticPNG(48, 48, 20))
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.changeRun(ctx, b.ID, false); err != nil {
		t.Fatal(err)
	}
	if err = s.finish(ctx, l, ocr, "cancelled", nil); err != nil {
		t.Fatal(err)
	}
	cancelled, err := s.asset(ctx, b.ID)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatal("cancelled job accepted late OCR output")
	}
	if err = s.changeRun(ctx, b.ID, true); err != nil {
		t.Fatal(err)
	}
	s.recognize = func(context.Context, image.Image) (OCR, string, error) { return ocr, "retry TSV", nil }
	if err = s.processNext(ctx); err != nil {
		t.Fatal(err)
	}
	done, err := s.asset(ctx, b.ID)
	if err != nil || done.Run != 2 || done.Status != "review_required" {
		t.Fatal("retry did not persist a new run")
	}
}

func TestHTTPRejectsUntrustedAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&Service{}).Register(router)
	for _, tc := range []struct {
		path, mark, origin string
		status             int
	}{
		{"/api/v1/screenshots/limits", "", "", 403},
		{"/api/v1/screenshots/limits", "1", "http://malicious.example.org", 403},
		{"/api/v1/screenshots/bad-id/preview", "1", "", 400},
		{"/api/v1/screenshots/limits", "1", "", 200},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("X-CareerPilot-Local", tc.mark)
		req.Header.Set("Origin", tc.origin)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != tc.status || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected local boundary status %d", response.Code)
		}
	}
}
