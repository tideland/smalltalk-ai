package webui

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/mcpfixture"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/workspace"
)

// TestSettingsCommands checks modal ownership, stale requests and direct persistence.
//
// Verifies: INC-0002/AC-01, INC-0002/AC-04.
func TestSettingsCommands(t *testing.T) {
	for _, direct := range []bool{false, true} {
		dir := t.TempDir()
		app := startupServer(t, dir)
		svc := app.Service
		path := filepath.Join(dir, "bank.db")
		startupOK(t, svc.Open(path, true))
		startupOK(t, svc.Save())
		if direct {
			svc.SetDirect()
			app.direct = true
		}
		v, err := svc.LaunchUI(t.Context(), "UIPanel new application", agent.Reference{})
		startupOK(t, err)
		send := func(c command, want int) []byte {
			t.Helper()
			r := request(t, app, c)
			if r.Code != want {
				t.Fatalf("%s %s: %d %s", c.Action, c.Operation, r.Code, r.Body)
			}
			return r.Body.Bytes()
		}
		open := command{Action: "open-settings", Owner: "owner", Panel: v.ID, Version: v.Version}
		app.batchRetry = true
		send(open, 409)
		app.batchRetry = false
		var lease workspace.SettingsReply
		startupOK(t, json.Unmarshal(send(open, 200), &lease))
		other := open
		other.Owner = "other"
		send(other, 409)
		send(command{Action: "resume-ui", Owner: "other"}, 200)
		send(command{Action: "close-ui", Panel: v.ID, Version: v.Version}, 409)
		send(command{Action: "ui-event", Panel: v.ID, Version: v.Version}, 409)
		send(command{Action: "add-agent"}, 409)
		c := open
		c.Action, c.Dialog, c.Sequence = "settings", lease.Dialog, lease.Sequence
		c.Operation = "save"
		send(c, 400)
		c.Operation = "edit-mcp"
		c.MCP = &mcp.Definition{Name: "Bank", Endpoint: mcpfixture.BankEndpoint}
		for i := range 6 {
			invalid := c
			switch i {
			case 0:
				invalid.Owner = "other"
			case 1:
				invalid.Dialog = ""
			case 2:
				invalid.Version++
			case 3:
				invalid.ProjectID = "other"
			case 4:
				invalid.Panel++
			case 5:
				invalid.Sequence++
			}
			send(invalid, 409)
		}
		startupOK(t, json.Unmarshal(send(c, 200), &lease))
		send(c, 409)
		c.Sequence = lease.Sequence
		c.Name = "Bank"
		c.MCP = nil
		send(c, 400)
		c.MCP = &mcp.Definition{Name: "Other", Endpoint: mcpfixture.BankEndpoint}
		send(c, 400)
		c.MCP = nil
		c.Operation = "test-mcp"
		send(c, 200)
		c.Operation = "inspect-mcp"
		send(c, 200)
		c.Action = "close-settings"
		var next object.UIView
		startupOK(t, json.Unmarshal(send(c, 200), &next))
		if next.ID != v.ID || next.Version <= v.Version {
			t.Fatal(next)
		}
		send(c, 409)
		send(command{Action: "close-ui", Panel: v.ID, Version: v.Version}, 409)
		send(command{Action: "close-ui", Panel: next.ID, Version: next.Version}, 200)
		if !direct && !svc.Snapshot().Dirty {
			t.Fatal("missing staged edit")
		}
		startupOK(t, app.Stop())
		reopened := startupServer(t, dir)
		startupOK(t, reopened.Service.Open(path, false))
		defs, err := reopened.Service.MCPConnections(reopened.Service.Snapshot().ID)
		startupOK(t, err)
		if (len(defs) == 1) != direct {
			t.Fatal(direct, defs)
		}
		startupOK(t, reopened.Stop())
	}
}
