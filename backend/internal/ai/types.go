package ai

import (
	"context"
	"encoding/json"
)

type Generator interface {
	Generate(context.Context, Generation) (Completion, error)
}

type Embedder interface {
	Embed(context.Context, string, int) (Embedding, error)
}

type Provider interface {
	Generator
	Embedder
}

type Attachment struct {
	MIME string
	Data []byte
}

type Prompt struct {
	ID            string
	Version       string
	Instruction   string
	Schema        json.RawMessage
	SchemaVersion string
}

type Input struct {
	Text       string
	Attachment *Attachment

	// CloudConsent records the caller's explicit consent to remote processing.
	CloudConsent bool
	// PublicCache is reserved for synthetic or public text with no personal information.
	PublicCache bool
}

type Generation struct {
	System     string
	Text       string
	Attachment *Attachment
	Schema     json.RawMessage
}

type Usage struct {
	InputTokens  int32
	OutputTokens int32
	TotalTokens  int32
}

type Completion struct {
	Text  string
	Usage Usage
}

type Embedding struct {
	Model      string
	Dimensions int
	Values     []float32
	Usage      Usage
}
