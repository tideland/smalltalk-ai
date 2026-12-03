package workspace

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// Navigation lists the latest staged definitions and durable execution names.
//
// Implements: J-10@1/AC-01, J-10@1/AC-04.
type Navigation struct {
	Agents, Queries []agent.Reference
	Saved           []string
}

// SavedExecution describes an accepted result and its durable provenance.
//
// Implements: J-10@1/AC-04.
type SavedExecution struct {
	Name, Agent, Query, Provider, Model, Verdict string
	RunID                                        int64
	Outcome                                      *object.PreviewNode
}

// ModelConfiguration identifies the supported provider and its configured model, if any.
//
// Implements: J-10@1/AC-06, J-10@2/AC-08.
type ModelConfiguration struct {
	Provider, Model string
}

// ModelConfiguration reports configured execution without contacting the provider.
//
// Implements: J-10@1/AC-06, J-10@2/AC-08.
func (s *Service) ModelConfiguration() ModelConfiguration {
	config := ModelConfiguration{Provider: "OpenAI"}
	if s.complete != nil {
		config.Model = strings.TrimSpace(s.model)
	}
	return config
}

// Navigation returns detached metadata, using the catalog captured before a run while borrowed.
//
// Implements: J-10@1/AC-01, J-10@1/AC-04, J-10@1/AC-05.
func (s *Service) Navigation() (Navigation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runner != nil {
		return Navigation{
			Agents: slices.Clone(s.borrowedCatalog.Agents), Queries: slices.Clone(s.borrowedCatalog.Queries),
			Saved: slices.Clone(s.borrowedCatalog.Saved),
		}, nil
	}
	if err := s.access(); err != nil {
		return Navigation{}, err
	}
	return s.navigation(), nil
}

// navigation reads the project catalog while the service lock and ownership are held.
//
// Implements: J-10@1/AC-01, J-10@1/AC-04, J-10@1/AC-05.
func (s *Service) navigation() Navigation {
	var catalog Navigation
	revisions := s.project.Revisions()
	for i, revision := range revisions {
		if i+1 < len(revisions) && revisions[i+1].Kind == revision.Kind &&
			revisions[i+1].Identifier == revision.Identifier {
			continue // Revisions are sorted by kind, identifier, and increasing version.
		}
		ref := agent.Reference{Identifier: revision.Identifier, Version: revision.Version}
		switch revision.Kind {
		case "agent":
			catalog.Agents = append(catalog.Agents, ref)
		case "query":
			if revision.Text != deletedClassRevision {
				catalog.Queries = append(catalog.Queries, ref)
			}
		}
	}
	for _, saved := range s.savedExecutions {
		catalog.Saved = append(catalog.Saved, saved.Name)
	}
	return catalog
}

// SavedExecution returns a copy of the named durable result under the ownership guard.
//
// Implements: J-10@1/AC-04, J-10@1/AC-05.
func (s *Service) SavedExecution(name string) (SavedExecution, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return SavedExecution{}, err
	}
	for _, saved := range s.savedExecutions {
		if saved.Name == name {
			saved.Outcome = clonePreview(saved.Outcome)
			return saved, nil
		}
	}
	return SavedExecution{}, fmt.Errorf("saved execution %q does not exist", name)
}

const executionRootPrefix = "__executions/"
const acceptedResultSchema = "smalltalk-ai/accepted-result/v1"

// captureSavedExecutions copies accepted outcomes at open or after a successful save.
// The service lock and project ownership are required.
//
// Implements: J-10@1/AC-04, J-10@1/AC-05.
func (s *Service) captureSavedExecutions() {
	s.savedExecutions = nil
	rt := s.project.Runtime()
	for _, root := range s.project.RootNames() {
		name, reserved := strings.CutPrefix(root, executionRootPrefix)
		if !reserved {
			continue
		}
		provenance, _ := s.project.Root(root)
		result, exists := s.project.Root(name)
		if !exists {
			continue
		}
		readText := func(key string) string {
			if value := rt.DictionaryStringEntry(provenance, key); value != nil {
				text, _ := value.Text()
				return text
			}
			return ""
		}
		readInteger := func(key string) int64 {
			if value := rt.DictionaryStringEntry(provenance, key); value != nil {
				number, _ := value.Integer()
				return number
			}
			return 0
		}
		resultID, runID := readInteger("result-id"), readInteger("run-id")
		verdict := readText("verdict")
		agentRef, queryRef := readText("agent"), readText("query")
		if readText("schema") != acceptedResultSchema || readText("project") != s.project.ID() ||
			resultID != int64(result.ID()) || runID <= 0 || verdict != "passed" || agentRef == "" || queryRef == "" {
			continue
		}
		outcome, _ := rt.Preview(result, 200, 8, 4096)
		s.savedExecutions = append(s.savedExecutions, SavedExecution{
			Name: name, RunID: runID, Agent: agentRef, Query: queryRef, Verdict: verdict,
			Provider: readText("provider"), Model: readText("model"), Outcome: outcome,
		})
	}
}

// Observe returns workspace metadata and the latest run's detached outcome together.
//
// Implements: J-10@1/AC-03, J-10@1/AC-05, J-10@7/AC-20.
func (s *Service) Observe() (State, *agent.Record, *object.PreviewNode, []string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return s.state, nil, nil, nil, ""
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	record := s.run.Snapshot()
	return s.state, &record, clonePreview(s.preview), append([]string(nil), s.trace...), s.transcript.String()
}
