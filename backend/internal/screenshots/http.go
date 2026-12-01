package screenshots

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Service) Register(router *gin.Engine) {
	g := router.Group("/api/v1/screenshots", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cross-Origin-Resource-Policy", "same-origin")
		if c.GetHeader("X-CareerPilot-Local") != "1" || c.GetHeader("Origin") != "" {
			c.AbortWithStatusJSON(403, gin.H{"code": "LOCAL_ACCESS_REQUIRED"})
			return
		}
		if id := c.Param("id"); id != "" && !idPattern.MatchString(id) {
			c.AbortWithStatusJSON(400, gin.H{"code": "INVALID_ID"})
			return
		}
		c.Next()
	})
	g.POST("", s.handleUpload)
	g.GET("", s.handleList)
	g.GET("/limits", func(c *gin.Context) { c.JSON(200, s.limits) })
	g.GET("/:id", func(c *gin.Context) {
		a, err := s.asset(c.Request.Context(), c.Param("id"))
		respond(c, http.StatusOK, a, err)
	})
	g.GET("/:id/preview", s.handlePreview)
	g.GET("/:id/ocr", s.handleOCR)
	g.GET("/:id/extractions", func(c *gin.Context) {
		if _, err := s.asset(c.Request.Context(), c.Param("id")); err != nil {
			respond(c, 0, nil, err)
			return
		}
		r, err := s.reviews(c.Request.Context(), c.Param("id"))
		respond(c, http.StatusOK, r, err)
	})
	g.PATCH("/:id/opportunities/:opportunity", s.reviewHandler("edit"))
	g.POST("/:id/opportunities/:opportunity/confirm", s.reviewHandler("confirm"))
	g.POST("/:id/opportunities/:opportunity/import", s.reviewHandler("import"))
	g.GET("/:id/opportunities/:opportunity/match", s.handleMatch)
	g.POST("/:id/retry", s.actionHandler(true))
	g.POST("/:id/cancel", s.actionHandler(false))
	g.DELETE("/:id", func(c *gin.Context) {
		if err := s.remove(c.Request.Context(), c.Param("id")); err != nil {
			respond(c, 0, nil, err)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func respond(c *gin.Context, status int, value any, err error) {
	if err == nil {
		c.JSON(status, value)
		return
	}
	code := "INTERNAL_ERROR"
	switch {
	case errors.Is(err, duplicate):
		a, _ := value.(Asset)
		c.JSON(http.StatusConflict, gin.H{"code": err.Error(), "existingId": a.ID})
		return
	case errors.Is(err, fileTooLarge), errors.Is(err, imageTooLarge):
		status, code = http.StatusRequestEntityTooLarge, err.Error()
	case errors.Is(err, unsupported):
		status, code = http.StatusUnsupportedMediaType, err.Error()
	case errors.Is(err, invalid), errors.Is(err, invalidFields), errors.Is(err, invalidImage):
		status, code = http.StatusBadRequest, err.Error()
	case errors.Is(err, conflict), errors.Is(err, stale), errors.Is(err, unconfirmed), errors.Is(err, capped):
		status, code = http.StatusConflict, err.Error()
	case errors.Is(err, sql.ErrNoRows):
		status, code = http.StatusNotFound, "NOT_FOUND"
	case errors.Is(err, busy), errors.Is(err, storage):
		status, code = http.StatusServiceUnavailable, err.Error()
	default:
		status = http.StatusInternalServerError
	}
	c.JSON(status, gin.H{"code": code})
}

func (s *Service) takeSlot() bool {
	select {
	case s.imageSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Service) handleUpload(c *gin.Context) {
	if !s.takeSlot() {
		respond(c, 0, nil, busy)
		return
	}
	defer func() { <-s.imageSlots }()
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, s.limits.MaxBytes+(8<<10))
	reader, err := c.Request.MultipartReader()
	if err != nil {
		respond(c, 0, nil, invalid)
		return
	}
	part, err := reader.NextPart()
	if err != nil {
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			respond(c, 0, nil, fileTooLarge)
		} else {
			respond(c, 0, nil, invalid)
		}
		return
	}
	if part.FormName() != "file" || part.FileName() == "" {
		respond(c, 0, nil, invalid)
		return
	}
	data, err := io.ReadAll(io.LimitReader(part, s.limits.MaxBytes+1))
	if int64(len(data)) > s.limits.MaxBytes {
		respond(c, 0, nil, fileTooLarge)
		return
	}
	if err != nil {
		respond(c, 0, nil, invalidImage)
		return
	}
	next, err := reader.NextPart()
	if next != nil || !errors.Is(err, io.EOF) {
		respond(c, 0, nil, invalid)
		return
	}
	// A single upload is atomic. The UI sends multiple selections in sequence.
	a, err := s.upload(c.Request.Context(), data)
	respond(c, http.StatusCreated, a, err)
}

func (s *Service) handleList(c *gin.Context) {
	limit, e1 := strconv.Atoi(c.DefaultQuery("limit", "30"))
	offset, e2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if e1 != nil || e2 != nil || limit < 1 || limit > 50 || offset < 0 || offset > 10000 {
		respond(c, 0, nil, invalid)
		return
	}
	a, err := s.list(c.Request.Context(), limit, offset)
	respond(c, http.StatusOK, a, err)
}

func (s *Service) handlePreview(c *gin.Context) {
	if !s.takeSlot() {
		respond(c, 0, nil, busy)
		return
	}
	defer func() { <-s.imageSlots }()
	id := c.Param("id")
	if _, err := s.asset(c.Request.Context(), id); err != nil {
		respond(c, 0, nil, err)
		return
	}
	img, err := s.readImage(id)
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	data, err := preview(c.Request.Context(), img)
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Data(http.StatusOK, "image/png", data)
}

func (s *Service) handleOCR(c *gin.Context) {
	var raw string
	var document []byte
	err := s.db.QueryRowContext(c.Request.Context(), "SELECT raw_tsv,document FROM screenshot_ocr WHERE asset_id=$1", c.Param("id")).Scan(&raw, &document)
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	if c.Query("format") == "tsv" {
		c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(raw))
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", document)
}

func reviewInput(c *gin.Context, out any) error {
	ct, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if ct != "application/json" {
		return invalid
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	v := json.NewDecoder(c.Request.Body)
	v.DisallowUnknownFields()
	if v.Decode(out) != nil || v.Decode(new(any)) != io.EOF {
		return invalid
	}
	return nil
}

func (s *Service) reviewHandler(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		number, err := strconv.Atoi(c.Param("opportunity"))
		if err != nil || number < 1 || number > maxOpportunities {
			respond(c, 0, nil, invalid)
			return
		}
		var input struct {
			Revision int                `json:"revision"`
			Fields   map[string]*string `json:"fields,omitempty"`
		}
		if err = reviewInput(c, &input); err != nil || input.Revision < 1 || input.Revision > 100 || (action != "edit" && input.Fields != nil) {
			respond(c, 0, nil, invalid)
			return
		}
		v, err := s.review(c.Request.Context(), c.Param("id"), number, input.Revision, action, input.Fields)
		respond(c, http.StatusOK, v, err)
	}
}

func (s *Service) actionHandler(retry bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := s.changeRun(c.Request.Context(), c.Param("id"), retry); err != nil {
			respond(c, 0, nil, err)
			return
		}
		a, err := s.asset(c.Request.Context(), c.Param("id"))
		respond(c, http.StatusAccepted, a, err)
	}
}

func (s *Service) handleMatch(c *gin.Context) {
	number, err := strconv.Atoi(c.Param("opportunity"))
	if err != nil || number < 1 || number > maxOpportunities {
		respond(c, 0, nil, invalid)
		return
	}
	var job string
	err = s.db.QueryRowContext(c.Request.Context(), `SELECT job_id FROM screenshot_reviews WHERE asset_id=$1 AND opportunity=$2
 AND job_id IS NOT NULL ORDER BY revision DESC LIMIT 1`, c.Param("id"), number).Scan(&job)
	if err != nil {
		respond(c, 0, nil, err)
		return
	}
	match, err := s.matches.CurrentForJob(c.Request.Context(), job)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusAccepted, gin.H{"status": "no_current_match", "jobId": job})
		return
	}
	respond(c, http.StatusOK, gin.H{"status": "ready", "match": match}, err)
}
