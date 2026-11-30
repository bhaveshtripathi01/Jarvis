package health

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	ginLogger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	up := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("private connection detail") }

	tests := []struct {
		name     string
		path     string
		postgres Check
		redis    Check
		status   int
		body     string
	}{
		{"live despite outages", "/live", down, down, 200, `{"status":"live"}`},
		{"ready", "/ready", up, up, 200, `{"checks":{"postgres":"up","redis":"up"},"status":"ready"}`},
		{"redis unavailable", "/ready", up, down, 503, `{"checks":{"postgres":"up","redis":"unavailable"},"code":"DEPENDENCY_UNAVAILABLE","status":"degraded"}`},
		{"postgres unavailable", "/ready", down, up, 503, `{"checks":{"postgres":"unavailable","redis":"up"},"code":"DEPENDENCY_UNAVAILABLE","status":"degraded"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := Router(ginLogger, tt.postgres, tt.redis)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health"+tt.path, nil))
			if response.Code != tt.status || response.Body.String() != tt.body {
				t.Fatalf("got %d %s, want %d %s", response.Code, response.Body, tt.status, tt.body)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("health response must not be cached")
			}
		})
	}
}
