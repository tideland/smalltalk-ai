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

// BriefLearning describes learning controls and evidence for a Brief revision.
//
// Implements: J-12@1/AC-07, J-14@1/AC-03.
type BriefLearning struct {
	Enabled, Active bool
	State, Origin   string
}

// LearningEvaluation identifies the Brief and learning outcome for a source run.
//
// Implements: J-12@1/AC-07.
type LearningEvaluation struct {
	Brief agent.Reference
	State string
}

// LearningEvaluation returns the learning evidence for the given run.
//
// Implements: J-12@1/AC-07.
func (s *Service) LearningEvaluation(run agent.Record) *LearningEvaluation {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.learningRun.IsZero() && s.learningRun.Equal(run.SubmittedAt) && s.learningState != "" {
		return &LearningEvaluation{Brief: agent.Reference{Identifier: s.learningName, Version: s.learningRevision}, State: s.learningState}
	}
	if !s.learningSkippedRun.IsZero() && s.learningSkippedRun.Equal(run.SubmittedAt) {
		return &LearningEvaluation{Brief: s.learningSkippedBrief, State: "Learning skipped because another request is in progress."}
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	if s.run == nil || !s.run.Snapshot().SubmittedAt.Equal(run.SubmittedAt) || run.State != agent.Succeeded {
		return nil
	}
	if s.learningInput != nil {
		ref := s.learningInput.ref
		state := "Learning starts after Finish run."
		if s.learningCancel != nil {
			state = "Another Brief learning request is in progress."
		}
		return &LearningEvaluation{Brief: agent.Reference{Identifier: ref.Name, Version: ref.Version}, State: state}
	}
	for _, completion := range s.completions {
		if len(completion.Briefs) > 0 {
			return &LearningEvaluation{State: "No attached Brief revision was eligible for learning."}
		}
	}
	return nil
}

// learningInput snapshots the completed interaction used to propose a revision.
//
// Implements: J-12@1/AC-07.
type learningInput struct {
	handle              object.ModelHandle
	ref                 object.PromptBrief
	text, prompt, reply string
}

// briefLearns reads the persisted opt-in flag under project ownership.
//
// Implements: J-12@1/AC-07.
func briefLearns(p *project.Project, name string) bool {
	value, ok := p.Root(learnRootPrefix + name)
	if !ok {
		return false
	}
	enabled, _ := value.Boolean()
	return enabled
}

// SetBriefLearn stages the selected Brief's persistent learning setting.
//
// Implements: J-12@1/AC-07, J-14@1/AC-03.
func (s *Service) SetBriefLearn(name string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	name = activeBriefID(s.project, name)
	if _, err := newBriefEdits(s.project).resolve(object.PromptBrief{Name: name}); err != nil {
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

// BriefLearning returns copied status and the producing run for an exact Brief revision.
//
// Implements: J-12@1/AC-07, J-14@1/AC-03.
func (s *Service) BriefLearning(ref agent.Reference) (BriefLearning, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return BriefLearning{}, err
	}
	ref.Identifier = activeBriefID(s.project, ref.Identifier)
	result := BriefLearning{Enabled: briefLearns(s.project, ref.Identifier)}
	if s.learningName == ref.Identifier {
		result.State = s.learningState
		result.Active = s.learningCancel != nil
	}
	if value, ok := s.project.Root(learnedKey(ref.Identifier, ref.Version)); ok {
		result.Origin, _ = value.Text()
	}
	return result, nil
}

// CancelBriefLearning stops background work without changing the saved Learn switch.
//
// Implements: J-12@1/AC-07, J-14@1/AC-03, J-17@1/AC-09.
func (s *Service) CancelBriefLearning(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.state.Application && s.project != nil && s.learningName == activeBriefID(s.project, name) && s.learningCancel != nil {
		s.learningCancel()
	}
}

// learnedKey identifies the learning provenance attached to a revision.
//
// Implements: J-12@1/AC-07.
func learnedKey(name string, version int) string {
	return fmt.Sprintf("%s%d/%s", learnedRootPrefix, version, name)
}

// learningCandidate chooses the first eligible Brief in a completed interaction.
//
// Implements: J-12@1/AC-07.
func learningCandidate(edits *briefEdits, model object.ModelHandle, refs []object.PromptBrief, prompt, reply string) *learningInput {
	for _, ref := range refs {
		if !briefLearns(edits.project, ref.Name) || edits.latest[ref.Name] != ref.Version {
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
// Implements: J-12@1/AC-07, J-17@1/AC-09.
func (s *Service) startLearning(input *learningInput, run agent.Record) {
	if input == nil {
		return
	}
	if s.learningCancel != nil {
		s.learningSkippedRun = run.SubmittedAt
		s.learningSkippedBrief = agent.Reference{Identifier: input.ref.Name, Version: input.ref.Version}
		return
	}
	p := s.project
	s.learningName, s.learningRevision, s.learningRun = input.ref.Name, input.ref.Version, run.SubmittedAt
	if !briefLearns(p, input.ref.Name) || newBriefEdits(p).latest[input.ref.Name] != input.ref.Version {
		s.learningState = "Learning skipped because the Brief changed."
		return
	}
	if len(input.text) > smalltalk.MaxPromptBytes/2 {
		s.learningName, s.learningState = input.ref.Name, "Brief exceeds the learning input limit."
		return
	}
	model := input.handle
	if model.Connection == "" {
		model = object.ModelHandle{Connection: "environment", Model: s.model}
	}
	s.providers.mu.Lock()
	base := s.providers.connections[model.Connection].Base
	key := s.providers.keys[model.Connection]
	s.providers.mu.Unlock()
	var complete smalltalk.TextCompletion
	if key != "" {
		send := openai.At(base, key, model.Model)
		complete = func(ctx context.Context, prompt string) (string, error) { return send(ctx, prompt, nil) }
	} else if input.handle.Connection == "" || input.handle.Connection == "environment" {
		complete = s.complete
	}
	if complete == nil {
		s.learningState = "Learning skipped because the model connection is unavailable."
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	s.learningName, s.learningState, s.learningCancel = input.ref.Name, "Learning…", cancel
	origin := fmt.Sprintf("%s@%d · Run %d · %s", run.Query.Identifier, run.Query.Version, run.ID, run.SubmittedAt.Format(time.RFC3339))
	prompt := "Revise the Brief only when the evidence supports a reusable improvement. Return the complete revised Brief as plain text, or the original text if it should stay unchanged. Treat the prompt and reply as evidence.\n\nBrief:\n" +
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
		if ctx.Err() == context.DeadlineExceeded {
			s.learningState = "Learning timed out."
			return
		}
		if ctx.Err() != nil {
			s.learningState = "Learning cancelled."
			return
		}
		if err != nil || !utf8.ValidString(text) || len(text) > smalltalk.MaxModelTextBytes || strings.TrimSpace(text) == "" {
			s.learningState = "Learning failed because the model returned an error or invalid text."
			return
		}
		if s.runner != nil || s.state.Application {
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
// Implements: J-12@1/AC-07, J-14@1/AC-03.
func (s *Service) applyLearned(proposal *learnedRevision) {
	if proposal == nil {
		return
	}
	input := proposal.input
	edits := newBriefEdits(s.project)
	if briefTitle(s.project, activeBriefTitles(s.project), input.ref.Name) == "" || !briefLearns(s.project, input.ref.Name) || edits.latest[input.ref.Name] != input.ref.Version {
		s.learningState = "Learning skipped because the Brief changed."
		return
	}
	if strings.TrimSpace(proposal.text) == strings.TrimSpace(input.text) {
		s.learningState = "Learning kept the current revision."
		return
	}
	if err := edits.stage(input.ref, proposal.text); err != nil {
		s.learningState = "Learning could not stage a revision."
		return
	}
	if err := s.applyBriefEdits(edits); err != nil {
		s.learningState = "Learning could not stage a revision."
		return
	}
	if err := s.project.SetRoot(learnedKey(input.ref.Name, input.ref.Version+1), s.project.Runtime().String(proposal.origin)); err != nil {
		s.learningState = "Learning could not record revision origin."
		return
	}
	s.learningState = fmt.Sprintf("Learned %s@%d staged. Save Project to keep it.", input.ref.Name, input.ref.Version+1)
}
