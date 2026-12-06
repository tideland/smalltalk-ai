package workspace

import (
	"fmt"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// StartEntry runs the latest staged class revision that explicitly declares run.
//
// Implements: J-12@1/AC-10.
func (s *Service) StartEntry(ref agent.Reference) (*agent.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	classes, err := s.classes()
	if err != nil {
		return nil, err
	}
	for _, class := range classes {
		if class.Identifier != ref.Identifier || class.Version != ref.Version {
			continue
		}
		for _, method := range class.Methods {
			if method.Selector != "run" {
				continue
			}
			executor := project.Revision{Kind: "agent", Identifier: "local-smalltalk", Version: 1, Text: localStrategy}
			if err := s.putStage(executor); err != nil {
				return nil, err
			}
			return s.startSource(agent.Reference{Identifier: executor.Identifier, Version: executor.Version}, ref, nil, "", class.Class)
		}
	}
	return nil, fmt.Errorf("the selected staged class must declare a parameterless run method")
}

// WithDemoEntry creates a new demo revision with an explicit run method.
// The bundled example expressions all end in a single-line result expression.
//
// Implements: J-12@1/AC-10.
func WithDemoEntry(revision project.Revision) (project.Revision, error) {
	def, _, err := smalltalk.Decode(revision.Text)
	if err != nil {
		return project.Revision{}, err
	}
	lines := strings.Split(strings.TrimSpace(def.Workspace), "\n")
	if revision.Identifier == modelExample {
		lines[0] = "^ " + lines[0]
	} else {
		lines[len(lines)-1] = "^ " + lines[len(lines)-1]
	}
	def.Methods = append(def.Methods, smalltalk.Method{Protocol: "execution", Selector: "run", Source: "run\n    " + strings.Join(lines, "\n    ")})
	revision.Version++
	revision.Text, err = smalltalk.Encode(def)
	return revision, err
}
