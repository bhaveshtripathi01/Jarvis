package matching

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"careerpilot/internal/resume"
)

type Choice struct {
	Values []string `json:"values"`
	Strict bool     `json:"strict"`
}

type Preferences struct {
	Titles                    Choice   `json:"titles"`
	Technologies              Choice   `json:"technologies"`
	Levels                    Choice   `json:"levels"`
	Locations                 Choice   `json:"locations"`
	Workplaces                Choice   `json:"workplaces"`
	Employment                Choice   `json:"employment"`
	Companies                 Choice   `json:"companies"`
	ExcludedCompanies         []string `json:"excludedCompanies"`
	SalaryMin                 int      `json:"salaryMin"`
	SalaryCurrency            string   `json:"salaryCurrency"`
	SalaryStrict              bool     `json:"salaryStrict"`
	CurrentLocation           string   `json:"currentLocation"`
	Relocation                *bool    `json:"relocation"`
	NeedsSponsorship          *bool    `json:"needsSponsorship"`
	ConfirmedExperienceMonths *int     `json:"confirmedExperienceMonths"`
}

type Weights [6]int

var defaultWeights = Weights{35, 15, 20, 15, 5, 10}
var componentNames = [6]string{"required_skills", "preferred_skills", "experience", "role_projects", "education", "preferences"}

type Component struct {
	Name            string  `json:"name"`
	Value           *int    `json:"value"`
	Weight          int     `json:"weight"`
	EffectiveWeight float64 `json:"effectiveWeight"`
	Coverage        int     `json:"coverage"`
}

type Finding struct {
	Requirement        Requirement    `json:"requirement"`
	State              string         `json:"state"`
	Matched            string         `json:"matched,omitempty"`
	CandidateEvidence  *resume.Source `json:"candidateEvidence,omitempty"`
	CandidateStatement string         `json:"candidateStatement,omitempty"`
}

type Result struct {
	Score       int         `json:"score"`
	Coverage    int         `json:"coverage"`
	Confidence  int         `json:"confidence"`
	Eligibility string      `json:"eligibility"`
	Priority    string      `json:"priority"`
	Explanation string      `json:"explanation"`
	Components  []Component `json:"components"`
	Findings    []Finding   `json:"findings"`
}

type factor struct{ count, known, total int }

func (f *factor) add(value int, known bool) {
	f.count++
	f.total += value
	if known {
		f.known++
	}
}

func positive(c resume.Claim) bool {
	return c.Origin == "user" || (c.Origin == "explicit" && c.Evidence != nil)
}
func skillEvidence(profile resume.Profile) map[string]resume.Claim {
	out := map[string]resume.Claim{}
	for _, c := range profile.Claims {
		if c.Section != "skills" {
			continue
		}
		name := canonical(c.Canonical)
		if name == "" {
			name = canonical(c.Value)
		}
		if name == "" {
			continue
		}
		prev, exists := out[name]
		if !exists || !positive(prev) && positive(c) {
			out[name] = c
		}
	}
	return out
}

var transferable = map[string][]string{
	"SQL":        {"PostgreSQL", "MySQL"},
	"TypeScript": {"JavaScript"},
}

func skillFinding(r Requirement, skills map[string]resume.Claim) (Finding, int, bool) {
	f := Finding{Requirement: r, State: "not_evidenced"}
	var inferred, related string
	for _, option := range r.Options {
		if c, ok := skills[option]; ok {
			if positive(c) {
				return withEvidence(f, "matched", option, c), 100, true
			}
			if inferred == "" {
				inferred = option
			}
		}
		for _, other := range transferable[option] {
			if c, ok := skills[other]; ok && positive(c) && related == "" {
				related = other
			}
		}
	}
	if r.Uncertain {
		f.State = "ambiguous"
		return f, 0, false
	}
	if inferred != "" {
		return withEvidence(f, "inferred_only", inferred, skills[inferred]), 0, false
	}
	if related != "" {
		return withEvidence(f, "transferable", related, skills[related]), 35, false
	}
	return f, 0, false
}

func withEvidence(f Finding, state, value string, claim resume.Claim) Finding {
	f.State, f.Matched = state, value
	f.CandidateEvidence = claim.Evidence
	if claim.Origin == "user" {
		f.CandidateStatement = claim.Value
	}
	return f
}

func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, v := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(v) < 3 || slices.Contains([]string{"and", "the", "with", "for", "from", "using", "built", "build", "senior", "junior", "lead", "intern", "staff", "principal", "mid", "role", "job", "you", "our", "developer", "engineer", "engineering", "team", "experience"}, v) {
			continue
		}
		if canonical(v) != v || v == "react" || v == "python" {
			continue
		}
		out[v] = true
	}
	return out
}

func shares(a, b map[string]bool) bool {
	for key := range a {
		if b[key] {
			return true
		}
	}
	return false
}

func roleFactor(profile resume.Profile, job Job, r Requirements) (Finding, int, bool) {
	roleTokens := tokens(job.Title)
	contextEvidence := job.Title
	for _, item := range r.Items {
		if item.Kind == "domain" || item.Kind == "responsibilities" {
			for k := range tokens(item.Evidence) {
				roleTokens[k] = true
			}
		}
	}
	f := Finding{Requirement: Requirement{Kind: "role_projects", Mode: "alignment", Evidence: contextEvidence}, State: "not_evidenced"}
	if len(roleTokens) == 0 {
		return f, 0, false
	}
	for _, c := range profile.Claims {
		if (c.Section == "projects" || c.Section == "experience" || c.Section == "internships") &&
			positive(c) && shares(roleTokens, tokens(c.Value+" "+c.Role)) {
			for _, item := range r.Items {
				if (item.Kind == "domain" || item.Kind == "responsibilities") && shares(tokens(item.Evidence), tokens(c.Value+" "+c.Role)) {
					f.Requirement.Evidence = item.Evidence
					break
				}
			}
			return withEvidence(f, "matched", "", c), 100, true
		}
	}
	return f, 0, false
}

func preferredMatch(values []string, value string) bool {
	for _, p := range values {
		if normalized(p) == normalized(value) {
			return true
		}
	}
	return false
}
func locationsMatch(values []string, value string) bool {
	for _, place := range strings.Split(value, ";") {
		if preferredMatch(values, place) {
			return true
		}
	}
	return false
}

func degreeRank(s string) int {
	return slices.Index([]string{"associate", "bachelors", "masters", "doctorate"}, s) + 1
}

func educationFinding(r Requirement, profile resume.Profile) (Finding, bool) {
	f := Finding{Requirement: r, State: "not_evidenced"}
	if r.Uncertain || len(r.Options) != 1 {
		f.State = "ambiguous"
		return f, false
	}
	for _, c := range profile.Claims {
		if c.Section != "education" || !positive(c) {
			continue
		}
		for _, degree := range degreeTerms {
			if degree.regex.MatchString(c.Qualification+" "+c.Value) && degreeRank(degree.name) >= degreeRank(r.Options[0]) {
				return withEvidence(f, "matched", degree.name, c), true
			}
		}
	}
	return f, false
}

func explicitOverall(r Requirement) bool {
	n := normalized(r.Evidence)
	return strings.Contains(n, "overall professional experience") || strings.Contains(n, "total professional experience")
}

func score(profile resume.Profile, job Job, requirements Requirements, pref Preferences, weights Weights) Result {
	var factors [6]factor
	res := Result{Findings: []Finding{}, Components: []Component{}}
	skills := skillEvidence(profile)
	must, resolved, mismatch := 0, 0, 0
	experienceUsed := false
	mandatoryDuration := false
	for _, item := range requirements.Items {
		if item.Kind == "experience" && item.Mode == "mandatory" {
			mandatoryDuration = true
		}
	}
	totalMonths := profile.ExperienceMonths
	if pref.ConfirmedExperienceMonths != nil {
		totalMonths = *pref.ConfirmedExperienceMonths
	}
	skillSeen := map[string]bool{}
	mandatorySets := map[string]bool{}
	for _, r := range requirements.Items {
		if r.Kind == "skill" && r.Mode == "mandatory" {
			options := slices.Clone(r.Options)
			slices.Sort(options)
			mandatorySets[strings.Join(options, "/")] = true
		}
	}
	for _, r := range requirements.Items {
		if r.Mode == "negated" {
			res.Findings = append(res.Findings, Finding{Requirement: r, State: "not_required"})
			continue
		}
		if r.Kind == "skill" {
			if r.Mode != "mandatory" && r.Mode != "preferred" {
				continue
			}
			group := slices.Clone(r.Options)
			slices.Sort(group)
			set := strings.Join(group, "/")
			if r.Mode == "preferred" && mandatorySets[set] {
				continue
			}
			key := r.Mode + ":" + set
			if skillSeen[key] {
				continue
			}
			skillSeen[key] = true
		}
		f := Finding{Requirement: r, State: "unknown"}
		passed, blocked := false, false
		switch r.Kind {
		case "skill":
			var value int
			f, value, passed = skillFinding(r, skills)
			i := 0
			if r.Mode == "preferred" {
				i = 1
			}
			factors[i].add(value, passed)
		case "experience":
			known := totalMonths > 0 || pref.ConfirmedExperienceMonths != nil
			if r.Mode != "mandatory" && r.Mode != "preferred" && r.Min == 0 && !r.Uncertain {
				continue
			}
			switch {
			case r.Uncertain || r.Min == 0:
				f.State = "ambiguous"
			case !known:
				f.State = "unknown"
			case pref.ConfirmedExperienceMonths != nil && explicitOverall(r):
				f.CandidateStatement = "User-confirmed overall professional experience"
				if totalMonths >= r.Min {
					f.State, passed = "matched", true
				} else {
					f.State = "confirmed_mismatch"
					blocked = r.Mode == "mandatory"
				}
			case totalMonths >= r.Min:
				f.State = "duration_aligned_relevance_unverified"
				for _, claim := range profile.Claims {
					if (claim.Section == "experience" || claim.Section == "internships") && claim.Start != "" && claim.End != "" {
						f.CandidateEvidence = claim.Evidence
						break
					}
				}
			default:
				f.State = "documented_duration_below_requirement"
			}
			// An inferred aggregate is a compatibility signal. Relevance to the specific role remains unverified.
			value := 0
			if passed || (!r.Uncertain && r.Min > 0 && totalMonths >= r.Min) {
				value = 100
			}
			if value > 0 && r.Max > 0 && totalMonths > r.Max {
				value = 80
			}
			if r.Mode != "preferred" && (!mandatoryDuration || r.Mode == "mandatory") {
				documented := passed || (!r.Uncertain && known && r.Min > 0)
				if !experienceUsed {
					factors[2].add(value, documented)
					experienceUsed = true
				} else {
					factors[2].total = min(factors[2].total, value)
					if !documented {
						factors[2].known = 0
					}
				}
			}
		case "education":
			f, passed = educationFinding(r, profile)
			v := 0
			if passed {
				v = 100
			}
			factors[4].add(v, passed)
		case "eligibility":
			if len(r.Options) == 1 && r.Options[0] == "no_sponsorship" && pref.NeedsSponsorship != nil {
				passed = !*pref.NeedsSponsorship
				blocked = !passed
				f.CandidateStatement = "User-confirmed sponsorship preference"
				if passed {
					f.State = "matched"
				} else {
					f.State = "confirmed_mismatch"
				}
			}
		case "location":
			if !r.Uncertain && pref.CurrentLocation != "" && preferredMatch(r.Options, pref.CurrentLocation) {
				f.State, passed = "matched", true
				f.CandidateStatement = "User-entered current location"
			}
		case "certification":
			f.State = "not_evidenced"
			if r.Uncertain {
				f.State = "ambiguous"
			} else {
				for _, claim := range profile.Claims {
					if claim.Section != "certifications" || !positive(claim) {
						continue
					}
					for _, item := range certifications {
						if len(r.Options) == 1 && item.name == r.Options[0] && item.regex.MatchString(claim.Value) {
							f = withEvidence(f, "matched", item.name, claim)
							passed = true
						}
					}
					if passed {
						break
					}
				}
			}
			if r.Mode == "mandatory" {
				value := 0
				if passed {
					value = 100
				}
				factors[4].add(value, passed)
			}
		case "qualification":
			f.State = "ambiguous"
			if r.Mode == "mandatory" {
				factors[0].add(0, false)
			}
		default:
			continue
		}
		if r.Mode == "mandatory" {
			must++
			if passed || blocked {
				resolved++
			}
			if blocked {
				mismatch++
			}
		}
		res.Findings = append(res.Findings, f)
	}
	// Ambiguous or absent job descriptions retain the required-skill weight.
	if requirements.Unclear {
		factors[0].add(0, false)
		must++
		res.Findings = append(res.Findings, Finding{Requirement: Requirement{Kind: "qualification", Mode: "mandatory", Evidence: "Incomplete listing text", Uncertain: true}, State: "unknown"})
	}

	if !experienceUsed && !pref.Levels.Strict && requirements.Level != "" && len(pref.Levels.Values) > 0 {
		v := 0
		if preferredMatch(pref.Levels.Values, requirements.Level) {
			v = 100
		}
		factors[2].add(v, true)
	}
	role, value, known := roleFactor(profile, job, requirements)
	if len(tokens(job.Title)) > 0 || value > 0 {
		factors[3].add(value, known)
		res.Findings = append(res.Findings, role)
	}
	if len(pref.Titles.Values) > 0 {
		titleMatch := preferredMatch(pref.Titles.Values, job.Title)
		broad := false
		for _, title := range pref.Titles.Values {
			if strings.Contains(" "+normalized(job.Title)+" ", " "+normalized(title)+" ") {
				broad = true
			}
		}
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "target role", job.Title, pref.Titles.Strict, job.Title != "", titleMatch || broad, true)
	}
	if len(pref.Levels.Values) > 0 && (experienceUsed || pref.Levels.Strict) {
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "seniority", requirements.Level, pref.Levels.Strict, requirements.Level != "", preferredMatch(pref.Levels.Values, requirements.Level), false)
	}
	if len(pref.Technologies.Values) > 0 {
		options := map[string]bool{}
		for _, item := range requirements.Items {
			if item.Kind == "skill" {
				for _, option := range item.Options {
					options[option] = true
				}
			}
		}
		found := false
		for _, wanted := range pref.Technologies.Values {
			if options[canonical(wanted)] {
				found = true
			}
		}
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "technology stack", job.Title, pref.Technologies.Strict, found, found, false)
	}
	if len(pref.Locations.Values) > 0 {
		loc := normalized(job.Location)
		known := loc != "" && loc != "remote" && loc != "unspecified" && loc != "multiple locations"
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "location", job.Location, pref.Locations.Strict, known, locationsMatch(pref.Locations.Values, job.Location), known)
	}
	if len(pref.Workplaces.Values) > 0 {
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "workplace", job.Workplace, pref.Workplaces.Strict, job.Workplace != "", preferredMatch(pref.Workplaces.Values, job.Workplace), true)
	}
	if len(pref.Employment.Values) > 0 {
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "employment type", requirements.Employment, pref.Employment.Strict, requirements.Employment != "", preferredMatch(pref.Employment.Values, requirements.Employment), false)
	}
	if len(pref.Companies.Values) > 0 {
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "company", job.Company, pref.Companies.Strict, job.Company != "", preferredMatch(pref.Companies.Values, job.Company), true)
	}
	if len(pref.ExcludedCompanies) > 0 {
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "excluded companies", job.Company, true, job.Company != "", !preferredMatch(pref.ExcludedCompanies, job.Company), true)
	}
	if pref.SalaryMin > 0 {
		known := requirements.Currency == pref.SalaryCurrency && requirements.SalaryLow > 0
		evidence := ""
		for _, item := range requirements.Items {
			if item.Kind == "salary" {
				evidence = item.Evidence
			}
		}
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "salary", evidence, pref.SalaryStrict, known, known && requirements.SalaryHigh >= pref.SalaryMin, false)
	}
	if pref.Relocation != nil && !*pref.Relocation && job.Workplace != "" && job.Workplace != "remote" {
		known := pref.CurrentLocation != "" && job.Location != "" && normalized(job.Location) != "remote" && normalized(job.Location) != "unspecified"
		addPreference(&res, &factors[5], &must, &resolved, &mismatch, "relocation", job.Location, true, known, locationsMatch([]string{pref.CurrentLocation}, job.Location), false)
	}

	weightSum := 0
	for i, f := range factors {
		if f.count > 0 {
			weightSum += weights[i]
		}
	}
	weighted, coverage := 0.0, 0.0
	for i, f := range factors {
		c := Component{Name: componentNames[i], Weight: weights[i]}
		if f.count > 0 {
			v := float64(f.total) / float64(f.count)
			rounded := int(math.Round(v))
			c.Value = &rounded
			c.Coverage = int(math.Round(100 * float64(f.known) / float64(f.count)))
			if weightSum > 0 {
				w := float64(weights[i]) / float64(weightSum)
				c.EffectiveWeight = math.Round(10000*w) / 100
				weighted += w * v
				coverage += w * 100 * float64(f.known) / float64(f.count)
			}
		}
		res.Components = append(res.Components, c)
	}
	res.Score, res.Coverage = int(math.Round(weighted)), int(math.Round(coverage))
	res.Confidence = res.Coverage
	if !profile.Reviewed {
		res.Confidence = res.Confidence * 85 / 100
	}
	if must > resolved {
		res.Confidence = min(res.Confidence, 79)
	}
	switch {
	case mismatch > 0:
		res.Eligibility = "confirmed_mismatch"
	case must == 0 && res.Coverage == 0:
		res.Eligibility = "insufficient_information"
	case must > 0 && must == resolved:
		res.Eligibility = "eligible"
	case res.Coverage == 0 && resolved == 0:
		res.Eligibility = "insufficient_information"
	default:
		res.Eligibility = "potentially_eligible"
	}
	switch {
	case mismatch > 0:
		res.Priority, res.Explanation = "low", "A stated requirement or strict preference conflicts with a confirmed input."
	case res.Eligibility == "insufficient_information":
		res.Priority, res.Explanation = "review", "Review the listing and profile to fill in missing information."
	case res.Score >= 80 && res.Eligibility == "eligible" && res.Confidence >= 70:
		res.Priority, res.Explanation = "high", "Strong documented alignment with the evaluated mandatory requirements."
	case res.Score >= 50:
		res.Priority, res.Explanation = "review", "Review the evidence and any unverified requirements before deciding."
	default:
		res.Priority, res.Explanation = "low", "Limited documented alignment with the available requirements."
	}
	return res
}

func addPreference(result *Result, f *factor, must, resolved, mismatch *int, name, evidence string, strict, known, match, confirm bool) {
	mode := "flexible"
	if strict {
		mode = "strict"
		*must++
	}
	state, value := "unknown", 0
	if known {
		switch {
		case match:
			state, value = "matched", 100
			if strict {
				*resolved++
			}
		case strict && confirm:
			state = "confirmed_mismatch"
			*resolved++
			*mismatch++
		default:
			state = "not_aligned"
		}
	}
	f.add(value, known)
	result.Findings = append(result.Findings, Finding{
		Requirement: Requirement{Kind: "preference", Mode: mode, Options: []string{name}, Evidence: evidence},
		State:       state,
	})
}
