package ai

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultModel          = "gemini-3.5-flash-lite"
	DefaultEmbeddingModel = "gemini-embedding-2"
)

type Options struct {
	Timeout           time.Duration
	MaxRetries        int
	MaxConcurrent     int
	RequestsPerMinute int
	RequestsPerDay    int
}

type Config struct {
	Model               string
	EmbeddingModel      string
	EmbeddingDimensions int
	Options             Options
}

func LoadConfig() (Config, error) {
	switch strings.TrimSpace(os.Getenv("AI_PROVIDER")) {
	case "", "disabled":
		return Config{}, ErrDisabled
	case "gemini":
	default:
		return Config{}, errors.New("AI_PROVIDER must be disabled or gemini")
	}
	if os.Getenv("AI_FREE_TIER_CONFIRMED") != "1" {
		return Config{}, errors.New("confirm an eligible Gemini project without billing using AI_FREE_TIER_CONFIRMED=1")
	}
	if strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) == "" {
		return Config{}, errors.New("set GEMINI_API_KEY locally as described in docs/AI.md")
	}
	cfg := Config{
		Model:          envOr("GEMINI_MODEL", DefaultModel),
		EmbeddingModel: envOr("GEMINI_EMBEDDING_MODEL", DefaultEmbeddingModel),
	}
	cfg.Options.Timeout = 30 * time.Second
	if raw := os.Getenv("AI_REQUEST_TIMEOUT"); raw != "" {
		duration, err := time.ParseDuration(raw)
		if err != nil || duration < time.Second || duration > 2*time.Minute {
			return Config{}, errors.New("AI_REQUEST_TIMEOUT must be between 1s and 2m")
		}
		cfg.Options.Timeout = duration
	}
	settings := []struct {
		name               string
		fallback, min, max int
		target             *int
	}{
		{"AI_MAX_RETRIES", 2, 0, 4, &cfg.Options.MaxRetries},
		{"AI_MAX_CONCURRENT_REQUESTS", 2, 1, 8, &cfg.Options.MaxConcurrent},
		{"AI_REQUESTS_PER_MINUTE", 6, 1, 120, &cfg.Options.RequestsPerMinute},
		{"AI_REQUESTS_PER_DAY", 20, 1, 1000, &cfg.Options.RequestsPerDay},
		{"GEMINI_EMBEDDING_DIMENSIONS", 768, 128, 3072, &cfg.EmbeddingDimensions},
	}
	for _, setting := range settings {
		value, err := strconv.Atoi(envOr(setting.name, strconv.Itoa(setting.fallback)))
		if err != nil || value < setting.min || value > setting.max {
			return Config{}, errors.New(setting.name + " is outside the supported range")
		}
		*setting.target = value
	}
	return cfg, nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
