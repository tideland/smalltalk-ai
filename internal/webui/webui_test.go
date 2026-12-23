package webui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/workspace"
)

// fixture creates an isolated server and closes all service-owned resources.
//
// Implements: J-05@1.
func fixture(t *testing.T) *Server {
	t.Helper()
	app, err := New(t.TempDir(), "127.0.0.1:12345", workspace.New(nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Stop() })
	return app
}

// request sends an authenticated JSON command directly through the handler.
//
// Implements: J-05@1, J-20@3/AC-21.
func request(t *testing.T, app *Server, c command) *httptest.ResponseRecorder {
	t.Helper()
	if c.ProjectID == "" {
		c.ProjectID = app.Service.Snapshot().ID
	}
	body, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://"+app.host+"/api", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Workspace-Token", app.token)
	response := httptest.NewRecorder()
	app.ServeHTTP(response, req)
	return response
}

// TestCommands verifies lifecycle, durable revisions, explicit discard, and visible errors.
//
// Verifies: J-05@1/AC-02, J-05@1/AC-04, J-05@1/AC-09.
func TestCommands(t *testing.T) {
	app := fixture(t)
	revision := project.Revision{Kind: "query", Identifier: "example", Version: 1, Text: "source"}
	for _, c := range []command{{Action: "create", Name: "test.db"}, {Action: "stage", Revision: revision}} {
		if response := request(t, app, c); response.Code != 200 {
			t.Fatal(response.Body.String())
		}
	}
	if request(t, app, command{Action: "close"}).Code != 409 {
		t.Fatal("dirty close accepted")
	}
	if request(t, app, command{Action: "create", Name: "other.db"}).Code != 409 {
		t.Fatal("project replaced")
	}
	revision.Text = "conflict"
	if request(t, app, command{Action: "stage", Revision: revision}).Code != 409 {
		t.Fatal("revision overwritten")
	}
	for _, c := range []command{{Action: "save"}, {Action: "close"}, {Action: "open", Name: "test.db"}} {
		if response := request(t, app, c); response.Code != 200 {
			t.Fatal(response.Body.String())
		}
	}
	response := request(t, app, command{Action: "read", Revision: revision})
	if response.Code != 200 || !strings.Contains(response.Body.String(), "source") {
		t.Fatal(response.Body.String())
	}
	if request(t, app, command{Action: "save", ProjectID: "another-project"}).Code != 400 {
		t.Fatal("stale project command accepted")
	}
	if request(t, app, command{Action: "unknown"}).Code != 400 {
		t.Fatal("unknown action accepted")
	}
	if request(t, app, command{Action: "read", Revision: project.Revision{}}).Code != 400 {
		t.Fatal("missing revision accepted")
	}
}

// TestBoundary verifies host, origin, capabilities, methods, JSON limits and file boundaries.
//
// Verifies: J-05@1/AC-03, J-05@1/AC-08, J-05@1/AC-09.
func TestBoundary(t *testing.T) {
	app := fixture(t)
	for _, tc := range []struct {
		path, method, body, host, origin, token, content string
		status                                           int
	}{
		{"/", "GET", "", app.host, "", "", "", 200},
		{"/assets/app.js", "GET", "", app.host, "", "", "", 200},
		{"/assets/app.css", "GET", "", app.host, "", "", "", 200},
		{"/assets/THIRD_PARTY_NOTICES.txt", "GET", "", app.host, "", "", "", 200},
		{"/api", "POST", "{}", "evil.example", "", app.token, "application/json", 403},
		{"/api", "POST", "{}", app.host, "http://evil.example", app.token, "application/json", 403},
		{"/api", "POST", "{}", app.host, "", "wrong", "application/json", 403},
		{"/api", "GET", "", app.host, "", app.token, "", 405},
		{"/api", "POST", "{}", app.host, "", app.token, "text/plain", 415},
		{"/api", "POST", `{"Unknown":1}`, app.host, "", app.token, "application/json", 400},
		{"/api", "POST", `{} {}`, app.host, "", app.token, "application/json", 400},
		{"/api", "POST", strings.Repeat("x", (1<<20)+1), app.host, "", app.token, "application/json", 400},
	} {
		req := httptest.NewRequest(tc.method, "http://"+app.host+tc.path, strings.NewReader(tc.body))
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Workspace-Token", tc.token)
		req.Header.Set("Content-Type", tc.content)
		response := httptest.NewRecorder()
		app.ServeHTTP(response, req)
		if response.Code != tc.status {
			t.Errorf("%s %s: %d want %d", tc.method, tc.path, response.Code, tc.status)
		}
	}
	for _, name := range []string{"../escape.db", "/tmp/escape.db", "nested/file.db", "file.txt", "..\\escape.db", "C:escape.db"} {
		if request(t, app, command{Action: "create", Name: name}).Code != 400 {
			t.Fatal("unsafe name accepted", name)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside.db")
	if err := os.WriteFile(outside, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(app.root, "link.db")); err != nil {
		t.Fatal(err)
	}
	if request(t, app, command{Action: "open", Name: "link.db"}).Code != 400 {
		t.Fatal("symlink opened")
	}
	if response := request(t, app, command{Action: "list"}); strings.Contains(response.Body.String(), "link.db") {
		t.Fatal("selector exposed symlink")
	}
	if _, err := New(app.root, "0.0.0.0:12345", app.Service); err == nil {
		t.Fatal("non-loopback accepted")
	}
	if _, err := New(outside, app.host, app.Service); err == nil {
		t.Fatal("file used as directory")
	}
}

// TestStreamOwnership verifies disconnect does not cancel work, explicit cancellation
// retains borrowing, and Stop joins callbacks and closes SSE observers and storage.
//
// Verifies: J-05@1/AC-01, J-05@1/AC-07, J-05@1/AC-09.
func TestStreamOwnership(t *testing.T) {
	app := fixture(t)
	if err := app.Service.Open(filepath.Join(app.root, "run.db"), true); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"agent", "query"} {
		if err := app.Service.Stage(project.Revision{Kind: kind, Identifier: "example", Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	entered := make(chan struct{})
	exited := make(chan struct{})
	finish := make(chan struct{})
	ref := agent.Reference{Identifier: "example", Version: 1}
	run, err := app.Service.Start(context.Background(), ref, ref, func(ctx context.Context, in agent.Invocation) (*object.Object, error) {
		close(entered)
		<-ctx.Done()
		<-finish
		close(exited)
		return nil, ctx.Err()
	}, func(ctx context.Context, in agent.Invocation, result *object.Object) (agent.Verdict, error) {
		return agent.Verdict{Passed: true}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	<-entered

	observerBrief, disconnect := context.WithCancel(context.Background())
	response := newStream()
	req := httptest.NewRequest("GET", "http://"+app.host+"/events?token="+app.token, nil).WithContext(observerBrief)
	observed := make(chan struct{})
	go func() { app.ServeHTTP(response, req); close(observed) }()
	<-response.flushed
	disconnect()
	<-observed
	if run.Snapshot().State != agent.Running {
		t.Fatal("disconnect changed native run")
	}
	if request(t, app, command{Action: "save"}).Code != 409 {
		t.Fatal("borrowed save accepted")
	}
	if request(t, app, command{Action: "cancel"}).Code != 200 {
		t.Fatal("cancel failed")
	}
	if request(t, app, command{Action: "close", Discard: true}).Code != 409 {
		t.Fatal("cancel released ownership before callback returned")
	}
	response = newStream()
	req = httptest.NewRequest("GET", "http://"+app.host+"/events?token="+app.token, nil)
	observed = make(chan struct{})
	go func() { app.ServeHTTP(response, req); close(observed) }()
	<-response.flushed
	stopped := make(chan error, 1)
	go func() { stopped <- app.Stop() }()
	close(finish)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	<-observed
	<-exited
	if !strings.Contains(response.Body.String(), "event: stopped") {
		t.Fatal(response.Body.String())
	}
	if !app.Service.Snapshot().Closed || run.Snapshot().State != agent.Cancelled {
		t.Fatal("shutdown incomplete")
	}
	p, err := project.Open(filepath.Join(app.root, "run.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, ok := p.Revision("query", "example", 1); ok {
		t.Fatal("shutdown saved staged state")
	}
}

// TestRunCancellation verifies listener shutdown and startup failures.
//
// Verifies: J-05@1/AC-01.
func TestRunCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var output bytes.Buffer
	if err := Run(ctx, t.TempDir(), 0, &output, io.Discard); err != nil {
		if !strings.Contains(err.Error(), "operation not permitted") {
			t.Fatal(err)
		}
		t.Log("Listener startup denied by execution sandbox; live listener shutdown is covered by the external browser suite when permitted.")
	} else if !strings.Contains(output.String(), "http://127.0.0.1:") {
		t.Fatal(output.String())
	}
	if err := Run(ctx, t.TempDir(), -1, &output, io.Discard); err == nil {
		t.Fatal("invalid port accepted")
	}
	invalidDataDir := filepath.Join(t.TempDir(), "data-file")
	if err := os.WriteFile(invalidDataDir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, invalidDataDir, 0, &output, io.Discard); err == nil {
		t.Fatal("regular file accepted as data directory")
	}
	// Verify cancelled request briefs terminate streams without closing the service.
	app := fixture(t)
	requestContext, stop := context.WithTimeout(context.Background(), time.Second)
	stop()
	req := httptest.NewRequest("GET", "http://"+app.host+"/events?token="+app.token, nil).WithContext(requestContext)
	response := httptest.NewRecorder()
	app.ServeHTTP(response, req)
	if app.Service.Snapshot().Closed {
		t.Fatal("observer closed service")
	}
	if !errors.Is(app.Service.Save(), workspace.ErrNoProject) {
		t.Fatal("observer changed service")
	}
}

// streamRecorder signals flushed data without requiring a network listener.
//
// Implements: J-05@1/AC-09.
type streamRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
}

// newStream creates a bounded notification recorder for handler tests.
//
// Implements: J-05@1/AC-09.
func newStream() *streamRecorder {
	return &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
}

// Flush records the flush and signals an observer without blocking.
//
// Implements: J-05@1/AC-09.
func (s *streamRecorder) Flush() {
	s.ResponseRecorder.Flush()
	select {
	case s.flushed <- struct{}{}:
	default:
	}
}

// TestLifecycleStderr verifies that each successful action reaches stderr before shutdown.
//
// Verifies: J-06@2/AC-09.
func TestLifecycleStderr(t *testing.T) {
	dir := t.TempDir()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()

	original := os.Stderr
	os.Stderr = writer
	app, err := New(dir, "127.0.0.1:12345", workspace.New(nil))
	os.Stderr = original
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop() })

	lines := bufio.NewReader(reader)
	for _, tc := range []struct {
		command command
		event   string
	}{
		{command{Action: "create", Name: "logging.db"}, "created project"},
		{command{Action: "draft-event", Revision: project.Revision{Kind: "created method draft"}, Name: "Example › test"}, "created method draft"},
		{command{Action: "stage", Revision: project.Revision{Kind: "query", Identifier: "example", Version: 1, Text: "private source text"}}, "staged definition"},
		{command{Action: "save"}, "saved project"},
		{command{Action: "close"}, "closed project"},
	} {
		if response := request(t, app, tc.command); response.Code != 200 {
			t.Fatalf("%s: %s", tc.command.Action, response.Body.String())
		}
		if err := reader.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		line, err := lines.ReadString('\n')
		if err != nil || !strings.Contains(line, tc.event) {
			t.Fatalf("waiting for %q before shutdown: %q (%v)", tc.event, line, err)
		}
		if strings.Contains(line, app.token) || strings.Contains(line, "private source text") {
			t.Fatalf("unexpected capability or source text in stderr: %s", line)
		}
	}
}

// TestModelExampleCommands checks model example staging, stale project guards,
// and the run and result lifecycle through the authenticated Workbench API.
//
// Verifies: J-09@1/AC-01, J-09@1/AC-04, J-09@1/AC-05, J-09@1/AC-06, J-10@2/AC-09, J-11@2/AC-11, J-16@1/AC-01.
func TestModelExampleCommands(t *testing.T) {
	s := workspace.NewWithModelExecution(nil, "fake-model", func(_ context.Context, prompt string) (string, error) {
		if !strings.HasPrefix(prompt, "Task: Summarize these release review notes") {
			return "", errors.New("unexpected example prompt")
		}
		return "Check backups and document rollback.", nil
	})
	app, err := New(t.TempDir(), "127.0.0.1:12345", s)
	if err != nil {
		t.Fatal(err)
	}
	logFile, err := os.CreateTemp(t.TempDir(), "ide-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	defer app.Stop()
	app.logger.SetOutput(logFile)

	if response := request(t, app, command{Action: "create", Name: "model.db"}); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if response := request(t, app, command{Action: "stage", ProjectID: "previous"}); response.Code != 400 {
		t.Fatal("stale project command accepted")
	}
	stageFixture(t, app, "model")
	catalog := request(t, app, command{Action: "navigation"})
	for _, query := range []string{"review-notes-model-risks", "review-notes-model-follow-ups"} {
		if catalog.Code != 200 || !strings.Contains(catalog.Body.String(), query) {
			t.Fatalf("model demo omitted %s: %s", query, catalog.Body)
		}
	}
	response := request(t, app, command{Action: "run", Agent: agent.Reference{Identifier: "openai-smalltalk", Version: 1}, Query: agent.Reference{Identifier: "review-notes-model", Version: 1}})
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	record := s.RunSnapshot()
	for record.State != agent.Succeeded && time.Now().Before(deadline) {
		if record.State == agent.Failed || record.State == agent.Cancelled {
			t.Fatalf("unexpected run outcome: %+v", record)
		}
		time.Sleep(time.Millisecond)
		record = s.RunSnapshot()
	}
	if record.State != agent.Succeeded {
		t.Fatalf("run did not succeed: %+v", record)
	}
	for _, c := range []command{
		{Action: "release"},
		{Action: "accept", Name: "review", RunID: record.ID},
		{Action: "save"},
		{Action: "close"},
		{Action: "open", Name: "model.db"},
	} {
		if response := request(t, app, c); response.Code != 200 {
			t.Fatalf("%s: %s", c.Action, response.Body.String())
		}
	}
	response = request(t, app, command{Action: "inspect", Name: "__executions/review"})
	if response.Code != 200 || !strings.Contains(response.Body.String(), "fake-model") {
		t.Fatal(response.Body.String())
	}
	for deadline := time.Now().Add(time.Second); ; {
		logged, err := os.ReadFile(logFile.Name())
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(logged, []byte("submitted run")) && bytes.Contains(logged, []byte("finished run")) {
			for _, fragment := range []string{"query review-notes-model@1", "agent openai-smalltalk@1", "model fake-model", "state succeeded"} {
				if !strings.Contains(string(logged), fragment) {
					t.Fatalf("run log omitted %s: %s", fragment, logged)
				}
			}
			if bytes.Contains(logged, []byte("Check backups")) {
				t.Fatal("run log included the model reply")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run logs did not reach the file before shutdown: %s", logged)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestNavigationCommands verifies project scoping and credential-free inspection
// of staged definitions, saved executions, and host model metadata.
//
// Verifies: J-10@1/AC-01, J-10@1/AC-02, J-10@1/AC-04, J-10@1/AC-05, J-10@1/AC-06, J-10@1/AC-07, J-10@2/AC-08.
func TestNavigationCommands(t *testing.T) {
	t.Setenv("STAI_ACP_AGENTS", "")
	plain := fixture(t)
	if response := request(t, plain, command{Action: "model-configuration"}); response.Code != 200 ||
		strings.TrimSpace(response.Body.String()) != `{"Provider":"OpenAI","Model":""}` {
		t.Fatalf("unconfigured model response: %d %s", response.Code, response.Body)
	}
	service := workspace.NewWithModelExecution(nil, "test-model", func(context.Context, string) (string, error) {
		return "", errors.New("configuration inspection invoked the adapter")
	})
	app, err := New(t.TempDir(), "127.0.0.1:12345", service)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop() })
	ok := func(c command) string {
		t.Helper()
		response := request(t, app, c)
		if response.Code != 200 {
			t.Fatalf("%s: HTTP %d %s", c.Action, response.Code, response.Body)
		}
		return strings.TrimSpace(response.Body.String())
	}
	if got := ok(command{Action: "model-configuration"}); got != `{"Provider":"OpenAI","Model":"test-model"}` {
		t.Fatalf("configured model response: %s", got)
	}
	ok(command{Action: "create", Name: "nav.db"})
	stageFixture(t, app, "review")
	stageFixture(t, app, "model")
	catalog := ok(command{Action: "navigation"})
	for _, identifier := range []string{"local-smalltalk", "openai-smalltalk", "review-notes", "review-notes-model"} {
		if !strings.Contains(catalog, `"Identifier":"`+identifier+`"`) {
			t.Fatalf("missing %s from %s", identifier, catalog)
		}
	}
	if response := request(t, app, command{Action: "navigation", ProjectID: "previous-project"}); response.Code != 400 {
		t.Fatalf("stale project command: HTTP %d %s", response.Code, response.Body)
	}
	agentRef := agent.Reference{Identifier: "local-smalltalk", Version: 1}
	queryRef := agent.Reference{Identifier: "review-notes", Version: 1}
	definition := ok(command{Action: "read", Revision: project.Revision{Kind: "agent", Identifier: agentRef.Identifier, Version: agentRef.Version}})
	if !strings.Contains(definition, "smalltalk/local-executor/v1") || service.RunSnapshot() != nil {
		t.Fatalf("agent inspection changed execution state or omitted the source: %s", definition)
	}
	ok(command{Action: "run", Agent: agentRef, Query: queryRef})
	deadline := time.Now().Add(time.Second)
	for service.RunSnapshot().State != agent.Succeeded {
		if time.Now().After(deadline) {
			t.Fatalf("run did not succeed: %+v", service.RunSnapshot())
		}
		time.Sleep(time.Millisecond)
	}
	if response := request(t, app, command{Action: "saved-execution", Name: "notes"}); response.Code != 409 {
		t.Fatalf("borrowed project inspection: HTTP %d %s", response.Code, response.Body)
	}
	ok(command{Action: "release"})
	ok(command{Action: "accept", Name: "notes", RunID: service.RunSnapshot().ID})
	ok(command{Action: "save"})
	ok(command{Action: "close"})
	ok(command{Action: "open", Name: "nav.db"})
	saved := ok(command{Action: "saved-execution", Name: "notes"})
	for _, fragment := range []string{"local-smalltalk@1", "review-notes@1", "passed", "Outcome"} {
		if !strings.Contains(saved, fragment) {
			t.Fatalf("missing %s from %s", fragment, saved)
		}
	}
}

// TestClassBrowserCapabilities verifies class metadata for the source service receivers.
//
// Verifies: J-10@6/AC-18, J-10@8/AC-23, J-11@1/AC-05, J-11@6/AC-20, J-12@1/AC-05, J-12@1/AC-07, J-16@1/AC-08, J-19@1/AC-01, J-19@1/AC-16.
func TestClassBrowserCapabilities(t *testing.T) {
	app := fixture(t)
	if response := request(t, app, command{Action: "create", Name: "browser.db"}); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	response := request(t, app, command{Action: "classes"})
	var classes []workspace.ClassRevision
	if err := json.Unmarshal(response.Body.Bytes(), &classes); response.Code != 200 || err != nil {
		t.Fatalf("classes: HTTP %d: %s (%v)", response.Code, response.Body, err)
	}
	for _, c := range classes {
		if c.Class == "JSON" {
			t.Fatal("obsolete JSON reference")
		}
	}
	for name, selectors := range map[string][]string{
		"CSVEncoder":       {"new", "quote:", "separator:", "hasHeaders:", "write:on:"},
		"CSVDecoder":       {"readFrom:do:", "decode:", "readFrom:"},
		"CSVDocument":      {"headers", "rows", "isEmpty"},
		"MarkdownDocument": {"section:", "replaceSection:with:", "tableOfContents", "blocks", "links", "headings"},
		"MarkdownEncoder":  {"encode:", "write:on:"},
		"MarkdownDecoder":  {"decode:", "readFrom:"},
		"Model":            {"complete:"}, "Prompt": {"new", "task:", "input:text:", "output:", "rule:", "brief:", "brief:improving:", "brief:revision:", "documentJSON"}, "JSONEncoder": {"encode:"}, "JSONDecoder": {"decode:"}, "HTTPClient": {"get:", "request:url:body:"}, "HTTPServer": {"on:do:"}, "JSONDocument": {"at:", "includesPath:", "at:keysAndValuesDo:", "jsonDocumentAt:", "jsonAt:", "asObject", "asJSONString"}} {
		count := 0
		for _, class := range classes {
			if class.Class != name {
				continue
			}
			count++
			parent := "Object"
			if strings.HasPrefix(name, "JSON") || strings.HasPrefix(name, "CSV") || strings.HasPrefix(name, "Markdown") {
				parent = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(name, "Markdown"), "JSON"), "CSV")
			} else if strings.HasPrefix(name, "HTTP") {
				parent = "Net"
			}
			if !class.Builtin || class.CanSubclass || class.Superclass != parent || len(class.Methods) < len(selectors) {
				t.Fatalf("invalid class reference: %+v", class)
			}
			for _, selector := range selectors {
				found := false
				for _, m := range class.Methods {
					if m.Selector == selector && m.Description != "" {
						found = true
					}
				}
				if !found {
					t.Fatalf("missing selector reference: %s", selector)
				}
			}
		}
		if count != 1 {
			t.Fatalf("expected one reference for %s, got %d", name, count)
		}
	}
}

// TestBriefRevisionCommands covers immutable Brief editing and revision
// discovery through the authenticated Workbench API.
//
// Verifies: J-11@1/AC-01, J-11@1/AC-02.
func TestBriefRevisionCommands(t *testing.T) {
	app := fixture(t)
	revisions := []project.Revision{
		{Kind: "brief", Identifier: "EditorialPolicy", Version: 1, Text: "Use blocklist."},
		{Kind: "brief", Identifier: "EditorialPolicy", Version: 2, Text: "Preserve quotations."},
	}
	commands := []command{{Action: "create", Name: "policy.db"},
		{Action: "stage", Revision: revisions[0]}, {Action: "stage", Revision: revisions[1]},
		{Action: "save"}, {Action: "close"}, {Action: "open", Name: "policy.db"}}
	for _, c := range commands {
		if result := request(t, app, c); result.Code != 200 {
			t.Fatalf("%s: %s", c.Action, result.Body)
		}
	}
	response := request(t, app, command{Action: "navigation"})
	var catalog workspace.Navigation
	if err := json.Unmarshal(response.Body.Bytes(), &catalog); err != nil || len(catalog.Briefs) != 2 {
		t.Fatalf("revision catalog: %s (%v)", response.Body, err)
	}
	for i, revision := range revisions {
		if reference := catalog.Briefs[i]; reference.Identifier != revision.Identifier || reference.Version != revision.Version {
			t.Fatal(reference)
		}
		response = request(t, app, command{Action: "read", Revision: revision})
		var loaded project.Revision
		if err := json.Unmarshal(response.Body.Bytes(), &loaded); err != nil || loaded != revision {
			t.Fatalf("read: %s (%v)", response.Body, err)
		}
	}
	revisions[0].Text = "Overwrite the first revision."
	if response = request(t, app, command{Action: "stage", Revision: revisions[0]}); response.Code != 409 {
		t.Fatalf("immutable revision changed: %d %s", response.Code, response.Body)
	}
}

// TestCancelModelRunKeepsProjectOpen checks cancellation during the provider
// call and verifies that the same project can be used after the run stops.
//
// Verifies: J-11@2/AC-11, J-11@2/AC-12.
func TestCancelModelRunKeepsProjectOpen(t *testing.T) {
	started := make(chan struct{})
	service := workspace.NewWithModelExecution(nil, "fake-model", func(ctx context.Context, _ string) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	})
	app, err := New(t.TempDir(), "127.0.0.1:12345", service)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop() })
	if response := request(t, app, command{Action: "create", Name: "cancel.db"}); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	stageFixture(t, app, "model")
	before := service.Snapshot()
	response := request(t, app, command{Action: "run", Agent: agent.Reference{Identifier: "openai-smalltalk", Version: 1}, Query: agent.Reference{Identifier: "review-notes-model", Version: 1}})
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"Model":"fake-model"`) || !strings.Contains(response.Body.String(), `"SubmittedAt"`) {
		t.Fatalf("submission: %s", response.Body)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("model execution did not start")
	}
	if response := request(t, app, command{Action: "cancel"}); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	for service.Snapshot().Borrowed && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	after := service.Snapshot()
	if after.Borrowed || after.ID != before.ID || after.Path != before.Path || service.RunSnapshot().State != agent.Cancelled {
		t.Fatalf("unexpected state after cancellation: %+v", after)
	}
	if response := request(t, app, command{Action: "classes"}); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
}

// TestDeleteProject verifies that deletion is limited to closed project databases.
//
// Verifies: J-05@1.
func TestDeleteProject(t *testing.T) {
	app := fixture(t)
	const name = "delete-me.db"
	for _, op := range []command{{Action: "create", Name: name}, {Action: "save"}} {
		if response := request(t, app, op); response.Code != 200 {
			t.Fatal(response.Body.String())
		}
	}
	remove := command{Action: "delete-project", Name: name}
	if response := request(t, app, remove); response.Code == 200 {
		t.Fatal("deleted an open project")
	}
	if response := request(t, app, command{Action: "close"}); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if err := os.WriteFile(filepath.Join(app.root, "unrelated.db"), []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"../outside.db", "unrelated.db"} {
		if response := request(t, app, command{Action: "delete-project", Name: invalid}); response.Code == 200 {
			t.Fatalf("deleted invalid project %s", invalid)
		}
	}
	if response := request(t, app, remove); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if _, err := os.Stat(filepath.Join(app.root, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed project still exists: %v", err)
	}
}

// TestCounterDetails verifies Workbench class navigation metadata after staging the demo.
//
// Verifies: J-16@1/AC-03, J-16@1/AC-08.
func TestCounterDetails(t *testing.T) {
	app := fixture(t)
	if r := request(t, app, command{Action: "create", Name: "shared.db"}); r.Code != 200 {
		t.Fatal(r.Body)
	}
	stageFixture(t, app, "numeric")
	for _, cmd := range []command{{Action: "save"}, {Action: "close"}, {Action: "open", Name: "shared.db"}} {
		if res := request(t, app, cmd); res.Code != 200 {
			t.Fatalf("%s: %s", cmd.Action, res.Body.String())
		}
	}
	var classes []workspace.ClassRevision
	if err := json.Unmarshal(request(t, app, command{Action: "classes"}).Body.Bytes(), &classes); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, c := range classes {
		switch c.Class {
		case "NumericCounter":
			if strings.Join(c.ClassVariables, " ") != "Count" {
				t.Fatal(c)
			}
			found++
		case "CounterRead", "CounterIncrement":
			if c.Superclass != "NumericCounter" || len(c.ClassVariables) != 0 {
				t.Fatal(c)
			}
			found++
		}
	}
	if found != 3 {
		t.Fatalf("found %d demo classes", found)
	}
}

// stageFixture imports historical projects through normal revision staging.
//
// Verifies: J-16@3/AC-14.
func stageFixture(t *testing.T, app *Server, name string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var revisions []project.Revision
	if err := json.Unmarshal(data, &revisions); err != nil {
		t.Fatal(err)
	}
	for _, rev := range revisions {
		if r := request(t, app, command{Action: "stage", Revision: rev}); r.Code != 200 {
			t.Fatalf("%s: %s", rev.Identifier, r.Body)
		}
	}
}

// TestRetiredInstallers checks that old staging requests cannot change a project.
//
// Verifies: J-16@3/AC-13.
func TestRetiredInstallers(t *testing.T) {
	app := fixture(t)
	if r := request(t, app, command{Action: "create", Name: "empty.db"}); r.Code != 200 {
		t.Fatal(r.Body)
	}
	for _, action := range []string{"create-example", "create-model-example", "create-markdown-example", "stage-numeric-tests", "create-ui-game", "stage-daily-plan"} {
		if r := request(t, app, command{Action: action}); r.Code != 400 || app.Service.Snapshot().Dirty {
			t.Errorf("%s: %d %s", action, r.Code, r.Body)
		}
	}
}

// TestAgentCatalog exposes ordered aliases while keeping host configuration private.
//
// Verifies: J-16@4/AC-15, J-16@4/AC-18.
func TestAgentCatalog(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]map[string]any{
		{"name": "First", "command": executable, "args": []string{"private-arg"}, "env": []string{"PRIVATE_ENV"}},
		{"name": "Second", "command": executable},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("STAI_ACP_AGENTS", string(raw))
	app := fixture(t)
	r := request(t, app, command{Action: "model-configuration"})
	var config map[string]any
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &config) != nil || len(config) != 3 || !strings.Contains(r.Body.String(), `"Agents":["First","Second"]`) {
		t.Fatalf("unexpected public metadata: %s", r.Body)
	}
	if r = request(t, app, command{Action: "create", Name: "agents.db"}); r.Code != 200 {
		t.Fatal(r.Body)
	}
	r = request(t, app, command{Action: "classes"})
	for _, class := range []string{"Agents", "Agent", "AgentSession"} {
		if !strings.Contains(r.Body.String(), `"Class":"`+class+`"`) {
			t.Fatalf("missing %s", class)
		}
	}
}

// TestLibraryExchangeCommands checks authenticated preview and transfer of source with unresolved dependencies.
//
// Verifies: J-19@1/AC-12, J-19@1/AC-13, J-19@1/AC-14, J-20@3/AC-20, J-20@3/AC-21, J-20@4/AC-24.
func TestLibraryExchangeCommands(t *testing.T) {
	app := fixture(t)
	app.files = t.TempDir()
	send := func(c command) []byte {
		t.Helper()
		res := request(t, app, c)
		if res.Code != 200 {
			t.Fatalf("%s: %s", c.Action, res.Body.String())
		}
		return res.Body.Bytes()
	}
	send(command{Action: "create", Name: "source.db"})
	src := `{"schema":"smalltalk-ai/source-query/v1","class":"Report","superclass":"Object","slots":["title"],"classVariables":["Total"],"imports":["Missing"],"methods":[{"protocol":"testing","selector":"run","source":"run\n    \"Grüße\"\n    ^ Unknown new"}],"workspace":"'stop' error: 'do not execute'"}`
	r := project.Revision{Kind: "query", Identifier: "report-origin", Version: 7, Text: src}
	send(command{Action: "stage", Revision: r})
	selection := workspace.LibrarySelection{Name: "Reports", Classes: []string{"Report"}}
	var file string
	if err := json.Unmarshal(send(command{Action: "export-library", Library: selection}), &file); err != nil {
		t.Fatal(err)
	}
	if file != "Reports.stai.json" || request(t, app, command{Action: "export-library", Library: selection}).Code == 200 {
		t.Fatal("filename or overwrite")
	}
	path := filepath.Join(app.files, file)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(path, filepath.Join(app.files, "alias.stai.json")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"alias.stai.json", "../Reports.stai.json", path, ".hidden.stai.json", "Reports.json"} {
		if request(t, app, command{Action: "preview-library", File: bad}).Code == 200 {
			t.Fatal("unsafe name", bad)
		}
	}
	send(command{Action: "close", Discard: true})
	send(command{Action: "create", Name: "destination.db"})
	if got := strings.TrimSpace(string(send(command{Action: "library-files"}))); got != `["Reports.stai.json"]` {
		t.Fatal(got)
	}
	var view workspace.LibraryPreview
	if err := json.Unmarshal(send(command{Action: "preview-library", File: file}), &view); err != nil {
		t.Fatal(err)
	}
	preview := view.Classes[0]
	if preview.OriginID != r.Identifier || preview.OriginVersion != 7 || preview.Version != 1 || app.Service.Snapshot().Dirty {
		t.Fatal(preview)
	}
	if err = os.WriteFile(path, append(original, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if request(t, app, command{Action: "import-library", File: file, Library: selection, Digest: view.Digest}).Code == 200 || app.Service.Snapshot().Dirty {
		t.Fatal("changed file accepted")
	}
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	send(command{Action: "import-library", File: file, Library: selection, Digest: view.Digest})
	var saved project.Revision
	if err := json.Unmarshal(send(command{Action: "read", Revision: project.Revision{Kind: "query", Identifier: preview.Identifier, Version: preview.Version}}), &saved); err != nil {
		t.Fatal(err)
	}
	var before, after map[string]any
	if json.Unmarshal([]byte(src), &before) != nil || json.Unmarshal([]byte(saved.Text), &after) != nil || !reflect.DeepEqual(before, after) {
		t.Fatal(saved)
	}
	if request(t, app, command{Action: "import-library", File: file, Library: selection, Digest: view.Digest}).Code == 200 {
		t.Fatal("stale confirmation accepted")
	}
}
