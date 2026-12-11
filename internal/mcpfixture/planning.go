// Package mcpfixture provides a deterministic MCP server for the Daily Plan example.
package mcpfixture

import (
	"encoding/json"
	"net/http"
)

// tool describes one read-only fixture capability.
//
// Implements: J-15@1/AC-06.
type tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

var tools = []tool{
	{"calendar_list", "Read calendar entries around a date", json.RawMessage(`{"type":"object","properties":{"date":{"type":"string","format":"date"}},"required":["date"]}`)},
	{"notes_search", "Read notes around a date and tag", json.RawMessage(`{"type":"object","properties":{"date":{"type":"string","format":"date"},"tag":{"type":"string"}},"required":["date","tag"]}`)},
}

// item contains a calendar entry or a note in the fixture.
//
// Implements: J-15@1/AC-06.
type item struct {
	Date   string `json:"date"`
	Title  string `json:"title"`
	Time   string `json:"time"`
	Minute int    `json:"minute"`
	Tag    string `json:"tag,omitempty"`
	Done   bool   `json:"done"`
}

var calendar = []item{
	{Date: "2026-12-11", Title: "Review release", Time: "13:00", Minute: 780},
	{Date: "2026-12-10", Title: "Yesterday's sync", Time: "08:00", Minute: 480},
	{Date: "2026-12-11", Title: "Team sync", Time: "09:00", Minute: 540},
}

var notes = []item{
	{"2026-12-11", "Draft release notes", "16:00", 960, "work", false},
	{"2026-12-11", "Buy groceries", "11:00", 660, "personal", false},
	{"2026-12-11", "Send weekly update", "08:00", 480, "work", true},
	{"2026-12-11", "Check deployment logs", "10:30", 630, "work", false},
	{"2026-12-12", "Review tomorrow's tasks", "09:00", 540, "work", false},
}

// ServeHTTP implements the stateless Streamable HTTP fixture protocol.
//
// Implements: J-15@1/AC-06.
func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var request struct {
		JSONRPC string
		ID      json.RawMessage
		Method  string
		Params  struct {
			Name      string
			Arguments map[string]string
		}
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil || request.JSONRPC != "2.0" {
		http.Error(w, "invalid JSON-RPC request", http.StatusBadRequest)
		return
	}
	if request.Method == "notifications/initialized" && len(request.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	reply := map[string]any{"jsonrpc": "2.0", "id": request.ID}
	switch request.Method {
	case "initialize":
		reply["result"] = map[string]any{
			"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]string{"name": "stai-planning-fixture", "version": "1"},
		}
	case "tools/list":
		reply["result"] = map[string]any{"tools": tools}
	case "tools/call":
		var items []item
		switch request.Params.Name {
		case "calendar_list":
			items = calendar
		case "notes_search":
			items = notes
		}
		if items == nil || request.Params.Arguments["date"] == "" || (request.Params.Name == "notes_search" && request.Params.Arguments["tag"] == "") {
			reply["error"] = map[string]any{"code": -32602, "message": "invalid tool or arguments"}
			break
		}
		reply["result"] = map[string]any{"structuredContent": map[string]any{"items": items}, "content": []any{}}
	default:
		reply["error"] = map[string]any{"code": -32601, "message": "method not found"}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(reply)
}
