package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/diagnostics"
)

// Field describes a bounded text or single-choice question.
//
// Implements: J-17@1/AC-19.
type Field struct {
	Type, Title, Description string
	Enum                     []string
	MinLength                int
	MaxLength                *int
}

// Form describes the supported subset of flat elicitation schemas.
//
// Implements: J-17@1/AC-19.
type Form struct {
	Type, Title, Description string
	AdditionalProperties     bool
	Properties               map[string]Field
	Required                 []string
}

// Answer holds a user's explicit decision for a single request.
//
// Implements: J-17@1/AC-19.
type Answer struct {
	Action  string            `json:"action"`
	Content map[string]string `json:"content,omitempty"`
}

// Valid checks mandatory fields, lengths and choice membership without exposing answers.
//
// Implements: J-17@1/AC-19, J-17@1/AC-20.
func (f Form) Valid(a Answer) bool {
	if a.Action != "accept" {
		return (a.Action == "decline" || a.Action == "cancel") && len(a.Content) == 0
	}
	for _, k := range f.Required {
		if a.Content[k] == "" {
			return false
		}
	}
	for k, v := range a.Content {
		p, ok := f.Properties[k]
		n := utf8.RuneCountInString(v)
		if !ok || n > 4096 || n < p.MinLength || p.MaxLength != nil && n > *p.MaxLength || p.Enum != nil && !slices.Contains(p.Enum, v) {
			return false
		}
	}
	return true
}

// Interaction routes progress and forms through the active synchronous turn.
//
// Implements: J-17@1/AC-18, J-17@1/AC-19.
type Interaction struct {
	Activity func(string, any) error
	Ask      func(context.Context, string, string, Form) (Answer, error)
}

// interactionKey isolates interaction from unattended runs.
//
// Implements: J-17@1/AC-20.
type interactionKey struct{}

// WithInteraction gives one callback access to its host's form and activity surface.
//
// Implements: J-17@1/AC-18, J-17@1/AC-19.
func WithInteraction(ctx context.Context, i Interaction) context.Context {
	return context.WithValue(ctx, interactionKey{}, i)
}

// elicit rejects unsupported scopes and schemas before requesting human input.
//
// Implements: J-17@1/AC-19, J-17@1/AC-20, J-20@1/AC-12.
func (s *Session) elicit(ctx context.Context, m message) (Answer, error) {
	host, _ := ctx.Value(interactionKey{}).(Interaction)
	if !s.forms || host.Ask == nil {
		return Answer{}, errors.New("ACP input required but unavailable in unattended execution")
	}
	p := m.Params
	var f Form
	schema := json.NewDecoder(bytes.NewReader(p.RequestedSchema))
	schema.DisallowUnknownFields()
	invalid := errors.New("unsupported ACP form or session")
	if p.RequestID != nil || len(p.Message) > 16384 || s.id == "" || p.SessionID != s.id || p.Mode != "form" {
		return Answer{}, invalid
	}
	var id any
	if json.Unmarshal(m.ID, &id) != nil {
		return Answer{}, invalid
	}
	switch id.(type) {
	case string, float64:
	default:
		return Answer{}, invalid
	}
	if schema.Decode(&f) != nil || f.AdditionalProperties || f.Type != "object" || len(f.Properties) == 0 || len(f.Properties) > 32 {
		return Answer{}, invalid
	}
	for _, k := range f.Required {
		if _, ok := f.Properties[k]; !ok {
			return Answer{}, invalid
		}
	}
	for k, v := range f.Properties {
		if k == "" || len(k) > 256 || v.Type != "string" || v.Enum != nil && len(v.Enum) == 0 || len(v.Enum) > 128 {
			return Answer{}, invalid
		}
		if v.MinLength < 0 || v.MinLength > 4096 || v.MaxLength != nil && *v.MaxLength < v.MinLength {
			return Answer{}, invalid
		}
	}
	question, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.stream, cancel)
	defer stop()
	diagnostics.Event(ctx, "Agent question", map[string]any{"agent": s.name, "message": p.Message, "form": f})
	a, err := host.Ask(question, s.name, p.Message, f)
	if ctx.Err() != nil {
		return Answer{}, ctx.Err()
	}
	if s.stream.Err() != nil {
		return Answer{}, errors.New("ACP stream ended during elicitation")
	}
	if err != nil {
		return Answer{}, err
	}
	if !f.Valid(a) {
		return Answer{}, errors.New("invalid ACP form response")
	}
	diagnostics.Event(ctx, "Agent answer", map[string]any{"agent": s.name, "action": a.Action, "content": a.Content})
	return a, ctx.Err()
}
