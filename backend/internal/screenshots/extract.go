package screenshots

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"careerpilot/internal/jobs"
)

const maxOpportunities = 12

var invalid = errors.New("INVALID_REQUEST")
var invalidFields = errors.New("INVALID_REVIEW_FIELDS")

type Claim struct {
	Value      string   `json:"value"`
	Lines      []int    `json:"lines,omitempty"`
	Confidence *float64 `json:"confidence"`
	Origin     string   `json:"origin"`
}

type Opportunity struct {
	Fields   map[string]Claim `json:"fields"`
	Emails   []Claim          `json:"emails"`
	Warnings []string         `json:"warnings"`
}

var fieldLimits = map[string]int{
	"company": 200, "title": 240, "recruiter": 160, "email": 254, "jobId": 120, "applicationUrl": 2048,
	"location": 400, "workMode": 80, "employmentType": 80, "experience": 240, "requiredSkills": 1600,
	"preferredSkills": 1600, "education": 1200, "description": 5000, "instructions": 2000,
	"deadline": 100, "salary": 240, "currency": 3, "contact": 800,
}

var labels = map[string]string{
	"employer": "company", "organization": "company", "organisation": "company", "company": "company", "company name": "company",
	"job title": "title", "position": "title", "role": "title", "hiring": "title", "hiring for": "title", "opening": "title",
	"recruiter": "recruiter", "recruiter name": "recruiter", "hiring contact": "recruiter",
	"email": "email", "recruiter email": "email", "e-mail": "email", "apply by email": "email",
	"job id": "jobId", "requisition id": "jobId", "requisition": "jobId", "req id": "jobId", "job reference": "jobId",
	"apply": "applicationUrl", "application url": "applicationUrl", "application link": "applicationUrl", "apply online": "applicationUrl",
	"location": "location", "job location": "location", "based in": "location",
	"work mode": "workMode", "workplace": "workMode", "work arrangement": "workMode",
	"employment": "employmentType", "employment type": "employmentType", "job type": "employmentType",
	"experience": "experience", "required experience": "experience", "minimum experience": "experience",
	"required skills": "requiredSkills", "technical skills": "requiredSkills", "must have": "requiredSkills", "requirements": "requiredSkills",
	"preferred skills": "preferredSkills", "nice to have": "preferredSkills", "bonus skills": "preferredSkills",
	"education": "education", "qualifications": "education", "educational qualifications": "education", "degree": "education",
	"job description": "description", "description": "description", "responsibilities": "description", "about the role": "description",
	"application instructions": "instructions", "instructions": "instructions", "how to apply": "instructions",
	"deadline": "deadline", "application deadline": "deadline", "closing date": "deadline", "apply before": "deadline",
	"salary": "salary", "compensation": "salary", "pay": "salary", "currency": "currency",
	"contact": "contact", "phone": "contact", "mobile": "contact", "telephone": "contact", "whatsapp": "contact",
}

var labelPattern = regexp.MustCompile(`^([a-zA-Z][a-zA-Z /-]{0,38})\s*[:：]\s*(.*)$`)
var standaloneTitle = regexp.MustCompile(`(?i)^(?:(?:junior|senior|staff|associate|graduate|lead|principal|entry.level)\s+)?(?:[a-z0-9+#.-]+\s+){0,5}(?:engineer|developer|analyst|designer|manager|intern|specialist|scientist|architect)(?:\s+(?:i{1,3}|[1-3]|intern))?$`)
var emailToken = regexp.MustCompile(`(?i)[a-z0-9.!#$%&'*+/=?^_{|}~-]+@[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
var urlToken = regexp.MustCompile(`(?i)https?://[^\s<>"]+`)
var looseLink = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>"]+`)
var phoneToken = regexp.MustCompile(`(?:\+?[0-9][0-9(). -]{7,}[0-9])`)
var currencyPattern = regexp.MustCompile(`(?i)\b(?:USD|EUR|INR|GBP|CAD|AUD|SGD|JPY|AED)\b|₹|€|£`)
var currencyCode = regexp.MustCompile(`^[A-Za-z]{3}$`)
var feePattern = regexp.MustCompile(`(?i)\b(?:registration fee|recruitment fee|processing fee|application fee|security deposit|upfront (?:fee|payment)|pay (?:a|the) fee)\b`)
var financialPattern = regexp.MustCompile(`(?i)\b(?:bank account|financial information|card details|credit card number|bank details|otp|one.time password|upi pin|routing number)\b`)
var requisition = regexp.MustCompile(`(?i)\b(?:job|req(?:uisition)?)\s*(?:id|no\.?|number|#)\s*[:#-]?\s*([a-z0-9][a-z0-9_-]{1,39})\b`)
var strictHostname = regexp.MustCompile(`(?i)^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var sensitiveQuery = regexp.MustCompile(`(?i)(?:token|secret|password|signature|session|authorization|credential|email|phone|access.key|redirect|return.url)`)

func labelled(text string) (string, string) {
	if m := labelPattern.FindStringSubmatch(text); len(m) == 3 {
		return labels[strings.ToLower(strings.Join(strings.Fields(m[1]), " "))], strings.TrimSpace(m[2])
	}
	if field := labels[strings.ToLower(strings.TrimSpace(text))]; field != "" {
		return field, ""
	}
	if len(text) < 100 && standaloneTitle.MatchString(text) {
		return "title", text
	}
	return "", ""
}

func newClaim(value string, line int, confidence float64) Claim {
	return Claim{Value: value, Lines: []int{line}, Confidence: &confidence, Origin: "ocr"}
}

func safeText(value string, limit int) string {
	value = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, value)
	value = strings.TrimSpace(value)
	if len(value) > limit {
		for !utf8.RuneStart(value[limit]) {
			limit--
		}
		value = value[:limit]
	}
	return value
}

func validEmail(value string) bool {
	if len(value) < 3 || len(value) > 254 || emailToken.FindString(value) != value {
		return false
	}
	a, err := mail.ParseAddress(value)
	if err != nil || a.Address != value || a.Name != "" {
		return false
	}
	local, host, _ := strings.Cut(value, "@")
	return len(local) <= 64 && strictHostname.MatchString(host)
}

func usableURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || len(value) > 2048 || u.Scheme != "https" || u.User != nil || u.Opaque != "" || !strictHostname.MatchString(u.Hostname()) ||
		strings.ContainsAny(value, "\\<>\r\n\t ") || (u.Port() != "" && u.Port() != "443") || net.ParseIP(u.Hostname()) != nil || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, suffix := range []string{".localhost", ".local", ".internal", ".onion", ".home", ".lan"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	for _, label := range strings.Split(host, ".") {
		if strings.HasPrefix(label, "xn--") {
			return false
		}
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key, values := range query {
		if sensitiveQuery.MatchString(key) {
			return false
		}
		for _, v := range values {
			if strings.Contains(v, "@") || strings.Contains(v, "://") {
				return false
			}
		}
	}
	return true
}

func deadline(value string) *time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02", "2 January 2006", "January 2, 2006", "2 Jan 2006", "Jan 2, 2006"} {
		if t, err := time.Parse(layout, value); err == nil {
			if layout != time.RFC3339 {
				t = t.Add(24*time.Hour - time.Second)
			}
			return &t
		}
	}
	return nil
}

func detect(o OCR, now time.Time) []Opportunity {
	starts := []int{0}
	hasTitle := false
	truncated := false
	for i, l := range o.Lines {
		if field, value := labelled(l.Text); field == "title" && value != "" {
			if hasTitle {
				if len(starts) >= maxOpportunities {
					truncated = true
					starts = append(starts, i)
					break
				}
				start := i
				if i > starts[len(starts)-1] {
					if field, _ := labelled(o.Lines[i-1].Text); field == "company" {
						start = i - 1
					}
				}
				starts = append(starts, start)
			}
			hasTitle = true
		}
	}
	if !truncated {
		starts = append(starts, len(o.Lines))
	}
	items := make([]Opportunity, 0, len(starts)-1)
	for p := 0; p < len(starts)-1; p++ {
		item := extractBlock(o.Lines, starts[p], starts[p+1])
		if o.Confidence < 75 || len(o.Lines) == 0 {
			item.Warnings = append(item.Warnings, "LOW_OCR_CONFIDENCE")
		}
		if len(starts) > 2 {
			item.Warnings = append(item.Warnings, "MULTIPLE_OPPORTUNITIES")
		}
		if truncated {
			item.Warnings = append(item.Warnings, "OPPORTUNITY_LIMIT")
		}
		items = append(items, verify(item, now))
	}
	return items
}

func extractBlock(lines []Line, start, end int) Opportunity {
	item := Opportunity{Fields: map[string]Claim{}, Emails: []Claim{}, Warnings: []string{}}
	seenEmails := map[string]bool{}
	section := ""
	for i := start; i < end; i++ {
		line := lines[i]
		field, value := labelled(line.Text)
		switch {
		case field != "":
			section = ""
			if slices.Contains([]string{"description", "instructions", "requiredSkills", "preferredSkills", "education"}, field) {
				section = field
			}
			if value != "" && field != "email" && field != "applicationUrl" {
				record(&item, field, value, i, line.Confidence, section != "")
			}
		case section != "":
			record(&item, section, line.Text, i, line.Confidence, true)
		}

		addresses := emailToken.FindAllString(line.Text, -1)
		valid := 0
		for _, address := range addresses {
			if !validEmail(address) {
				continue
			}
			valid++
			conf := line.Confidence
			for _, w := range line.Words {
				if strings.Contains(w.Text, address) {
					conf = w.Confidence
					break
				}
			}
			if !seenEmails[address] && len(item.Emails) < 24 {
				item.Emails = append(item.Emails, newClaim(address, i, conf))
				seenEmails[address] = true
			}
		}
		if valid < strings.Count(line.Text, "@") || (field == "email" && value != "" && valid == 0) {
			item.Warnings = append(item.Warnings, "AMBIGUOUS_EMAIL")
		}
		if strings.Contains(line.Text, "@") && (field == "email" || field == "contact") && line.Confidence < 78 {
			item.Warnings = append(item.Warnings, "AMBIGUOUS_EMAIL")
		}

		if match := requisition.FindStringSubmatch(line.Text); len(match) == 2 && item.Fields["jobId"].Value == "" {
			record(&item, "jobId", match[1], i, line.Confidence, false)
		}
		if field == "salary" && item.Fields["currency"].Value == "" {
			code := strings.ToUpper(currencyPattern.FindString(value))
			switch code {
			case "₹":
				code = "INR"
			case "€":
				code = "EUR"
			case "£":
				code = "GBP"
			}
			if code != "" {
				record(&item, "currency", code, i, line.Confidence, false)
			}
		}
		if field == "contact" && value == "" {
			if number := phoneToken.FindString(line.Text); number != "" {
				record(&item, "contact", number, i, line.Confidence, false)
			}
		}
		for _, link := range urlToken.FindAllString(line.Text, -1) {
			link = strings.TrimRight(link, ".,;)>]")
			if !usableURL(link) {
				item.Warnings = append(item.Warnings, "SUSPICIOUS_APPLICATION_LINK")
			}
			if field == "applicationUrl" || field == "instructions" || strings.Contains(strings.ToLower(line.Text), "apply") {
				record(&item, "applicationUrl", link, i, line.Confidence, false)
			}
		}
		if field == "applicationUrl" && value != "" && len(urlToken.FindAllString(value, 1)) == 0 && len(addresses) == 0 {
			item.Warnings = append(item.Warnings, "SUSPICIOUS_APPLICATION_LINK")
		}
		if feePattern.MatchString(line.Text) {
			item.Warnings = append(item.Warnings, "RECRUITMENT_FEE_REQUEST")
		}
		if financialPattern.MatchString(line.Text) {
			item.Warnings = append(item.Warnings, "FINANCIAL_INFORMATION_REQUEST")
		}
	}
	if len(item.Emails) == 1 && !slices.Contains(item.Warnings, "AMBIGUOUS_EMAIL") {
		if *item.Emails[0].Confidence >= 78 {
			item.Fields["email"] = item.Emails[0]
		} else {
			item.Warnings = append(item.Warnings, "AMBIGUOUS_EMAIL")
		}
	}
	return item
}

func record(item *Opportunity, key, value string, line int, confidence float64, accumulate bool) {
	value = safeText(value, fieldLimits[key])
	if value == "" {
		return
	}
	old, exists := item.Fields[key]
	if !exists {
		item.Fields[key] = newClaim(value, line, confidence)
		return
	}
	if old.Value == value {
		return
	}
	if !accumulate {
		item.Warnings = append(item.Warnings, "CONFLICTING_FIELDS")
		return
	}
	if len(old.Lines) < 24 && len(old.Value)+len(value)+1 <= fieldLimits[key] {
		old.Value += "\n" + value
		old.Lines = append(old.Lines, line)
		confidence = min(*old.Confidence, confidence)
		old.Confidence = &confidence
		item.Fields[key] = old
	}
}

func verify(item Opportunity, now time.Time) Opportunity {
	warnings := []string{}
	for _, w := range item.Warnings {
		if !slices.Contains([]string{"MISSING_COMPANY", "EXPIRED_DEADLINE", "UNKNOWN_DEADLINE", "MULTIPLE_RECIPIENTS"}, w) {
			warnings = append(warnings, w)
		}
	}
	if item.Fields["company"].Value == "" {
		warnings = append(warnings, "MISSING_COMPANY")
	}
	if len(item.Emails) > 1 {
		warnings = append(warnings, "MULTIPLE_RECIPIENTS")
	}
	if value := item.Fields["applicationUrl"].Value; value != "" && !usableURL(value) {
		warnings = append(warnings, "SUSPICIOUS_APPLICATION_LINK")
	}
	if value := item.Fields["deadline"].Value; value != "" {
		if t := deadline(value); t == nil {
			warnings = append(warnings, "UNKNOWN_DEADLINE")
		} else if !t.After(now) {
			warnings = append(warnings, "EXPIRED_DEADLINE")
		}
	}
	slices.Sort(warnings)
	item.Warnings = slices.Compact(warnings)
	return item
}

func edited(item Opportunity, values map[string]*string) (Opportunity, error) {
	if len(values) == 0 || len(values) > len(fieldLimits) {
		return Opportunity{}, invalidFields
	}
	for key, value := range values {
		limit, exists := fieldLimits[key]
		if !exists {
			return Opportunity{}, invalidFields
		}
		if value == nil || strings.TrimSpace(*value) == "" {
			delete(item.Fields, key)
			continue
		}
		if len(*value) > limit || !utf8.ValidString(*value) {
			return Opportunity{}, invalidFields
		}
		clean := safeText(*value, limit)
		if clean == "" || (key == "email" && !validEmail(clean)) || (key == "applicationUrl" && !usableURL(clean)) ||
			(key == "currency" && !currencyCode.MatchString(clean)) {
			return Opportunity{}, invalidFields
		}
		old := item.Fields[key]
		if old.Value == clean {
			continue
		}
		item.Fields[key] = Claim{Value: clean, Lines: old.Lines, Origin: "user"}
	}
	return verify(item, time.Now().UTC()), nil
}

func redacted(value, recruiter string) string {
	if recruiter != "" {
		value = regexp.MustCompile("(?i)"+regexp.QuoteMeta(recruiter)).ReplaceAllString(value, "[contact omitted]")
	}
	value = looseLink.ReplaceAllString(value, "[link omitted]")
	value = emailToken.ReplaceAllString(value, "[contact omitted]")
	// Keep distorted OCR addresses and standalone contact numbers out of catalog text.
	if strings.Contains(value, "@") {
		rows := strings.Split(value, "\n")
		for i, l := range rows {
			if strings.Contains(l, "@") {
				rows[i] = "[contact omitted]"
			}
		}
		value = strings.Join(rows, "\n")
	}
	return phoneToken.ReplaceAllStringFunc(value, func(number string) string {
		if strings.Count(number, "-") >= 2 || strings.HasPrefix(number, "+") || len(strings.Fields(number)) > 1 || len(number) >= 10 {
			return "[contact omitted]"
		}
		return number
	})
}

var numericPay = regexp.MustCompile(`(?:^|[^\w.,])([0-9][0-9,]{2,})(?:\s*[-–]\s*([0-9][0-9,]{2,}))?(?:$|[^\w.,])`)
var yearRange = regexp.MustCompile(`(?i)^([0-9]{1,2})(?:\s*[-–]\s*([0-9]{1,2}))?\+?\s+years?$`)

func catalog(item Opportunity) (jobs.Listing, error) {
	value := func(key string) string { return item.Fields[key].Value }
	company, title, link := value("company"), value("title"), value("applicationUrl")
	recruiter := value("recruiter")
	if company == "" || title == "" || company != redacted(company, recruiter) || title != redacted(title, recruiter) ||
		strings.ContainsAny(company+title, "\n\r") || (link != "" && !usableURL(link)) || (value("email") != "" && !validEmail(value("email"))) {
		return jobs.Listing{}, invalidFields
	}
	j := jobs.Listing{Company: company, Title: title, Location: redacted(value("location"), recruiter),
		Workplace: normalizeMode(value("workMode")), EmploymentType: redacted(value("employmentType"), recruiter), URL: link, Apply: link,
		Expires: deadline(value("deadline")), SalaryCurrency: strings.ToUpper(value("currency"))}
	var description []string
	for _, part := range []struct{ key, label string }{
		{"description", "Job description"}, {"experience", "Experience"}, {"education", "Education"}, {"requiredSkills", "Required skills"},
		{"preferredSkills", "Preferred skills"}, {"salary", "Compensation"},
	} {
		if text := redacted(value(part.key), recruiter); text != "" {
			description = append(description, fmt.Sprintf("%s:\n%s", part.label, text))
		}
	}
	j.Description = strings.Join(description, "\n")
	if m := yearRange.FindStringSubmatch(value("experience")); len(m) == 3 {
		n, _ := strconv.Atoi(m[1])
		if n <= 80 {
			j.ExperienceMin = &n
		}
		if m[2] != "" {
			upper, _ := strconv.Atoi(m[2])
			if upper >= n && upper <= 80 {
				j.ExperienceMax = &upper
			}
		}
	}
	if m := numericPay.FindStringSubmatch(value("salary")); len(m) == 3 && j.SalaryCurrency != "" {
		amount, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		if err == nil && amount <= 1e12 {
			j.SalaryMin = &amount
			if m[2] != "" {
				high, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
				if err == nil && high >= amount && high <= 1e12 {
					j.SalaryMax = &high
				}
			}
		}
	}
	return j, nil
}

func normalizeMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "remote", "work from home", "wfh":
		return "remote"
	case "hybrid":
		return "hybrid"
	case "on-site", "onsite", "on site", "in office":
		return "onsite"
	default:
		return ""
	}
}

func selectedSkills(item Opportunity) []jobs.Skill {
	text := "Required skills:\n" + item.Fields["requiredSkills"].Value + "\nPreferred skills:\n" + item.Fields["preferredSkills"].Value
	return jobs.RecognizedSkills(text)
}
