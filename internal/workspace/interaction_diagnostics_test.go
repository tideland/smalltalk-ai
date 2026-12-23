package workspace

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestAgentDiagnostics verifies the complete ACP form round trip, including
// the permission denial, without recording session IDs or private tool content.
//
// Verifies: J-20@1/AC-10, J-20@1/AC-12, J-20@1/AC-14, J-20@1/AC-17.
func TestAgentDiagnostics(t *testing.T) {
	scope := &smalltalk.AgentScope{Adapters: []acp.Adapter{configureACP(t)}}
	defer scope.Close()
	parent, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx, rec := diagnostics.New(parent, "Workspace")
	ctx = acp.WithInteraction(ctx, acp.Interaction{Ask: func(context.Context, string, string, acp.Form) (acp.Answer, error) {
		return acp.Answer{Action: "accept", Content: map[string]string{"topic": "März", "style": "brief"}}, nil
	}})
	_, _, err := smalltalk.ExecuteWithPromptBriefs(ctx, classlib.NewRuntime(), `Agent complete: 'form:accept'`, "turn@1", nil, smalltalk.TranscriptOutput{}, nil, nil, smalltalk.TextFiles{}, smalltalk.PromptBriefAccess{Agents: scope})
	check(t, err)
	record := rec.Finish(err)
	if len(record.Interactions) != 8 {
		t.Fatalf("expected one request and seven activity records, got %d", len(record.Interactions))
	}
	event := record.Interactions[0]
	if event.Kind != "Agent" || event.Details["response"] != "turn 1" || event.Details["submitted"] != "form:accept" || event.Details["agent"] != "Fixture" || event.Outcome != "success" {
		t.Error("wrong Agent interaction")
	}
	b, err := json.Marshal(record)
	check(t, err)
	for _, want := range []string{"Inspect", "Which report?", "März", "denied"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, secret := range []string{"not public", "fixture", "hidden"} {
		if strings.Contains(string(b), secret) {
			t.Error("retained private ACP data")
		}
	}
}

// TestBankDiagnostics distinguishes decoder failure from cancellation, checks
// callback rollback, and verifies that reading and clearing never repeat a call.
//
// Verifies: J-20@1/AC-01, J-20@1/AC-03, J-20@1/AC-10, J-20@1/AC-11, J-20@1/AC-13, J-20@1/AC-14, J-20@1/AC-17, J-20@1/AC-18.
func TestBankDiagnostics(t *testing.T) {
	const key = "SENTINEL-key-987"
	t.Setenv("STAI_ACP_AGENTS", "")
	calls := 0
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := NewWithModelExecution(nil, "fixture", func(ctx context.Context, prompt string) (string, error) {
		calls++
		if calls == 2 {
			cancel()
			return "", ctx.Err()
		}
		return "malformed JSON " + key, nil
	})
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "bank.db")
	check(t, s.ConfigureProviders(filepath.Dir(path), key))
	check(t, s.Open(path, true))
	id := s.Snapshot().ID
	check(t, s.StageBank(id))
	check(t, s.Save())
	run, err := s.StartEntry(agent.Reference{Identifier: "DemoApplication", Version: 1})
	check(t, err)
	entry := waitModelRun(t, s, run, agent.Succeeded)
	panel, err := s.OpenRunUI(entry.ID)
	check(t, err)
	for i, want := range []string{"failure", "cancelled"} {
		_, err = s.DispatchUI(ctx, panel.ID, panel.Children[0].ID, "", nil)
		if err == nil {
			t.Fatal("expected unsuccessful callback")
		}
		current := s.CurrentUI()
		if current.ID != panel.ID || current.Children[1].Text != panel.Children[1].Text || current.Children[2].Hidden != panel.Children[2].Hidden {
			t.Fatal("callback failed to restore application")
		}
		for range 2 {
			view, err := s.Diagnostics(id, false)
			check(t, err)
			if len(view.Records) != i+2 {
				t.Fatalf("unexpected history length %d", len(view.Records))
			}
			raw := view.Records[i+1]
			if strings.Contains(string(raw), key) {
				t.Fatal("leaked credential in malformed response or frame")
			}
			var record diagnostics.Record
			check(t, json.Unmarshal(raw, &record))
			if record.Outcome != want || len(record.Interactions) != 2 {
				t.Fatalf("expected %s, got %s (%d interactions), %v", want, record.Outcome, len(record.Interactions), record.Error)
			}
			mcp, model := record.Interactions[0], record.Interactions[1]
			if mcp.Kind != "MCP" || mcp.Outcome != "success" || mcp.Details["tool"] != "statement" || mcp.Details["connection"] != "DemoBank" || mcp.Details["result"] == nil || mcp.Details["arguments"] == nil {
				t.Fatal("lost MCP statement evidence")
			}
			if model.Kind != "Model" || model.Details["model"] != "fixture" || model.Details["provider"] != "OpenAI" || model.Details["connection"] != "environment" {
				t.Fatal("lost model identity")
			}
			if model.Site.Line < 1 || mcp.Site.Line < 1 {
				t.Errorf("lost call sites: %+v %+v", model.Site, mcp.Site)
			}
			if i == 0 && (model.Outcome != "success" || model.Details["response"] != "malformed JSON [redacted]" || !strings.Contains(string(raw), "DemoBookingSchema@1")) {
				t.Fatal("local parsing failure obscured successful reply")
			}
			if i == 1 && model.Outcome != "cancelled" {
				t.Fatal("model cancellation not recorded")
			}
		}
	}
	view, err := s.Diagnostics(id, true)
	check(t, err)
	if len(view.Records) != 0 || calls != 2 {
		t.Fatal("unexpected replay or incomplete clear")
	}
	_, err = s.CloseUI(panel.ID)
	check(t, err)
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	view, err = s.Diagnostics(s.Snapshot().ID, false)
	check(t, err)
	if len(view.Records) != 0 || calls != 2 {
		t.Fatal("history crossed project lifetime")
	}
}
