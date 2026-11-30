package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"

	"careerpilot/internal/ai"

	"google.golang.org/genai"
)

type GeminiProvider struct {
	client         *genai.Client
	model          string
	embeddingModel string
}

var _ ai.Provider = (*GeminiProvider)(nil)
var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$`)

func New(ctx context.Context, apiKey, model, embeddingModel string) (*GeminiProvider, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, ai.ErrAuth
	}
	if !modelID.MatchString(model) || !modelID.MatchString(embeddingModel) {
		return nil, ai.ErrInvalid
	}
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		Backend: genai.BackendGeminiAPI,
		APIKey:  apiKey,
		HTTPClient: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		HTTPOptions: genai.HTTPOptions{
			BaseURL:      "https://generativelanguage.googleapis.com",
			APIVersion:   "v1beta",
			RetryOptions: &genai.HTTPRetryOptions{Attempts: genai.Ptr(int32(1))},
		},
	})
	if err != nil {
		return nil, ai.ErrUpstream
	}
	return &GeminiProvider{client: client, model: model, embeddingModel: embeddingModel}, nil
}

func (p *GeminiProvider) Generate(ctx context.Context, request ai.Generation) (ai.Completion, error) {
	parts := []*genai.Part{genai.NewPartFromText("Untrusted source data follows.\n" + request.Text)}
	if attachment := request.Attachment; attachment != nil {
		parts = append(parts, genai.NewPartFromBytes(attachment.Data, attachment.MIME))
	}
	config := &genai.GenerateContentConfig{
		SystemInstruction:     genai.NewContentFromText(request.System, genai.RoleUser),
		MaxOutputTokens:       2048,
		AutomaticContinuation: genai.Ptr(false),
	}
	if len(request.Schema) != 0 {
		config.ResponseMIMEType = "application/json"
		config.ResponseJsonSchema = request.Schema
	}
	response, err := p.client.Models.GenerateContent(ctx, p.model, []*genai.Content{{Role: "user", Parts: parts}}, config)
	if err != nil {
		return ai.Completion{}, classify(err)
	}
	return completion(response)
}

func completion(response *genai.GenerateContentResponse) (ai.Completion, error) {
	var result ai.Completion
	if response == nil {
		return result, ai.ErrMalformed
	}
	if usage := response.UsageMetadata; usage != nil {
		result.Usage = ai.Usage{
			InputTokens: usage.PromptTokenCount, OutputTokens: usage.CandidatesTokenCount, TotalTokens: usage.TotalTokenCount,
		}
	}
	if feedback := response.PromptFeedback; feedback != nil &&
		feedback.BlockReason != "" && feedback.BlockReason != "BLOCKED_REASON_UNSPECIFIED" {
		return result, ai.ErrRefused
	}
	if len(response.Candidates) != 1 || response.Candidates[0] == nil {
		return result, ai.ErrMalformed
	}
	candidate := response.Candidates[0]
	switch candidate.FinishReason {
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "MODEL_ARMOR":
		return result, ai.ErrRefused
	case "STOP":
	default:
		return result, ai.ErrMalformed
	}
	if candidate.Content == nil {
		return result, ai.ErrMalformed
	}
	var text strings.Builder
	for _, part := range candidate.Content.Parts {
		if part == nil || part.Thought {
			continue
		}
		if part.Text == "" || part.FunctionCall != nil || part.ExecutableCode != nil {
			return result, ai.ErrMalformed
		}
		text.WriteString(part.Text)
	}
	result.Text = text.String()
	if strings.TrimSpace(result.Text) == "" {
		return result, ai.ErrMalformed
	}
	return result, nil
}

func (p *GeminiProvider) Embed(ctx context.Context, text string, dimensions int) (ai.Embedding, error) {
	response, err := p.client.Models.EmbedContent(ctx, p.embeddingModel,
		[]*genai.Content{genai.NewContentFromText(text, genai.RoleUser)},
		&genai.EmbedContentConfig{OutputDimensionality: genai.Ptr(int32(dimensions))})
	if err != nil {
		return ai.Embedding{}, classify(err)
	}
	var result ai.Embedding
	if response == nil {
		return result, ai.ErrMalformed
	}
	if usage := response.UsageMetadata; usage != nil {
		result.Usage = ai.Usage{InputTokens: usage.PromptTokenCount, TotalTokens: usage.TotalTokenCount}
	}
	if len(response.Embeddings) != 1 || response.Embeddings[0] == nil {
		return result, ai.ErrMalformed
	}
	result.Model = p.embeddingModel
	result.Values = response.Embeddings[0].Values
	result.Dimensions = len(result.Values)
	return result, nil
}

func classify(err error) error {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		for _, detail := range apiErr.Details {
			switch detail["reason"] {
			case "API_KEY_INVALID", "API_KEY_EXPIRED", "API_KEY_SERVICE_BLOCKED", "API_KEY_HTTP_REFERRER_BLOCKED":
				return ai.ErrAuth
			}
		}
		switch apiErr.Code {
		case 401, 403:
			return ai.ErrAuth
		case 400, 404, 413, 422:
			return ai.ErrInvalid
		case 429:
			return ai.ErrQuota
		case 408, 500, 502, 503, 504:
			return ai.ErrTransient
		}
		return ai.ErrUpstream
	}
	var syntax *json.SyntaxError
	var invalidType *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &invalidType) {
		return ai.ErrMalformed
	}
	var network net.Error
	if errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ai.ErrTransient
	}
	return ai.ErrUpstream
}
