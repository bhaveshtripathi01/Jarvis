package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestProviders(t *testing.T) {
	for _, tc := range []struct {
		provider, board, host, body, key string
		posted                           bool
	}{
		{"greenhouse", "fixture", "boards-api.greenhouse.io", `{"jobs":[{"id":10,"title":"Engineer","location":{"name":"NYC"},"absolute_url":"https://jobs.example.org/10","updated_at":"2026-01-01T00:00:00Z","content":"&lt;h2&gt;Requirements&lt;/h2&gt;&lt;p&gt;PostgreSQL&lt;/p&gt;"}],"meta":{"total":1}}`, "10", false},
		{"lever", "fixture", "api.lever.co", `[{"id":"c","text":"Engineer","hostedUrl":"https://jobs.example.org/c","applyUrl":"https://jobs.example.org/c/apply","descriptionPlain":"Requirements: PostgreSQL","categories":{"location":"NYC"}}]`, "c", false},
		{"lever-eu", "fixture", "api.eu.lever.co", `[{"id":"c","text":"Engineer","hostedUrl":"https://jobs.example.org/c","descriptionPlain":"Requirements: PostgreSQL"}]`, "c", false},
		{"ashby", "fixture", "api.ashbyhq.com", `{"jobs":[{"title":"Engineer","jobUrl":"https://jobs.example.org/c","applyUrl":"https://jobs.example.org/c/apply","publishedAt":"2026-01-01T00:00:00Z","descriptionPlain":"Requirements: PostgreSQL"},{"isListed":false}]}`, "https://jobs.example.org/c", true},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			p := Provider{client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != tc.host || r.URL.Scheme != "https" || r.Method != "GET" || r.Body != nil {
					t.Fatal("unexpected provider request")
				}
				return response(200, tc.body), nil
			})}}
			list, err := p.Fetch(t.Context(), Source{Provider: tc.provider, Board: tc.board, Company: "Synthetic Co"})
			if err != nil || len(list) != 1 {
				t.Fatalf("invalid result: %v, %d", err, len(list))
			}
			j := list[0]
			if j.Key != tc.key || (j.Posted != nil) != tc.posted || j.Skills[0].Kind != "required" {
				t.Fatalf("incorrect normalization: %+v", j)
			}
		})
	}
}

func TestUnsafeInputAndBadSnapshots(t *testing.T) {
	for _, board := range []string{"../fixture", "a?redirect=elsewhere", "http://localhost", "%2f"} {
		if _, err := endpoint("greenhouse", board); err == nil {
			t.Fatal("unsafe board accepted")
		}
	}
	for _, v := range []string{"127.0.0.1", "100.64.0.1", "::ffff:192.168.1.10", "fe80::1", "169.254.169.254", "0.0.0.0"} {
		if publicIP(netip.MustParseAddr(v)) {
			t.Fatal("private answer accepted")
		}
	}
	for _, v := range []string{"javascript:alert(1)", "https://user@jobs.example.org", "https://127.0.0.1/path", "https://internal.local/path"} {
		if canonicalURL(v) != "" {
			t.Fatal("unsafe link accepted")
		}
	}
	if canonicalURL("https://Jobs.Example.org/42?utm_medium=mail&gh_jid=42#apply") != "https://jobs.example.org/42?gh_jid=42" {
		t.Fatal("canonicalization failed")
	}
	for _, body := range []string{`{}`, `{"jobs":[],"meta":{"total":1}}`, `{"jobs":null,"meta":{"total":0}}`} {
		p := Provider{client: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { return response(200, body), nil })}}
		if _, err := p.Fetch(t.Context(), Source{Provider: "greenhouse", Board: "board", Company: "Co"}); !errors.Is(err, errFormat) {
			t.Fatalf("incomplete snapshot accepted: %v", err)
		}
	}
	if d, retry := nextRetry(upstreamError{429, 25 * time.Second}, 1); !retry || d < 25*time.Second {
		t.Fatal("Retry-After ignored")
	}
	if _, retry := nextRetry(upstreamError{404, 0}, 1); retry {
		t.Fatal("permanent error retried")
	}
	if d, retry := nextRetry(upstreamError{503, 0}, 2); !retry || d < 30*time.Second || d > 37*time.Second {
		t.Fatal("5xx backoff missing")
	}
	if text := htmlText(`<p>Hello</p><script>unsafe()</script><style>hidden</style><p>Docker</p>`); strings.Contains(text, "unsafe") || strings.Contains(text, "hidden") || !strings.Contains(text, "Docker") {
		t.Fatal("unsafe description handling")
	}
}

func TestLeverPagination(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	pages := 0
	p := Provider{client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		pages++
		switch r.URL.Query().Get("skip") {
		case "0":
			items := make([]string, 100)
			for i := range items {
				items[i] = fmt.Sprintf(`{"id":"%d","text":"Role","hostedUrl":"https://jobs.example.org/%d"}`, i, i)
			}
			return response(200, "["+strings.Join(items, ",")+"]"), nil
		case "100":
			return response(200, "[]"), nil
		default:
			t.Fatal("unexpected page")
			return nil, nil
		}
	})}}
	items, err := p.Fetch(ctx, Source{Provider: "lever", Board: "board", Company: "Co"})
	if err != nil || len(items) != 100 || pages != 2 {
		t.Fatalf("pagination failed: %v, %d, %d", err, len(items), pages)
	}
}

func TestHimalayasIndiaPaginationAndNormalization(t *testing.T) {
	requests := 0
	provider := Provider{client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Host != "himalayas.app" || r.URL.Path != "/jobs/api/search" || r.URL.Query().Get("country") != "IN" || r.Method != http.MethodGet {
			t.Fatalf("unexpected Himalayas request: %s", r.URL)
		}
		if requests == 1 {
			return response(200, `{"jobs":[{"guid":"https://himalayas.app/companies/synthetic/jobs/associate-go-engineer","companyName":"Synthetic Systems","title":"Associate Go Engineer","description":"<p>Build APIs with Go.</p><script>ignore()</script>","applicationLink":"https://himalayas.app/companies/synthetic/jobs/associate-go-engineer?apply=1","pubDate":1796030363,"expiryDate":1801214362,"locationRestrictions":["India"],"timezoneRestrictions":[5.5],"currency":"INR","minSalary":600000,"maxSalary":900000,"salaryPeriod":"annual","employmentType":"Full Time","seniority":["Entry-level"]}],"totalCount":1}`), nil
		}
		return response(200, `{"jobs":[],"totalCount":1}`), nil
	})}}
	items, err := provider.Fetch(t.Context(), Source{Provider: "himalayas", Board: "india", Company: "Himalayas"})
	if err != nil || requests != 2 || len(items) != 1 {
		t.Fatalf("Himalayas pagination failed: err=%v requests=%d items=%d", err, requests, len(items))
	}
	item := items[0]
	if item.Company != "Synthetic Systems" || item.Workplace != "remote" || item.EligibilityScope != "restricted" ||
		len(item.EligibleCountries) != 1 || item.EligibleCountries[0] != "IN" || item.SalaryCurrency != "INR" ||
		item.EmploymentType != "full-time" || item.Seniority != "Entry-level" || strings.Contains(item.Description, "ignore") ||
		item.Apply != "https://himalayas.app/companies/synthetic/jobs/associate-go-engineer?apply=1" || item.Posted != nil || item.Updated == nil || item.Expires == nil {
		t.Fatalf("Himalayas fields were not normalized or preserved: %+v", item)
	}
}

func TestHimalayasBoundedSnapshotIsMarkedIncomplete(t *testing.T) {
	requests := 0
	provider := Provider{pageDelay: 0, client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		requests++
		page := r.URL.Query().Get("page")
		if page != fmt.Sprint(requests) {
			t.Fatalf("unexpected page order: page=%s request=%d", page, requests)
		}
		jobs := make([]string, 20)
		for i := range jobs {
			id := (requests-1)*20 + i
			jobs[i] = fmt.Sprintf(`{"guid":"https://himalayas.app/jobs/%d","companyName":"Fixture Co","title":"Engineer","applicationLink":"https://apply.example.org/%d"}`, id, id)
		}
		return response(200, `{"jobs":[`+strings.Join(jobs, ",")+`],"totalCount":1000}`), nil
	})}}
	listings, err := provider.Fetch(t.Context(), Source{Provider: "himalayas", Board: "india", Company: "Himalayas"})
	var partial incompleteSnapshotError
	if !errors.As(err, &partial) || len(listings) != maxHimalayasJobs || requests != maxHimalayasJobs/20 {
		t.Fatalf("large feed was not bounded and marked incomplete: err=%v listings=%d requests=%d", err, len(listings), requests)
	}
}

func TestExplicitExperienceIsConservative(t *testing.T) {
	minimum, maximum := explicitExperience("Job description\nRequired experience: 0–2 years\nBuild APIs.")
	if minimum == nil || maximum == nil || *minimum != 0 || *maximum != 2 {
		t.Fatal("explicit experience range was lost")
	}
	for _, description := range []string{"Our company has 25 years in business", "Experience: 5-3 years", "Experience: 2 years\nMinimum experience: 5 years"} {
		if minimum, maximum = explicitExperience(description); minimum != nil || maximum != nil {
			t.Fatalf("ambiguous experience was accepted: %q", description)
		}
	}
}

func TestLiveBoards(t *testing.T) {
	if os.Getenv("CAREERPILOT_LIVE_JOBS") != "1" {
		t.Skip("opt-in public API probe")
	}
	for _, s := range []Source{
		{Provider: "greenhouse", Board: "figma", Company: "Figma"},
		{Provider: "lever", Board: "palantir", Company: "Palantir"},
		{Provider: "ashby", Board: "cursor", Company: "Cursor"},
	} {
		t.Run(s.Provider, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			start := time.Now()
			list, err := NewProvider().Fetch(ctx, s)
			if err != nil || len(list) == 0 {
				t.Fatalf("public board unavailable: %v (%d jobs)", err, len(list))
			}
			dates := 0
			for _, item := range list {
				if item.Posted != nil {
					dates++
				}
			}
			t.Logf("board=%s jobs=%d with_publication_dates=%d elapsed=%s", s.Board, len(list), dates, time.Since(start).Round(time.Millisecond))
		})
	}
}
