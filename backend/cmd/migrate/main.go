package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"careerpilot/internal/config"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, time.Minute)
	defer cancel()

	if !migrate(ctx, logger) {
		os.Exit(1)
	}
}

func migrate(ctx context.Context, logger *slog.Logger) bool {
	dsn, err := config.DatabaseURL()
	if err != nil {
		logger.Error("invalid database configuration", "reason", err.Error())
		return false
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		logger.Error("could not configure migration database")
		return false
	}
	defer db.Close()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		logger.Error("could not configure migration lock")
		return false
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("migrations"), goose.WithSessionLocker(locker))
	if err != nil {
		logger.Error("could not initialize migrations")
		return false
	}
	applied, err := provider.Up(ctx)
	if err != nil {
		logger.Error("migration failed", "error_type", fmt.Sprintf("%T", err))
		return false
	}
	logger.Info("migrations complete", "applied", len(applied))
	return true
}
