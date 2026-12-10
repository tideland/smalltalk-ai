package workspace

import (
	"fmt"
	"math"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// resolveBrief selects an exact or latest Brief under the workspace lock.
//
// Implements: J-11@1/AC-02, J-14@1/AC-03.
func (s *Service) resolveBrief(selection agent.Reference) (agent.Reference, error) {
	if selection == (agent.Reference{}) {
		return selection, nil
	}
	if selection.Version == 0 {
		for _, ref := range s.navigation().Briefs {
			if ref.Identifier == selection.Identifier {
				selection.Version = ref.Version
			}
		}
	}
	selection.Identifier = activeBriefID(s.project, selection.Identifier)
	if _, ok := s.project.Revision("brief", selection.Identifier, selection.Version); !ok {
		return agent.Reference{}, fmt.Errorf("selected Brief %q revision %d does not exist", selection.Identifier, selection.Version)
	}
	return selection, nil
}

// promptBriefInput converts a project revision to explicit Prompt input.
//
// Implements: J-12@1/AC-05.
func promptBriefInput(revision project.Revision) smalltalk.BriefInput {
	return smalltalk.BriefInput{
		Label: fmt.Sprintf("%s@%d", revision.Identifier, revision.Version), Text: revision.Text,
		Reference: object.PromptBrief{Name: revision.Identifier, Version: revision.Version},
	}
}

// briefEdits tracks immutable revisions privately until the source run verifies.
//
// Implements: J-12@1/AC-05, J-12@1/AC-06.
type briefEdits struct {
	project *project.Project
	latest  map[string]int
	base    map[string]int
	staged  []project.Revision
}

// newBriefEdits indexes the current Brief versions under project ownership.
//
// Implements: J-12@1/AC-06.
func newBriefEdits(p *project.Project) *briefEdits {
	latest := make(map[string]int)
	for _, revision := range p.Revisions() {
		if revision.Kind == "brief" {
			latest[revision.Identifier] = revision.Version
		}
	}
	return &briefEdits{project: p, latest: latest, base: make(map[string]int)}
}

// resolve finds the requested revision in the private source view or in the project.
//
// Implements: J-12@1/AC-05, J-12@1/AC-06, J-14@1/AC-03.
func (edits *briefEdits) resolve(ref object.PromptBrief) (smalltalk.BriefInput, error) {
	if ref.Version == 0 {
		ref.Version = edits.latest[ref.Name]
	}
	for i := len(edits.staged) - 1; i >= 0; i-- {
		revision := edits.staged[i]
		if revision.Identifier == ref.Name && revision.Version == ref.Version {
			return edits.briefInput(revision), nil
		}
	}
	revision, ok := edits.project.Revision("brief", ref.Name, ref.Version)
	if !ok {
		return smalltalk.BriefInput{}, fmt.Errorf("Prompt Brief %q revision %d does not exist", ref.Name, ref.Version)
	}
	return edits.briefInput(revision), nil
}

// stage creates a revision only when the caller's expected version is still current.
//
// Implements: J-12@1/AC-06.
func (edits *briefEdits) stage(ref object.PromptBrief, text string) error {
	if version := edits.latest[ref.Name]; version != ref.Version || version == math.MaxInt {
		return fmt.Errorf("%w: Brief %q revision %d is unavailable for editing", project.ErrConflict, ref.Name, ref.Version)
	}
	if _, exists := edits.base[ref.Name]; !exists {
		edits.base[ref.Name] = ref.Version
	}
	edits.staged = append(edits.staged, project.Revision{Kind: "brief", Identifier: ref.Name, Version: ref.Version + 1, Text: text})
	edits.latest[ref.Name]++
	return nil
}

// applyBriefEdits rechecks every base before staging a verified run's changes.
//
// Implements: J-12@1/AC-06.
func (s *Service) applyBriefEdits(edits *briefEdits) error {
	if edits == nil || len(edits.staged) == 0 {
		return nil
	}
	current := newBriefEdits(s.project)
	for name, version := range edits.base {
		if current.latest[name] != version {
			return fmt.Errorf("%w: Brief %q advanced during the source run", project.ErrConflict, name)
		}
	}
	for _, revision := range edits.staged {
		if err := s.putStage(revision); err != nil {
			return err
		}
	}
	return nil
}

// briefInput keeps the human title in model prompts and the history ID in provenance.
//
// Implements: J-14@1/AC-03.
func (edits *briefEdits) briefInput(revision project.Revision) smalltalk.BriefInput {
	input := promptBriefInput(revision)
	if value, ok := edits.project.Root(briefHistoryTitlePrefix + revision.Identifier); ok {
		title, _ := value.Text()
		input.Label = fmt.Sprintf("%s@%d", title, revision.Version)
	}
	return input
}
