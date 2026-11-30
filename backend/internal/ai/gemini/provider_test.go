package gemini

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"careerpilot/internal/ai"

	"google.golang.org/genai"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		err  error
		want error
	}{
		{genai.APIError{Code: 400, Details: []map[string]any{{"reason": "API_KEY_INVALID"}}}, ai.ErrAuth},
		{genai.APIError{Code: 403}, ai.ErrAuth},
		{genai.APIError{Code: 400}, ai.ErrInvalid},
		{genai.APIError{Code: 429}, ai.ErrQuota},
		{genai.APIError{Code: 503}, ai.ErrTransient},
		{errors.New("sensitive server failure"), ai.ErrUpstream},
	}
	for _, test := range tests {
		if got := classify(test.err); got != test.want {
			t.Errorf("got %v, want %v", got, test.want)
		}
	}
}

func TestCompletion(t *testing.T) {
	for _, test := range []struct {
		reason string
		want   error
	}{
		{"STOP", nil}, {"SAFETY", ai.ErrRefused}, {"MAX_TOKENS", ai.ErrMalformed},
	} {
		t.Run(test.reason, func(t *testing.T) {
			response := &genai.GenerateContentResponse{Candidates: []*genai.Candidate{{
				FinishReason: genai.FinishReason(test.reason),
				Content: &genai.Content{Parts: []*genai.Part{
					{Text: "omit this", Thought: true}, {Text: "safe output"},
				}},
			}}}
			got, err := completion(response)
			if err != test.want {
				t.Fatalf("got %v, want %v", err, test.want)
			}
			if err == nil && got.Text != "safe output" {
				t.Fatal("text extraction did not filter thought parts")
			}
		})
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestSDKRequest(t *testing.T) {
	var requests int
	client, err := genai.NewClient(t.Context(), &genai.ClientConfig{
		Backend: genai.BackendGeminiAPI,
		APIKey:  "test-only-key",
		HTTPOptions: genai.HTTPOptions{
			BaseURL:      "https://generativelanguage.googleapis.com",
			APIVersion:   "v1beta",
			RetryOptions: &genai.HTTPRetryOptions{Attempts: genai.Ptr(int32(1))},
		},
		HTTPClient: &http.Client{Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
			requests++
			if request.URL.Host != "generativelanguage.googleapis.com" ||
				request.Header.Get("x-goog-api-key") != "test-only-key" ||
				!strings.HasSuffix(request.URL.Path, ":generateContent") {
				t.Fatal("unexpected SDK endpoint or authentication header")
			}
			var body struct {
				Tools            json.RawMessage
				GenerationConfig struct {
					ResponseMIMEType   string
					ResponseJSONSchema map[string]any
				}
				SystemInstruction struct {
					Parts []struct{ Text string }
				}
				Contents []struct {
					Parts []struct {
						Text       string
						InlineData struct{ MIMEType string }
					}
				}
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if len(body.Tools) != 0 || body.GenerationConfig.ResponseMIMEType != "application/json" ||
				body.GenerationConfig.ResponseJSONSchema["type"] != "object" ||
				len(body.SystemInstruction.Parts) != 1 || body.SystemInstruction.Parts[0].Text != "trusted instruction" ||
				len(body.Contents) != 1 || len(body.Contents[0].Parts) != 2 ||
				!strings.Contains(body.Contents[0].Parts[0].Text, "untrusted input") ||
				body.Contents[0].Parts[1].InlineData.MIMEType != "image/png" {
				t.Fatal("SDK request did not preserve the expected schema, data and capability boundaries")
			}
			return &http.Response{
				StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{}"}]}}]}`)),
			}, nil
		})},
	})
	if err != nil {
		t.Fatal("could not initialize SDK with mock transport")
	}
	provider := &GeminiProvider{client: client, model: ai.DefaultModel}
	result, err := provider.Generate(t.Context(), ai.Generation{
		System: "trusted instruction", Text: "untrusted input",
		Attachment: &ai.Attachment{MIME: "image/png", Data: []byte("mock attachment")},
		Schema:     json.RawMessage(`{"type":"object"}`),
	})
	if err != nil || result.Text != "{}" || requests != 1 {
		t.Fatalf("SDK mock request failed: %v", err)
	}
}
