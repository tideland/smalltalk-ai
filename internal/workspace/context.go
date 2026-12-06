package workspace

import (
	"fmt"
	"math"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// resolveContext selects an exact or latest Context under the workspace lock.
//
// Implements: J-11@1/AC-02.
func (s *Service) resolveContext(selection agent.Reference) (agent.Reference, error) {
	if selection == (agent.Reference{}) {
		return selection, nil
	}
	if selection.Version == 0 {
		for _, ref := range s.navigation().Contexts {
			if ref.Identifier == selection.Identifier {
				selection.Version = ref.Version
			}
		}
	}
	if _, ok := s.project.Revision("context", selection.Identifier, selection.Version); !ok {
		return agent.Reference{}, fmt.Errorf("selected Context %q revision %d does not exist", selection.Identifier, selection.Version)
	}
	return selection, nil
}

// promptContextInput converts a project revision to explicit Prompt input.
//
// Implements: J-12@1/AC-05.
func promptContextInput(revision project.Revision) smalltalk.ContextInput {
	return smalltalk.ContextInput{
		Label: fmt.Sprintf("%s@%d", revision.Identifier, revision.Version), Text: revision.Text,
		Reference: object.PromptContext{Name: revision.Identifier, Version: revision.Version},
	}
}

// contextEdits tracks immutable revisions privately until the source run verifies.
//
// Implements: J-12@1/AC-05, J-12@1/AC-06.
type contextEdits struct {
	project *project.Project
	latest  map[string]int
	base    map[string]int
	staged  []project.Revision
}

// newContextEdits indexes the current Context versions under project ownership.
//
// Implements: J-12@1/AC-06.
func newContextEdits(p *project.Project) *contextEdits {
	latest := make(map[string]int)
	for _, revision := range p.Revisions() {
		if revision.Kind == "context" {
			latest[revision.Identifier] = revision.Version
		}
	}
	return &contextEdits{project: p, latest: latest, base: make(map[string]int)}
}

// resolve finds the requested revision in the private source view or in the project.
//
// Implements: J-12@1/AC-05, J-12@1/AC-06.
func (edits *contextEdits) resolve(ref object.PromptContext) (smalltalk.ContextInput, error) {
	if ref.Version == 0 {
		ref.Version = edits.latest[ref.Name]
	}
	for i := len(edits.staged) - 1; i >= 0; i-- {
		revision := edits.staged[i]
		if revision.Identifier == ref.Name && revision.Version == ref.Version {
			return promptContextInput(revision), nil
		}
	}
	revision, ok := edits.project.Revision("context", ref.Name, ref.Version)
	if !ok {
		return smalltalk.ContextInput{}, fmt.Errorf("Prompt Context %q revision %d does not exist", ref.Name, ref.Version)
	}
	return promptContextInput(revision), nil
}

// stage creates a revision only when the caller's expected version is still current.
//
// Implements: J-12@1/AC-06.
func (edits *contextEdits) stage(ref object.PromptContext, text string) error {
	if version := edits.latest[ref.Name]; version != ref.Version || version == math.MaxInt {
		return fmt.Errorf("%w: Context %q revision %d is unavailable for editing", project.ErrConflict, ref.Name, ref.Version)
	}
	if _, exists := edits.base[ref.Name]; !exists {
		edits.base[ref.Name] = ref.Version
	}
	edits.staged = append(edits.staged, project.Revision{Kind: "context", Identifier: ref.Name, Version: ref.Version + 1, Text: text})
	edits.latest[ref.Name]++
	return nil
}

// applyContextEdits rechecks every base before staging a verified run's changes.
//
// Implements: J-12@1/AC-06.
func (s *Service) applyContextEdits(edits *contextEdits) error {
	if edits == nil || len(edits.staged) == 0 {
		return nil
	}
	current := newContextEdits(s.project)
	for name, version := range edits.base {
		if current.latest[name] != version {
			return fmt.Errorf("%w: Context %q advanced during the source run", project.ErrConflict, name)
		}
	}
	for _, revision := range edits.staged {
		if err := s.putStage(revision); err != nil {
			return err
		}
	}
	return nil
}
