package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// waitModelRun waits for a terminal state and for automatic release after an
// unsuccessful run, with a bound on both transitions.
//
// Implements: J-09@1/AC-06.
func waitModelRun(t *testing.T, s *Service, run *agent.Run, expected agent.State) agent.Record {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	record, err := run.Wait(ctx)
	if record.State != expected {
		t.Fatalf("run state = %s, expected %s: %v", record.State, expected, err)
	}
	if expected != agent.Succeeded {
		for s.Snapshot().Borrowed {
			select {
			case <-ctx.Done():
				t.Fatal("workspace kept borrowing after terminal run")
			case <-time.After(time.Millisecond):
			}
		}
	}
	return record
}

// TestModelReviewNotes verifies exact staged revisions, the explicit prompt,
// acceptance and durable provenance, and side-effect-free reopen and inspect.
//
// Verifies: J-09@1/AC-01, J-09@1/AC-02, J-09@1/AC-04, J-09@1/AC-06.
func TestModelReviewNotes(t *testing.T) {
	calls := make(chan string, 2)
	s := NewWithModelExecution(nil, "fake-model", func(ctx context.Context, prompt string) (string, error) {
		if _, ok := ctx.Deadline(); !ok {
			return "", errors.New("missing run deadline")
		}
		calls <- prompt
		return "Check backups and document the rollback.", nil
	})
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "notes.db")
	query, executionAgent, err := ModelExampleDefinition()
	if err != nil {
		t.Fatal(err)
	}
	newQuery := query
	newQuery.Version = 2
	newQuery.Text = strings.ReplaceAll(newQuery.Text, "Check the backup procedure.", "A later revision.")
	newAgent := executionAgent
	newAgent.Version = 2
	newAgent.Text = localStrategy
	if err := s.Open(path, true); err != nil {
		t.Fatal(err)
	}
	for _, revision := range []project.Revision{query, newQuery, executionAgent, newAgent} {
		if err := s.Stage(revision); err != nil {
			t.Fatal(err)
		}
	}
	agentRef := agent.Reference{Identifier: executionAgent.Identifier, Version: 1}
	queryRef := agent.Reference{Identifier: query.Identifier, Version: 1}
	run, err := s.StartSource(agentRef, queryRef)
	if err != nil {
		t.Fatal(err)
	}
	record := waitModelRun(t, s, run, agent.Succeeded)
	select {
	case prompt := <-calls:
		const want = "Summarize these release review notes in two short bullets:\nCheck the backup procedure.\nDocument the rollback procedure."
		if prompt != want {
			t.Fatalf("sent prompt = %q", prompt)
		}
	default:
		t.Fatal("provider received no prompt")
	}
	if record.Query != queryRef || record.Agent != agentRef || !record.Verdict.Passed {
		t.Fatalf("unexpected record: %+v", record)
	}
	if err := s.Release(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InspectRoot("summary"); err == nil {
		t.Fatal("run implicitly accepted its result")
	}
	if err := s.AcceptResult("summary", false, record.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(false); err != nil {
		t.Fatal(err)
	}
	if err := s.Open(path, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"summary":              {"Check backups and document the rollback."},
		"__executions/summary": {"fake-model", "OpenAI", "review-notes-model@1", "openai-smalltalk@1"},
	} {
		node, err := s.InspectRoot(name)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(node)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range want {
			if !strings.Contains(string(raw), value) {
				t.Fatalf("%s missing from %s", value, raw)
			}
		}
	}
	if len(calls) != 0 {
		t.Fatal("unexpected provider call during reopen or inspection")
	}

	// The newer agent revision runs locally even though this workspace has a provider.
	run, err = s.StartSource(agent.Reference{Identifier: executionAgent.Identifier, Version: 2}, queryRef)
	if err != nil {
		t.Fatal(err)
	}
	failed := waitModelRun(t, s, run, agent.Failed)
	if err := s.AcceptResult("summary", true, failed.ID); err == nil {
		t.Fatal("an unsuccessful run replaced the accepted result")
	}
	node, err := s.InspectRoot("summary")
	if err != nil || node.Value != "Check backups and document the rollback." || len(calls) != 0 {
		t.Fatalf("local failure changed the accepted result or called the provider: %v", err)
	}
}

// TestModelRunFailures verifies the run boundary, single-call allowance across
// blocks, result verification, cancellation, and editing after failure.
//
// Verifies: J-09@1/AC-01, J-09@1/AC-03, J-09@1/AC-04, J-09@1/AC-06.
func TestModelRunFailures(t *testing.T) {
	for _, tc := range []struct {
		name, source, problem string
		calls                 int
		state                 agent.State
	}{
		{"local", `Model complete: 'notes'`, "requires a configured", 0, agent.Failed},
		{"unconfigured", `Model complete: 'notes'`, "OPENAI_MODEL", 0, ""},
		{"type", `Model complete: 42`, "nonblank String", 0, agent.Failed},
		{"blank", `Model complete: '  '`, "nonblank String", 0, agent.Failed},
		{"once", `[Model complete: 'first'] value. Model complete: 'second'`, "once per run", 1, agent.Failed},
		{"provider", `Model complete: 'notes'`, "test provider declined", 1, agent.Failed},
		{"verify", `Model complete: 'notes'. 42`, "", 1, agent.Failed},
		{"cancel", `Model complete: 'notes'`, "context canceled", 1, agent.Cancelled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := make(chan string, 2)
			completion := func(ctx context.Context, prompt string) (string, error) {
				calls <- prompt
				switch tc.name {
				case "provider":
					return "", errors.New("test provider declined")
				case "cancel":
					<-ctx.Done()
					return "", ctx.Err()
				default:
					return "Summary.", nil
				}
			}
			if tc.name == "unconfigured" {
				completion = nil
			}
			s := NewWithModelExecution(nil, "fake-model", completion)
			defer s.Shutdown()
			if err := s.Open(filepath.Join(t.TempDir(), "notes.db"), true); err != nil {
				t.Fatal(err)
			}
			query, executionAgent, err := ModelExampleDefinition()
			if err != nil {
				t.Fatal(err)
			}
			definition, _, err := smalltalk.Decode(query.Text)
			if err != nil {
				t.Fatal(err)
			}
			definition.Workspace = tc.source
			query.Text, err = smalltalk.Encode(definition)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "local" {
				executionAgent.Text = localStrategy
			}
			for _, revision := range []project.Revision{query, executionAgent} {
				if err := s.Stage(revision); err != nil {
					t.Fatal(err)
				}
			}
			run, err := s.StartSource(agent.Reference{Identifier: executionAgent.Identifier, Version: 1}, agent.Reference{Identifier: query.Identifier, Version: 1})
			if tc.state == "" {
				if err == nil || !strings.Contains(err.Error(), tc.problem) || len(calls) != 0 {
					t.Fatalf("unexpected unconfigured outcome: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "cancel" {
				select {
				case <-calls:
				case <-time.After(3 * time.Second):
					t.Fatal("provider did not start")
				}
				if err := s.Cancel(); err != nil {
					t.Fatal(err)
				}
			}
			record := waitModelRun(t, s, run, tc.state)
			count := len(calls)
			if tc.name == "cancel" {
				count++
			}
			if count != tc.calls {
				t.Fatalf("provider calls = %d, want %d", count, tc.calls)
			}
			if tc.problem != "" && (record.Err == nil || !strings.Contains(record.Err.Error(), tc.problem)) {
				t.Fatalf("unexpected diagnostic: %v", record.Err)
			}
			if tc.name == "verify" && (!record.VerificationCompleted || record.Verdict.Passed || !strings.Contains(strings.Join(record.Verdict.Findings, ""), "nonblank String")) {
				t.Fatalf("unexpected verdict: %+v", record)
			}
			if err := s.AcceptResult("summary", true, record.ID); err == nil {
				t.Fatal("accepted unsuccessful result")
			}
			query.Version++
			if err := s.Stage(query); err != nil {
				t.Fatalf("could not resume editing: %v", err)
			}
		})
	}
}
