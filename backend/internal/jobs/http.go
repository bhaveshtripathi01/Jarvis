package jobs

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func (s *Service) Register(r *gin.Engine) {
	g := r.Group("/api/v1/jobs", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		if c.GetHeader("X-CareerPilot-Local") != "1" || c.GetHeader("Origin") != "" {
			c.AbortWithStatusJSON(403, gin.H{"code": "LOCAL_ACCESS_REQUIRED"})
			return
		}
		if value := c.Param("id"); value != "" && !idPattern.MatchString(value) {
			c.AbortWithStatusJSON(400, gin.H{"code": "INVALID_ID"})
			return
		}
		c.Next()
	})
	g.GET("", s.handleList)
	g.GET("/browse", s.browse)
	g.GET("/:id", func(c *gin.Context) {
		value, err := s.provenance(c.Request.Context(), c.Param("id"))
		respond(c, 200, value, err)
	})
	g.GET("/sources", func(c *gin.Context) { value, err := s.sources(c.Request.Context()); respond(c, 200, value, err) })
	g.PUT("/sources", s.handleSource)
	g.GET("/sources/:id/runs", func(c *gin.Context) {
		value, err := s.runs(c.Request.Context(), c.Param("id"))
		respond(c, 200, value, err)
	})
	g.POST("/discover", s.handleDiscover)
	g.POST("/imports", s.handleImport)
}

func respond(c *gin.Context, status int, value any, err error) {
	if err == nil {
		c.JSON(status, value)
		return
	}
	code := "INTERNAL_ERROR"
	status = 500
	switch {
	case errors.Is(err, sql.ErrNoRows):
		status, code = 404, "NOT_FOUND"
	case errors.Is(err, errInvalid):
		status, code = 400, err.Error()
	case err.Error() == "SOURCE_DISABLED" || err.Error() == "SOURCE_LIMIT":
		status, code = 409, err.Error()
	}
	c.JSON(status, gin.H{"code": code})
}

func decode(c *gin.Context, out any) error {
	if len(c.GetHeader("Content-Type")) == 0 || !strings.HasPrefix(c.GetHeader("Content-Type"), "application/json") {
		return errInvalid
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 100<<10)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return errInvalid
	}
	return nil
}
func (s *Service) handleSource(c *gin.Context) {
	var in struct {
		Provider, Company, Board string
		Enabled                  bool
		Interval                 int `json:"intervalMinutes"`
	}
	if err := decode(c, &in); err != nil {
		respond(c, 0, nil, err)
		return
	}
	if in.Interval == 0 {
		in.Interval = 30
	}
	source, err := s.saveSource(c.Request.Context(), Source{Provider: in.Provider, Board: strings.TrimSpace(in.Board), Company: in.Company, Enabled: in.Enabled, Interval: in.Interval})
	respond(c, 200, source, err)
}
func (s *Service) handleDiscover(c *gin.Context) {
	var in struct {
		SourceID string `json:"sourceId"`
	}
	if decode(c, &in) != nil || !idPattern.MatchString(in.SourceID) {
		respond(c, 0, nil, errInvalid)
		return
	}
	run, err := s.enqueue(c.Request.Context(), in.SourceID)
	respond(c, 202, run, err)
}
func (s *Service) handleImport(c *gin.Context) {
	var in struct {
		Company, Title, Location, Workplace, Description, SourceURL, ApplyURL, PostedAt, ExpiresAt string
	}
	if decode(c, &in) != nil || len(in.Description) > 64<<10 {
		respond(c, 0, nil, errInvalid)
		return
	}
	posted, a := parseDate(in.PostedAt)
	expires, b := parseDate(in.ExpiresAt)
	if a != nil || b != nil || (posted != nil && posted.After(time.Now())) {
		respond(c, 0, nil, errInvalid)
		return
	}
	id, err := s.importJob(c.Request.Context(), Listing{Company: in.Company, Title: in.Title, Location: in.Location, Workplace: in.Workplace,
		Description: in.Description, URL: in.SourceURL, Apply: in.ApplyURL, Posted: posted, Expires: expires})
	respond(c, 200, gin.H{"id": id}, err)
}
func (s *Service) handleList(c *gin.Context) {
	limit, e1 := strconv.Atoi(c.DefaultQuery("limit", "25"))
	offset, e2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	q := strings.TrimSpace(c.Query("q"))
	status, freshness := c.DefaultQuery("status", "open"), c.Query("freshness")
	if e1 != nil || e2 != nil || limit < 1 || limit > 100 || offset < 0 || offset > 100000 || len(q) > 200 ||
		(status != "open" && status != "closed" && status != "all") || (freshness != "" && freshness != "recent" && freshness != "unknown") {
		respond(c, 0, nil, errInvalid)
		return
	}
	jobs, err := s.list(c.Request.Context(), q, status, freshness, limit, offset)
	respond(c, 200, jobs, err)
}
