package workspace

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// Navigation lists the latest staged definitions and durable execution names.
//
// Implements: J-10@1/AC-01, J-10@1/AC-04, J-11@1/AC-01, J-11@6/AC-19.
type Navigation struct {
	Agents, Queries, Briefs []agent.Reference
	Saved, Documents        []string
	Labels                  map[string]string
}

// CompletionReference identifies the model and exact Brief revisions sent in one call.
//
// Implements: J-12@1/AC-05, J-16@4/AC-16.
type CompletionReference struct {
	Provider          string `json:",omitempty"`
	Connection, Model string
	Briefs            []agent.Reference
}

// SavedExecution describes an accepted result and its durable provenance.
//
// Implements: J-10@1/AC-04, J-11@1/AC-03, J-11@6/AC-18, J-12@1/AC-05.
type SavedExecution struct {
	Name, Agent, Query, Brief, Provider, Model, Verdict string
	Label                                               string                `json:",omitempty"`
	Briefs                                              []agent.Reference     `json:",omitempty"`
	Completions                                         []CompletionReference `json:",omitempty"`
	RunID                                               int64
	Outcome                                             *object.PreviewNode
}

// ModelConfiguration identifies the supported provider and its configured model, if any.
//
// Implements: J-10@1/AC-06, J-10@2/AC-08, J-16@4/AC-15.
type ModelConfiguration struct {
	Connection      string   `json:",omitempty"`
	Agents          []string `json:",omitempty"`
	AgentError      string   `json:",omitempty"`
	Provider, Model string
}

// ModelConfiguration reports configured execution without contacting the provider.
//
// Implements: J-10@1/AC-06, J-10@2/AC-08, J-16@4/AC-15.
func (s *Service) ModelConfiguration() ModelConfiguration {
	config := ModelConfiguration{Provider: "OpenAI"}
	if s.adapterError != nil {
		config.AgentError = s.adapterError.Error()
	}
	for _, a := range s.activeAgents() {
		config.Agents = append(config.Agents, a.Name)
	}
	handle, complete, _ := s.defaultModel()
	if complete != nil || handle.Connection != "environment" {
		config.Model = strings.TrimSpace(handle.Model)
	}
	if handle.Provider != "" {
		config.Connection = handle.Connection
		config.Provider = handle.Provider
	}
	return config
}

// Navigation returns detached metadata, using the catalog captured before a run while borrowed.
//
// Implements: J-10@1/AC-01, J-10@1/AC-04, J-10@1/AC-05, J-11@1/AC-01, J-11@6/AC-19.
func (s *Service) Navigation() (Navigation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runner != nil {
		return Navigation{
			Agents: slices.Clone(s.borrowedCatalog.Agents), Queries: slices.Clone(s.borrowedCatalog.Queries),
			Labels: maps.Clone(s.borrowedCatalog.Labels), Saved: slices.Clone(s.borrowedCatalog.Saved), Documents: slices.Clone(s.borrowedCatalog.Documents), Briefs: slices.Clone(s.borrowedCatalog.Briefs),
		}, nil
	}
	if err := s.access(); err != nil {
		return Navigation{}, err
	}
	return s.navigation(), nil
}

// navigation reads the project catalog while the service lock and ownership are held.
//
// Implements: J-10@1/AC-01, J-10@1/AC-04, J-10@1/AC-05, J-11@1/AC-01, J-11@6/AC-19, J-14@1/AC-03.
func (s *Service) navigation() Navigation {
	var catalog Navigation
	revisions := s.project.Revisions()
	titles := activeBriefTitles(s.project)
	for i, revision := range revisions {
		if revision.Kind != "brief" && i+1 < len(revisions) && revisions[i+1].Kind == revision.Kind &&
			revisions[i+1].Identifier == revision.Identifier {
			continue // Revisions are sorted by kind, identifier, and increasing version.
		}
		ref := agent.Reference{Identifier: revision.Identifier, Version: revision.Version}
		switch revision.Kind {
		case "brief":
			if title := briefTitle(s.project, titles, ref.Identifier); title != "" {
				ref.Identifier = title
				catalog.Briefs = append(catalog.Briefs, ref)
			}
		case "agent":
			catalog.Agents = append(catalog.Agents, ref)
		case "query":
			if revision.Text != deletedClassRevision {
				catalog.Queries = append(catalog.Queries, ref)
			}
		}
	}
	for _, root := range s.project.RootNames() {
		if strings.HasPrefix(root, "__") {
			continue
		}
		if provenance, ok := s.project.Root(executionRootPrefix + root); ok {
			if label := s.project.Runtime().DictionaryStringEntry(provenance, "label"); label != nil {
				if text, ok := label.Text(); ok && text != "" {
					if catalog.Labels == nil {
						catalog.Labels = make(map[string]string)
					}
					catalog.Labels[root] = text
				}
			}
		}
		value, _ := s.project.Root(root)
		if content, ok := value.Text(); ok && json.Valid([]byte(content)) {
			catalog.Documents = append(catalog.Documents, root)
		}
	}
	for _, saved := range s.savedExecutions {
		catalog.Saved = append(catalog.Saved, saved.Name)
	}
	return catalog
}

// SavedExecution returns a copy of the named durable result under the ownership guard.
//
// Implements: J-10@1/AC-04, J-10@1/AC-05, J-12@1/AC-05.
func (s *Service) SavedExecution(name string) (SavedExecution, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return SavedExecution{}, err
	}
	for _, saved := range s.savedExecutions {
		if saved.Name == name {
			saved.Outcome = clonePreview(saved.Outcome)
			saved.Briefs = slices.Clone(saved.Briefs)
			saved.Completions = slices.Clone(saved.Completions)
			for i := range saved.Completions {
				saved.Completions[i].Briefs = slices.Clone(saved.Completions[i].Briefs)
			}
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
// Implements: J-10@1/AC-04, J-10@1/AC-05, J-11@1/AC-03, J-11@6/AC-18, J-12@1/AC-05.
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
		var briefs []agent.Reference
		if data := readText("contexts"); data != "" {
			_ = json.Unmarshal([]byte(data), &briefs)
		}
		var completions []CompletionReference
		if data := readText("completions"); data != "" {
			var entries []struct {
				CompletionReference
				Contexts []agent.Reference
			}
			if json.Unmarshal([]byte(data), &entries) == nil {
				for _, entry := range entries {
					if entry.Briefs == nil {
						entry.Briefs = entry.Contexts
					}
					completions = append(completions, entry.CompletionReference)
				}
			}
		}
		s.savedExecutions = append(s.savedExecutions, SavedExecution{
			Name: name, Label: readText("label"), Briefs: briefs, Completions: completions, RunID: runID, Agent: agentRef, Query: queryRef, Verdict: verdict,
			Brief: readText("context"), Provider: readText("provider"), Model: readText("model"), Outcome: outcome,
		})
	}
}

// Observe returns workspace metadata and the latest run's detached outcome together.
//
// Implements: J-10@1/AC-03, J-10@1/AC-05, J-10@7/AC-20, J-12@1/AC-09.
func (s *Service) Observe() (State, *agent.Record, *object.PreviewNode, []string, string, string, []CompletionReference) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return s.state, nil, nil, nil, "", "", nil
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	record := s.run.Snapshot()
	completions := slices.Clone(s.completions)
	for i := range completions {
		completions[i].Briefs = slices.Clone(completions[i].Briefs)
	}
	return s.state, &record, clonePreview(s.preview), append([]string(nil), s.trace...), s.transcript.String(), s.modelOutput.String(), completions
}

// rebindExecutionScopes moves saved execution provenance into the copied project.
//
// Implements: J-14@1/AC-05.
func rebindExecutionScopes(copy *project.Project, sourceScope string) error {
	rt := copy.Runtime()
	for _, name := range copy.RootNames() {
		if !strings.HasPrefix(name, executionRootPrefix) {
			continue
		}
		value, _ := copy.Root(name)
		scope := rt.DictionaryStringEntry(value, "project")
		if scope == nil {
			continue
		}
		if text, _ := scope.Text(); text == sourceScope {
			if _, err := rt.Send(value, "at:put:", rt.String("project"), rt.String(copy.ID())); err != nil {
				return err
			}
		}
	}
	return nil
}

// HistoricalBrief opens an exact Brief revision recorded by a saved execution.
//
// Implements: J-14@1/AC-03.
func (s *Service) HistoricalBrief(execution string, ref agent.Reference) (project.Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return project.Revision{}, err
	}
	for _, saved := range s.savedExecutions {
		if saved.Name != execution {
			continue
		}
		recorded := slices.Contains(saved.Briefs, ref)
		for _, completion := range saved.Completions {
			recorded = recorded || slices.Contains(completion.Briefs, ref)
		}
		if recorded {
			if revision, ok := s.project.Revision("brief", ref.Identifier, ref.Version); ok {
				if title, ok := s.project.Root(briefHistoryTitlePrefix + ref.Identifier); ok {
					revision.Identifier, _ = title.Text()
				}
				return revision, nil
			}
		}
		break
	}
	return project.Revision{}, fmt.Errorf("saved execution does not reference Brief %s@%d", ref.Identifier, ref.Version)
}
