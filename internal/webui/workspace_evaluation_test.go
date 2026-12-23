package webui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
)

// TestRunWorkspace verifies transient evaluation, rollback, repeated execution and selected class context.
//
// Verifies: J-20@5/AC-25, J-20@1/AC-04, J-20@1/AC-09.
func TestRunWorkspace(t *testing.T) {
	app := startupServer(t, t.TempDir())
	defer app.Stop()
	s := app.Service
	if request(t, app, command{Action: "create", Name: "scratch.db"}).Code != 200 {
		t.Fatal("create")
	}
	if request(t, app, command{Action: "run-workspace", Source: " "}).Code == 200 {
		t.Fatal("blank input accepted")
	}
	evaluate := func(text string, ref agent.Reference, want agent.State) {
		t.Helper()
		res := request(t, app, command{Action: "run-workspace", Source: text, Query: ref})
		if res.Code != 200 {
			t.Fatal(res.Body.String())
		}
		deadline := time.Now().Add(3 * time.Second)
		for s.Snapshot().Borrowed && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		r := s.RunSnapshot()
		if r == nil || !r.Workspace || r.State != want || s.Snapshot().Borrowed {
			t.Fatalf("evaluation: %+v", r)
		}
	}
	evaluate("Transcript show: 'hello'. Diagnostics inspect: (6 * 7)", agent.Reference{}, agent.Succeeded)
	_, _, preview, _, transcript, _, _ := s.Observe()
	if preview.Value != "42" || transcript != "hello" {
		t.Fatal(preview, transcript)
	}
	if _, err := s.AcceptExecution("scratch", s.RunSnapshot().ID); err == nil {
		t.Fatal("draft accepted as saved execution")
	}
	evaluate("'lost' assignRoot: #Lost. [1 / 0] value", agent.Reference{}, agent.Failed)
	if _, err := s.InspectRoot("__application_Lost"); err == nil {
		t.Fatal("failed evaluation leaked mutation")
	}
	history, err := s.Diagnostics(s.Snapshot().ID, false)
	startupOK(t, err)
	if len(history.Records) != 2 || !strings.Contains(string(history.Records[0]), "Inspect") {
		t.Fatal("missing history")
	}
	var failure diagnostics.Record
	startupOK(t, json.Unmarshal(history.Records[1], &failure))
	if len(failure.Frames) != 2 || failure.Frames[0].Revision != "workspace draft" {
		t.Fatal(failure)
	}
	nav, err := s.Navigation()
	startupOK(t, err)
	if len(nav.Queries)+len(nav.Agents) != 0 {
		t.Fatal("transient execution created definitions")
	}
	stageEntry(t, s, "Sample", 1, "run ^ 21")
	evaluate("Sample new run * 2", agent.Reference{Identifier: "entry-Sample", Version: 1}, agent.Succeeded)
	if s.ExecutionPreview().Value != "42" {
		t.Fatal("staged expression ran instead of editor text")
	}
	startupOK(t, s.Save())
	startupOK(t, s.Close(false))
	if request(t, app, command{Action: "open", Name: "scratch.db"}).Code != 200 {
		t.Fatal("reopen")
	}
	nav, err = s.Navigation()
	startupOK(t, err)
	if len(nav.Queries) != 1 || nav.Queries[0].Version != 1 {
		t.Fatal("editor text changed source revisions")
	}
}
