package matching

import (
	"regexp"
	"strconv"
	"strings"
)

const extractorVersion = "requirements-v1"
const algorithm = "deterministic-v1"

type Job struct {
	Company     string `json:"company"`
	Title       string `json:"title"`
	Location    string `json:"location"`
	Workplace   string `json:"workplace"`
	Description string `json:"description"`
	URL         string `json:"url"`
	ApplyURL    string `json:"applyUrl"`
}

type Requirement struct {
	Kind      string   `json:"kind"`
	Mode      string   `json:"mode"`
	Options   []string `json:"options,omitempty"`
	Evidence  string   `json:"evidence"`
	Uncertain bool     `json:"uncertain,omitempty"`
	Min       int      `json:"min,omitempty"`
	Max       int      `json:"max,omitempty"`
}

type Requirements struct {
	Items      []Requirement `json:"items"`
	Level      string        `json:"level,omitempty"`
	Employment string        `json:"employment,omitempty"`
	SalaryLow  int           `json:"salaryLow,omitempty"`
	SalaryHigh int           `json:"salaryHigh,omitempty"`
	Currency   string        `json:"currency,omitempty"`
	Unclear    bool          `json:"unclear"`
}

type term struct {
	name  string
	regex *regexp.Regexp
}

func pattern(name, aliases string) term {
	return term{name, regexp.MustCompile(`(?i)(?:^|[^\pL\pN+#])(` + aliases + `)(?:$|[^\pL\pN+#])`)}
}

var vocabulary = []term{
	{"Go", regexp.MustCompile(`(?:^|[^\pL\pN+#])((?i:golang)|Go)(?:$|[^\pL\pN+#])`)},
	pattern("Java", "java"), pattern("Python", "python"), pattern("Rust", "rust"), pattern("Kotlin", "kotlin"), pattern("C++", `c\+\+`), pattern("C#", `c#`),
	pattern("JavaScript", "javascript|js"), pattern("TypeScript", "typescript|ts"), pattern("SQL", "sql"),
	pattern("React", `react(?:\.js|js)?`), pattern("Next.js", `next\.?js`), pattern("Node.js", `node\.?js`),
	pattern("Gin", "gin-gonic|gin"), pattern("Django", "django"), pattern("Spring Boot", "spring boot"),
	pattern("PostgreSQL", "postgres(?:ql)?"), pattern("MySQL", "mysql"), pattern("Redis", "redis"), pattern("MongoDB", "mongodb"),
	pattern("AWS", "aws|amazon web services"), pattern("Google Cloud", "gcp|google cloud"), pattern("Azure", "azure"),
	pattern("Docker", "docker"), pattern("Kubernetes", "kubernetes|k8s"), pattern("Terraform", "terraform"), pattern("Git", "git"),
	pattern("CI/CD", "ci/cd"),
}

func normalized(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func canonical(value string) string {
	n := normalized(value)
	if n == "go" {
		return "Go"
	}
	for _, t := range vocabulary {
		m := t.regex.FindStringSubmatch(value)
		if m != nil && normalized(m[1]) == n {
			return t.name
		}
	}
	return n
}

type occurrence struct {
	name       string
	start, end int
}

func skillGroups(text string) [][]string {
	var matches []occurrence
	for _, t := range vocabulary {
		m := t.regex.FindStringSubmatchIndex(text)
		if m != nil {
			matches = append(matches, occurrence{t.name, m[2], m[3]})
		}
	}
	for i := 1; i < len(matches); i++ {
		for j := i; j > 0 && matches[j].start < matches[j-1].start; j-- {
			matches[j], matches[j-1] = matches[j-1], matches[j]
		}
	}
	out := [][]string{}
	for i, m := range matches {
		if i > 0 && matches[i-1].end <= m.start {
			join := normalized(strings.Trim(text[matches[i-1].end:m.start], " ,()"))
			if join == "or" || join == "and/or" || join == "/" {
				out[len(out)-1] = append(out[len(out)-1], m.name)
				continue
			}
		}
		out = append(out, []string{m.name})
	}
	// An explicit either/or list with commas is one requirement.
	if len(out) > 1 && (strings.Contains(strings.ToLower(text), "one of") || strings.Contains(strings.ToLower(text), "either")) &&
		!strings.Contains(strings.ToLower(text), " and ") {
		var alternatives []string
		for _, group := range out {
			alternatives = append(alternatives, group...)
		}
		return [][]string{alternatives}
	}
	return out
}

var clauseSplit = regexp.MustCompile(`(?i)\n|;|[.!?]\s+|\s+but\s+`)
var optional = regexp.MustCompile(`(?i)\b(not (?:strictly )?required|no (?:prior )?experience (?:is )?required|optional|nice.to.have|preferred|a plus|bonus)\b`)
var negation = regexp.MustCompile(`(?i)\b(not (?:strictly )?required|not necessary|no (?:prior )?experience|no\s+[\w+#.-]+\s+(?:experience\s+)?required|without (?:prior )?experience)\b`)
var mandatory = regexp.MustCompile(`(?i)\b(required|mandatory|must(?: have)?|minimum|at least)\b`)
var years = regexp.MustCompile(`(?i)\b(\d{1,2}(?:\.\d)?)(?:\s*(?:-|–|—|to)\s*(\d{1,2}(?:\.\d)?))?\s*\+?\s*(years?|yrs?|months?)\b`)
var yearWord = regexp.MustCompile(`(?i)\b(years?|yrs?|months?|extensive experience|some experience|industry experience|unknown experience|experience range)\b`)
var salary = regexp.MustCompile(`(?i)\b(USD|EUR|GBP|CAD|INR)\s*([0-9][0-9,]*(?:\.[0-9]+)?)(k?)(?:\s*(?:-|–|—|to)\s*(?:(?:USD|EUR|GBP|CAD|INR)\s*)?([0-9][0-9,]*(?:\.[0-9]+)?)(k?))?`)
var certifications = []term{
	pattern("AWS Certified Solutions Architect", "aws certified solutions architect"),
	pattern("Certified Kubernetes Administrator", "certified kubernetes administrator|cka"),
	pattern("PMP", "project management professional|pmp"),
	pattern("CISSP", "cissp"),
}
var residency = regexp.MustCompile(`(?i)^(?:candidates )?(?:must reside in|must be based in|remote within) ([^,;()]{2,90})[.]?$`)
var degreeTerms = []term{
	pattern("doctorate", `ph\.?d\.?|doctorate`), pattern("masters", `master(?:'s|s)?|msc|m\.sc\.?|mba`),
	pattern("bachelors", `bachelor(?:'s|s)?|bsc|b\.sc\.?|btech|b\.tech\.?|bs degree`),
	pattern("associate", `associate(?:'s)? degree`),
}

func level(title string) string {
	n := " " + normalized(strings.NewReplacer("-", " ", ",", " ", "/", " ").Replace(title)) + " "
	for _, item := range []struct {
		level string
		terms []string
	}{
		{"principal", []string{"principal", "staff", "lead", "director", "head"}},
		{"senior", []string{"senior", "sr.", "sr"}}, {"junior", []string{"junior", "jr.", "entry level", "graduate"}},
		{"intern", []string{"intern", "internship"}}, {"mid", []string{"mid", "mid level", "intermediate"}},
	} {
		for _, word := range item.terms {
			if strings.Contains(n, " "+word+" ") {
				return item.level
			}
		}
	}
	return ""
}

func monthValue(n, unit string) int {
	value, _ := strconv.ParseFloat(n, 64)
	if !strings.HasPrefix(strings.ToLower(unit), "month") {
		value *= 12
	}
	return int(value + 0.5)
}

func amount(n, k string) int {
	v, _ := strconv.ParseFloat(strings.ReplaceAll(n, ",", ""), 64)
	if strings.EqualFold(k, "k") {
		v *= 1000
	}
	if v > 100_000_000 {
		return 0
	}
	return int(v)
}

func extract(job Job) Requirements {
	r := Requirements{Items: []Requirement{}, Level: level(job.Title), Unclear: strings.TrimSpace(job.Description) == ""}
	mode := "mentioned"
	seen := map[string]bool{}
	add := func(item Requirement) {
		if len(r.Items) >= 160 {
			r.Unclear = true
			return
		}
		key := item.Kind + "|" + item.Mode + "|" + strings.Join(item.Options, "|") + "|" + item.Evidence
		if !seen[key] {
			seen[key] = true
			r.Items = append(r.Items, item)
		}
	}
	for _, raw := range clauseSplit.Split(job.Description, -1) {
		line := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(raw), "-•*"))
		if line == "" {
			continue
		}
		if len(line) > 1000 {
			r.Unclear = true
			continue
		}
		n := normalized(line)
		head, after, colon := strings.Cut(n, ":")
		switch head {
		case "requirements", "minimum qualifications", "required qualifications", "required skills", "what you need":
			mode = "mandatory"
		case "preferred qualifications", "preferred skills", "nice to have", "nice-to-have", "bonus":
			mode = "preferred"
		case "responsibilities", "what you'll do", "what you’ll do":
			mode = "responsibilities"
		case "domain knowledge", "industry knowledge":
			mode = "domain"
		case "about us", "benefits", "compensation", "about the role":
			mode = "mentioned"
		default:
			head = ""
		}
		if head != "" && (!colon || strings.TrimSpace(after) == "") {
			continue
		}
		kind := mode
		if mandatory.MatchString(line) {
			kind = "mandatory"
		}
		if optional.MatchString(line) {
			kind = "preferred"
		}
		negative := negation.MatchString(line)
		if negative {
			add(Requirement{Kind: "qualification", Mode: "negated", Evidence: line})
			continue
		}
		if r.Employment == "" && !strings.Contains(n, "prior") && !strings.Contains(n, "previous") {
			switch {
			case strings.Contains(n, "employment type") || strings.HasPrefix(n, "full-time") || strings.HasPrefix(n, "part-time") || strings.HasPrefix(n, "contract position"):
				switch {
				case strings.Contains(n, "full-time") || strings.Contains(n, "full time"):
					r.Employment = "full-time"
				case strings.Contains(n, "part-time") || strings.Contains(n, "part time"):
					r.Employment = "part-time"
				case strings.Contains(n, "intern"):
					r.Employment = "internship"
				case strings.Contains(n, "contract"):
					r.Employment = "contract"
				}
				if r.Employment != "" {
					add(Requirement{Kind: "employment", Mode: "stated", Options: []string{r.Employment}, Evidence: line})
				}
			}
		}
		if r.SalaryLow == 0 && !strings.Contains(n, "per hour") && !strings.Contains(n, "hourly") && !strings.Contains(n, "/hr") && !strings.Contains(n, "monthly") && !strings.Contains(n, "per month") {
			if m := salary.FindStringSubmatch(line); m != nil {
				lo := amount(m[2], m[3])
				hi := amount(m[4], m[5])
				if hi == 0 {
					hi = lo
				}
				if lo >= 1000 && hi >= lo {
					r.Currency, r.SalaryLow, r.SalaryHigh = strings.ToUpper(m[1]), lo, hi
					add(Requirement{Kind: "salary", Mode: "stated", Options: []string{r.Currency}, Min: lo, Max: hi, Evidence: line})
				}
			}
		}
		if strings.Contains(n, "no visa sponsorship") || strings.Contains(n, "sponsorship is not available") || strings.Contains(n, "unable to sponsor") || strings.Contains(n, "cannot sponsor") {
			add(Requirement{Kind: "eligibility", Mode: "mandatory", Options: []string{"no_sponsorship"}, Evidence: line})
			continue
		}
		if strings.Contains(n, "authorized to work") || strings.Contains(n, "right to work") || strings.Contains(n, "citizenship") || strings.Contains(n, "security clearance") {
			add(Requirement{Kind: "eligibility", Mode: "mandatory", Evidence: line, Uncertain: true})
			continue
		}
		if strings.Contains(n, "must reside") || strings.Contains(n, "must be based") || strings.Contains(n, "only candidates located") || strings.Contains(n, "remote within") || strings.Contains(n, "not eligible outside") {
			item := Requirement{Kind: "location", Mode: "mandatory", Evidence: line, Uncertain: true}
			if m := residency.FindStringSubmatch(line); m != nil &&
				!strings.Contains(normalized(m[1]), " or ") && !strings.Contains(normalized(m[1]), " and ") && !strings.Contains(normalized(m[1]), " only") {
				item.Options = []string{strings.TrimSuffix(strings.TrimSpace(m[1]), ".")}
				item.Uncertain = false
			}
			add(item)
			continue
		}
		var certificates []string
		for _, c := range certifications {
			if c.regex.MatchString(line) {
				certificates = append(certificates, c.name)
			}
		}
		if len(certificates) > 0 || strings.Contains(n, "certification") || strings.Contains(n, "certified") || strings.Contains(n, "certificate") {
			add(Requirement{Kind: "certification", Mode: kind, Evidence: line, Options: certificates,
				Uncertain: len(certificates) != 1 || strings.Contains(n, " or ")})
			continue
		}
		var degrees []string
		for _, degree := range degreeTerms {
			if degree.regex.MatchString(line) {
				degrees = append(degrees, degree.name)
			}
		}
		if len(degrees) > 0 || strings.Contains(n, " degree") {
			add(Requirement{Kind: "education", Mode: kind, Options: degrees, Evidence: line,
				Uncertain: len(degrees) != 1 || strings.Contains(n, "equivalent") || strings.Contains(n, " or ") || strings.Contains(n, " degree in ")})
			continue
		}
		if matches := years.FindAllStringSubmatch(line, 2); len(matches) == 1 &&
			(strings.Contains(n, "experience") || kind == "mandatory" || kind == "preferred") {
			m := matches[0]
			lo, hi := monthValue(m[1], m[3]), monthValue(m[2], m[3])
			uncertain := strings.Contains(n, " or ") || strings.Contains(n, "up to") || strings.Contains(n, "less than") || lo == 0 || (hi > 0 && hi < lo)
			add(Requirement{Kind: "experience", Mode: kind, Min: lo, Max: hi, Evidence: line, Uncertain: uncertain})
			if kind == "mandatory" || kind == "preferred" {
				for _, group := range skillGroups(line) {
					add(Requirement{Kind: "skill", Mode: kind, Options: group, Evidence: line, Uncertain: strings.Contains(n, " or ") && len(group) == 1})
				}
			}
			continue
		} else if yearWord.MatchString(line) && (strings.Contains(n, "experience") || kind == "mandatory") {
			add(Requirement{Kind: "experience", Mode: kind, Evidence: line, Uncertain: true})
			continue
		}
		groups := skillGroups(line)
		if kind == "mandatory" || kind == "preferred" || kind == "mentioned" {
			for _, g := range groups {
				add(Requirement{Kind: "skill", Mode: kind, Options: g, Evidence: line,
					Uncertain: strings.Contains(n, " or ") && len(g) == 1 && len(groups) <= 1})
			}
		}
		if kind == "responsibilities" || kind == "domain" || strings.Contains(n, "domain knowledge") {
			if kind != "responsibilities" {
				kind = "domain"
			}
			add(Requirement{Kind: kind, Mode: "stated", Evidence: line})
		} else if kind == "mandatory" && len(groups) == 0 {
			add(Requirement{Kind: "qualification", Mode: kind, Evidence: line, Uncertain: true})
		}
	}
	if r.Level != "" {
		add(Requirement{Kind: "seniority", Mode: "stated", Options: []string{r.Level}, Evidence: job.Title})
	}
	return r
}
