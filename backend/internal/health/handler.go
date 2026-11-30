package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Check func(context.Context) error

func Router(logger *slog.Logger, postgres, redis Check) *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()
		logger.Info("http request",
			"method", c.Request.Method,
			"route", c.FullPath(),
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}, gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) {
		logger.Error("request handler panicked", "route", c.FullPath())
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "INTERNAL_ERROR"})
	}))

	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"code": "NOT_FOUND"})
	})
	router.GET("/api/v1/health/live", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"status": "live"})
	})
	router.GET("/api/v1/health/ready", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		checks := gin.H{"postgres": "unavailable", "redis": "unavailable"}
		type result struct {
			name string
			err  error
		}
		results := make(chan result, len(checks))
		go func() { results <- result{"postgres", postgres(ctx)} }()
		go func() { results <- result{"redis", redis(ctx)} }()

		for range len(checks) {
			select {
			case check := <-results:
				if check.err == nil {
					checks[check.name] = "up"
				}
			case <-ctx.Done():
			}
		}
		if checks["postgres"] == "up" && checks["redis"] == "up" {
			c.JSON(http.StatusOK, gin.H{"status": "ready", "checks": checks})
			return
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status": "degraded",
			"code":   "DEPENDENCY_UNAVAILABLE",
			"checks": checks,
		})
	})
	return router
}
