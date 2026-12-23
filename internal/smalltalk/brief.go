package smalltalk

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// PromptBriefAccess provides the run's isolated view of project Briefs.
//
// Implements: J-12@1/AC-05, J-12@1/AC-06, J-13@1/AC-05, J-13@1/AC-07, J-15@1/AC-05, J-16@4/AC-16, J-20@1/AC-11.
type PromptBriefAccess struct {
	Agents        *AgentScope
	Refresh       func(object.UIView) error
	MCP           MCPResolver
	Project       ProjectSource
	Resolve       BriefResolver
	Stage         func(object.PromptBrief, string) error
	ModelIdentity func(object.ModelHandle) object.ModelHandle
	SelectModel   func(object.ModelHandle) (TextCompletion, error)
	OnCompletion  func(object.ModelHandle, []object.PromptBrief)
	OnReply       func(object.ModelHandle, []object.PromptBrief, string, string)
}

// editBrief creates or revises a Brief in the source run's private view.
//
// Implements: J-12@1/AC-06, J-12@1/AC-08.
func (f *frame) editBrief(message expr, depth int) (*object.Object, error) {
	access := f.budget.briefAccess
	if access.Stage == nil || access.Resolve == nil {
		return nil, errors.New("project Brief edits are unavailable")
	}
	nameValue, err := f.eval(message.args[1], depth)
	if err != nil {
		return nil, err
	}
	name, ok := nameValue.Text()
	if !ok || name == "" || strings.TrimSpace(name) != name || !utf8.ValidString(name) || len(name) > MaxSource {
		return nil, errors.New("Briefs requires a valid Brief name")
	}
	value, err := f.eval(message.args[2], depth)
	if err != nil {
		return nil, err
	}
	ref := object.PromptBrief{Name: name}
	if message.text == "update:content:" {
		if err := f.rt.ValidateBlock(value, 1); err != nil {
			return nil, err
		}
		current, err := access.Resolve(ref)
		if err != nil {
			return nil, err
		}
		if !utf8.ValidString(current.Text) {
			return nil, errors.New("Brief must contain valid UTF-8 before editing")
		}
		ref = current.Reference
		value, err = f.rt.SendContext(f.ctx, value, "value:", f.rt.String(current.Text))
		if err != nil {
			return nil, err
		}
	}
	text, ok := value.Text()
	if !ok || len(text) > MaxSource || !utf8.ValidString(text) {
		return nil, errors.New("Brief contents must be a UTF-8 String within the source size limit")
	}
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	if err := access.Stage(ref, text); err != nil {
		return nil, err
	}
	return value, nil
}
