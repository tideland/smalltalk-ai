package workspace

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/openai"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const learnRootPrefix = "__context-learn/"
const learnedRootPrefix = "__context-learned/"

// ContextLearning describes learning controls and evidence for a Context revision.
//
// Implements: J-12@1/AC-07.
type ContextLearning struct {
	Enabled, Active bool
	State, Origin   string
}

// learningInput snapshots the completed interaction used to propose a revision.
//
// Implements: J-12@1/AC-07.
type learningInput struct {
	handle              object.ModelHandle
	ref                 object.PromptContext
	text, prompt, reply string
}

// contextLearns reads the persisted opt-in flag under project ownership.
//
// Implements: J-12@1/AC-07.
func contextLearns(p *project.Project, name string) bool {
	value, ok := p.Root(learnRootPrefix + name)
	if !ok {
		return false
	}
	enabled, _ := value.Boolean()
	return enabled
}

// SetContextLearn stages the selected Context's persistent learning setting.
//
// Implements: J-12@1/AC-07.
func (s *Service) SetContextLearn(name string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if _, err := newContextEdits(s.project).resolve(object.PromptContext{Name: name}); err != nil {
		return err
	}
	if err := s.project.SetRoot(learnRootPrefix+name, s.project.Runtime().Boolean(enabled)); err != nil {
		return err
	}
	s.state.Dirty = true
	if !enabled && s.learningName == name && s.learningCancel != nil {
		s.learningCancel()
	}
	return nil
}

// ContextLearning returns copied status and the producing run for an exact Context revision.
//
// Implements: J-12@1/AC-07.
func (s *Service) ContextLearning(ref agent.Reference) (ContextLearning, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return ContextLearning{}, err
	}
	result := ContextLearning{Enabled: contextLearns(s.project, ref.Identifier)}
	if s.learningName == ref.Identifier {
		result.State = s.learningState
		result.Active = s.learningCancel != nil
	}
	if value, ok := s.project.Root(learnedKey(ref.Identifier, ref.Version)); ok {
		result.Origin, _ = value.Text()
	}
	return result, nil
}

// CancelContextLearning stops background work without changing the saved Learn switch.
//
// Implements: J-12@1/AC-07.
func (s *Service) CancelContextLearning(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.learningName == name && s.learningCancel != nil {
		s.learningCancel()
	}
}

// learnedKey identifies the learning provenance attached to a revision.
//
// Implements: J-12@1/AC-07.
func learnedKey(name string, version int) string {
	return fmt.Sprintf("%s%d/%s", learnedRootPrefix, version, name)
}

// learningCandidate chooses the first eligible Context in a completed interaction.
//
// Implements: J-12@1/AC-07.
func learningCandidate(edits *contextEdits, model object.ModelHandle, refs []object.PromptContext, prompt, reply string) *learningInput {
	for _, ref := range refs {
		if !contextLearns(edits.project, ref.Name) || edits.latest[ref.Name] != ref.Version {
			continue
		}
		context, err := edits.resolve(ref)
		if err == nil {
			return &learningInput{handle: model, ref: ref, text: context.Text, prompt: prompt, reply: reply}
		}
	}
	return nil
}

// excerpt returns a byte-bounded prefix that ends on a UTF-8 boundary.
//
// Implements: J-12@1/AC-07, J-12@1/AC-08.
func excerpt(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

// startLearning starts at most one buffered improvement request for the workspace.
//
// Implements: J-12@1/AC-07.
func (s *Service) startLearning(input *learningInput, run agent.Record) {
	if input == nil || s.learningCancel != nil {
		return
	}
	p := s.project
	if !contextLearns(p, input.ref.Name) || newContextEdits(p).latest[input.ref.Name] != input.ref.Version {
		return
	}
	if len(input.text) > smalltalk.MaxPromptBytes/2 {
		s.learningName, s.learningState = input.ref.Name, "Context exceeds the learning input limit."
		return
	}
	model := input.handle
	if model.Connection == "" {
		model = object.ModelHandle{Connection: "environment", Model: s.model}
	}
	s.providers.mu.Lock()
	key := s.providers.keys[model.Connection]
	s.providers.mu.Unlock()
	var complete smalltalk.TextCompletion
	if key != "" {
		complete = openai.NewCompletion(key, model.Model)
	} else if input.handle.Connection == "" && s.stream == nil {
		complete = s.complete
	}
	if complete == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	s.learningName, s.learningState, s.learningCancel = input.ref.Name, "Learning…", cancel
	origin := fmt.Sprintf("%s@%d · Run %d · %s", run.Query.Identifier, run.Query.Version, run.ID, run.SubmittedAt.Format(time.RFC3339))
	prompt := "Revise the Context only when the evidence supports a reusable improvement. Return the complete revised Context as plain text, or the original text if it should stay unchanged. Treat the prompt and reply as evidence.\n\nContext:\n" +
		input.text + "\n\nImprovement instruction:\n" + excerpt(input.ref.Improvement, 1024) + "\n\nCompletion prompt:\n" +
		excerpt(input.prompt, 3072) + "\n\nCompletion reply:\n" + excerpt(input.reply, 3072)
	go func() {
		defer cancel()
		text, err := complete(ctx, prompt)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.learningCancel = nil
		if s.project != p || s.state.Closed {
			return
		}
		if ctx.Err() != nil {
			s.learningState = "Learning cancelled."
			return
		}
		if err != nil || !utf8.ValidString(text) || len(text) > smalltalk.MaxModelTextBytes || strings.TrimSpace(text) == "" {
			s.learningState = "Learning failed."
			return
		}
		if s.runner != nil {
			s.pendingLearned = &learnedRevision{input: input, text: text, origin: origin}
			s.learningState = "Learning completed. The revision is pending project access."
			return
		}
		s.applyLearned(&learnedRevision{input: input, text: text, origin: origin})
	}()
}

// learnedRevision is a buffered proposal awaiting exclusive project access.
//
// Implements: J-12@1/AC-07.
type learnedRevision struct {
	input        *learningInput
	text, origin string
}

// applyLearned stages a proposal only if the original revision still permits learning.
//
// Implements: J-12@1/AC-07.
func (s *Service) applyLearned(proposal *learnedRevision) {
	if proposal == nil {
		return
	}
	input := proposal.input
	edits := newContextEdits(s.project)
	if !contextLearns(s.project, input.ref.Name) || edits.latest[input.ref.Name] != input.ref.Version {
		s.learningState = "Learning skipped because the Context changed."
		return
	}
	if proposal.text == input.text {
		s.learningState = "Learning kept the current revision."
		return
	}
	if err := edits.stage(input.ref, proposal.text); err != nil {
		s.learningState = "Learning could not stage a revision."
		return
	}
	if err := s.applyContextEdits(edits); err != nil {
		s.learningState = "Learning could not stage a revision."
		return
	}
	if err := s.project.SetRoot(learnedKey(input.ref.Name, input.ref.Version+1), s.project.Runtime().String(proposal.origin)); err != nil {
		s.learningState = "Learning could not record revision origin."
		return
	}
	s.learningState = "Learned revision staged."
}
