package webui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/project"
)

// TestBriefExchangeCommands verifies authenticated previews, changes, and saved copies.
//
// Verifies: J-14@1/AC-01, J-14@1/AC-02, J-14@1/AC-03, J-14@1/AC-05.
func TestBriefExchangeCommands(t *testing.T) {
	app := fixture(t)
	app.briefs = t.TempDir()
	app.Service.UseProjectFileDirectories()
	for _, c := range []command{
		{Action: "create", Name: "source.db"},
		{Action: "stage", Revision: project.Revision{Kind: "brief", Identifier: "Guide", Version: 1, Text: "Grüße"}},
		{Action: "set-brief-learn", Name: "Guide", Enabled: true},
		{Action: "export-brief", Name: "Guide", File: "guide.json"},
		{Action: "save"},
	} {
		if response := request(t, app, c); response.Code != 200 {
			t.Fatalf("%s: %s", c.Action, response.Body)
		}
	}
	dir := app.Service.Snapshot().DataDirectory
	if dir != filepath.Join(app.root, "source.db.files") {
		t.Fatalf("private file directory: %s", dir)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("private file directory was unavailable: %v", err)
	}
	preview := request(t, app, command{Action: "preview-brief", File: "guide.json"})
	var parsed struct {
		Title, Digest string
		Count         int
		Learn         bool
	}
	if preview.Code != 200 || json.Unmarshal(preview.Body.Bytes(), &parsed) != nil ||
		parsed.Title != "Guide" || parsed.Count != 1 || !parsed.Learn || parsed.Digest == "" {
		t.Fatalf("preview = %s", preview.Body)
	}
	if response := request(t, app, command{Action: "import-brief", Name: "New Guide", File: "guide.json", Digest: "stale"}); response.Code != 409 {
		t.Fatalf("stale preview was accepted: %s", response.Body)
	}
	if response := request(t, app, command{Action: "preview-brief", File: "../guide.json"}); response.Code != 400 {
		t.Fatal("exchange accepted a path outside the Brief directory")
	}
	for _, c := range []command{
		{Action: "import-brief", Name: "New Guide", File: "guide.json", Digest: parsed.Digest},
		{Action: "copy-project", Source: "source.db", Name: "copy.db"},
		{Action: "close", Discard: true},
		{Action: "open", Name: "copy.db"},
	} {
		if response := request(t, app, c); response.Code != 200 {
			t.Fatalf("%s: %s", c.Action, response.Body)
		}
	}
	if app.Service.Snapshot().DataDirectory != filepath.Join(app.root, "copy.db.files") {
		t.Fatal("copy did not get its own private file directory")
	}
	if catalog, err := app.Service.Navigation(); err != nil || len(catalog.Briefs) != 1 || catalog.Briefs[0].Identifier != "Guide" {
		t.Fatalf("copy included the unsaved import: %+v, %v", catalog, err)
	}
}

// TestTechnicalTestCommands verifies the staged demo and filtered execution through HTTP.
func TestTechnicalTestCommands(t *testing.T) {
	app := fixture(t)
	for _, c := range []command{
		{Action: "create", Name: "tests.db"},
		{Action: "stage-numeric-tests"},
	} {
		if response := request(t, app, c); response.Code != 200 {
			t.Fatalf("%s: %s", c.Action, response.Body)
		}
	}
	response := request(t, app, command{Action: "technical-tests"})
	var tests []struct{ Class, Selector string }
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &tests) != nil || len(tests) != 3 {
		t.Fatalf("discovery: %s", response.Body)
	}
	response = request(t, app, command{Action: "run-technical-tests", Name: "ExactNumbersTest", Source: "testDecimalRounding"})
	var results []struct{ Selector, State string }
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &results) != nil || len(results) != 1 ||
		results[0].Selector != "testDecimalRounding" || results[0].State != "passed" {
		t.Fatalf("execution: %s", response.Body)
	}
}
