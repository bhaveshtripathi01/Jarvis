package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"careerpilot/internal/config"
	"careerpilot/internal/health"
	"careerpilot/internal/jobs"
	"careerpilot/internal/matching"
	"careerpilot/internal/resume"
	"careerpilot/internal/screenshots"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("API stopped", "reason", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	dsn, err := config.DatabaseURL()
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("could not configure database")
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)

	cache := redis.NewClient(&redis.Options{
		Addr:                  config.RedisAddress(),
		ContextTimeoutEnabled: true,
		DialTimeout:           time.Second,
		ReadTimeout:           time.Second,
		WriteTimeout:          time.Second,
		MaxRetries:            -1,
		PoolSize:              8,
	})
	defer cache.Close()

	gin.SetMode(gin.ReleaseMode)
	router := health.Router(logger, func(ctx context.Context) error {
		var installed bool
		err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'vector')").Scan(&installed)
		if err == nil && !installed {
			return errors.New("vector extension missing")
		}
		return err
	}, func(ctx context.Context) error {
		return cache.Ping(ctx).Err()
	})
	resumes, err := resume.New(db)
	if err != nil {
		return errors.New("could not configure private resume storage")
	}
	defer resumes.Close()
	resumes.Register(router)
	jobDiscovery := jobs.New(db)
	jobDiscovery.Register(router)
	matches := matching.New(db)
	matches.Register(router)
	screenshotReview, err := screenshots.New(db, matches)
	if err != nil {
		return err
	}
	defer screenshotReview.Close()
	screenshotReview.Register(router)
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		resumes.Run(workerCtx, logger)
	}()
	jobWorkerDone := make(chan struct{})
	go func() {
		defer close(jobWorkerDone)
		jobDiscovery.Run(workerCtx, logger)
	}()
	matchWorkerDone := make(chan struct{})
	go func() {
		defer close(matchWorkerDone)
		matches.Run(workerCtx, logger)
	}()
	screenshotWorkerDone := make(chan struct{})
	go func() {
		defer close(screenshotWorkerDone)
		screenshotReview.Run(workerCtx, logger)
	}()
	defer func() { stopWorker(); <-workerDone; <-jobWorkerDone; <-matchWorkerDone; <-screenshotWorkerDone }()
	server := &http.Server{
		Addr:              config.HTTPAddress(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("API starting")
		serverErrors <- server.ListenAndServe()
	}()
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return errors.New("HTTP server could not listen")
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return errors.New("HTTP shutdown exceeded its deadline")
		}
		logger.Info("API stopped")
	}
	return nil
}
