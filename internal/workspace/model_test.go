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
// Verifies: J-09@1/AC-01, J-09@1/AC-02, J-09@1/AC-04, J-09@1/AC-06, J-16@1/AC-01.
func TestModelReviewNotes(t *testing.T) {
	calls := make(chan string, 4)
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
		const want = "Task: Summarize these release review notes in two short bullets:\nCheck the backup procedure.\nDocument the rollback procedure."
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

// TestModelRunFailures verifies the run boundary, four-call allowance across
// blocks, result verification, cancellation, and editing after failure.
//
// Verifies: J-09@1/AC-01, J-09@1/AC-03, J-09@1/AC-04, J-09@1/AC-06, J-12@1/AC-04.
func TestModelRunFailures(t *testing.T) {
	for _, tc := range []struct {
		name, source, problem string
		calls                 int
		state                 agent.State
	}{
		{"local", `Model complete: 'notes'`, "requires a configured", 0, agent.Failed},
		{"unconfigured", `Model complete: 'notes'`, "OPENAI_MODEL", 0, ""},
		{"type", `Model complete: 42`, "nonblank", 0, agent.Failed},
		{"blank", `Model complete: '  '`, "nonblank", 0, agent.Failed},
		{"limit", `[Model complete: 'first'] value. Model complete: 'second'. Model complete: 'third'. Model complete: 'fourth'. Model complete: 'fifth'`, "at most four", 4, agent.Failed},
		{"provider", `Model complete: 'notes'`, "test provider declined", 1, agent.Failed},
		{"verify", `Model complete: 'notes'. 42`, "", 1, agent.Failed},
		{"cancel", `Model complete: 'notes'`, "context canceled", 1, agent.Cancelled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := make(chan string, 4)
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

// TestModelReviewSuite runs both specialized queries before their base has run
// and verifies the hierarchy can be rebuilt after reopening the project.
//
// Verifies: J-10@2/AC-09, J-10@2/AC-10.
func TestModelReviewSuite(t *testing.T) {
	prompts := make(chan string, 4)
	s := NewWithModelExecution(nil, "fake-model", func(_ context.Context, prompt string) (string, error) {
		prompts <- prompt
		return "review report", nil
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "suite.db")
	must(s.Open(path, true))
	_, strategy, err := s.StageModelExample()
	must(err)
	agentRef := agent.Reference{Identifier: strategy.Identifier, Version: strategy.Version}
	runSpecializations := func() {
		t.Helper()
		for _, tc := range []struct{ identifier, instruction string }{
			{riskReviewExample, "operational risks"},
			{followUpReviewExample, "follow-up checklist"},
		} {
			run, err := s.StartSource(agentRef, agent.Reference{Identifier: tc.identifier, Version: 1})
			must(err)
			waitModelRun(t, s, run, agent.Succeeded)
			_, record, preview, trace, _, _, _ := s.Observe()
			if record.Query.Identifier != tc.identifier || preview == nil || preview.Value != "review report" {
				t.Fatalf("unexpected execution for %s: %+v, outcome %+v", tc.identifier, record, preview)
			}
			if !strings.Contains(strings.Join(trace, "\n"), "superclass query review-notes-model@2\n") {
				t.Fatalf("missing inherited query reference in trace: %v", trace)
			}
			select {
			case prompt := <-prompts:
				if !strings.Contains(prompt, tc.instruction) {
					t.Fatalf("%s prompt = %q", tc.identifier, prompt)
				}
			default:
				t.Fatalf("no completion called for %s", tc.identifier)
			}
			must(s.Release())
		}
	}
	runSpecializations()
	must(s.Save())
	must(s.Close(false))
	must(s.Open(path, false))
	runSpecializations()
}

// TestModelSuiteConflict verifies a later conflicting definition prevents the
// demo from adding any of its earlier definitions to the project.
//
// Verifies: J-10@2/AC-09, J-10@2/AC-10.
func TestModelSuiteConflict(t *testing.T) {
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	if err := s.Open(filepath.Join(t.TempDir(), "conflict.db"), true); err != nil {
		t.Fatal(err)
	}
	if err := s.Stage(project.Revision{Kind: "query", Identifier: followUpReviewExample, Version: 1, Text: "existing definition"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.StageModelExample(); !errors.Is(err, project.ErrConflict) {
		t.Fatalf("stage suite: %v", err)
	}
	catalog, err := s.Navigation()
	if err != nil || len(catalog.Queries) != 1 || len(catalog.Agents) != 0 {
		t.Fatalf("partial demo staged: %+v (%v)", catalog, err)
	}
}

// TestStructuredRiskDemo verifies the decoded report and its accepted result after reopen.
//
// Verifies: J-10@5/AC-17, J-10@8/AC-23.
func TestStructuredRiskDemo(t *testing.T) {
	s := NewWithModelExecution(nil, "fake-model", func(_ context.Context, prompt string) (string, error) {
		if !strings.Contains(prompt, "JSON object") {
			return "", errors.New("expected a structured reply request")
		}
		return `{"risks":[{"description":"Restore untested","mitigation":"Run restore test"}]}`, nil
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "risks.db")
	must(s.Open(path, true))
	_, strategy, err := s.StageModelExample()
	must(err)
	run, err := s.StartSource(agent.Reference{Identifier: strategy.Identifier, Version: strategy.Version},
		agent.Reference{Identifier: riskReviewExample, Version: 3})
	must(err)
	record := waitModelRun(t, s, run, agent.Succeeded)
	_, _, _, _, transcript, _, _ := s.Observe()
	if transcript != "Requesting a risk review...Risks found: 1" {
		t.Fatalf("unexpected demo transcript: %q", transcript)
	}
	must(s.Release())
	must(s.AcceptResult("riskReport", false, record.ID))
	must(s.Save())
	must(s.Close(false))
	must(s.Open(path, false))
	saved, err := s.SavedExecution("riskReport")
	must(err)
	preview, err := json.Marshal(saved.Outcome)
	must(err)
	for _, fragment := range []string{"riskCount", "risks", "mitigations", "Run restore test"} {
		if !strings.Contains(string(preview), fragment) {
			t.Errorf("missing %q in saved outcome %s", fragment, preview)
		}
	}
	if saved.Query != riskReviewExample+"@3" || saved.Model != "fake-model" {
		t.Fatalf("unexpected saved provenance: %+v", saved)
	}
}
