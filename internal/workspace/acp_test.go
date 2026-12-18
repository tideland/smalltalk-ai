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
// Verifies: J-16@4/AC-15, J-16@4/AC-16, J-16@4/AC-17, J-16@5/AC-23, J-16@8/AC-33, J-16@10/AC-39, J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20.
func TestACPChild(t *testing.T) {
	if os.Getenv("STAI_TEST_CHILD") != "yes" {
		return
	}
	if os.Getenv("STAI_TEST_SECRET") != "" {
		os.Exit(1)
	}
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	forms := false
	turns := 0
	for {
		var req struct {
			ID     int
			Method string
			Params struct {
				ClientCapabilities struct {
					Elicitation struct{ Form, URL map[string]any }
				}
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
			forms = req.Params.ClientCapabilities.Elicitation.Form != nil
			if req.Params.ClientCapabilities.Elicitation.URL != nil || req.Params.ProtocolVersion != 1 {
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
			if strings.HasPrefix(text, "form:") {
				scenario := strings.TrimPrefix(text, "form:")
				if forms != (scenario != "unattended") {
					os.Exit(11)
				}
				for _, event := range []string{
					`{"sessionUpdate":"plan","entries":[{"content":"Inspect","status":"pending","priority":"high"}]}`,
					`{"sessionUpdate":"tool_call","toolCallId":"t","title":"Inspect","status":"in_progress","content":[{"secret":"not public"}]}`,
					`{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"completed"}`,
					`{"sessionUpdate":"plan","entries":[{"content":"Inspect","status":"completed","priority":"high"}]}`,
				} {
					fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"fixture","update":%s}}`+"\n", event)
				}
				sessionID, mode := "fixture", "form"
				if scenario == "wrong-session" {
					sessionID = "other"
				}
				if scenario == "url" {
					mode = "url"
				}
				fmt.Printf(`{"jsonrpc":"2.0","id":43,"method":"elicitation/create","params":{"sessionId":%q,"mode":%q,"message":"Which report?","requestedSchema":{"type":"object","properties":{"topic":{"type":"string","minLength":1,"maxLength":5},"style":{"type":"string","enum":["brief","full"]}},"required":["topic","style"]}}}`+"\n", sessionID, mode)
				if scenario == "broken" {
					os.Exit(12)
				}
				var answer struct {
					ID     int
					Result acp.Answer
				}
				if in.Decode(&answer) != nil || answer.ID != 43 || answer.Result.Action != scenario {
					os.Exit(13)
				}
				if scenario == "accept" && (answer.Result.Content["topic"] != "März" || answer.Result.Content["style"] != "brief") {
					os.Exit(14)
				}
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

// TestACPInteractive turns a synchronous prompt into a form and resumes its session.
//
// Verifies: J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20.
func TestACPInteractive(t *testing.T) {
	adapter := configureACP(t)
	for _, scenario := range []string{"accept", "decline", "cancel", "wrong-session", "url", "unattended", "timeout", "interrupt", "broken", "invalid"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var updates []string
			asked := false
			if scenario != "unattended" {
				ctx = acp.WithInteraction(ctx, acp.Interaction{
					Activity: func(name string, v any) error {
						data, err := json.Marshal(v)
						if name != "Fixture" || strings.Contains(string(data), "not public") {
							t.Errorf("unexpected activity %s", data)
						}
						updates = append(updates, string(data))
						return err
					},
					Ask: func(ctx context.Context, name, question string, f acp.Form) (acp.Answer, error) {
						asked = true
						if name != "Fixture" || question != "Which report?" || len(f.Properties) != 2 {
							t.Fatal("unexpected question")
						}
						switch scenario {
						case "interrupt":
							cancel()
							fallthrough
						case "timeout", "broken":
							<-ctx.Done()
							return acp.Answer{}, ctx.Err()
						case "accept":
							time.Sleep(10 * time.Millisecond)
							return acp.Answer{Action: "accept", Content: map[string]string{"topic": "März", "style": "brief"}}, nil
						case "invalid":
							return acp.Answer{Action: "accept", Content: map[string]string{"topic": "sensitive", "style": "other"}}, nil
						}
						return acp.Answer{Action: scenario}, nil
					},
				})
			}
			session, err := acp.Open(ctx, adapter)
			check(t, err)
			defer session.Close()
			if scenario == "timeout" {
				var release context.CancelFunc
				ctx, release = context.WithTimeout(ctx, 250*time.Millisecond)
				defer release()
			}
			var output strings.Builder
			reply, err := session.Complete(ctx, "form:"+scenario, 100, func(chunk string) { output.WriteString(chunk) })
			switch scenario {
			case "accept", "decline", "cancel":
				check(t, err)
				if !asked || reply != "turn 1" || output.String() != reply || len(updates) != 5 || !strings.Contains(updates[1], "pending") || !strings.Contains(updates[2], "in_progress") || !strings.Contains(updates[3], "completed") || !strings.Contains(updates[4], "completed") {
					t.Fatal("turn did not resume cleanly", updates)
				}
				reply, err = session.Complete(ctx, "hello", 100, nil)
				check(t, err)
				if reply != "turn 2" {
					t.Fatal("lost session")
				}
			default:
				if err == nil || reply != "" || output.Len() != 0 || strings.Contains(err.Error(), "sensitive") {
					t.Fatalf("expected sanitized form failure: %v", err)
				}
				switch scenario {
				case "wrong-session", "url", "unattended":
					if asked || scenario == "unattended" && !strings.Contains(err.Error(), "input required") {
						t.Fatal(err)
					}
				case "interrupt":
					if !asked || !errors.Is(err, context.Canceled) {
						t.Fatal(err)
					}
				case "timeout":
					if !asked || !errors.Is(err, context.DeadlineExceeded) {
						t.Fatal(err)
					}
				case "broken":
					if !strings.Contains(err.Error(), "stream ended") {
						t.Fatal(err)
					}
				}
				if _, err := session.Complete(t.Context(), "again", 100, nil); err == nil {
					t.Fatal("failed session still usable")
				}
			}
		})
	}
}

// TestACPApplicationQuestion resumes the original Smalltalk callback after a
// form response and permits a fresh turn after cancelling a waiting action.
//
// Verifies: J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20.
func TestACPApplicationQuestion(t *testing.T) {
	configureACP(t)
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	check(t, s.Open(filepath.Join(t.TempDir(), "forms.db"), true))
	v, err := s.LaunchUI(t.Context(), `| panel button |
 panel := UIPanel new application.
 button := UIButton new.
 button text: 'Start'.
 button onAction: [button text: (Agent complete: 'form:accept')].
 panel add: button column: 1 row: 1 width: 1 height: 1.
 panel`, agent.Reference{})
	check(t, err)
	for _, interrupt := range []bool{true, false} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		asked := false
		ctx = acp.WithInteraction(ctx, acp.Interaction{Ask: func(ctx context.Context, name, question string, form acp.Form) (acp.Answer, error) {
			asked = true
			if interrupt {
				cancel()
				return acp.Answer{}, ctx.Err()
			}
			return acp.Answer{Action: "accept", Content: map[string]string{"topic": "März", "style": "brief"}}, nil
		}})
		_, err = s.DispatchUI(ctx, v.ID, v.Children[0].ID, "", nil)
		cancel()
		if !asked {
			t.Fatalf("missing question: %v", err)
		}
		v = s.CurrentUI()
		if len(v.Children) != 1 {
			t.Fatal("lost application")
		}
		if interrupt {
			if err == nil || v.Children[0].Text != "Start" {
				t.Fatal("cancelled callback was applied")
			}
		} else {
			check(t, err)
			if v.Children[0].Text != "turn 1" {
				t.Fatal("reply was not applied")
			}
		}
	}
	_, err = s.CloseUI(v.ID)
	check(t, err)
	if s.panelAgents != nil {
		t.Fatal("application retained agent scope")
	}
}
