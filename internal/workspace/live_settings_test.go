package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestLiveSettings exercises the same defaults seen by running Smalltalk and a restarted host.
//
// Verifies: J-16@6/AC-24, J-16@6/AC-25, J-16@6/AC-26, J-16@6/AC-27, J-17@1/AC-08, J-17@1/AC-22.
func TestLiveSettings(t *testing.T) {
	const key = "ephemeral-test-token"
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("wrong credential")
			w.WriteHeader(401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			fmt.Fprint(w, `{"data":[{"id":"local-model"},{"id":"echo-ephemeral-test-token"}]}`)
		case "POST /v1/responses":
			var body struct {
				Model  string
				Stream bool
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "local-model" || !body.Stream {
				t.Error(body)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"type":"response.output_text.delta","delta":"online"}

data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"online"}]}]}}

`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	})
	base := "http://127.0.0.1:8091/v1"
	listener, listenErr := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(listenErr, syscall.EPERM) || errors.Is(listenErr, syscall.EACCES) {
		t.Logf("Using in-process provider transport: %v", listenErr)
		transport := http.DefaultTransport
		defer func() { http.DefaultTransport = transport }()
		http.DefaultTransport = fixtureTransport{handler: handler}
	} else {
		check(t, listenErr)
		server := &http.Server{Handler: handler}
		go func() { _ = server.Serve(listener) }()
		defer server.Close()
		base = "http://" + listener.Addr().String() + "/v1"
	}
	a := configureACP(t)
	dir := t.TempDir()
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	check(t, s.ConfigureProviders(dir, ""))

	check(t, s.RegisterEndpoint("Local", base, key))
	if s.RegisterEndpoint("Local", base+"/changed", key) == nil || s.RegisterEndpoint("Remote", "http://example.org", key) == nil {
		t.Fatal("untrusted endpoint")
	}
	_, err := s.DiscoverModels(context.Background(), "Local")
	check(t, err)
	if len(s.Providers()[0].Models) != 1 {
		t.Fatal("catalog echoed credential")
	}
	check(t, s.SetDefaultModel("Local", "local-model"))
	a.Name = "Online"
	check(t, s.AddAgent(a))
	if s.AddAgent(a) == nil {
		t.Fatal("duplicate agent")
	}
	check(t, s.ChooseAgent(a.Name, false))
	check(t, s.Open(filepath.Join(dir, "client.db"), true))
	text, err := smalltalk.Encode(smalltalk.Definition{Schema: smalltalk.Schema, Class: "Client", Superclass: "Object", Workspace: "Client new run", Methods: []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: `run
 | p |
 p := Prompt new task: 'hello'.
 ^ (Model complete: p) , (Agent complete: p)`}}})
	check(t, err)
	check(t, s.Stage(project.Revision{Kind: "query", Identifier: "client", Version: 1, Text: text}))
	run, err := s.StartEntry(agent.Reference{Identifier: "client", Version: 1})
	check(t, err)
	waitModelRun(t, s, run, agent.Succeeded)
	if s.ExecutionPreview().Value != "onlineturn 1" {
		t.Fatal(s.ExecutionPreview())
	}
	check(t, s.Release())
	saved, err := os.ReadFile(s.providers.path)
	check(t, err)
	public, err := json.Marshal(s.Providers())
	check(t, err)
	if strings.Contains(string(saved)+string(public), key) {
		t.Fatal("credential leaked")
	}
	reopened := NewWithSourceExecution(nil)
	defer reopened.Shutdown()
	check(t, reopened.ConfigureProviders(dir, ""))
	h, complete, _ := reopened.defaultModel()
	if complete != nil || h.Model != "local-model" || reopened.ModelConfiguration().Agents[0] != "Online" {
		t.Fatal(h)
	}
	check(t, reopened.RegisterEndpoint("Local", base, key))
	if _, complete, _ := reopened.defaultModel(); complete == nil {
		t.Fatal("missing completion")
	}
	check(t, reopened.RemoveProvider("Local"))
	check(t, reopened.ChooseAgent("Online", true))
	check(t, reopened.ChooseAgent("Fixture", true))
	check(t, reopened.ConfigureProviders(dir, ""))
	if len(reopened.Providers())+len(reopened.ModelConfiguration().Agents) != 0 {
		t.Fatal("removal lost")
	}
}

// TestAgentRegistrationFields verifies preflight and registration share safe diagnostics.
//
// Verifies: J-16@11/AC-40, J-16@11/AC-41.
func TestAgentRegistrationFields(t *testing.T) {
	a := configureACP(t)
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	dir := t.TempDir()
	check(t, s.ConfigureProviders(dir, ""))
	plain := filepath.Join(dir, "plain")
	check(t, os.WriteFile(plain, []byte("test"), 0600))
	for _, tc := range []struct{ name, path, arg, env, contains string }{
		{"Fixture", a.Command, "", "OK", "already registered"},
		{"Bad-Name", a.Command, "", "OK", "Agent name must"},
		{"Next", "~/tool", "", "OK", "absolute"},
		{"Next", filepath.Join(dir, "missing"), "", "OK", "not found"},
		{"Next", dir, "", "OK", "regular file"},
		{"Next", plain, "", "OK", "execute permission"},
		{"Next", a.Command, "private\x00", "OK", "Argument 1"},
		{"Next", a.Command, "", "TOKEN=private", "Environment variable name 1"},
	} {
		if runtime.GOOS == "windows" && tc.path == plain {
			continue
		}
		candidate := a
		candidate.Name, candidate.Command = tc.name, tc.path
		candidate.Args, candidate.Env = []string{tc.arg}, []string{tc.env}
		for _, err := range []error{s.CheckAgent(candidate), s.AddAgent(candidate)} {
			if err == nil || !strings.Contains(err.Error(), tc.contains) || strings.Contains(err.Error(), "private") {
				t.Fatalf("expected %q, got %v", tc.contains, err)
			}
		}
	}
	a.Name = "Claude_2"
	check(t, s.CheckAgent(a))
	if len(s.activeAgents()) != 1 {
		t.Fatal("preflight saved the agent")
	}
	check(t, s.AddAgent(a))
	if s.CheckAgent(a) == nil {
		t.Fatal("duplicate accepted")
	}
}
