package webui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/mcp"
)

// TestMCPCommands verifies staged definitions, stale project guards, and the demo entry.
//
// Verifies: J-15@1/AC-03, J-15@1/AC-06, J-16@8/AC-33.
func TestMCPCommands(t *testing.T) {
	app := fixture(t)
	definition := mcp.Definition{Name: "DemoBank", Endpoint: "https://demo-bank.invalid/mcp"}
	for _, c := range []command{
		{Action: "create", Name: "planning.db"},
		{Action: "stage-bank"},
	} {
		if result := request(t, app, c); result.Code != 200 {
			t.Fatalf("%s: %s", c.Action, result.Body)
		}
	}
	response := request(t, app, command{Action: "mcp-connections"})
	var definitions []mcp.Definition
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &definitions) != nil || len(definitions) != 2 || definitions[0] != definition || definitions[1].Endpoint != "https://mcp.kiwi.com" {
		t.Fatalf("unexpected connection list: %s", response.Body)
	}
	response = request(t, app, command{Action: "edit-mcp", ProjectID: "stale", Name: "DemoBank"})
	if response.Code != 409 {
		t.Fatalf("stale project edit accepted: %s", response.Body)
	}
	response = request(t, app, command{Action: "classes"})
	if response.Code != 200 || !strings.Contains(response.Body.String(), "DemoApplication") {
		t.Fatalf("missing DemoApplication: %s", response.Body)
	}
}
