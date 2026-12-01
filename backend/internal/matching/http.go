package matching

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Service) Register(router *gin.Engine) {
	local := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		if c.GetHeader("X-CareerPilot-Local") != "1" || c.GetHeader("Origin") != "" {
			c.AbortWithStatusJSON(403, gin.H{"code": "LOCAL_ACCESS_REQUIRED"})
			return
		}
		if id := c.Param("id"); id != "" && !uuidPattern.MatchString(id) {
			c.AbortWithStatusJSON(400, gin.H{"code": "INVALID_ID"})
			return
		}
		c.Next()
	}
	g := router.Group("/api/v1/matching", local)
	g.GET("/preferences", s.getSettings)
	g.PUT("/preferences", s.putSettings)
	g.GET("/summary", func(c *gin.Context) {
		var strong, saved int
		err := s.db.QueryRowContext(c.Request.Context(), "SELECT (SELECT count(*) "+currentResults+" AND m.score>=80),(SELECT count(*) FROM matching_saved_jobs)", extractorVersion, algorithm).Scan(&strong, &saved)
		respond(c, 200, gin.H{"strong": strong, "saved": saved}, err)
	})
	g.GET("/recommendations", s.listRanked)
	g.GET("/compare", s.compare)
	g.GET("/matches/:id", s.detail)
	g.GET("/matches/:id/gaps", s.gaps)
	g.PUT("/matches/:id/saved", s.save)
	g.POST("/runs", func(c *gin.Context) { v, err := s.plan(c.Request.Context(), true); respond(c, 202, v, err) })
	g.GET("/runs", s.runStatus)
	g.GET("/runs/:id", s.runStatus)
	g.POST("/runs/:id/cancel", func(c *gin.Context) {
		err := s.cancel(c.Request.Context(), c.Param("id"))
		respond(c, 200, gin.H{"status": "canceled"}, err)
	})
	router.GET("/api/v1/preferences", local, s.getSettings)
	router.PUT("/api/v1/preferences", local, s.putSettings)
	router.GET("/api/v1/jobs/:id/match", local, s.detail)
}

func respond(c *gin.Context, status int, v any, err error) {
	if err == nil {
		c.JSON(status, v)
		return
	}
	status = 500
	code := "INTERNAL_ERROR"
	switch {
	case errors.Is(err, errInvalid):
		status, code = 400, err.Error()
	case errors.Is(err, errNoProfile):
		status, code = 409, err.Error()
	case errors.Is(err, sql.ErrNoRows):
		status, code = 404, "NOT_FOUND"
	}
	c.JSON(status, gin.H{"code": code})
}

func requestJSON(c *gin.Context, out any) error {
	content, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if content != "application/json" {
		return errInvalid
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 48<<10)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return errInvalid
	}
	return nil
}

func (s *Service) getSettings(c *gin.Context) {
	v, err := s.settings(c.Request.Context())
	respond(c, 200, v, err)
}
func (s *Service) putSettings(c *gin.Context) {
	var in settingsInput
	if err := requestJSON(c, &in); err != nil {
		respond(c, 0, nil, err)
		return
	}
	v, err := s.update(c.Request.Context(), in)
	respond(c, 200, v, err)
}

func (s *Service) listRanked(c *gin.Context) {
	limit, e1 := strconv.Atoi(c.DefaultQuery("limit", "15"))
	offset, e2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	minimum, e3 := strconv.Atoi(c.DefaultQuery("minScore", "0"))
	confidence, e4 := strconv.Atoi(c.DefaultQuery("confidence", "0"))
	e := c.Query("eligibility")
	rawSaved := c.DefaultQuery("saved", "false")
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || limit < 1 || limit > 50 || offset < 0 || offset > 100000 ||
		minimum < 0 || minimum > 100 || confidence < 0 || confidence > 100 ||
		!slices.Contains([]string{"", "eligible", "potentially_eligible", "confirmed_mismatch", "insufficient_information"}, e) ||
		(rawSaved != "true" && rawSaved != "false") {
		respond(c, 0, nil, errInvalid)
		return
	}
	v, err := s.ranked(c.Request.Context(), filters{eligibility: e, confidence: confidence, minScore: minimum, limit: limit, offset: offset, saved: rawSaved == "true", summary: true})
	respond(c, 200, v, err)
}

func (s *Service) one(c *gin.Context) (Ranked, error) {
	return s.CurrentForJob(c.Request.Context(), c.Param("id"))
}

// CurrentForJob returns only a match for the current job, profile and preferences.
func (s *Service) CurrentForJob(ctx context.Context, id string) (Ranked, error) {
	v, err := s.ranked(ctx, filters{ids: []string{id}, limit: 1})
	if err != nil {
		return Ranked{}, err
	}
	if len(v) == 0 {
		return Ranked{}, sql.ErrNoRows
	}
	return v[0], nil
}
func (s *Service) detail(c *gin.Context) { v, err := s.one(c); respond(c, 200, v, err) }
func (s *Service) gaps(c *gin.Context) {
	match, err := s.one(c)
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	gaps := []Finding{}
	for _, f := range match.Result.Findings {
		if f.State != "matched" && (f.Requirement.Mode == "mandatory" || f.Requirement.Mode == "preferred" || f.Requirement.Mode == "strict") {
			gaps = append(gaps, f)
		}
	}
	respond(c, 200, gaps, nil)
}

func (s *Service) compare(c *gin.Context) {
	ids := strings.Split(c.Query("ids"), ",")
	if len(ids) < 2 || len(ids) > 3 {
		respond(c, 0, nil, errInvalid)
		return
	}
	for i, id := range ids {
		if !uuidPattern.MatchString(id) || slices.Contains(ids[:i], id) {
			respond(c, 0, nil, errInvalid)
			return
		}
	}
	values, err := s.ranked(c.Request.Context(), filters{ids: ids, limit: 3})
	if err == nil && len(values) != len(ids) {
		err = sql.ErrNoRows
	}
	respond(c, 200, values, err)
}

func (s *Service) save(c *gin.Context) {
	var in struct {
		Saved *bool `json:"saved"`
	}
	if requestJSON(c, &in) != nil || in.Saved == nil {
		respond(c, 0, nil, errInvalid)
		return
	}
	err := s.saveJob(c.Request.Context(), c.Param("id"), *in.Saved)
	respond(c, 200, in, err)
}

func (s *Service) runStatus(c *gin.Context) {
	id := c.Param("id")
	v, err := s.runs(c.Request.Context(), id)
	if id != "" && err == nil {
		if len(v) == 0 {
			err = sql.ErrNoRows
		} else {
			respond(c, 200, v[0], nil)
			return
		}
	}
	respond(c, 200, v, err)
}
