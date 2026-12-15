package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestACPChild speaks ACP over the test executable's standard streams.
//
// Verifies: J-16@4/AC-15, J-16@4/AC-16, J-16@4/AC-17, J-16@5/AC-23, J-16@8/AC-33, J-16@10/AC-39.
func TestACPChild(t *testing.T) {
	if os.Getenv("STAI_TEST_CHILD") != "yes" {
		return
	}
	if os.Getenv("STAI_TEST_SECRET") != "" {
		os.Exit(1)
	}
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	turns := 0
	for {
		var req struct {
			ID     int
			Method string
			Params struct {
				ProtocolVersion int
				Cwd, SessionID  string
				MCPServers      []any
				Prompt          []struct{ Type, Text string }
			}
		}
		if in.Decode(&req) != nil {
			os.Exit(0)
		}
		reply := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			if req.Params.ProtocolVersion != 1 {
				os.Exit(2)
			}
			reply["result"] = map[string]any{"protocolVersion": 1, "agentCapabilities": map[string]any{}}
		case "session/new":
			if !filepath.IsAbs(req.Params.Cwd) || req.Params.MCPServers == nil || len(req.Params.MCPServers) != 0 {
				os.Exit(3)
			}
			reply["result"] = map[string]string{"sessionId": "fixture"}
		case "session/prompt":
			if req.Params.SessionID != "fixture" || len(req.Params.Prompt) != 1 || req.Params.Prompt[0].Type != "text" {
				os.Exit(4)
			}
			text := req.Params.Prompt[0].Text
			turns++
			if strings.Contains(text, "Simulate login failure") {
				reply["error"] = map[string]any{"code": -32000, "message": "private diagnostic", "data": "secret details"}
				out.Encode(reply)
				continue
			}
			if text == "hang" {
				time.Sleep(time.Minute)
			}
			if text == "malformed" {
				fmt.Println("bad")
				os.Exit(5)
			}
			if strings.Contains(text, "Task: Answer the question") && (!strings.Contains(text, "latest five insurance bookings") || !strings.Contains(text, "DemoBookingSchema@1") || !strings.Contains(text, "Car insurance")) {
				os.Exit(9)
			}
			if strings.HasPrefix(text, "Task: policy") && !strings.Contains(text, "Policy@1):\nUse cents.") {
				os.Exit(6)
			}
			out.Encode(map[string]any{"jsonrpc": "2.0", "id": "p", "method": "session/request_permission", "params": map[string]string{"sessionId": "fixture"}})
			var permission struct {
				ID     string
				Result struct{ Outcome struct{ Outcome string } }
			}
			if in.Decode(&permission) != nil || permission.ID != "p" || permission.Result.Outcome.Outcome != "cancelled" {
				os.Exit(7)
			}
			parts := []string{"turn ", fmt.Sprint(turns)}
			if strings.HasPrefix(text, "Task: Prepare Kiwi.com") {
				if turns != 1 || !strings.Contains(text, "Bremen to Rome") || !strings.Contains(text, "flyFrom") || strings.Contains(text, "1860") || strings.Contains(text, "Salary") {
					os.Exit(10)
				}
				parts = []string{`{"currency":"EUR","departureDate":"04/05/2027","returnDate":"11/05/2027","flyFrom":"BRE","flyTo":"ROM"}`}
			}
			for _, part := range parts {
				out.Encode(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": "fixture", "update": map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": part}}}})
			}
			reason := "end_turn"
			if text == "partial" {
				reason = "max_tokens"
			}
			reply["result"] = map[string]string{"stopReason": reason}
		default:
			os.Exit(8)
		}
		out.Encode(reply)
	}
}

// configureACP enables a named subprocess fixture without forwarding unrelated secrets.
//
// Implements: J-16@4/AC-18.
func configureACP(t *testing.T) acp.Adapter {
	t.Helper()
	bin, err := os.Executable()
	check(t, err)
	a := acp.Adapter{Name: "Fixture", Command: bin, Args: []string{"-test.run=^TestACPChild$"}, Env: []string{"STAI_TEST_CHILD"}}
	raw, err := json.Marshal([]acp.Adapter{a})
	check(t, err)
	t.Setenv("STAI_ACP_AGENTS", string(raw))
	t.Setenv("STAI_TEST_CHILD", "yes")
	t.Setenv("STAI_TEST_SECRET", "hidden")
	return a
}

// TestACPEntry checks independent and retained turns, streaming and saved metadata.
//
// Verifies: J-16@4/AC-15, J-16@4/AC-16, J-16@4/AC-18.
func TestACPEntry(t *testing.T) {
	configureACP(t)
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "acp.db")
	check(t, s.Open(path, true))
	config := s.ModelConfiguration()
	if len(config.Agents) != 1 || config.Agents[0] != "Fixture" {
		t.Fatal(config)
	}
	check(t, s.Stage(project.Revision{Kind: "brief", Identifier: "Policy", Version: 1, Text: "Use cents."}))
	source := `run
 | p a session answer |
 p := Prompt new task: 'policy'.
 p brief: #Policy.
 a := Agents choose: #Fixture.
 (Agent complete: p) = 'turn 1' ifFalse: [self error: 'default'].
 session := a newSession.
 session complete: p.
 answer := session complete: p.
 session close.
 session close.
 ^ answer`
	def := smalltalk.Definition{Schema: smalltalk.Schema, Class: "Client", Superclass: "Object", Workspace: "Client new run", Methods: []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: source}}}
	text, err := smalltalk.Encode(def)
	check(t, err)
	check(t, s.Stage(project.Revision{Kind: "query", Identifier: "client", Version: 1, Text: text}))
	run, err := s.StartEntry(agent.Reference{Identifier: "client", Version: 1})
	check(t, err)
	record := waitModelRun(t, s, run, agent.Succeeded)
	if s.ExecutionPreview().Value != "turn 2" || s.modelOutput.String() != "turn 2" {
		t.Fatal(s.ExecutionPreview())
	}
	check(t, s.Release())
	check(t, s.AcceptResult("answer", false, record.ID))
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	saved, err := s.SavedExecution("answer")
	check(t, err)
	if saved.Provider != "ACP" || saved.Model != "Fixture" || len(saved.Completions) != 3 || saved.Completions[2].Provider != "ACP" || len(saved.Completions[2].Briefs) != 1 || saved.Completions[2].Briefs[0].Version != 1 {
		t.Fatal(saved)
	}
}

// TestACPPanel verifies callback continuity and automatic disposal on panel close.
//
// Verifies: J-16@4/AC-16, J-16@4/AC-17, J-16@4/AC-18.
func TestACPPanel(t *testing.T) {
	configureACP(t)
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	check(t, s.Open(filepath.Join(t.TempDir(), "panel.db"), true))
	v, err := s.LaunchUI(t.Context(), `| panel button session |
 panel := UIPanel new.
 panel text: 'Assistant'.
 panel columns: 1 rows: 1.
 button := UIButton new.
 button text: 'Start'.
 button onAction: [
 (session = nil) ifTrue: [session := Agent newSession].
 button text: (session complete: (Prompt new task: 'hello'))
 ].
 panel add: button column: 1 row: 1 width: 1 height: 1.
 panel`, agent.Reference{})
	check(t, err)
	for _, want := range []string{"turn 1", "turn 2"} {
		v, err = s.DispatchUI(t.Context(), v.ID, v.Children[0].ID, "", nil)
		check(t, err)
		if v.Children[0].Text != want {
			t.Fatal(v)
		}
	}
	s.CloseUI(v.ID)
	if s.panelAgents != nil {
		t.Fatal("panel retained ACP ownership")
	}
}

// TestACPFailures rejects invalid configuration, broken replies, overflow and hangs.
//
// Verifies: J-16@4/AC-15, J-16@4/AC-17, J-16@4/AC-18.
func TestACPFailures(t *testing.T) {
	t.Setenv("STAI_ACP_AGENTS", `[{"name":"bad","command":"relative"}]`)
	if _, err := acp.Config(); err == nil {
		t.Fatal("relative executable accepted")
	}
	a := configureACP(t)
	for _, input := range []string{"partial", "malformed", "limit", "hang"} {
		session, err := acp.Open(t.Context(), a)
		check(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		limit := 100
		if input == "limit" {
			limit = 1
		}
		_, err = session.Complete(ctx, input, limit, nil)
		cancel()
		session.Close()
		if err == nil || input == "hang" && !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("%s: %v", input, err)
		}
	}
}

// TestACPBoundaries checks selection errors, ownership and the common turn budget.
//
// Verifies: J-16@4/AC-16, J-16@4/AC-17, J-16@4/AC-18.
func TestACPBoundaries(t *testing.T) {
	configureACP(t)
	svc := NewWithSourceExecution(nil)
	defer svc.Shutdown()
	rt := object.NewRuntime()
	scope := svc.agentScope()
	defer scope.Close()
	execute := func(source string) (*object.Object, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		v, _, err := smalltalk.ExecuteWithPromptBriefs(ctx, rt, source, "agent", nil, smalltalk.TranscriptOutput{}, nil, nil, smalltalk.TextFiles{}, smalltalk.PromptBriefAccess{Agents: scope})
		return v, err
	}
	for source, want := range map[string]string{
		"Agents choose: #Missing":                                  "unknown ACP agent",
		"Agents choose: 'Fixture'":                                 "requires a Symbol",
		"| s | s := Agent newSession. s close. s complete: 'test'": "session closed",
		"| s | s := Agent newSession. " + strings.Repeat("s complete: 'test'. ", 4) + "s complete: 'last'": "four completions",
	} {
		if _, err := execute(source); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", source, err)
		}
		scope.Close()
	}
	handle, err := execute("Agent newSession")
	check(t, err)
	if _, err := rt.Capture(map[string]*object.Object{"session": handle}); err == nil {
		t.Fatal("ACP session entered snapshot")
	}
}
