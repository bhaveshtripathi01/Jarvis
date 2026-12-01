package jobs

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type browseJob struct {
	Job
	Employment    string `json:"employment"`
	Experience    *int   `json:"experienceYears"`
	Compatibility *int   `json:"compatibility"`
	Saved         bool   `json:"saved"`
}
type browseResult struct {
	Items []browseJob `json:"items"`
	Total int         `json:"total"`
}

var countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)

func (s *Service) browse(c *gin.Context) {
	q, loc := strings.TrimSpace(c.Query("q")), strings.TrimSpace(c.Query("location"))
	state, fresh := c.DefaultQuery("status", "open"), c.Query("freshness")
	discovery := c.Query("discovery")
	provider, work, employment := c.Query("provider"), c.Query("workplace"), c.Query("employment")
	company, country, eligibility, level := strings.TrimSpace(c.Query("company")), strings.ToUpper(strings.TrimSpace(c.Query("country"))), c.Query("eligibility"), c.Query("level")
	experience, exErr := strconv.Atoi(c.DefaultQuery("experience", "-1"))
	score, scoreErr := strconv.Atoi(c.DefaultQuery("minScore", "0"))
	limit, limErr := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, offErr := strconv.Atoi(c.DefaultQuery("offset", "0"))
	saved := c.DefaultQuery("saved", "false")
	job := c.Query("job")
	order := c.DefaultQuery("sort", "relevance")
	if (job != "" && !idPattern.MatchString(job)) || len(q) > 200 || len(loc) > 160 || len(company) > 200 || (country != "" && !countryCodePattern.MatchString(country)) ||
		exErr != nil || experience < -1 || experience > 30 || scoreErr != nil || score < 0 || score > 100 ||
		limErr != nil || limit < 1 || limit > 50 || offErr != nil || offset < 0 || offset > 100000 ||
		!oneOf(state, "open", "closed", "all") || !oneOf(fresh, "", "recent", "week", "unknown") || !oneOf(discovery, "", "recent", "week") ||
		!oneOf(provider, "", "manual", "greenhouse", "lever", "lever-eu", "ashby", "himalayas") || !oneOf(work, "", "remote", "hybrid", "onsite", "unknown") ||
		!oneOf(employment, "", "full-time", "part-time", "contract", "internship", "unknown") || !oneOf(saved, "false", "true") ||
		!oneOf(eligibility, "", "eligible", "unknown", "based") || !oneOf(level, "", "entry", "mid", "senior") ||
		!oneOf(order, "relevance", "newest", "match", "company", "discovered") {
		respond(c, 0, nil, errInvalid)
		return
	}
	result, err := s.browseRows(c.Request.Context(), q, loc, state, fresh, discovery, provider, work, employment, experience, score, saved == "true", order, job, company, country, eligibility, level, limit, offset)
	respond(c, 200, result, err)
}

func oneOf(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

// Filter canonical listing candidates before pagination. Metadata inferred by earlier
// matching is reused when the job revision agrees; explicit listing lines cover jobs
// that have no match. Unavailable metadata stays unknown.
func (s *Service) browseRows(ctx context.Context, q, loc, state, fresh, discovery, provider, work, employment string, experience, score int, saved bool, order, job, company, country, eligibility, level string, limit, offset int) (browseResult, error) {
	out := browseResult{Items: []browseJob{}}
	// The singleton row bound prevents a large cardinality estimate from triggering JIT on browse.
	const selection = `WITH settings AS MATERIALIZED (
    SELECT x.profile_version,x.preference_id,x.config_id,
    (SELECT max(revision) FROM resume_profiles WHERE version_id=x.profile_version) AS profile_revision
    FROM matching_settings x WHERE x.singleton LIMIT 1
 ), selected AS (
 SELECT DISTINCT ON(l.job_id) ` + jobFields + canonicalOpenSQL + ` AS is_open,(s.enabled AND (` + openSQL + `)),l.missing_count,
   COALESCE(NULLIF(l.employment_type,''),f.employment,'') AS employment, COALESCE(l.experience_min_years,f.years), m.score, (sv.job_id IS NOT NULL) AS saved,
   CASE WHEN $1='' THEN 0 ELSE ts_rank(l.search,websearch_to_tsquery('simple',$1)) +
     CASE WHEN position(lower($1) in lower(l.title))>0 THEN 1 ELSE 0 END END AS relevance
 FROM job_listings l JOIN jobs j ON j.id=l.job_id JOIN job_sources s ON s.id=l.source_id
 CROSS JOIN settings x
 LEFT JOIN matching_saved_jobs sv ON sv.job_id=l.job_id
 LEFT JOIN matching_open_jobs o ON o.job_id=l.job_id
 LEFT JOIN matching_results m ON m.job_id=l.job_id AND m.job_revision=o.matching_revision AND m.job_revision=l.matching_revision
  AND m.profile_version=x.profile_version AND m.profile_revision=x.profile_revision
  AND m.preference_id=x.preference_id AND m.config_id=x.config_id AND m.extractor='requirements-v1'
 LEFT JOIN matching_requirements r ON r.job_revision=l.matching_revision AND r.extractor='requirements-v1'
 LEFT JOIN LATERAL (
   SELECT COALESCE(NULLIF(r.document->>'employment',''),
       replace(lower(substring(l.description from '(?im)^(?:employment type|job type|employment):[[:blank:]]*(full[- ]time|part[- ]time|contract|internship)[[:blank:]]*$')),' ','-')) AS employment,
       COALESCE((SELECT (item->>'min')::integer / 12
          FROM jsonb_array_elements(r.document->'items') item
          WHERE item->>'kind'='experience' AND item->>'mode'='mandatory' AND item->>'uncertain' IS NULL
          ORDER BY (item->>'min')::integer DESC LIMIT 1),
          substring(l.description from '(?im)^(?:experience|minimum experience):[[:blank:]]*([0-9]{1,2})(?:[[:blank:]]*[-–][[:blank:]]*[0-9]{1,2})?[+]?[[:blank:]]+years?')::integer) AS years
 ) f ON true
 WHERE ` + visibleSQL + ` AND ($1='' OR l.search @@ websearch_to_tsquery('simple',$1))
 AND ($2='' OR position(lower($2) in lower(l.location))>0)
 AND ($3<>'recent' OR l.posted_at BETWEEN now()-interval '24 hours' AND now())
 AND ($3<>'week' OR l.posted_at BETWEEN now()-interval '7 days' AND now())
 AND ($3<>'unknown' OR l.posted_at IS NULL OR l.posted_at>now())
 AND ($4='' OR ($4='recent' AND j.first_seen_at>=now()-interval '24 hours') OR ($4='week' AND j.first_seen_at>=now()-interval '7 days'))
 AND ($5<>'open' OR (` + openSQL + `))
 AND ($5<>'closed' OR NOT (` + canonicalOpenSQL + `))
 AND ($6='' OR s.provider=$6)
 AND ($7='' OR l.workplace=CASE WHEN $7='unknown' THEN '' ELSE $7 END)
 AND ($8='' OR COALESCE(NULLIF(l.employment_type,''),f.employment,'')=CASE WHEN $8='unknown' THEN '' ELSE $8 END)
 AND ($9::int < 0 OR COALESCE(l.experience_min_years,f.years) <= $9)
 AND ($10::int=0 OR m.score >= $10)
 AND (NOT $11 OR sv.job_id IS NOT NULL)
 AND ($12='' OR l.job_id=NULLIF($12,'')::uuid)
 AND ($13='' OR position(lower($13) in lower(l.company))>0)
 AND ($14='' OR l.location_country=$14 OR l.eligible_countries @> ARRAY[$14]::text[] OR
      ($14='IN' AND l.eligibility_scope='worldwide' AND l.workplace='remote' AND
       (cardinality(l.timezone_restrictions)=0 OR l.timezone_restrictions @> ARRAY[5.5]::numeric[])))
 AND ($15<>'eligible' OR (l.workplace='remote' AND
      (l.eligible_countries @> ARRAY['IN']::text[] OR l.eligibility_scope='worldwide') AND
      (cardinality(l.timezone_restrictions)=0 OR l.timezone_restrictions @> ARRAY[5.5]::numeric[])))
 AND ($15<>'based' OR (l.location_country='IN' AND l.workplace<>'remote'))
 AND ($15<>'unknown' OR (l.eligibility_scope='unknown' AND l.location_country<>'IN'))
 AND ($16<>'entry' OR lower(l.seniority) ~ '(entry|junior|graduate|associate|intern|fresher)' OR
     lower(l.title) ~ '^(junior|graduate|entry.level|associate)[ -].*(engineer|developer)|^(software engineer|developer) (i|1)$|engineering intern' OR
     COALESCE(l.experience_min_years,f.years)<=2)
 AND ($16<>'mid' OR lower(l.seniority) ~ '(mid|intermediate)' OR (COALESCE(l.experience_min_years,f.years)>2 AND COALESCE(l.experience_min_years,f.years)<=5))
 AND ($16<>'senior' OR lower(l.seniority) ~ '(senior|staff|principal|lead)' OR COALESCE(l.experience_min_years,f.years)>=5)
 ORDER BY l.job_id,(` + openSQL + `) DESC, (m.score IS NOT NULL) DESC,
    (s.provider<>'manual' AND s.enabled AND l.missing_count=0) DESC,l.posted_at DESC NULLS LAST,l.last_seen_at DESC,l.source_id,l.source_key
 ) `
	sort := "relevance DESC,posted_at DESC NULLS LAST,first_seen_at DESC,id DESC"
	switch order {
	case "newest":
		sort = "posted_at DESC NULLS LAST,first_seen_at DESC,id DESC"
	case "match":
		sort = "score DESC NULLS LAST,posted_at DESC NULLS LAST,first_seen_at DESC,id DESC"
	case "company":
		sort = "lower(company),lower(title),id"
	case "discovered":
		sort = "first_seen_at DESC,id DESC"
	}
	args := []any{q, loc, fresh, discovery, state, provider, work, employment, experience, score, saved, job, company, country, eligibility, level}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, selection+"SELECT *,count(*) OVER() FROM selected ORDER BY "+sort+" LIMIT $17 OFFSET $18", append(args, limit, offset)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item browseJob
		var relevance float32
		item.Job, err = scanJob(rows, &item.Employment, &item.Experience, &item.Compatibility, &item.Saved, &relevance, &out.Total)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows.Close()
	if len(out.Items) == 0 && offset > 0 {
		if err = tx.QueryRowContext(ctx, selection+"SELECT count(*) FROM selected", args...).Scan(&out.Total); err != nil {
			return out, err
		}
	}
	return out, tx.Commit()
}
