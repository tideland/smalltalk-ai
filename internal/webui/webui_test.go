package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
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
// Implements: J-05@1.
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

	observerContext, disconnect := context.WithCancel(context.Background())
	response := newStream()
	req := httptest.NewRequest("GET", "http://"+app.host+"/events?token="+app.token, nil).WithContext(observerContext)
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
	if err := Run(ctx, t.TempDir(), 0, &output); err != nil {
		if !strings.Contains(err.Error(), "operation not permitted") {
			t.Fatal(err)
		}
		t.Log("Listener startup denied by execution sandbox; live listener shutdown is covered by the external browser suite when permitted.")
	} else if !strings.Contains(output.String(), "http://127.0.0.1:") {
		t.Fatal(output.String())
	}
	if err := Run(ctx, t.TempDir(), -1, &output); err == nil {
		t.Fatal("invalid port accepted")
	}
	if err := Run(ctx, filepath.Join(t.TempDir(), "missing"), 0, &output); err == nil {
		t.Fatal("missing directory accepted")
	}
	// Verify cancelled request contexts terminate streams without closing the service.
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

// TestLifecycleStderr verifies that a newly constructed server logs directly to process stderr.
//
// Verifies: J-06@2/AC-09.
func TestLifecycleStderr(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stderr.log")
	stderr, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	original := os.Stderr
	os.Stderr = stderr
	app, err := New(dir, "127.0.0.1:12345", workspace.New(nil))
	os.Stderr = original
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop() })

	for _, c := range []command{
		{Action: "create", Name: "logging.db"},
		{Action: "draft-event", Revision: project.Revision{Kind: "created method draft"}, Name: "Example › test"},
		{Action: "stage", Revision: project.Revision{Kind: "query", Identifier: "example", Version: 1, Text: "private source text"}},
		{Action: "save"},
		{Action: "close"},
	} {
		if response := request(t, app, c); response.Code != 200 {
			t.Fatalf("%s: %s", c.Action, response.Body.String())
		}
	}
	logged, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []string{"created project", "created method draft", "staged definition", "saved project", "closed project"} {
		if !bytes.Contains(logged, []byte(event)) {
			t.Errorf("missing %q in stderr: %s", event, logged)
		}
	}
	if bytes.Contains(logged, []byte(app.token)) || bytes.Contains(logged, []byte("private source text")) {
		t.Fatalf("unexpected capability or source text in stderr: %s", logged)
	}
}

// TestModelExampleCommands checks model example staging, stale project guards,
// and the run and result lifecycle through the authenticated Workbench API.
//
// Verifies: J-09@1/AC-01, J-09@1/AC-04, J-09@1/AC-05, J-09@1/AC-06.
func TestModelExampleCommands(t *testing.T) {
	s := workspace.NewWithModelExecution(nil, "fake-model", func(_ context.Context, prompt string) (string, error) {
		if !strings.HasPrefix(prompt, "Summarize these release review notes") {
			return "", errors.New("unexpected example prompt")
		}
		return "Check backups and document rollback.", nil
	})
	app, err := New(t.TempDir(), "127.0.0.1:12345", s)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Stop()

	if response := request(t, app, command{Action: "create", Name: "model.db"}); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if response := request(t, app, command{Action: "create-model-example", ProjectID: "previous"}); response.Code != 400 {
		t.Fatal("stale project command accepted")
	}
	response := request(t, app, command{Action: "create-model-example"})
	var example struct {
		Query project.Revision
		Agent project.Revision
	}
	if err := json.Unmarshal(response.Body.Bytes(), &example); response.Code != 200 || err != nil {
		t.Fatalf("stage example: %s (%v)", response.Body.String(), err)
	}
	response = request(t, app, command{
		Action: "run",
		Agent:  agent.Reference{Identifier: example.Agent.Identifier, Version: example.Agent.Version},
		Query:  agent.Reference{Identifier: example.Query.Identifier, Version: example.Query.Version},
	})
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
}
