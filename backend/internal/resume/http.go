package resume

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Service) Register(router *gin.Engine) {
	g := router.Group("/api/v1/resumes")
	localOnly := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		if c.GetHeader("X-CareerPilot-Local") != "1" || c.GetHeader("Origin") != "" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "LOCAL_ACCESS_REQUIRED"})
			return
		}
		for _, p := range []string{"id", "version"} {
			if value := c.Param(p); value != "" && !idPattern.MatchString(value) {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "INVALID_ID"})
				return
			}
		}
		c.Next()
	}
	g.Use(localOnly)
	g.GET("/limits", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"maxBytes": s.limit}) })
	g.POST("", s.handleUpload)
	g.GET("", s.handleList)
	g.GET("/:id", s.handleVersion)
	g.DELETE("/:id", func(c *gin.Context) {
		if err := s.remove(c.Request.Context(), c.Param("id")); err != nil {
			if errors.Is(err, cleanupPending) {
				c.JSON(http.StatusAccepted, gin.H{"status": "cleanup_pending"})
				return
			}
			httpError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})
	g.GET("/:id/versions", s.handleList)
	g.POST("/:id/versions", s.handleUpload)
	g.GET("/:id/analyze", s.withVersion(s.handleStatus))
	g.POST("/:id/analyze", s.withVersion(s.handleAnalyze))
	v := g.Group("/:id/versions/:version")
	v.GET("", s.handleVersion)
	v.GET("/file", s.withVersion(s.handleDownload))
	v.GET("/preview", s.withVersion(s.handlePreview))
	v.GET("/status", s.withVersion(s.handleStatus))
	v.POST("/analyze", s.withVersion(s.handleAnalyze))
	v.GET("/profile", s.withVersion(s.handleProfile))
	v.PATCH("/profile", s.withVersion(s.handleReview))
	v.GET("/profile/revisions", s.withVersion(s.handleHistory))
	v.GET("/evidence", s.withVersion(func(c *gin.Context, v Version) {
		p, err := s.profile(c.Request.Context(), v.ID)
		if err != nil {
			httpError(c, err)
			return
		}
		evidence := map[int]*Source{}
		for i, claim := range p.Claims {
			if claim.Evidence != nil {
				evidence[i] = claim.Evidence
			}
		}
		c.JSON(http.StatusOK, evidence)
	}))
	v.GET("/privacy-preview", s.withVersion(func(c *gin.Context, v Version) {
		p, err := s.profile(c.Request.Context(), v.ID)
		if err != nil {
			httpError(c, err)
			return
		}
		c.JSON(http.StatusOK, privatePreview(p))
	}))
	router.GET("/api/v1/profile", localOnly, s.withVersion(s.handleProfile))
	router.PATCH("/api/v1/profile", localOnly, s.withVersion(s.handleReview))
}

var tooLarge = errors.New("FILE_TOO_LARGE")

func httpError(c *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "INTERNAL_ERROR"
	var maxBytes *http.MaxBytesError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		status, code = http.StatusNotFound, "NOT_FOUND"
	case errors.Is(err, tooLarge), errors.As(err, &maxBytes):
		status, code = http.StatusRequestEntityTooLarge, tooLarge.Error()
	case errors.Is(err, duplicate), errors.Is(err, busy), errors.Is(err, stale):
		status, code = http.StatusConflict, err.Error()
	case errors.Is(err, unsupported):
		status, code = http.StatusUnsupportedMediaType, err.Error()
	case errors.Is(err, malformed), errors.Is(err, encrypted):
		status, code = http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, invalid):
		status, code = http.StatusBadRequest, err.Error()
	}
	c.JSON(status, gin.H{"code": code})
}

func (s *Service) handleUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, s.limit+(64<<10))
	reader, err := c.Request.MultipartReader()
	if err != nil {
		httpError(c, invalid)
		return
	}
	part, err := reader.NextPart()
	if err != nil {
		var size *http.MaxBytesError
		if !errors.As(err, &size) {
			err = invalid
		}
		httpError(c, err)
		return
	}
	if part.FormName() != "file" || part.FileName() == "" {
		httpError(c, invalid)
		return
	}
	data, err := io.ReadAll(io.LimitReader(part, s.limit+1))
	if err != nil {
		httpError(c, err)
		return
	}
	if int64(len(data)) > s.limit {
		httpError(c, tooLarge)
		return
	}
	declared, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
	name := part.FileName()
	kind, err := documentType(data, name)
	if err != nil {
		httpError(c, err)
		return
	}
	if declared != "" && declared != "application/octet-stream" && declared != kind {
		httpError(c, unsupported)
		return
	}
	if _, err = reader.NextPart(); err != io.EOF {
		var size *http.MaxBytesError
		if !errors.As(err, &size) {
			err = invalid
		}
		httpError(c, err)
		return
	}
	v, err := s.upload(c.Request.Context(), c.Param("id"), name, data)
	if err != nil {
		httpError(c, err)
		return
	}
	c.Header("Location", "/api/v1/resumes/"+v.ResumeID+"/versions/"+v.ID)
	c.JSON(http.StatusCreated, v)
}

func (s *Service) handleList(c *gin.Context) {
	limit, e1 := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, e2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if e1 != nil || e2 != nil || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		httpError(c, invalid)
		return
	}
	if parent := c.Param("id"); parent != "" {
		if _, err := s.version(c.Request.Context(), parent, ""); err != nil {
			httpError(c, err)
			return
		}
	}
	list, err := s.versions(c.Request.Context(), c.Param("id"), limit, offset)
	if err != nil {
		httpError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func (s *Service) withVersion(next func(*gin.Context, Version)) gin.HandlerFunc {
	return func(c *gin.Context) {
		parent, id := c.Param("id"), c.Param("version")
		if parent == "" {
			parent, id = c.Query("resumeId"), c.Query("versionId")
		}
		if !idPattern.MatchString(parent) || (id != "" && !idPattern.MatchString(id)) {
			httpError(c, invalid)
			return
		}
		v, err := s.version(c.Request.Context(), parent, id)
		if err != nil {
			httpError(c, err)
			return
		}
		next(c, v)
	}
}

func (s *Service) handleVersion(c *gin.Context)           { s.withVersion(s.handleStatus)(c) }
func (s *Service) handleStatus(c *gin.Context, v Version) { c.JSON(http.StatusOK, v) }

func (s *Service) handleAnalyze(c *gin.Context, v Version) {
	if v.Status == "failed" {
		updated, err := readVersion(s.db.QueryRowContext(c.Request.Context(),
			"UPDATE resume_versions SET status='pending',error_code='' WHERE id=$1 AND status='failed' RETURNING "+columns, v.ID))
		if errors.Is(err, sql.ErrNoRows) {
			updated, err = s.version(c.Request.Context(), v.ResumeID, v.ID)
		}
		if err != nil {
			httpError(c, err)
			return
		}
		v = updated
	}
	status := http.StatusAccepted
	if v.Status == "ready" {
		status = http.StatusOK
	}
	c.JSON(status, v)
}

func (s *Service) handleDownload(c *gin.Context, v Version) {
	f, err := s.root.Open(v.ID)
	if errors.Is(err, os.ErrNotExist) {
		err = sql.ErrNoRows
	}
	if err != nil {
		httpError(c, err)
		return
	}
	defer f.Close()
	c.Header("Content-Type", v.MIME)
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(v.Filename)}))
	c.Header("Content-Security-Policy", "sandbox")
	http.ServeContent(c.Writer, c.Request, v.Filename, v.Created, f)
}

// Render only the first page of a verified PDF. The response carries pixels,
// never the executable document or its embedded links.
func (s *Service) handlePreview(c *gin.Context, v Version) {
	if v.MIME != "application/pdf" || v.Status != "ready" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": "PREVIEW_UNAVAILABLE"})
		return
	}
	select {
	case previewSlots <- struct{}{}:
		defer func() { <-previewSlots }()
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "PREVIEW_BUSY"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	preview, err := tool(ctx, "pdftoppm", "-png", "-f", "1", "-l", "1", "-singlefile", "-scale-to", "950", filepath.Join(s.dir, v.ID))
	if err != nil || !hasPreviewContent(preview) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": "PREVIEW_UNAVAILABLE"})
		return
	}
	c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'")
	c.Data(http.StatusOK, "image/png", []byte(preview))
}

func hasPreviewContent(raw string) bool {
	raster, err := png.Decode(strings.NewReader(raw))
	if err != nil {
		return false
	}
	bounds := raster.Bounds()
	ink := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := raster.At(x, y).RGBA()
			if a > 60000 && min(r, g, b) < 55000 {
				ink++
				if ink >= 16 {
					return true
				}
			}
		}
	}
	return false
}

var previewSlots = make(chan struct{}, 1)

func (s *Service) handleProfile(c *gin.Context, v Version) {
	p, err := s.profile(c.Request.Context(), v.ID)
	if err != nil {
		httpError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (s *Service) handleReview(c *gin.Context, v Version) {
	if !strings.HasPrefix(c.GetHeader("Content-Type"), "application/json") {
		httpError(c, invalid)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	var review Review
	if err := d.Decode(&review); err != nil {
		httpError(c, invalid)
		return
	}
	if err := d.Decode(new(any)); err != io.EOF {
		httpError(c, invalid)
		return
	}
	p, err := s.review(c.Request.Context(), v.ID, review)
	if err != nil {
		httpError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (s *Service) handleHistory(c *gin.Context, v Version) {
	rows, err := s.db.QueryContext(c.Request.Context(), "SELECT profile FROM resume_profiles WHERE version_id=$1 ORDER BY revision DESC LIMIT 20", v.ID)
	if err != nil {
		httpError(c, err)
		return
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			httpError(c, err)
			return
		}
		out = append(out, raw)
	}
	if err = rows.Err(); err != nil {
		httpError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
