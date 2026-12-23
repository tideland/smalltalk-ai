package webui

import (
	"bytes"
	"encoding/json"
	"log"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestDirectDiagnostics exercises the same calculator failure with and without detailed access.
//
// Verifies: J-20@1/AC-01, J-20@1/AC-04, J-20@1/AC-15, J-20@1/AC-16, J-20@1/AC-17, J-20@1/AC-18.
func TestDirectDiagnostics(t *testing.T) {
	dir := t.TempDir()
	initial := startupServer(t, dir)
	for _, cmd := range []command{{Action: "create", Name: "calc.db"}, {Action: "stage-calculator"}, {Action: "save"}} {
		if res := request(t, initial, cmd); res.Code != 200 {
			t.Fatal(res.Body.String())
		}
	}
	startupOK(t, initial.Stop())
	for _, details := range []bool{false, true} {
		app := startupServer(t, dir)
		startupOK(t, app.startup(t.Context(), Startup{Project: "calc", Direct: true, Diagnostics: details, Entry: "DemoTableCalculator"}))
		for _, step := range []struct {
			index  int
			choice string
		}{{3, "Divide"}, {2, "Integer"}, {5, "Integer"}, {6, ""}} {
			v := app.Service.CurrentUI()
			c := command{Action: "ui-event", Panel: v.ID, Version: v.Version, Control: v.Children[step.index].ID, Name: step.choice}
			if step.index == 6 {
				c.Values = map[object.ID]string{v.Children[1].ID: "4", v.Children[4].ID: "0"}
			}
			res := request(t, app, c)
			if (step.index == 6) != (res.Code != 200) {
				t.Fatal(res.Body.String())
			}
			if step.index == 6 && strings.Contains(res.Body.String(), "Division by zero") != details {
				t.Fatal("wrong callback error", res.Body.String())
			}
		}
		before := app.Service.CurrentUI()
		res := request(t, app, command{Action: "diagnostics"})
		if !details {
			if res.Code == 200 || request(t, app, command{Action: "clear-diagnostics"}).Code == 200 {
				t.Fatal("direct history exposed")
			}
		} else {
			var v diagnostics.View
			startupOK(t, json.Unmarshal(res.Body.Bytes(), &v))
			if len(v.Records) != 5 {
				t.Fatal(len(v.Records))
			}
			var last diagnostics.Record
			startupOK(t, json.Unmarshal(v.Records[4], &last))
			if last.Outcome != "failure" || len(last.Frames) < 2 || !strings.Contains(last.Error, "Division by zero") {
				t.Fatal(last.Error)
			}
			if request(t, app, command{Action: "clear-diagnostics"}).Code != 200 {
				t.Fatal("clear")
			}
		}
		if app.Service.CurrentUI().Version != before.Version {
			t.Fatal("diagnostics modified application")
		}
		if result := request(t, app, command{Action: "close-ui", Panel: before.ID, Version: before.Version}); result.Code != 200 {
			t.Fatal(result.Body.String())
		}
		startupOK(t, app.Stop())
	}
}

// TestDiagnosticConfidentiality checks nested values, errors, source and logs across a session boundary.
//
// Verifies: J-20@1/AC-03, J-20@1/AC-09, J-20@1/AC-14, J-20@1/AC-17.
func TestDiagnosticConfidentiality(t *testing.T) {
	const sentinel = "SENTINEL-key-012345"
	dir := t.TempDir()
	app := startupServer(t, dir)
	defer app.Stop()
	var logs bytes.Buffer
	app.logger = log.New(&logs, "", 0)
	s := app.Service
	startupOK(t, s.ConfigureProviders(dir, sentinel))
	path := filepath.Join(dir, "safe.db")
	startupOK(t, s.Open(path, true))
	c := command{Action: "launch-ui"}
	c.Revision.Text = "Diagnostics inspect: {'" + sentinel + "'. '" + app.token + "'}. Object new error: '" + sentinel + "'"
	app.logAction("fixture", sentinel)
	event := s.FilterObservation([]byte(`{"run":{"ID":9007199254740993,"Error":"` + sentinel + `"},"modelOutput":"` + sentinel + `","preview":{"children":[{"value":"` + sentinel + `"}]}}`))
	if !bytes.Contains(event, []byte("9007199254740993")) || bytes.Contains(event, []byte(sentinel)) {
		t.Fatal("unsafe observation")
	}
	failure := request(t, app, c)
	res := request(t, app, command{Action: "diagnostics"})
	if failure.Code == 200 || res.Code != 200 || !strings.Contains(res.Body.String(), "[redacted]") || !strings.Contains(res.Body.String(), "Inspect") {
		t.Fatal("missing redacted evidence")
	}
	for _, text := range []string{failure.Body.String(), res.Body.String(), logs.String()} {
		if strings.Contains(text, sentinel) || strings.Contains(text, app.token) {
			t.Fatal("diagnostic credential leak")
		}
	}
	if request(t, app, command{Action: "diagnostics", ProjectID: "another"}).Code == 200 {
		t.Fatal("wrong project accepted")
	}
	startupOK(t, s.Save())
	startupOK(t, s.Close(false))
	copyPath := filepath.Join(dir, "copy.db")
	startupOK(t, s.CopySavedProject(path, copyPath))
	for _, name := range []string{path, copyPath} {
		startupOK(t, s.Open(name, false))
		view, err := s.Diagnostics(s.Snapshot().ID, false)
		startupOK(t, err)
		if len(view.Records) != 0 {
			t.Fatal("persisted diagnostic data")
		}
		startupOK(t, s.Close(false))
	}
}
