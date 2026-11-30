package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

func compileSchema(prompt Prompt) (*jsonschema.Schema, error) {
	if prompt.SchemaVersion == "" || len(prompt.Schema) > 32<<10 {
		return nil, ErrInvalid
	}
	var root map[string]any
	if json.Unmarshal(prompt.Schema, &root) != nil || root["type"] != "object" {
		return nil, ErrInvalid
	}
	compiler := jsonschema.NewCompiler()
	compiler.LoadURL = func(string) (io.ReadCloser, error) {
		return nil, errors.New("external schema references are disabled")
	}
	const schemaURL = "https://careerpilot.invalid/schema.json"
	if compiler.AddResource(schemaURL, bytes.NewReader(prompt.Schema)) != nil {
		return nil, ErrInvalid
	}
	schema, err := compiler.Compile(schemaURL)
	if err != nil {
		return nil, ErrInvalid
	}
	return schema, nil
}

func validateJSON(text string, schema *jsonschema.Schema) bool {
	body := []byte(text)
	if !json.Valid(body) {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return false
	}
	return schema.Validate(value) == nil
}
