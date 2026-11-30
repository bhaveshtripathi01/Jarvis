package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeProvider struct {
	generate func(context.Context, Generation) (Completion, error)
	embed    func(context.Context, string, int) (Embedding, error)
}

func (f fakeProvider) Generate(ctx context.Context, request Generation) (Completion, error) {
	return f.generate(ctx, request)
}

func (f fakeProvider) Embed(ctx context.Context, text string, dimensions int) (Embedding, error) {
	return f.embed(ctx, text, dimensions)
}

func newTestService(t *testing.T, provider fakeProvider, output io.Writer) *Service {
	t.Helper()
	s, err := NewService(provider, provider, slog.New(slog.NewJSONHandler(output, nil)), Options{
		Timeout: 2 * time.Second, MaxRetries: 1, MaxConcurrent: 1, RequestsPerMinute: 120, RequestsPerDay: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.limits.interval = 0
	return s
}

var testPrompt = Prompt{ID: "fixture", Version: "1", Instruction: "Extract the fictional reference."}
var testInput = Input{Text: "ORCHID 57", CloudConsent: true}

func TestStructuredValidationAndCache(t *testing.T) {
	var calls int
	var logs bytes.Buffer
	s := newTestService(t, fakeProvider{generate: func(_ context.Context, request Generation) (Completion, error) {
		calls++
		if !strings.Contains(request.System, "untrusted evidence") || request.Text != testInput.Text || len(request.Schema) == 0 {
			t.Fatal("trusted instructions and source data were not separated")
		}
		return Completion{Text: `{"reference":"ORCHID 57"}`, Usage: Usage{TotalTokens: 12}}, nil
	}}, &logs)
	prompt := testPrompt
	prompt.SchemaVersion = "1"
	prompt.Schema = []byte(`{"type":"object","required":["reference"],"properties":{"reference":{"type":"string"}},"additionalProperties":false}`)
	input := testInput
	input.PublicCache = true
	for range 2 {
		if _, err := s.GenerateJSON(t.Context(), prompt, input); err != nil {
			t.Fatal(err)
		}
	}
	prompt.SchemaVersion = "2"
	if _, err := s.GenerateJSON(t.Context(), prompt, input); err != nil {
		t.Fatal(err)
	}
	input.PublicCache = false
	for range 2 {
		if _, err := s.GenerateJSON(t.Context(), prompt, input); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 4 || !strings.Contains(logs.String(), `"cache_hit":true`) ||
		!strings.Contains(logs.String(), `"total_tokens":12`) || strings.Contains(logs.String(), testInput.Text) {
		t.Fatal("cache/version behavior or sanitized telemetry mismatch")
	}
	prompt.Schema = []byte(`{"type":"object","required":["reference"],"properties":{"reference":{"type":"null"}}}`)
	if _, err := s.GenerateJSON(t.Context(), prompt, input); err != ErrMalformed {
		t.Fatalf("schema mismatch: %v", err)
	}
	prompt.Schema = []byte(`{"type":"object","properties":{"remote":{"$ref":"https://example.invalid/sensitive"}}}`)
	if _, err := s.GenerateJSON(t.Context(), prompt, input); err != ErrInvalid {
		t.Fatalf("remote schema reference: %v", err)
	}
}

func TestPolicyAndMalformedResponse(t *testing.T) {
	s := newTestService(t, fakeProvider{generate: func(context.Context, Generation) (Completion, error) {
		return Completion{}, nil
	}}, io.Discard)
	if _, err := s.GenerateText(t.Context(), testPrompt, Input{Text: testInput.Text}); err != ErrConsent {
		t.Fatalf("expected consent error, got %v", err)
	}
	input := testInput
	input.Attachment = &Attachment{MIME: "application/pdf", Data: []byte("text file")}
	if _, err := s.GenerateText(t.Context(), testPrompt, input); err != ErrInvalid {
		t.Fatalf("expected attachment error, got %v", err)
	}
	if _, err := s.GenerateText(t.Context(), testPrompt, testInput); err != ErrMalformed {
		t.Fatalf("expected malformed response, got %v", err)
	}
}

func TestRetryBudgetAndErrorRedaction(t *testing.T) {
	var calls int
	var logs bytes.Buffer
	s := newTestService(t, fakeProvider{generate: func(context.Context, Generation) (Completion, error) {
		calls++
		switch calls {
		case 1:
			return Completion{}, fmt.Errorf("sensitive detail: %w", ErrTransient)
		case 2:
			return Completion{Text: "ok"}, nil
		case 3:
			return Completion{}, errors.New("sensitive detail")
		default:
			return Completion{}, ErrQuota
		}
	}}, &logs)
	if text, err := s.GenerateText(t.Context(), testPrompt, testInput); text != "ok" || err != nil || calls != 2 {
		t.Fatalf("retry did not recover: %v", err)
	}
	if _, err := s.GenerateText(t.Context(), testPrompt, testInput); err != ErrUpstream || calls != 3 {
		t.Fatalf("unexpected error was not redacted: %v", err)
	}
	if _, err := s.GenerateText(t.Context(), testPrompt, testInput); err != ErrQuota || calls != 4 {
		t.Fatalf("quota error was retried or misclassified: %v", err)
	}
	if strings.Contains(logs.String(), "sensitive detail") {
		t.Fatal("raw error reached logs")
	}
}

func TestLocalLimitsAndCancellation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var calls atomic.Int32
	s := newTestService(t, fakeProvider{generate: func(ctx context.Context, _ Generation) (Completion, error) {
		calls.Add(1)
		once.Do(func() { close(started) })
		select {
		case <-release:
			return Completion{Text: "ok"}, nil
		case <-ctx.Done():
			return Completion{}, ctx.Err()
		}
	}}, io.Discard)
	s.limits.daily = 1
	first := make(chan error, 1)
	go func() {
		_, err := s.GenerateText(t.Context(), testPrompt, testInput)
		first <- err
	}()
	defer func() {
		close(release)
		<-first
	}()
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.GenerateText(ctx, testPrompt, testInput); !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 1 {
		t.Fatalf("queued request did not honor concurrency or deadline: %v", err)
	}
	s.limits.mu.Lock()
	used := s.limits.used
	s.limits.mu.Unlock()
	if used != 1 {
		t.Fatalf("cancelled request consumed quota: %d", used)
	}
}

func TestRateAndDailyBudget(t *testing.T) {
	l := limits{interval: time.Hour, daily: 2}
	if err := l.acquire(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := l.acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("rate limiter ignored deadline: %v", err)
	}
	l.next = time.Now().Add(-time.Second)
	if err := l.acquire(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := l.acquire(t.Context()); err != ErrQuota {
		t.Fatalf("daily cap not enforced: %v", err)
	}
}

func TestEmbeddingValidation(t *testing.T) {
	s := newTestService(t, fakeProvider{embed: func(_ context.Context, _ string, dimensions int) (Embedding, error) {
		return Embedding{Model: "test-model", Dimensions: dimensions, Values: []float32{1, float32(math.NaN())}}, nil
	}}, io.Discard)
	if _, err := s.Embed(t.Context(), testInput, 2); err != ErrMalformed {
		t.Fatalf("invalid vector was accepted: %v", err)
	}
}

func TestConfigRequiresOptInAndKey(t *testing.T) {
	t.Setenv("AI_PROVIDER", "disabled")
	if _, err := LoadConfig(); err != ErrDisabled {
		t.Fatalf("disabled AI: %v", err)
	}
	t.Setenv("AI_PROVIDER", "gemini")
	t.Setenv("AI_FREE_TIER_CONFIRMED", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected free-tier confirmation")
	}
	t.Setenv("AI_FREE_TIER_CONFIRMED", "1")
	t.Setenv("GEMINI_API_KEY", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected a missing-key error")
	}
	t.Setenv("GEMINI_API_KEY", "test-only-fixture")
	t.Setenv("AI_REQUEST_TIMEOUT", "0s")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected an invalid timeout")
	}
}
