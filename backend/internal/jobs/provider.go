package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maxBody = 12 << 20
const maxSnapshot = 32 << 20
const maxJobs = 2000

var boardPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}$`)
var errInvalid = errors.New("INVALID_REQUEST")
var errFormat = errors.New("PROVIDER_FORMAT")
var errNetwork = errors.New("PROVIDER_UNREACHABLE")

type Source struct {
	ID       string    `json:"id"`
	Provider string    `json:"provider"`
	Board    string    `json:"board"`
	Company  string    `json:"company"`
	Enabled  bool      `json:"enabled"`
	Interval int       `json:"intervalMinutes"`
	Next     time.Time `json:"nextSyncAt"`
	Latest   *Run      `json:"latestRun,omitempty"`
}

type Listing struct {
	Key         string     `json:"-"`
	Company     string     `json:"company"`
	Title       string     `json:"title"`
	Location    string     `json:"location"`
	Workplace   string     `json:"workplace"`
	Description string     `json:"description"`
	URL         string     `json:"sourceUrl"`
	Apply       string     `json:"applyUrl"`
	Posted      *time.Time `json:"postedAt"`
	Updated     *time.Time `json:"updatedAt"`
	Expires     *time.Time `json:"expiresAt"`
	Canonical   string     `json:"-"`
	Fingerprint string     `json:"-"`
	Skills      []Skill    `json:"skills"`
}

type Provider struct{ client *http.Client }
type upstreamError struct {
	status int
	retry  time.Duration
}

func (e upstreamError) Error() string {
	if e.status == 429 {
		return "PROVIDER_RATE_LIMITED"
	}
	if e.status == 404 {
		return "BOARD_NOT_FOUND"
	}
	return "PROVIDER_HTTP_ERROR"
}

func NewProvider() *Provider {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DialContext = publicDial
	t.ResponseHeaderTimeout = 8 * time.Second
	t.MaxResponseHeaderBytes = 64 << 10
	return &Provider{&http.Client{Transport: t, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

var reserved = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("2002::/16"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errNetwork
	}
	switch host {
	case "boards-api.greenhouse.io", "api.lever.co", "api.eu.lever.co", "api.ashbyhq.com":
	default:
		return nil, errNetwork
	}
	if port != "443" {
		return nil, errNetwork
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, errNetwork
	}
	dial := net.Dialer{Timeout: 3 * time.Second}
	for _, ip := range ips {
		if !publicIP(ip) {
			continue
		}
		conn, err := dial.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errNetwork
}

func endpoint(provider, board string) (string, error) {
	if !boardPattern.MatchString(board) {
		return "", errInvalid
	}
	switch provider {
	case "greenhouse":
		return "https://boards-api.greenhouse.io/v1/boards/" + board + "/jobs?content=true", nil
	case "lever", "lever-eu":
		host := "api.lever.co"
		if provider == "lever-eu" {
			host = "api.eu.lever.co"
		}
		return "https://" + host + "/v0/postings/" + board + "?mode=json", nil
	case "ashby":
		return "https://api.ashbyhq.com/posting-api/job-board/" + board, nil
	default:
		return "", errInvalid
	}
}

func retryAfter(raw string, now time.Time) time.Duration {
	if seconds, e := strconv.ParseInt(strings.TrimSpace(raw), 10, 32); e == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, e := http.ParseTime(raw); e == nil && when.After(now) {
		return when.Sub(now)
	}
	return 0
}

func (p *Provider) get(ctx context.Context, endpoint string, budget *int, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return errInvalid
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "CareerPilotAI/0.4 (local job board reader)")
	response, err := p.client.Do(req)
	if err != nil {
		return errNetwork
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return upstreamError{response.StatusCode, retryAfter(response.Header.Get("Retry-After"), time.Now())}
	}
	limit := min(maxBody, *budget)
	data, err := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
	if err != nil {
		return errNetwork
	}
	if len(data) > limit || json.Unmarshal(data, out) != nil {
		return errFormat
	}
	*budget -= len(data)
	return nil
}

func stamp(value string) *time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}
	timeUTC := t.UTC()
	return &timeUTC
}

func (p *Provider) Fetch(ctx context.Context, s Source) ([]Listing, error) {
	u, err := endpoint(s.Provider, s.Board)
	if err != nil {
		return nil, err
	}
	budget := maxSnapshot
	var listings []Listing
	switch s.Provider {
	case "greenhouse":
		var feed struct {
			Jobs []struct {
				ID             int64
				Title, Content string
				Location       struct{ Name string }
				URL            string `json:"absolute_url"`
				Updated        string `json:"updated_at"`
			}
			Meta *struct{ Total int }
		}
		if err = p.get(ctx, u, &budget, &feed); err != nil {
			return nil, err
		}
		if feed.Jobs == nil || feed.Meta == nil || feed.Meta.Total != len(feed.Jobs) || len(feed.Jobs) > maxJobs {
			return nil, errFormat
		}
		for _, j := range feed.Jobs {
			if j.ID <= 0 {
				return nil, errFormat
			}
			listings = append(listings, Listing{Key: strconv.FormatInt(j.ID, 10), Title: j.Title, Location: j.Location.Name, Description: htmlText(j.Content), URL: j.URL, Apply: j.URL, Updated: stamp(j.Updated)})
		}
	case "lever", "lever-eu":
		const pageSize = 100
		complete := false
		for skip := 0; skip <= maxJobs; skip += pageSize {
			if skip > 0 {
				timer := time.NewTimer(250 * time.Millisecond)
				select {
				case <-ctx.Done():
					timer.Stop()
					return nil, errNetwork
				case <-timer.C:
				}
			}
			var feed []struct {
				ID, Text, HostedURL, ApplyURL, DescriptionPlain, Description, AdditionalPlain, WorkplaceType string
				Categories                                                                                   struct {
					Location     string
					AllLocations []string
				}
				Lists []struct{ Text, Content string }
			}
			if err = p.get(ctx, fmt.Sprintf("%s&limit=%d&skip=%d", u, pageSize, skip), &budget, &feed); err != nil {
				return nil, err
			}
			if feed == nil || len(feed) > pageSize || len(listings)+len(feed) > maxJobs {
				return nil, errFormat
			}
			for _, j := range feed {
				desc := j.DescriptionPlain
				if desc == "" {
					desc = htmlText(j.Description)
				}
				for _, list := range j.Lists {
					desc += "\n" + list.Text + "\n" + htmlText(list.Content)
				}
				location := j.Categories.Location
				if len(j.Categories.AllLocations) > 0 {
					location = strings.Join(j.Categories.AllLocations, "; ")
				}
				listings = append(listings, Listing{Key: j.ID, Title: j.Text, URL: j.HostedURL, Apply: j.ApplyURL, Description: desc + "\n" + j.AdditionalPlain, Location: location, Workplace: j.WorkplaceType})
			}
			if len(feed) < pageSize {
				complete = true
				break
			}
		}
		if !complete {
			return nil, errFormat
		}
	case "ashby":
		var feed struct {
			Jobs []struct {
				ID, Title, Location, WorkplaceType, DescriptionPlain, DescriptionHTML, JobURL, ApplyURL, PublishedAt string
				IsListed                                                                                             *bool
				SecondaryLocations                                                                                   []struct{ Location string }
			}
		}
		if err = p.get(ctx, u, &budget, &feed); err != nil {
			return nil, err
		}
		if feed.Jobs == nil || len(feed.Jobs) > maxJobs {
			return nil, errFormat
		}
		for _, j := range feed.Jobs {
			if j.IsListed != nil && !*j.IsListed {
				continue
			}
			id := j.ID
			if id == "" {
				id = canonicalURL(j.JobURL)
			}
			desc := j.DescriptionPlain
			if desc == "" {
				desc = htmlText(j.DescriptionHTML)
			}
			locations := []string{j.Location}
			for _, other := range j.SecondaryLocations {
				if other.Location != "" && other.Location != j.Location {
					locations = append(locations, other.Location)
				}
			}
			listings = append(listings, Listing{Key: id, Title: j.Title, Location: strings.Join(locations, "; "), Workplace: j.WorkplaceType, Description: desc, URL: j.JobURL, Apply: j.ApplyURL, Posted: stamp(j.PublishedAt)})
		}
	}
	seen := map[string]bool{}
	for i := range listings {
		j := &listings[i]
		j.Company = s.Company
		if j.Key == "" || len(j.Key) > 512 || seen[j.Key] || normalize(j) != nil {
			return nil, errFormat
		}
		seen[j.Key] = true
	}
	return listings, nil
}

func canonicalURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.ContainsAny(raw, "\\\r\n\t") || len(raw) > 2048 {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if u.Port() != "" && u.Port() != "443" {
		return ""
	}
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return ""
	}
	if ip, e := netip.ParseAddr(host); e == nil && !publicIP(ip) {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	q := u.Query()
	for key := range q {
		switch strings.ToLower(key) {
		case "gh_src", "lever-source", "source", "ref", "fbclid", "gclid":
			q.Del(key)
		}
		if strings.HasPrefix(strings.ToLower(key), "utm_") {
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode()
	if u.Path == "" {
		u.Path = "/"
	}
	canonical := u.String()
	if len(canonical) > 2048 {
		return ""
	}
	return canonical
}
