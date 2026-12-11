package webui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/mcp"
)

// TestMCPCommands verifies staged definitions, stale project guards, and the demo entry.
//
// Verifies: J-15@1/AC-03, J-15@1/AC-06.
func TestMCPCommands(t *testing.T) {
	app := fixture(t)
	definition := mcp.Definition{Name: "Planning", Endpoint: "http://127.0.0.1:8091/mcp"}
	for _, c := range []command{
		{Action: "create", Name: "planning.db"},
		{Action: "stage-daily-plan", Name: "2026-12-11"},
	} {
		if result := request(t, app, c); result.Code != 200 {
			t.Fatalf("%s: %s", c.Action, result.Body)
		}
	}
	response := request(t, app, command{Action: "mcp-connections"})
	var definitions []mcp.Definition
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &definitions) != nil || len(definitions) != 1 || definitions[0] != definition {
		t.Fatalf("unexpected connection list: %s", response.Body)
	}
	response = request(t, app, command{Action: "edit-mcp", ProjectID: "stale", Name: "Planning"})
	if response.Code != 409 {
		t.Fatalf("stale project edit accepted: %s", response.Body)
	}
	response = request(t, app, command{Action: "classes"})
	if response.Code != 200 || !strings.Contains(response.Body.String(), "DailyPlan") {
		t.Fatalf("missing DailyPlan: %s", response.Body)
	}
}
