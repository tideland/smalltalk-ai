package workspace

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
)

// TestMarkdownStructureLearning verifies evidence for a streamed Markdown run
// whose background learning requests keep and then improve the Brief.
//
// Verifies: J-12@1/AC-07, J-12@1/AC-09.
func TestMarkdownStructureLearning(t *testing.T) {
	const original = "Number headings hierarchically starting from 1. Treat level two headings as children of the preceding level one heading."
	const improvement = " Include every Markdown heading exactly once."
	var requests atomic.Int32
	s := NewWithStreamingModelExecution(nil, "fixture", func(_ context.Context, prompt string, publish func(string)) (string, error) {
		reply := `{"sections":[]}`
		if strings.HasPrefix(prompt, "Revise the Brief") {
			if !strings.Contains(prompt, "missed a heading") {
				t.Error("learning request omitted the Markdown improvement instruction")
			}
			reply = original + "\n"
			if requests.Add(1) == 2 {
				reply = original + improvement
			}
		}
		publish(reply)
		return reply, nil
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	check(t, s.Open(filepath.Join(t.TempDir(), "markdown-learning.db"), true))
	revision, err := s.StageMarkdownExample()
	check(t, err)
	check(t, s.SetBriefLearn("MarkdownStructure", true))
	run, err := s.StartEntry(agent.Reference{Identifier: revision.Identifier, Version: revision.Version})
	check(t, err)
	record := waitModelRun(t, s, run, agent.Succeeded)
	evaluation := s.LearningEvaluation(record)
	if evaluation == nil || evaluation.Brief.Identifier != "MarkdownStructure" || evaluation.State != "Learning starts after Finish run." {
		t.Fatalf("unexpected learning evidence before Finish: %+v", evaluation)
	}
	check(t, s.Release())
	for deadline := time.Now().Add(time.Second); ; {
		evaluation = s.LearningEvaluation(record)
		if evaluation != nil && evaluation.State == "Learning kept the current revision." {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("unexpected final learning evidence: %+v", evaluation)
		}
		time.Sleep(time.Millisecond)
	}
	if _, found, err := s.Revision("brief", "MarkdownStructure", 2); found || err != nil {
		t.Fatalf("an unchanged reply created a revision: found=%t err=%v", found, err)
	}
	run, err = s.StartEntry(agent.Reference{Identifier: revision.Identifier, Version: revision.Version})
	check(t, err)
	record = waitModelRun(t, s, run, agent.Succeeded)
	check(t, s.Release())
	for deadline := time.Now().Add(time.Second); ; {
		evaluation = s.LearningEvaluation(record)
		if evaluation != nil && strings.Contains(evaluation.State, "MarkdownStructure@2 staged") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected learned revision evidence: %+v", evaluation)
		}
		time.Sleep(time.Millisecond)
	}
	learned, found, err := s.Revision("brief", "MarkdownStructure", 2)
	check(t, err)
	if !found || learned.Text != original+improvement {
		t.Fatalf("unexpected learned revision: %+v", learned)
	}

}
