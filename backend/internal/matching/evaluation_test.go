package matching

import (
	"crypto/sha256"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"careerpilot/internal/resume"
)

func evidenceClaim(section, value, origin string) resume.Claim {
	return resume.Claim{Section: section, Value: value, Origin: origin, Evidence: &resume.Source{Page: 1, Paragraph: 1, Text: value}}
}
func evidenceProfile(tech []string, project string, months int) resume.Profile {
	p := resume.Profile{Reviewed: true, ExperienceMonths: months}
	for _, v := range tech {
		p.Claims = append(p.Claims, evidenceClaim("skills", v, "explicit"))
	}
	p.Claims = append(p.Claims, evidenceClaim("projects", project, "explicit"), evidenceClaim("education", "Bachelor's degree", "explicit"))
	return p
}
func extractFixture(title, desc string) Job {
	return Job{Title: title, Description: desc, Company: "Example hiring fixture", Workplace: "remote", Location: "Example City"}
}

type labeledJob struct {
	id        string
	job       Job
	relevance int
}
type queryFixture struct {
	label    string
	profile  resume.Profile
	prefs    Preferences
	jobs     []labeledJob
	expected []string
}

func rankingFixtures() []queryFixture {
	// Labels and expected top pairs were specified before measuring the initial weights.
	no := false
	yes := true
	return []queryFixture{
		{"backend", evidenceProfile([]string{"Golang", "Postgres", "Docker"}, "Backend payments reconciliation", 48),
			Preferences{Workplaces: Choice{[]string{"remote"}, true}, Levels: Choice{Values: []string{"mid"}}},
			[]labeledJob{
				{"A", extractFixture("Backend Engineer", "Requirements\nGo or Java\nPostgreSQL\nPreferred skills\nDocker\nResponsibilities\nPayments reconciliation"), 3},
				{"B", extractFixture("Backend Platform Engineer", "Requirements\nGo\nPython\nPreferred skills\nDocker\nResponsibilities\nPlatform observability"), 2},
				{"C", extractFixture("Principal Frontend Engineer", "Requirements\nGo\nPostgreSQL\nDocker\nRust\nKubernetes\nResponsibilities\nFrontend design systems"), 0},
				{"D", extractFixture("Backend Assistant", "Some experience with Go or other tools"), 1},
				{"E", extractFixture("Unknown Listing", ""), 0},
			}, []string{"A", "B"}},
		{"frontend", evidenceProfile([]string{"JavaScript", "React", "TypeScript"}, "Frontend accessibility design system", 30),
			Preferences{Titles: Choice{Values: []string{"Frontend Engineer"}}, NeedsSponsorship: &yes},
			[]labeledJob{
				{"A", extractFixture("Frontend Engineer", "Requirements\nReact\nTypeScript\nPreferred skills\nJavaScript\nResponsibilities\nFrontend accessibility design system"), 3},
				{"B", extractFixture("Frontend Engineer", "Requirements\nReact\nTypeScript\nJavaScript\nNo visa sponsorship"), 0},
				{"C", extractFixture("Frontend Web Engineer", "Requirements\nReact or Vue\nPreferred skills\nJavaScript\nResponsibilities\nFrontend accessibility"), 2},
				{"D", extractFixture("Senior Data Engineer", "Requirements\nReact\nJavaScript\nPython\nSQL\nAt least 12 years of experience"), 0},
				{"E", extractFixture("Frontend Engineer", "TypeScript is optional\nUnknown experience range"), 1},
			}, []string{"A", "C"}},
		{"data", evidenceProfile([]string{"Python", "PostgreSQL", "SQL"}, "Data pipeline warehouse", 60),
			Preferences{Relocation: &no, CurrentLocation: "Example City", Companies: Choice{Values: []string{"Example hiring fixture"}}},
			[]labeledJob{
				{"A", extractFixture("Data Pipeline Engineer", "Requirements\nPython\nSQL\nResponsibilities\nData pipeline warehouse\n3-6 years of experience"), 3},
				{"B", extractFixture("Data Engineer", "Requirements\nPython\nPostgreSQL\nSQL\nJava\nRust\nDocker\nKubernetes"), 1},
				{"C", extractFixture("Data Warehouse Engineer", "Required skills\nSQL\nPreferred skills\nPostgreSQL\nResponsibilities\nWarehouse"), 2},
				{"D", extractFixture("Backend Engineer", "Requirements\nPython\nPostgreSQL\nSQL\nMust be based in Other City\nExtensive leadership experience"), 0},
				{"E", extractFixture("Unknown Opening", "Senior role; some experience"), 0},
			}, []string{"A", "C"}},
	}
}

type rated struct {
	id                     string
	label, score, priority int
}

func metrics(rank []rated, k int) (float64, float64, float64) {
	positives := 0
	ideal := slices.Clone(rank)
	sort.Slice(ideal, func(i, j int) bool { return ideal[i].label > ideal[j].label })
	for _, r := range rank {
		if r.label >= 2 {
			positives++
		}
	}
	hits := 0
	dcg, idcg := 0.0, 0.0
	for i := range min(k, len(rank)) {
		if rank[i].label >= 2 {
			hits++
		}
		dcg += (math.Pow(2, float64(rank[i].label)) - 1) / math.Log2(float64(i+2))
		idcg += (math.Pow(2, float64(ideal[i].label)) - 1) / math.Log2(float64(i+2))
	}
	return float64(hits) / float64(k), float64(hits) / float64(positives), dcg / idcg
}
func overlap(skills map[string]resume.Claim, r Requirements) int {
	unique := map[string]bool{}
	for _, item := range r.Items {
		for _, name := range item.Options {
			if item.Kind == "skill" {
				if c, ok := skills[name]; ok && positive(c) {
					unique[name] = true
				}
			}
		}
	}
	return len(unique)
}
func TestLabeledRanking(t *testing.T) {
	var weightedSum, baseSum [3]float64
	fixtures := rankingFixtures()
	for _, q := range fixtures {
		var weighted, base []rated
		for _, item := range q.jobs {
			req := extract(item.job)
			r := score(q.profile, item.job, req, q.prefs, defaultWeights)
			if r.Score < 0 || r.Score > 100 || r.Confidence < 0 || r.Confidence > 100 || !reflect.DeepEqual(r, score(q.profile, item.job, req, q.prefs, defaultWeights)) {
				t.Fatal("bounds or determinism")
			}
			priority := map[string]int{"high": 0, "review": 1, "low": 2}[r.Priority]
			weighted = append(weighted, rated{item.id, item.relevance, r.Score, priority})
			base = append(base, rated{item.id, item.relevance, overlap(skillEvidence(q.profile), req), 0})
		}
		compare := func(r []rated) {
			sort.Slice(r, func(i, j int) bool {
				if r[i].priority != r[j].priority {
					return r[i].priority < r[j].priority
				}
				if r[i].score != r[j].score {
					return r[i].score > r[j].score
				}
				return r[i].id < r[j].id
			})
		}
		compare(weighted)
		compare(base)
		if weighted[0].id != q.expected[0] || weighted[1].id != q.expected[1] {
			t.Errorf("%s expected %v, got %v", q.label, q.expected, weighted)
		}
		p, r, n := metrics(weighted, 3)
		bp, br, bn := metrics(base, 3)
		t.Logf("%s weighted P@3=%.3f R@3=%.3f NDCG@3=%.3f; overlap %.3f %.3f %.3f", q.label, p, r, n, bp, br, bn)
		for i, v := range []float64{p, r, n} {
			weightedSum[i] += v / float64(len(fixtures))
		}
		for i, v := range []float64{bp, br, bn} {
			baseSum[i] += v / float64(len(fixtures))
		}
	}
	t.Logf("macro @3 weighted %.3f %.3f %.3f, overlap %.3f %.3f %.3f", weightedSum[0], weightedSum[1], weightedSum[2], baseSum[0], baseSum[1], baseSum[2])
	if weightedSum[2] < baseSum[2] || weightedSum[1] < 0.8 {
		t.Fatal("ranking gate failed")
	}
}

func TestEligibilityEvidenceAndNegation(t *testing.T) {
	p := evidenceProfile([]string{"Java", "postgres"}, "Payments API", 36)
	p.Claims = append(p.Claims, evidenceClaim("skills", "Python", "inferred"), evidenceClaim("certifications", "CKA", "user"))
	job := extractFixture("Senior Payments Engineer", strings.Join([]string{
		"Requirements", "Go or Java", "Python", "Docker is not required", "At least 3 years of overall professional experience",
		"Certified Kubernetes Administrator", "Must reside in Example City", "Preferred skills", "SQL", "PostgreSQL",
	}, "\n"))
	years := 36
	pref := Preferences{ConfirmedExperienceMonths: &years, CurrentLocation: "Example City"}
	r := score(p, job, extract(job), pref, defaultWeights)
	want := map[string]bool{"matched": false, "inferred_only": false, "not_required": false, "transferable": false}
	for _, f := range r.Findings {
		if _, ok := want[f.State]; ok {
			want[f.State] = true
		}
		if f.State == "matched" && f.Requirement.Kind == "skill" && f.CandidateEvidence == nil {
			t.Fatal("missing source evidence")
		}
	}
	for state, ok := range want {
		if !ok {
			t.Errorf("missing %s", state)
		}
	}
	if r.Eligibility != "potentially_eligible" {
		t.Fatalf("unverified skill was treated as resolved: %s", r.Eligibility)
	}
	pref.Workplaces = Choice{[]string{"onsite"}, true}
	if score(p, job, extract(job), pref, defaultWeights).Eligibility != "confirmed_mismatch" {
		t.Fatal("strict workplace mismatch missed")
	}
	job.Workplace = ""
	if score(p, job, extract(job), pref, defaultWeights).Eligibility == "confirmed_mismatch" {
		t.Fatal("missing workplace treated as failure")
	}
	unknown := score(resume.Profile{}, extractFixture("Unknown Role", ""), extract(extractFixture("Unknown Role", "")), Preferences{}, defaultWeights)
	if unknown.Score != 0 || unknown.Eligibility != "insufficient_information" {
		t.Fatal("unknown coverage inflated")
	}
	sum := 0.0
	for _, c := range r.Components {
		sum += c.EffectiveWeight
	}
	if math.Abs(sum-100) > 0.1 {
		t.Fatalf("weights not normalized: %.2f", sum)
	}
	hints := extract(extractFixture("Developer", "Requirements\nSome years of industry experience\nNo Go experience required\nPython is not required but Java is required"))
	for _, item := range hints.Items {
		if item.Kind == "skill" && item.Mode == "mandatory" && slices.Contains(item.Options, "Go") {
			t.Fatal("negated skill treated as mandatory")
		}
	}
}

func TestLexicalHashCollision(t *testing.T) {
	buckets := map[byte]string{}
	for _, key := range vocabulary {
		index := sha256.Sum256([]byte(key.name))[0] % 128
		if other, ok := buckets[index]; ok {
			t.Logf("128-slot skill vectors collide: %s vs %s, cosine 1 and exact overlap 0", other, key.name)
			return
		}
		buckets[index] = key.name
	}
	t.Fatal("expected lexical collision")
}

func BenchmarkMatching(b *testing.B) {
	fixture := rankingFixtures()[0]
	job := fixture.jobs[0].job
	req := extract(job)
	skills := skillEvidence(fixture.profile)
	b.Run("Weighted", func(b *testing.B) {
		for b.Loop() {
			score(fixture.profile, job, req, fixture.prefs, defaultWeights)
		}
	})
	b.Run("Overlap", func(b *testing.B) {
		for b.Loop() {
			overlap(skills, req)
		}
	})
	b.Run("Extract", func(b *testing.B) {
		for b.Loop() {
			extract(job)
		}
	})
}
