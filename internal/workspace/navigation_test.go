package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// TestExecutionNavigation checks staged definitions, ownership, exact run
// references, and durable accepted results across a reused run ID.
//
// Verifies: J-10@1/AC-01, J-10@1/AC-03, J-10@1/AC-04, J-10@1/AC-05, J-10@1/AC-06, J-10@1/AC-07.
func TestExecutionNavigation(t *testing.T) {
	calls := 0
	s := NewWithModelExecution(nil, "fake-model", func(context.Context, string) (string, error) {
		calls++
		return "Accepted report", nil
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "navigation.db")
	must(s.Open(path, true))
	localQuery, localAgent, err := ExampleDefinition()
	must(err)
	modelQuery, modelAgent, err := ModelExampleDefinition()
	must(err)
	for _, revision := range []project.Revision{localQuery, localAgent, modelQuery, modelAgent} {
		must(s.Stage(revision))
	}
	ref := func(revision project.Revision) agent.Reference {
		return agent.Reference{Identifier: revision.Identifier, Version: revision.Version}
	}
	run, err := s.StartSource(ref(modelAgent), ref(modelQuery))
	must(err)
	detached, err := s.Navigation()
	must(err)
	if len(detached.Agents) != 2 || len(detached.Queries) != 2 {
		t.Fatalf("borrowed catalog = %+v", detached)
	}
	detached.Agents[0].Identifier = "changed"
	detached, err = s.Navigation()
	must(err)
	if detached.Agents[0] != ref(localAgent) {
		t.Fatalf("caller changed borrowed catalog: %+v", detached)
	}
	if _, err := s.SavedExecution("report"); !errors.Is(err, ErrBusy) {
		t.Fatalf("borrowed inspection returned %v", err)
	}
	if got := s.ModelConfiguration(); got != (ModelConfiguration{Provider: "OpenAI", Model: "fake-model"}) {
		t.Fatalf("model configuration = %+v", got)
	}
	first := waitModelRun(t, s, run, agent.Succeeded)
	must(s.Release())
	laterQuery, laterAgent := modelQuery, modelAgent
	laterQuery.Version++
	laterAgent.Version++
	must(s.Stage(laterQuery))
	must(s.Stage(laterAgent))
	want := Navigation{
		Agents:  []agent.Reference{ref(localAgent), ref(laterAgent)},
		Queries: []agent.Reference{ref(localQuery), ref(laterQuery)},
	}
	catalog, err := s.Navigation()
	must(err)
	if !reflect.DeepEqual(catalog, want) {
		t.Fatalf("staged catalog = %+v, want %+v", catalog, want)
	}
	_, observed, outcome, _, _, _, _ := s.Observe()
	if observed.Agent != ref(modelAgent) || observed.Query != ref(modelQuery) ||
		outcome == nil || outcome.Value != "Accepted report" {
		t.Fatalf("current execution = %+v, outcome = %+v", observed, outcome)
	}
	must(s.AcceptResult("report", false, first.ID))
	catalog, err = s.Navigation()
	must(err)
	if len(catalog.Saved) != 0 {
		t.Fatalf("unsaved acceptance listed as durable: %+v", catalog)
	}
	_, err = s.DeleteClass(localQuery.Identifier, localQuery.Version)
	must(err)
	must(s.Save())
	must(s.Close(false))
	must(s.Open(path, false))
	catalog, err = s.Navigation()
	must(err)
	want.Queries = []agent.Reference{ref(laterQuery)}
	want.Saved = []string{"report"}
	if !reflect.DeepEqual(catalog, want) || s.RunSnapshot() != nil {
		t.Fatalf("reopened catalog = %+v, want %+v and no current run", catalog, want)
	}
	saved, err := s.SavedExecution("report")
	must(err)
	if saved.Agent != "openai-smalltalk@1" || saved.Query != "review-notes-model@1" ||
		saved.Provider != "OpenAI" || saved.Model != "fake-model" || saved.RunID != int64(first.ID) ||
		saved.Outcome == nil || saved.Outcome.Value != "Accepted report" || calls != 1 {
		t.Fatalf("saved execution = %+v, provider calls = %d", saved, calls)
	}
	run, err = s.StartSource(ref(laterAgent), ref(laterQuery))
	must(err)
	second := waitModelRun(t, s, run, agent.Succeeded)
	must(s.Release())
	if second.ID != first.ID || second.Query == first.Query {
		t.Fatalf("expected reused run ID with another query revision, got %+v", second)
	}
	must(s.AcceptResult("report", true, second.ID))
	saved, err = s.SavedExecution("report")
	must(err)
	if saved.Query != "review-notes-model@1" {
		t.Fatalf("unsaved replacement changed saved execution: %+v", saved)
	}
	must(s.Save())
	saved, err = s.SavedExecution("report")
	must(err)
	if saved.Query != "review-notes-model@2" {
		t.Fatalf("saved replacement failed: %+v", saved)
	}
}
