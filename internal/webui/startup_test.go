package webui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
	"github.com/tideland/smalltalk-ai/internal/workspace"
)

// startupServer creates a fresh host for a saved project directory.
//
// Implements: J-17@1/AC-11, J-17@1/AC-13.
func startupServer(t *testing.T, dir string) *Server {
	t.Helper()
	app, err := New(dir, "127.0.0.1:12345", workspace.NewWithSourceExecution(nil))
	startupOK(t, err)
	return app
}

// startupOK reports failures at the caller's verification step.
//
// Implements: J-17@1/AC-11, J-17@1/AC-13.
func startupOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// stageEntry adds a named entry whose class and source identifier differ.
//
// Implements: J-17@1/AC-11.
func stageEntry(t *testing.T, s *workspace.Service, class string, version int, source string) {
	t.Helper()
	text, err := smalltalk.Encode(smalltalk.Definition{Schema: smalltalk.Schema, Class: class, Superclass: "Object", Workspace: "1", Methods: []smalltalk.Method{{Selector: "run", Protocol: "execution", Source: source}}})
	startupOK(t, err)
	startupOK(t, s.Stage(project.Revision{Kind: "query", Identifier: "entry-" + class, Version: version, Text: text}))
}

// TestStartupCopies verifies independent ownership, source histories, object
// state and MCP definitions through direct launch and Workbench reopen.
//
// Verifies: J-17@1/AC-08, J-17@1/AC-11, J-17@1/AC-13, J-17@1/AC-21.
func TestStartupCopies(t *testing.T) {
	dir := t.TempDir()
	initial := filepath.Join(dir, "initial.db")
	app := startupServer(t, dir)
	svc := app.Service
	startupOK(t, svc.Open(initial, true))
	startupOK(t, svc.StageBank(svc.Snapshot().ID))
	startupOK(t, svc.Stage(project.Revision{Kind: "brief", Identifier: "DemoStatementLayout", Version: 2, Text: "Second revision"}))
	stageEntry(t, svc, "BatchEntry", 1, "run\n ^ 1 unknownMessage")
	stageEntry(t, svc, "BatchEntry", 2, "run\n ^ Settings at: 'currency' put: 'EUR'")
	v, err := svc.LaunchUI(t.Context(), `| d | d := Dictionary new. d at: 'currency' put: 'USD'. d assignRoot: #Settings. UIPanel new`, agent.Reference{})
	startupOK(t, err)
	_, err = svc.CloseUI(v.ID)
	startupOK(t, err)
	startupOK(t, svc.Save())
	startupOK(t, app.Stop())
	original, err := os.ReadFile(initial)
	startupOK(t, err)
	scopes := map[string]bool{}
	for _, name := range []string{"north", "south.db"} {
		host := startupServer(t, dir)
		startupOK(t, host.startup(t.Context(), Startup{Project: name, Copy: initial, Direct: true}))
		res := request(t, host, command{Action: "resume-ui"})
		var resumed struct {
			Direct bool
			View   object.UIView
		}
		startupOK(t, json.Unmarshal(res.Body.Bytes(), &resumed))
		if !resumed.Direct || !resumed.View.Application {
			t.Fatalf("expected direct application: %s", res.Body)
		}
		if r := request(t, host, command{Action: "save"}); r.Code != 409 {
			t.Fatalf("external save returned %d", r.Code)
		}
		if r := request(t, host, command{Action: "close-ui", Panel: resumed.View.ID, Version: resumed.View.Version}); r.Code != 200 {
			t.Fatal(r.Body.String())
		}
		select {
		case <-host.done:
		default:
			t.Fatal("direct close did not request shutdown")
		}
		startupOK(t, host.Stop())
	}
	batch := startupServer(t, dir)
	startupOK(t, batch.startup(t.Context(), Startup{Project: "north", Entry: "BatchEntry", Direct: true}))
	select {
	case <-batch.done:
	default:
		t.Fatal("successful batch should finish immediately")
	}
	startupOK(t, batch.Stop())
	edit := startupServer(t, dir)
	startupOK(t, edit.startup(t.Context(), Startup{Project: "north"}))
	stageEntry(t, edit.Service, "BatchEntry", 3, "run\n ^ 42")
	startupOK(t, edit.Service.Stage(project.Revision{Kind: "brief", Identifier: "DemoStatementLayout", Version: 3, Text: "North revision"}))
	startupOK(t, edit.Service.EditMCP(edit.Service.Snapshot().ID, "Kiwi", nil))
	startupOK(t, edit.Service.Save())
	startupOK(t, edit.Stop())
	for _, start := range []Startup{
		{Project: "north", Copy: initial},
		{Project: "initial", Copy: initial},
		{Project: "missing"},
		{Project: "north", Direct: true, Entry: "NoSuchClass"},
		{Project: "north", Direct: true, Entry: "DemoStatement"},
		{Project: "../north"},
		{Direct: true},
	} {
		host := startupServer(t, dir)
		if err := host.startup(t.Context(), start); err == nil || host.Service.RunSnapshot() != nil {
			t.Fatalf("bad startup %+v: %v", start, err)
		}
		startupOK(t, host.Stop())
	}
	for _, name := range []string{"initial", "north", "south"} {
		host := startupServer(t, dir)
		startupOK(t, host.startup(t.Context(), Startup{Project: name}))
		s := host.Service
		id := s.Snapshot().ID
		if id == "" || scopes[id] || s.CurrentUI().ID != 0 || s.RunSnapshot() != nil {
			t.Fatal("unexpected Workbench startup", name, id)
		}
		scopes[id] = true
		brief, err := s.ExportBrief("DemoStatementLayout")
		startupOK(t, err)
		expected, revisions, endpoints := "USD", 2, 2
		if name == "north" {
			expected, revisions, endpoints = "EUR", 3, 1
		}
		if len(brief.Revisions) != revisions || brief.Revisions[1].Text != "Second revision" {
			t.Fatal("Brief history lost", name)
		}
		if _, ok, err := s.Revision("query", "DemoApplication", 1); err != nil || !ok {
			t.Fatal("missing entry", name, err)
		}
		connections, err := s.MCPConnections(id)
		startupOK(t, err)
		if _, ok, err := s.Revision("query", "entry-BatchEntry", 3); err != nil || ok != (name == "north") {
			t.Fatal("class revisions leaked", name, err)
		}
		if len(connections) != endpoints {
			t.Fatal("lost MCP configuration", name)
		}
		view, err := s.LaunchUI(t.Context(), `| p | p:=UIPanel new. p text: (Settings at: 'currency'). p`, agent.Reference{})
		startupOK(t, err)
		if view.Text != expected {
			t.Fatalf("%s currency = %s", name, view.Text)
		}
		startupOK(t, host.Stop())
	}
	data, err := os.ReadFile(initial)
	startupOK(t, err)
	if !bytes.Equal(data, original) {
		t.Fatal("initial project changed")
	}
}

// TestDirectSaveBoundary verifies explicit application Save, subsequent changes,
// transport reconnection and the common Done path independently.
//
// Verifies: J-17@1/AC-10, J-17@1/AC-11, J-17@1/AC-12.
func TestDirectSaveBoundary(t *testing.T) {
	for _, done := range []bool{false, true} {
		dir := t.TempDir()
		initial := startupServer(t, dir)
		s := initial.Service
		startupOK(t, s.Open(filepath.Join(dir, "edit.db"), true))
		stageEntry(t, s, "EditorApp", 1, `run
 | p save edit done |
 p:=UIPanel new application.
 save:=UIButton new.
 save onAction: ['before' assignRoot: #First. p save].
 edit:=UIButton new.
 edit onAction: ['after' assignRoot: #Last].
 done:=UIButton new.
 done onAction: [p close].
 p add: save column: 1 row: 1 width: 1 height: 1.
 p add: edit column: 2 row: 1 width: 1 height: 1.
 p add: done column: 3 row: 1 width: 1 height: 1.
 ^ p`)
		startupOK(t, s.Save())
		startupOK(t, initial.Stop())
		host := startupServer(t, dir)
		startupOK(t, host.startup(t.Context(), Startup{Project: "edit", Direct: true, Entry: "EditorApp"}))
		for i := 0; i < 3; i++ {
			if i == 2 && !done {
				break
			}
			view := host.Service.CurrentUI()
			if r := request(t, host, command{Action: "ui-event", Panel: view.ID, Version: view.Version, Control: view.Children[i].ID}); r.Code != 200 {
				t.Fatal(r.Body.String())
			}
			if i == 0 && host.Service.Snapshot().Dirty {
				t.Fatal("explicit Save did not commit")
			}
			if i == 1 && request(t, host, command{Action: "resume-ui"}).Code != 200 {
				t.Fatal("application unavailable after disconnect")
			}
		}
		select {
		case <-host.done:
			if !done {
				t.Fatal("stopped on save")
			}
		default:
			if done {
				t.Fatal("still active after Done")
			}
		}
		startupOK(t, host.Stop())
		reopened := startupServer(t, dir)
		startupOK(t, reopened.startup(t.Context(), Startup{Project: "edit"}))
		for key, want := range map[string]string{"First": "before", "Last": "after"} {
			value, err := reopened.Service.InspectRoot("__application_" + key)
			if key == "Last" && !done {
				if err == nil {
					t.Fatal("abnormal shutdown saved later edits")
				}
				continue
			}
			if err != nil || value.Value != want {
				t.Fatalf("%s: %+v, %v", key, value, err)
			}
		}
		startupOK(t, reopened.Stop())
	}
}

// TestBatchStartup executes a full startup and validates the committed result without opening a browser.
//
// Verifies: J-17@1/AC-08, J-17@1/AC-11, J-17@1/AC-13.
func TestBatchStartup(t *testing.T) {
	dir := t.TempDir()
	initial := startupServer(t, dir)
	path := filepath.Join(dir, "initial.db")
	startupOK(t, initial.Service.Open(path, true))
	stageEntry(t, initial.Service, "MonthlyReport", 1, "run\n ^ ('Balance {1}' format: {42 printPaddedWith: $0 to: 4}) assignRoot: #FinalReport")
	startupOK(t, initial.Service.Save())
	startupOK(t, initial.Stop())
	var output, log bytes.Buffer
	startupOK(t, RunStartup(t.Context(), dir, 0, &output, &log, Startup{Project: "report", Entry: "MonthlyReport", Copy: path, Direct: true}))
	if output.Len() != 0 {
		t.Fatal("batch unexpectedly announced a browser")
	}
	host := startupServer(t, filepath.Join(dir, "projects"))
	defer host.Stop()
	startupOK(t, host.startup(t.Context(), Startup{Project: "report"}))
	result, err := host.Service.InspectRoot("__application_FinalReport")
	startupOK(t, err)
	if result.Value != "Balance 0042" {
		t.Fatal(result.Value)
	}
}
