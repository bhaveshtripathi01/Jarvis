package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	htmlparser "golang.org/x/net/html"
)

type Skill struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
}

func htmlText(value string) string {
	for i := 0; i < 2 && strings.Contains(value, "&"); i++ {
		value = html.UnescapeString(value)
	}
	z := htmlparser.NewTokenizer(strings.NewReader(value))
	var b strings.Builder
	skip := ""
	for {
		switch z.Next() {
		case htmlparser.ErrorToken:
			return b.String()
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			tag, _ := z.TagName()
			switch string(tag) {
			case "script", "style", "template":
				if skip == "" {
					skip = string(tag)
				}
			case "br", "li", "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "tr":
				if skip == "" {
					b.WriteByte('\n')
				}
			}
		case htmlparser.EndTagToken:
			tag, _ := z.TagName()
			if skip != "" {
				if skip == string(tag) {
					skip = ""
				}
				continue
			}
			switch string(tag) {
			case "p", "li", "div", "h1", "h2", "h3", "h4", "h5", "h6", "tr":
				b.WriteByte('\n')
			}
		case htmlparser.TextToken:
			if skip == "" {
				b.Write(z.Text())
			}
		}
	}
}

func clean(s string, maxBytes int, multi bool) string {
	s = strings.Map(func(c rune) rune {
		if c == '\n' || c == '\r' {
			if multi {
				return '\n'
			}
			return ' '
		}
		if unicode.IsSpace(c) {
			return ' '
		}
		if unicode.IsControl(c) || unicode.In(c, unicode.Cf) {
			return -1
		}
		return c
	}, s)
	lines := strings.Split(s, "\n")
	out := lines[:0]
	for _, line := range lines {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			out = append(out, line)
		}
	}
	s = strings.Join(out, "\n")
	if len(s) <= maxBytes {
		return s
	}
	for !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

func normalize(j *Listing) error {
	j.Company = clean(j.Company, 200, false)
	j.Title = clean(j.Title, 240, false)
	j.Location = clean(j.Location, 400, false)
	j.Description = clean(j.Description, 64<<10, true)
	j.URL = strings.TrimSpace(j.URL)
	j.Apply = strings.TrimSpace(j.Apply)
	j.Canonical = canonicalURL(j.URL)
	if j.Title == "" || j.Company == "" || j.Canonical == "" {
		return errInvalid
	}
	if j.Apply == "" {
		j.Apply = j.URL
	}
	if canonicalURL(j.Apply) == "" {
		return errInvalid
	}
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(j.Workplace), "-", "")) {
	case "remote", "hybrid", "onsite":
		j.Workplace = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(j.Workplace), "-", ""))
	default:
		j.Workplace = ""
	}
	j.Fingerprint = ""
	if j.Location != "" && !strings.EqualFold(j.Location, "unspecified") {
		fingerprint := strings.ToLower(j.Company + "\x00" + j.Title + "\x00" + j.Location)
		h := sha256.Sum256([]byte(fingerprint))
		j.Fingerprint = hex.EncodeToString(h[:])
	}
	j.Skills = extractSkills(j.Description)
	return nil
}

var skills = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"Go", skillPattern(`golang|Go`, false)}, {"Python", skillPattern("python", true)},
	{"Java", skillPattern("java", true)}, {"JavaScript", skillPattern("javascript", true)},
	{"TypeScript", skillPattern("typescript", true)}, {"Rust", skillPattern("rust", true)},
	{"C++", skillPattern(`c\+\+`, true)}, {"C#", skillPattern(`c#`, true)},
	{"SQL", skillPattern("sql", true)}, {"React", skillPattern(`react(?:\.js)?`, true)},
	{"Next.js", skillPattern(`next\.js|nextjs`, true)}, {"Node.js", skillPattern(`node\.js|nodejs`, true)},
	{"Django", skillPattern("django", true)}, {"PostgreSQL", skillPattern("postgres(?:ql)?", true)},
	{"MySQL", skillPattern("mysql", true)}, {"Redis", skillPattern("redis", true)}, {"MongoDB", skillPattern("mongodb", true)},
	{"Docker", skillPattern("docker", true)}, {"Kubernetes", skillPattern("kubernetes|k8s", true)},
	{"Terraform", skillPattern("terraform", true)}, {"AWS", skillPattern("aws|amazon web services", true)},
	{"Google Cloud", skillPattern("google cloud|gcp", true)}, {"Azure", skillPattern("azure", true)},
}

func skillPattern(value string, fold bool) *regexp.Regexp {
	prefix := ""
	if fold {
		prefix = "(?i)"
	}
	return regexp.MustCompile(prefix + `(?:^|[^\pL\pN])(?:` + value + `)(?:$|[^\pL\pN+#])`)
}

func extractSkills(description string) []Skill {
	found := map[string]bool{}
	out := []Skill{}
	section := "mentioned"
	for _, line := range strings.Split(description, "\n") {
		head, _, _ := strings.Cut(strings.ToLower(line), ":")
		switch strings.TrimSpace(head) {
		case "requirements", "minimum qualifications", "required qualifications", "required skills", "must have":
			section = "required"
		case "preferred qualifications", "preferred skills", "nice to have", "bonus":
			section = "preferred"
		case "responsibilities", "benefits", "about us", "about the role", "what you'll do":
			section = "mentioned"
		}
		for _, s := range skills {
			key := s.name + "/" + section
			if !found[key] && s.pattern.MatchString(line) {
				found[key] = true
				out = append(out, Skill{s.name, section, clean(line, 1400, false)})
			}
		}
	}
	return out
}
