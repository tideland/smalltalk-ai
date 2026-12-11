package workspace

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/mcpfixture"
)

// fixtureTransport passes client HTTP requests to a reference server in process.
//
// Implements: J-15@1.
type fixtureTransport struct {
	handler http.Handler
}

// RoundTrip records an HTTP exchange without needing a listening socket.
//
// Implements: J-15@1.
func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, req)
	return recorder.Result(), nil
}

// TestDailyPlan exercises discovery, authenticated tool calls, and the staged entry point.
//
// Verifies: J-15@1/AC-03, J-15@1/AC-04, J-15@1/AC-05, J-15@1/AC-06.
func TestDailyPlan(t *testing.T) {
	const endpoint = "http://127.0.0.1:8091/mcp"
	const token = "test-only-secret"
	t.Setenv("STAI_TEST_TOKEN", token)
	t.Setenv("STAI_TEST_TOKEN_ENDPOINT", endpoint)
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = fixtureTransport{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mcpfixture.ServeHTTP(w, r)
	})}
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	check(t, s.Open(filepath.Join(t.TempDir(), "daily.db"), true))
	id := s.Snapshot().ID
	check(t, s.EditMCP(id, "", &mcp.Definition{Name: "Planning", Endpoint: endpoint, TokenEnv: "STAI_TEST_TOKEN"}))
	_, err := s.InspectMCP(context.Background(), id, "Planning", false)
	check(t, err)
	tools, err := s.InspectMCP(context.Background(), id, "Planning", true)
	check(t, err)
	if len(tools) != 2 || tools[0].Name != "calendar_list" || tools[1].Name != "notes_search" || len(tools[1].InputSchema) == 0 {
		t.Fatalf("unexpected tools: %+v", tools)
	}
	check(t, s.StageDailyPlan(id, "2026-12-11"))
	run, err := s.StartEntry(agent.Reference{Identifier: "daily-plan-example", Version: 1})
	check(t, err)
	waitModelRun(t, s, run, agent.Succeeded)
	preview := s.ExecutionPreview()
	want := "# Daily Plan — 2026-12-11\n\n## Meetings\n- 09:00 Team sync\n- 13:00 Review release\n\n## Tasks\n- 10:30 Check deployment logs\n- 16:00 Draft release notes\n"
	if preview == nil || preview.Value != want {
		t.Fatalf("expected filtered agenda, got %+v", preview)
	}
	check(t, s.Release())
}

// TestMCPDefinitionCopies verifies save, staged edits, and independent copies.
//
// Verifies: J-15@1/AC-03.
func TestMCPDefinitionCopies(t *testing.T) {
	t.Setenv("STAI_TEST_TOKEN", "secret-that-must-not-be-in-either-db")
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	dir := t.TempDir()
	original := filepath.Join(dir, "original.db")
	copyPath := filepath.Join(dir, "copy.db")
	check(t, s.Open(original, true))
	id := s.Snapshot().ID
	saved := mcp.Definition{Name: "Planning", Endpoint: "http://127.0.0.1:8091/mcp", TokenEnv: "STAI_TEST_TOKEN"}
	edited := mcp.Definition{Name: "Renamed", Endpoint: saved.Endpoint}
	check(t, s.EditMCP(id, "", &saved))
	if !s.Snapshot().Dirty {
		t.Fatal("MCP edit should mark the project dirty")
	}
	check(t, s.Save())
	check(t, s.EditMCP(id, "Planning", &edited))
	check(t, s.CopySavedProject(original, copyPath))
	check(t, s.EditMCP(id, "Renamed", nil))
	check(t, s.Save())
	check(t, s.Close(false))
	for _, path := range []string{original, copyPath} {
		bytes, err := os.ReadFile(path)
		check(t, err)
		if strings.Contains(string(bytes), os.Getenv("STAI_TEST_TOKEN")) {
			t.Fatal("database contains credential")
		}
		check(t, s.Open(path, false))
		current := s.Snapshot().ID
		list, err := s.MCPConnections(current)
		check(t, err)
		if path == original && len(list) != 0 {
			t.Fatalf("removal was not saved: %+v", list)
		}
		if path == copyPath && (len(list) != 1 || list[0] != saved || current == id) {
			t.Fatalf("unexpected saved copy: %+v", list)
		}
		check(t, s.Close(false))
	}
}

// TestMCPHTTPFixture verifies the real loopback transport when sockets are available.
//
// Verifies: J-15@1/AC-04, J-15@1/AC-06.
func TestMCPHTTPFixture(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("loopback listener unavailable: %v", err)
	}
	server := &http.Server{Handler: http.HandlerFunc(mcpfixture.ServeHTTP)}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	session, err := mcp.Open(context.Background(), mcp.Definition{Name: "Planning", Endpoint: "http://" + listener.Addr().String()})
	check(t, err)
	defer session.Close(context.Background())
	tools, err := session.Tools(context.Background())
	check(t, err)
	if len(tools) != 2 {
		t.Fatalf("unexpected tools: %+v", tools)
	}
}
