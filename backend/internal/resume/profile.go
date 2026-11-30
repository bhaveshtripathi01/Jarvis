package resume

import (
	"crypto/sha256"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Claim struct {
	Role          string   `json:"role,omitempty"`
	Organization  string   `json:"organization,omitempty"`
	Qualification string   `json:"qualification,omitempty"`
	Title         string   `json:"title,omitempty"`
	Section       string   `json:"section"`
	Value         string   `json:"value"`
	Origin        string   `json:"origin"`
	Confidence    string   `json:"confidence"`
	Category      string   `json:"category,omitempty"`
	Canonical     string   `json:"canonical,omitempty"`
	RelatedSkills []string `json:"relatedSkills,omitempty"`
	Start         string   `json:"start,omitempty"`
	End           string   `json:"end,omitempty"`
	Evidence      *Source  `json:"evidence,omitempty"`
}

type Profile struct {
	Revision         int      `json:"revision"`
	Claims           []Claim  `json:"claims"`
	Warnings         []string `json:"warnings"`
	Method           string   `json:"method"`
	Quality          string   `json:"quality"`
	Reviewed         bool     `json:"reviewed"`
	ExperienceMonths int      `json:"experienceMonths"`
}

var sections = map[string]string{
	"summary": "summary", "professional summary": "summary", "profile": "summary", "objective": "summary",
	"education": "education", "qualifications": "education", "academic background": "education",
	"experience": "experience", "work experience": "experience", "employment": "experience", "professional experience": "experience",
	"internship": "internships", "internships": "internships", "projects": "projects", "personal projects": "projects",
	"skills": "skills", "technical skills": "skills", "technologies": "skills", "certificates": "certifications", "certifications": "certifications",
	"achievements": "achievements", "awards": "achievements", "languages": "languages", "interests": "other",
	"links": "links", "contact": "contact",
}

var validSections = map[string]bool{
	"name": true, "contact": true, "summary": true, "education": true, "experience": true, "internships": true,
	"projects": true, "skills": true, "certifications": true, "achievements": true, "links": true, "languages": true, "other": true,
}

var contactPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)[a-z0-9.!#$%&'*+/=?^_` + "\x60" + `{|}~-]+@[a-z0-9-]+(?:\.[a-z0-9-]+)+`),
	regexp.MustCompile(`(?:\+?\d[\d(). -]{7,}\d)`),
}
var linkPattern = regexp.MustCompile(`(?i)(?:https?://|www\.|(?:github|linkedin)\.com/)\S+`)
var namePattern = regexp.MustCompile(`^[\p{L}][\p{L}’.'-]*(?:\s+[\p{L}][\p{L}’.'-]*){1,3}$`)
var dated = regexp.MustCompile(`(?i)\b((?:19|20)\d{2}[-/](?:0[1-9]|1[0-2])|(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\s+(?:19|20)\d{2})\s*(?:[-–—]|to)\s*((?:19|20)\d{2}[-/](?:0[1-9]|1[0-2])|(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\s+(?:19|20)\d{2}|present|current)\b`)
var yearPattern = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)

type skill struct {
	name, category string
	aliases        *regexp.Regexp
}

func technology(name, category, aliases string) skill {
	return skill{name, category, regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:` + aliases + `)(?:$|[^\pL\pN+#])`)}
}

var catalog = []skill{
	technology("Go", "Programming languages", `golang|go`), technology("Python", "Programming languages", `python`),
	technology("Java", "Programming languages", `java`), technology("JavaScript", "Programming languages", `javascript|js`),
	technology("TypeScript", "Programming languages", `typescript|ts`), technology("C++", "Programming languages", `c\+\+`),
	technology("C#", "Programming languages", `c#`), technology("SQL", "Programming languages", `sql`),
	technology("Rust", "Programming languages", `rust`), technology("Kotlin", "Programming languages", `kotlin`),
	technology("React", "Frameworks and libraries", `react(?:\.js|js)?`), technology("Next.js", "Frameworks and libraries", `next\.js|nextjs`),
	technology("Gin", "Frameworks and libraries", `gin(?:-gonic)?`), technology("Django", "Frameworks and libraries", `django`),
	technology("Node.js", "Frameworks and libraries", `node\.js|nodejs`), technology("Spring Boot", "Frameworks and libraries", `spring boot`),
	technology("PostgreSQL", "Databases", `postgres(?:ql)?`), technology("MySQL", "Databases", `mysql`),
	technology("MongoDB", "Databases", `mongodb`), technology("Redis", "Databases", `redis`),
	technology("AWS", "Cloud and DevOps", `aws|amazon web services`), technology("Google Cloud", "Cloud and DevOps", `gcp|google cloud`),
	technology("Azure", "Cloud and DevOps", `azure`), technology("Docker", "Cloud and DevOps", `docker`),
	technology("Kubernetes", "Cloud and DevOps", `kubernetes|k8s`), technology("Terraform", "Cloud and DevOps", `terraform`),
	technology("Git", "Cloud and DevOps", `git`), technology("CI/CD", "Cloud and DevOps", `ci/cd`),
}

func infer(sources []Source, method string, now time.Time) Profile {
	p := Profile{Claims: []Claim{}, Warnings: []string{}, Method: method, Quality: "review_required"}
	section := "other"
	for i, source := range sources {
		text := source.Text
		if len(text) > 1000 {
			p.Warnings = appendOnce(p.Warnings, "Long lines were omitted from automatic claims.")
			continue
		}
		head, remainder, hasColon := strings.Cut(text, ":")
		if s := sections[strings.ToLower(strings.TrimSpace(head))]; s != "" {
			section = s
			if !hasColon || strings.TrimSpace(remainder) == "" {
				continue
			}
			text = strings.TrimSpace(remainder)
		}
		add := func(c Claim) { c.Evidence = &source; p.Claims = append(p.Claims, c) }
		claimedContact := false
		for _, pattern := range contactPatterns {
			for _, value := range pattern.FindAllString(text, 4) {
				add(Claim{Section: "contact", Value: value, Origin: "explicit", Confidence: "high"})
				claimedContact = true
			}
		}
		for _, value := range linkPattern.FindAllString(text, 4) {
			add(Claim{Section: "links", Value: value, Origin: "explicit", Confidence: "high"})
			claimedContact = true
		}
		if section == "other" && i == 0 && namePattern.MatchString(text) {
			add(Claim{Section: "name", Value: text, Origin: "inferred", Confidence: "low"})
			continue
		}
		if claimedContact && (section == "other" || section == "contact" || section == "links") {
			continue
		}
		c := Claim{Section: section, Value: text, Origin: "explicit", Confidence: "medium"}
		if section == "experience" || section == "internships" {
			if matches := dated.FindAllStringSubmatch(text, 2); len(matches) == 1 {
				m := matches[0]
				c.Start, c.End = month(m[1]), month(m[2])
				if c.End == "present" {
					c.End = now.Format("2006-01")
				}
				if c.Start == "" || c.End == "" || c.End < c.Start || c.End > now.Format("2006-01") {
					c.Start, c.End = "", ""
					p.Warnings = appendOnce(p.Warnings, "An employment date range needs review.")
				}
			} else if yearPattern.MatchString(text) {
				p.Warnings = appendOnce(p.Warnings, "Ambiguous employment dates were excluded from the duration.")
			}
		}
		if section == "skills" || section == "projects" || section == "experience" || section == "internships" {
			for _, s := range catalog {
				if s.name == "Go" && section != "skills" && !strings.Contains(strings.ToLower(text), "golang") && !strings.Contains(text, "Go") {
					continue
				}
				if !s.aliases.MatchString(text) {
					continue
				}
				origin, confidence := "inferred", "low"
				if section == "skills" {
					origin, confidence = "explicit", "high"
				}
				add(Claim{Section: "skills", Value: s.name, Canonical: s.name, Category: s.category, Origin: origin, Confidence: confidence})
				if section == "projects" {
					c.RelatedSkills = append(c.RelatedSkills, s.name)
				}
			}
		}
		assignFields(&c)
		add(c)
		if len(p.Claims) >= 350 {
			p.Warnings = appendOnce(p.Warnings, "Automatic extraction reached the claim limit.")
			break
		}
	}
	p.ExperienceMonths = duration(p.Claims)
	return p
}

// A pipe-delimited heading is the only pattern assigned separate named fields.
func assignFields(c *Claim) {
	parts := strings.Split(c.Value, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	switch c.Section {
	case "experience", "internships":
		if len(parts) == 3 && dated.MatchString(parts[2]) {
			c.Role, c.Organization = parts[0], parts[1]
		}
	case "education":
		if len(parts) == 2 {
			c.Qualification, c.Organization = parts[0], parts[1]
		}
	case "projects", "certifications":
		if len(parts) == 2 {
			c.Title = parts[0]
		}
	}
}

func appendOnce(values []string, value string) []string {
	for _, s := range values {
		if s == value {
			return values
		}
	}
	return append(values, value)
}

func month(value string) string {
	value = strings.ToLower(value)
	if value == "present" || value == "current" {
		return "present"
	}
	if len(value) == 7 && (value[4] == '-' || value[4] == '/') {
		return value[:4] + "-" + value[5:]
	}
	fields := strings.Fields(value)
	if len(fields) != 2 || len(fields[0]) < 3 {
		return ""
	}
	date, err := time.Parse("Jan 2006", fields[0][:3]+" "+fields[1])
	if err != nil {
		return ""
	}
	return date.Format("2006-01")
}

func duration(claims []Claim) int {
	type interval struct{ start, end int }
	var ranges []interval
	for _, c := range claims {
		if c.Section != "experience" && c.Section != "internships" {
			continue
		}
		start, end := monthIndex(c.Start), monthIndex(c.End)
		if start >= 0 && end >= start {
			ranges = append(ranges, interval{start, end + 1})
		}
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].start < ranges[j].start })
	total, last := 0, 0
	for _, r := range ranges {
		total += max(0, r.end-max(last, r.start))
		last = max(last, r.end)
	}
	return total
}

func monthIndex(value string) int {
	if len(value) != 7 || value[4] != '-' {
		return -1
	}
	year, yerr := strconv.Atoi(value[:4])
	m, merr := strconv.Atoi(value[5:])
	if yerr != nil || merr != nil || year < 1900 || year > 2099 || m < 1 || m > 12 {
		return -1
	}
	return year*12 + m - 1
}

// The preview is an allowlist projection. Free-text redaction alone does not establish anonymity.
func privatePreview(p Profile) map[string]any {
	groups := map[string]bool{}
	findings := map[string]int{"name": 0, "contact": 0, "links": 0}
	for _, c := range p.Claims {
		switch c.Section {
		case "name", "contact", "links":
			findings[c.Section]++
		case "skills":
			for _, s := range catalog {
				if c.Canonical == s.name {
					groups[s.category] = true
				}
			}
		}
	}
	categories := []string{}
	for group := range groups {
		categories = append(categories, group)
	}
	sort.Strings(categories)
	return map[string]any{"genericSkillCategories": categories, "detectedPersonalFields": findings, "externalProcessing": false}
}

func localVector(claims []Claim) string {
	values := make([]float64, 128)
	seen := map[string]bool{}
	for _, c := range claims {
		for _, s := range catalog {
			if c.Section == "skills" && c.Canonical == s.name && !seen[s.name] {
				h := sha256.Sum256([]byte(s.name))
				values[int(h[0])%len(values)]++
				seen[s.name] = true
			}
		}
	}
	norm := 0.0
	for _, v := range values {
		norm += v * v
	}
	if norm > 0 {
		for i := range values {
			values[i] /= math.Sqrt(norm)
		}
	}
	raw, _ := json.Marshal(values)
	return string(raw)
}
