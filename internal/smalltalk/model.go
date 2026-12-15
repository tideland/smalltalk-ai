package smalltalk

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// MaxPromptBytes bounds the explicit prompt sent by a model execution.
const MaxPromptBytes = 16 << 10

// MaxModelTextBytes bounds the text materialized in the executing runtime.
const MaxModelTextBytes = 32 << 10

const maxModelCalls = 4

// TextCompletion completes one prompt using a trusted, cancellable host adapter.
// Errors returned by the adapter must be safe to display in execution diagnostics.
//
// Implements: J-09@1/AC-01, J-09@1/AC-02, J-09@1/AC-03.
type TextCompletion func(context.Context, string) (string, error)

// BriefInput pairs a resolved revision label with its text and reference.
//
// Implements: J-11@6/AC-18, J-12@1/AC-05.
type BriefInput struct {
	Label, Text string
	Reference   object.PromptBrief
}

// BriefResolver resolves a named or pinned Brief for the current completion.
//
// Implements: J-12@1/AC-05.
type BriefResolver func(object.PromptBrief) (BriefInput, error)

// composePrompt resolves ordered Briefs and validates the bounded UTF-8 payload.
//
// Implements: J-12@1/AC-05, J-12@1/AC-08, J-16@1/AC-01.
func (f *frame) composePrompt(value *object.Object) (string, []object.PromptBrief, error) {
	text, briefs, structured := value.Prompt()
	if structured && text == "" {
		return "", nil, errors.New("Model complete: Prompt requires task:")
	}
	if !structured {
		var ok bool
		text, ok = value.Text()
		if !ok {
			return "", nil, errors.New("Model complete: requires a nonblank String or Prompt")
		}
	}
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) {
		return "", nil, errors.New("Model complete: requires nonblank UTF-8 prompt text")
	}
	if len(text) > MaxPromptBytes {
		return "", nil, errors.New("Model complete: prompt exceeds the byte limit")
	}
	if len(briefs) == 0 {
		return text, nil, nil
	}
	if f.budget.briefAccess.Resolve == nil {
		return "", nil, errors.New("Model complete: project Briefs are unavailable")
	}
	var composed strings.Builder
	composed.WriteString(text)
	resolved := make([]object.PromptBrief, 0, len(briefs))
	for _, reference := range briefs {
		if err := f.ctx.Err(); err != nil {
			return "", nil, err
		}
		input, err := f.budget.briefAccess.Resolve(reference)
		if err != nil {
			return "", nil, err
		}
		if !utf8.ValidString(input.Label) || !utf8.ValidString(input.Text) {
			return "", nil, errors.New("Model complete: Brief must contain valid UTF-8")
		}
		header := "\n\nProject Brief (" + input.Label + "):\n"
		if len(header)+len(input.Text) > MaxPromptBytes-composed.Len() {
			return "", nil, errors.New("Model complete: prompt exceeds the byte limit")
		}
		composed.WriteString(header)
		composed.WriteString(input.Text)
		input.Reference.Improvement = reference.Improvement
		resolved = append(resolved, input.Reference)
	}
	return composed.String(), resolved, nil
}

// chooseModel creates a credentials-free receiver with an exact model identity.
//
// Implements: J-12@1/AC-04, J-12@1/AC-08.
func (f *frame) chooseModel(message expr, depth int) (*object.Object, error) {
	connection, err := f.eval(message.args[1], depth)
	if err != nil {
		return nil, err
	}
	model, err := f.eval(message.args[2], depth)
	if err != nil {
		return nil, err
	}
	id, ok := connection.Text()
	name, modelOK := model.Text()
	if !ok || !modelOK || id == "" || name == "" || strings.TrimSpace(id) != id || strings.TrimSpace(name) != name ||
		len(id) > 100 || len(name) > 200 || !utf8.ValidString(id) || !utf8.ValidString(name) {
		return nil, errors.New("Models choose:model: requires a connection ID and model ID")
	}
	return f.rt.NewModelHandle(object.ModelHandle{Connection: id, Model: name}), nil
}

// complete calls the default adapter and materializes its complete UTF-8 reply.
//
// Implements: J-12@1/AC-04, J-12@1/AC-05, J-12@1/AC-08.
func (f *frame) complete(argument expr, depth int, handle object.ModelHandle) (*object.Object, error) {
	complete := f.budget.complete
	if handle.Connection != "" {
		if f.budget.briefAccess.SelectModel == nil {
			return nil, errors.New("model selection requires a configured model execution agent")
		}
		selected, err := f.budget.briefAccess.SelectModel(handle)
		if err != nil {
			return nil, err
		}
		complete = selected
	}
	if complete == nil {
		return nil, errors.New("Model complete: requires a configured model execution agent and model")
	}
	value, err := f.eval(argument, depth)
	if err != nil {
		return nil, err
	}
	// The argument can itself send a model message.
	if f.budget.modelCalls >= maxModelCalls {
		return nil, errors.New("Model complete: at most four completions per run")
	}
	text, references, err := f.composePrompt(value)
	if err != nil {
		return nil, err
	}
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	f.budget.modelCalls++
	if record := f.budget.briefAccess.OnCompletion; record != nil {
		record(handle, references)
	}
	reply, err := complete(f.ctx, text)
	if err != nil {
		return nil, err
	}
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	if len(reply) > MaxModelTextBytes || strings.TrimSpace(reply) == "" || !utf8.ValidString(reply) {
		return nil, errors.New("Model complete: expected nonblank UTF-8 text within the response byte limit")
	}
	if receive := f.budget.briefAccess.OnReply; receive != nil {
		receive(handle, references, text, reply)
	}
	return f.rt.String(reply), nil
}
