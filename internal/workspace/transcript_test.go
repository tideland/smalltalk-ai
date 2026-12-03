package workspace

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestTranscriptDuringRun verifies intermediate output while completion is pending and the final Inspector result.
//
// Verifies: J-10@7/AC-19, J-10@7/AC-20.
func TestTranscriptDuringRun(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	s := NewWithModelExecution(nil, "fake", func(ctx context.Context, _ string) (string, error) {
		close(entered)
		select {
		case <-resume:
			return "result", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	check(t, s.Open(filepath.Join(t.TempDir(), "output.db"), true))
	query, executionAgent, err := ModelExampleDefinition()
	check(t, err)
	definition, _, err := smalltalk.Decode(query.Text)
	check(t, err)
	definition.Workspace = "Transcript show: 'before'. Model complete: 'prompt'"
	query.Text, err = smalltalk.Encode(definition)
	check(t, err)
	check(t, s.Stage(query))
	check(t, s.Stage(executionAgent))
	run, err := s.StartSource(agent.Reference{Identifier: executionAgent.Identifier, Version: 1},
		agent.Reference{Identifier: query.Identifier, Version: 1})
	check(t, err)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("completion did not start")
	}
	state, _, preview, _, transcript := s.Observe()
	if !state.Borrowed || transcript != "before\n" || preview != nil {
		t.Fatalf("unexpected in-flight observation: %+v %q %v", state, transcript, preview)
	}
	close(resume)
	waitModelRun(t, s, run, agent.Succeeded)
	_, _, preview, _, transcript = s.Observe()
	if preview == nil || preview.Value != "result" || transcript != "before\n" {
		t.Fatalf("unexpected output or result: %q %v", transcript, preview)
	}
	check(t, s.Release())
	check(t, s.Close(true))
	_, _, _, _, transcript = s.Observe()
	if transcript != "" {
		t.Fatalf("closed project retained output: %q", transcript)
	}
}
