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
// Verifies: J-10@7/AC-19, J-10@7/AC-20, J-12@1/AC-09, J-12@1/AC-11.
func TestTranscriptDuringRun(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	s := NewWithStreamingModelExecution(nil, "fake", func(ctx context.Context, _ string, publish func(string)) (string, error) {
		publish("res")
		close(entered)
		select {
		case <-resume:
			publish("ult")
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
	definition.Workspace = "Transcript show: 'discard'. Transcript clear. Transcript show: 'before'. Transcript space. Transcript tab. Transcript show: 'call'. Transcript cr. Model complete: 'prompt'"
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
	state, _, preview, _, transcript, streamed, _ := s.Observe()
	if !state.Borrowed || transcript != "before \tcall\n" || streamed != "res" || preview != nil {
		t.Fatalf("unexpected in-flight observation: %+v %q %v", state, transcript, preview)
	}
	close(resume)
	waitModelRun(t, s, run, agent.Succeeded)
	_, _, preview, _, transcript, streamed, _ = s.Observe()
	if preview == nil || preview.Value != "result" || streamed != "result" || transcript != "before \tcall\n" {
		t.Fatalf("unexpected output or result: %q %v", transcript, preview)
	}
	check(t, s.Release())
	check(t, s.Close(true))
	_, _, _, _, transcript, _, _ = s.Observe()
	if transcript != "" {
		t.Fatalf("closed project retained output: %q", transcript)
	}
}
