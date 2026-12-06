package workspace

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestVerifiedContextEditsAndLearning exercises private revisions, verified staging, and learned provenance.
//
// Verifies: J-12@1/AC-05, J-12@1/AC-06, J-12@1/AC-07.
func TestVerifiedContextEditsAndLearning(t *testing.T) {
	requests := make(chan string, 4)
	service := NewWithModelExecution(nil, "fake", func(_ context.Context, prompt string) (string, error) {
		requests <- prompt
		if strings.HasPrefix(prompt, "Revise the Context") {
			return "Learned style.", nil
		}
		return "Reviewed.", nil
	})
	t.Cleanup(func() { _ = service.Shutdown() })
	path := filepath.Join(t.TempDir(), "contexts.db")
	check(t, service.Open(path, true))
	query, execution, err := ModelExampleDefinition()
	check(t, err)
	check(t, service.Stage(execution))
	definition, _, err := smalltalk.Decode(query.Text)
	check(t, err)
	query.Identifier = "context-workflow"
	run := func(version int, source string, state agent.State) {
		t.Helper()
		definition.Workspace = source
		query.Version = version
		query.Text, err = smalltalk.Encode(definition)
		check(t, err)
		check(t, service.Stage(query))
		active, err := service.StartSource(agent.Reference{Identifier: execution.Identifier, Version: execution.Version}, agent.Reference{Identifier: query.Identifier, Version: version})
		check(t, err)
		waitModelRun(t, service, active, state)
		check(t, service.Release())
	}

	run(1, "Contexts add: 'DiscardMe' contents: 'draft'. 1 unknownMessage", agent.Failed)
	if _, exists, err := service.Revision("context", "DiscardMe", 1); exists || err != nil {
		t.Fatalf("failed run staged a Context: %v", err)
	}

	run(2, "| p | Contexts add: 'Style' contents: 'Plain.'."+
		" Contexts update: 'Style' content: [:text | text , ' Concise.']."+
		" p := Prompt new: 'Review'. p addContext: 'Style' improving: 'Keep useful rules'. Model complete: p", agent.Succeeded)
	select {
	case prompt := <-requests:
		if !strings.Contains(prompt, "(Style@2):\nPlain. Concise.") || strings.Contains(prompt, "Keep useful rules") {
			t.Fatalf("unexpected foreground prompt %q", prompt)
		}
	default:
		t.Fatal("foreground model was not called")
	}
	ref := agent.Reference{Identifier: "Style", Version: 2}
	state, err := service.ContextLearning(ref)
	check(t, err)
	if state.Enabled || len(requests) != 0 {
		t.Fatal("a new Context learned with Learn off")
	}
	check(t, service.SetContextLearn("Style", true))
	run(3, "| p | p := Prompt new: 'Review'. p addContext: 'Style' improving: 'Keep useful rules'. Model complete: p", agent.Succeeded)
	<-requests // The completed foreground request.
	select {
	case request := <-requests:
		if !strings.Contains(request, "Keep useful rules") || !strings.Contains(request, "Reviewed.") {
			t.Fatalf("learning request omitted evidence: %q", request)
		}
	case <-time.After(time.Second):
		t.Fatal("learning request did not start")
	}
	deadline := time.Now().Add(time.Second)
	for {
		revision, exists, err := service.Revision("context", "Style", 3)
		check(t, err)
		if exists {
			if revision != (project.Revision{Kind: "context", Identifier: "Style", Version: 3, Text: "Learned style."}) {
				t.Fatalf("unexpected learned revision %+v", revision)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("learning did not stage a revision")
		}
		time.Sleep(time.Millisecond)
	}
	check(t, service.Save())
	check(t, service.Close(false))
	check(t, service.Open(path, false))
	state, err = service.ContextLearning(agent.Reference{Identifier: "Style", Version: 3})
	check(t, err)
	if !state.Enabled || !strings.Contains(state.Origin, "context-workflow@3") {
		t.Fatalf("learning metadata after reopening: %+v", state)
	}
}
