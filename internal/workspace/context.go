package workspace

import (
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/agent"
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
