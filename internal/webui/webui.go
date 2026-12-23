// Package webui serves the embedded local browser workspace.
//
// Implements: J-05@1.
package webui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/openai"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/workspace"
)

// assets contains generated browser assets and the HTML template.
//
//go:embed assets/*
var assets embed.FS

// Server owns HTTP resources, directory selection, and a coordinated workspace.
// The directory must be controlled by the local user, without concurrent hostile
// filesystem modifications. All browser requests share one workspace.
//
// Implements: J-05@1/AC-01, J-05@1/AC-03, J-05@1/AC-07, J-14@1/AC-02, J-17@1/AC-11, J-17@1/AC-19, INC-0002/AC-01, J-20@1/AC-16, J-20@4/AC-24.
type Server struct {
	Service         *workspace.Service
	direct, details bool
	batchRetry      bool
	root            string
	briefs, files   string
	host            string
	token           string
	done            chan struct{}
	once            sync.Once
	forms           sync.Map
	commands        sync.Mutex
	runLogs         sync.WaitGroup
	logger          *log.Logger
}

// New validates a local directory and exact loopback authority and creates a capability.
//
// Implements: J-05@1/AC-03, J-20@1/AC-14.
func New(directory, host string, service *workspace.Service) (*Server, error) {
	hostname, _, err := net.SplitHostPort(host)
	if err != nil || net.ParseIP(hostname) == nil || !net.ParseIP(hostname).IsLoopback() {
		return nil, errors.New("server requires a loopback IP authority")
	}
	root, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || service == nil {
		return nil, errors.New("project directory and workspace are required")
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	service.SetDiagnosticAccess(hex.EncodeToString(secret[:]), false)
	return &Server{
		Service: service, root: root, host: host, token: hex.EncodeToString(secret[:]),
		done: make(chan struct{}), logger: log.New(os.Stderr, "", log.LstdFlags),
	}, nil
}

// URL returns the local launch URL with its capability in the fragment.
//
// Implements: J-05@1/AC-01, J-05@1/AC-03, J-09@1/AC-05.
func (s *Server) URL() string { return "http://" + s.host + "/#" + s.token }

// Stop ends event streams before joining execution and closing project storage.
//
// Implements: J-05@1/AC-01, J-05@1/AC-07.
func (s *Server) Stop() error {
	s.once.Do(func() { close(s.done) })
	s.commands.Lock()
	defer s.commands.Unlock()
	path := s.Service.Snapshot().Path
	err := s.Service.Shutdown()
	s.runLogs.Wait()
	if path != "" && err == nil {
		s.logAction("closed project on shutdown", path)
	}
	return err
}

// logAction records a successful browser action with a quoted label and no source text.
//
// Implements: J-05@1/AC-02, J-06@1/AC-09, J-20@1/AC-14.
func (s *Server) logAction(action, label string) {
	s.logger.Printf("%s %q", action, s.Service.SafeDiagnosticText(label))
}

// ServeHTTP enforces authority, origin, capability, and bounded JSON commands.
//
// Implements: J-05@1/AC-03, J-05@1/AC-07, J-17@1/AC-09, J-17@1/AC-11, J-17@1/AC-12, J-17@1/AC-17, J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20, INC-0002/AC-01, J-17@2/AC-24, J-20@1/AC-14, J-20@1/AC-16, J-20@3/AC-21, J-20@4/AC-24.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'")
	if r.Host != s.host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+s.host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, "local same-origin access required", http.StatusForbidden)
		return
	}
	select {
	case <-s.done:
		http.Error(w, "server stopped", http.StatusServiceUnavailable)
		return
	default:
	}
	if r.URL.Path == "/" && r.Method == http.MethodGet {
		page, err := template.ParseFS(assets, "assets/index.html")
		if err != nil {
			http.Error(w, "template unavailable", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = page.Execute(w, struct{ Direct bool }{s.direct})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/assets/") && r.Method == http.MethodGet {
		if r.URL.Path == "/assets/diagram.html" {
			serveDiagram(w)
			return
		}
		files, _ := fs.Sub(assets, "assets")
		http.StripPrefix("/assets/", http.FileServer(http.FS(files))).ServeHTTP(w, r)
		return
	}
	capability := r.Header.Get("X-Workspace-Token")
	if r.URL.Path == "/events" {
		capability = r.URL.Query().Get("token")
	}
	if subtle.ConstantTimeCompare([]byte(capability), []byte(s.token)) != 1 {
		http.Error(w, "launch with the printed capability URL", 403)
		return
	}
	if r.URL.Path == "/events" && r.Method == http.MethodGet {
		s.events(w, r)
		return
	}
	if r.URL.Path != "/api" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST required", 405)
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "JSON required", 415)
		return
	}
	var command command
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || !utf8.Valid(raw) {
		http.Error(w, "expected UTF-8 command within the byte limit", http.StatusBadRequest)
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&command); err != nil {
		http.Error(w, "invalid or oversized command", 400)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		http.Error(w, "one command required", 400)
		return
	}
	if command.Action == "answer-form" {
		s.answerForm(w, command)
		return
	}
	if command.Action == "open-settings" {
		if !s.commands.TryLock() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Wait for the current operation to finish before opening Settings."})
			return
		}
		defer s.commands.Unlock()
	} else if command.Action != "check-syntax" && command.Action != "refresh-models" && command.Action != "settings" {
		s.commands.Lock()
		defer s.commands.Unlock()
	}
	if (command.Action == "ui-event" || command.Action == "close-ui") && s.Service.Snapshot().Application && command.Version != s.Service.CurrentUI().Version {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Stale application event. Reload the current view."})
		return
	}
	if command.Action == "ui-event" && r.Header.Get("Accept") == "application/x-ndjson" {
		if command.ProjectID == "" || s.Service.Snapshot().ID != command.ProjectID {
			http.Error(w, "project changed", 409)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		encoder := json.NewEncoder(w)
		publish := func(view object.UIView) error {
			if err := encoder.Encode(map[string]any{"progress": view}); err != nil {
				return err
			}
			return http.NewResponseController(w).Flush()
		}
		view, err := s.Service.DispatchUIProgress(s.interactive(r.Context(), w, command.ProjectID), command.Panel, command.Control, command.Name, command.Values, publish)
		if err != nil {
			_ = encoder.Encode(map[string]any{"error": s.executionError(err), "view": s.Service.CurrentUI()})
			return
		}
		_ = encoder.Encode(map[string]any{"result": view})
		s.finishDirect(view)
		return
	}
	result, err := s.execute(r.Context(), command)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, workspace.ErrBusy) || errors.Is(err, workspace.ErrDirty) || errors.Is(err, workspace.ErrOpen) || errors.Is(err, project.ErrConflict) {
			status = http.StatusConflict
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		problem := err.Error()
		if command.Action == "ui-event" || command.Action == "launch-ui" {
			problem = s.executionError(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"error": problem})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
	if v, ok := result.(object.UIView); ok {
		s.finishDirect(v)
	}
}

// command carries one explicit lifecycle or definition operation.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04, J-11@1/AC-02, J-14@1/AC-07, J-15@1/AC-03, J-15@1/AC-06, J-17@1/AC-09, J-17@1/AC-19, INC-0002/AC-01, J-17@2/AC-24, J-20@3/AC-21.
type command struct {
	Library                  workspace.LibrarySelection
	Owner, Dialog, Operation string
	Sequence                 uint64
	Version                  uint64
	Answer                   acp.Answer
	Base                     string
	Adapter                  acp.Adapter
	MCP                      *mcp.Definition
	Panel                    object.ID
	Control                  object.ID
	Values                   map[object.ID]string
	Action                   string
	ProjectID                string
	Name                     string
	Source                   string
	Expected                 string
	File                     string
	Digest                   string
	Connection               string
	Model                    string
	Credential               string
	Discard                  bool
	Enabled                  bool
	Revision                 project.Revision
	Agent                    agent.Reference
	Query                    agent.Reference
	Brief                    agent.Reference
	Briefs                   []agent.Reference
	InputRoot                string
	RunID                    uint64
	Replace                  bool
}

// path accepts only regular project files directly inside the configured directory.
// Symlinks and nested or absolute paths are rejected before project access.
//
// Implements: J-05@1/AC-03.
func (s *Server) path(name string) (string, error) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") || !strings.HasSuffix(name, ".db") {
		return "", errors.New("choose a project filename ending in .db inside the project directory")
	}
	path := filepath.Join(s.root, name)
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err == nil && !info.Mode().IsRegular() {
		return "", errors.New("project must be a regular file, not a symlink")
	}
	return path, nil
}

// execute handles parser-only checks independently and routes project commands through the workspace service.
//
// Implements: J-05@1/AC-02, J-05@1/AC-03, J-05@1/AC-04, J-05@1/AC-07, J-09@1/AC-05, J-10@1, J-10@2/AC-09, J-11@1/AC-02, J-11@2/AC-11, J-11@2/AC-12, J-11@3/AC-13, J-11@3/AC-14, J-11@6/AC-18, J-11@6/AC-19, J-12@1/AC-03, J-12@1/AC-07, J-14@1/AC-02, J-14@1/AC-03, J-14@1/AC-04, J-14@1/AC-05, J-14@1/AC-06, J-14@1/AC-07, J-14@1/AC-08, J-15@1/AC-03, J-15@1/AC-06, J-17@1/AC-09, J-17@1/AC-10, J-17@1/AC-11, J-17@1/AC-12, INC-0002/AC-01, J-17@2/AC-24, J-18@1/AC-07, J-19@1/AC-12, J-19@1/AC-13, J-19@1/AC-15, J-20@1/AC-03, J-20@1/AC-15, J-20@1/AC-16, J-20@3/AC-21, J-20@4/AC-24, J-20@5/AC-25.
func (s *Server) execute(ctx context.Context, c command) (any, error) {
	switch c.Action {
	case "check-syntax":
		return checkSyntax(c.Name, c.Source)
	case "diagnostics", "clear-diagnostics", "library-files", "export-library", "preview-library", "import-library", "technical-tests", "run-technical-tests", "historical-brief", "launch-ui", "run-ui", "ui-event", "close-ui", "brief-files", "preview-brief", "export-brief", "import-brief", "delete-brief", "brief-identity", "merge-brief", "stage-brief-merge", "brief-learning", "set-brief-learn", "cancel-brief-learning", "delete-class", "draft-event", "classes", "navigation", "saved-execution", "stage", "read", "save", "close", "cancel", "release", "run", "run-workspace", "run-entry", "accept", "accept-execution", "inspect", "set-data-directory", "apply-file-write":
		if current := s.Service.Snapshot(); c.ProjectID == "" || c.ProjectID != current.ID {
			return nil, errors.New("project changed; refresh before applying this command")
		}
	}
	if s.direct || s.Service.Snapshot().Application {
		switch c.Action {
		case "diagnostics", "clear-diagnostics", "application-write", "state", "resume-ui", "ui-event", "close-ui", "open-settings", "settings", "close-settings":
		default:
			return nil, workspace.ErrBusy
		}
	}
	switch c.Action {
	case "diagnostics", "clear-diagnostics":
		if s.direct && !s.details {
			return nil, workspace.ErrBusy
		}
		return s.Service.Diagnostics(c.ProjectID, c.Action == "clear-diagnostics")
	case "application-write":
		return nil, s.Service.ResolveApplicationWrite(workspace.SettingsAccess{ProjectID: c.ProjectID, Panel: c.Panel, Version: c.Version}, c.Name, c.Replace, c.Discard)
	case "resume-ui":
		return map[string]any{"view": s.Service.ResumeUI(c.Owner), "direct": s.direct, "batchRetry": s.batchRetry, "diagnosticsEnabled": !s.direct || s.details}, nil
	case "open-settings", "settings", "close-settings":
		if s.batchRetry {
			return nil, workspace.ErrBusy
		}
		access := workspace.SettingsAccess{ProjectID: c.ProjectID, Owner: c.Owner, Dialog: c.Dialog, Panel: c.Panel, Version: c.Version, Sequence: c.Sequence}
		if c.Action == "open-settings" {
			return s.Service.OpenSettings(access)
		}
		if c.Action == "close-settings" {
			return s.Service.CloseSettings(access)
		}
		return s.Service.Settings(ctx, access, workspace.SettingsOperation{
			Operation: c.Operation, Name: c.Name, Model: c.Model, Base: c.Base, Credential: c.Credential, Adapter: c.Adapter, MCP: c.MCP,
		})
	case "navigation":
		return s.Service.Navigation()
	case "saved-execution":
		return s.Service.SavedExecution(c.Name)
	case "model-configuration":
		return s.Service.ModelConfiguration(), nil
	case "technical-tests":
		return s.Service.TechnicalTests()
	case "run-technical-tests":
		return s.Service.RunTechnicalTests(ctx, c.Name, c.Source)
	case "historical-brief":
		return s.Service.HistoricalBrief(c.Name, c.Brief)
	case "launch-ui":
		return s.Service.LaunchUI(ctx, c.Revision.Text, c.Query)
	case "run-ui":
		return s.Service.OpenRunUI(c.RunID)
	case "ui-event":
		return s.Service.DispatchUI(ctx, c.Panel, c.Control, c.Name, c.Values)
	case "close-ui":
		return s.Service.CloseUI(c.Panel)
	case "brief-files":
		entries, err := os.ReadDir(s.briefs)
		if err != nil {
			return nil, err
		}
		files := []string{}
		for _, entry := range entries {
			if _, err := s.briefFilePath(entry.Name()); err == nil && entry.Type().IsRegular() {
				files = append(files, entry.Name())
			}
		}
		return files, nil
	case "brief-identity":
		id, version, err := s.Service.BriefIdentity(c.Name)
		return struct {
			ID      string
			Version int
		}{id, version}, err
	case "preview-brief":
		file, digest, err := s.readBriefFile(c.File)
		return struct {
			Title  string
			Learn  bool
			Count  int
			Digest string
		}{file.Title, file.Learn, len(file.Revisions), digest}, err
	case "export-brief":
		file, err := s.Service.ExportBrief(c.Name)
		if err != nil {
			return nil, err
		}
		return nil, s.writeBriefFile(c.File, file)
	case "import-brief":
		file, digest, err := s.readBriefFile(c.File)
		if err != nil {
			return nil, err
		}
		if digest != c.Digest {
			return nil, fmt.Errorf("%w: the Brief file changed after preview", project.ErrConflict)
		}
		return nil, s.Service.ImportBrief(file, c.Name, c.Expected)
	case "delete-brief":
		return nil, s.Service.DeleteBrief(c.Name, c.Expected)
	case "merge-brief":
		ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		return s.Service.ProposeBriefMerge(ctx, c.Name, c.Source, c.Connection, c.Model)
	case "stage-brief-merge":
		return s.Service.StageBriefMerge(c.Name, c.Expected, c.Revision.Version, c.Revision.Text)
	case "brief-learning":
		return s.Service.BriefLearning(c.Brief)
	case "set-brief-learn":
		return nil, s.Service.SetBriefLearn(c.Name, c.Enabled)
	case "cancel-brief-learning":
		s.Service.CancelBriefLearning(c.Name)
		return nil, nil
	case "stage-calculator":
		return nil, s.Service.StageCalculator(c.ProjectID)
	case "stage-bank":
		return nil, s.Service.StageBank(c.ProjectID)
	case "mcp-connections":
		return s.Service.MCPConnections(c.ProjectID)
	case "edit-mcp":
		return nil, s.Service.EditMCP(c.ProjectID, c.Name, c.MCP)
	case "test-mcp", "inspect-mcp":
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return s.Service.InspectMCP(ctx, c.ProjectID, c.Name, c.Action == "inspect-mcp")
	case "providers":
		return s.Service.Providers(), nil
	case "register-provider":
		if c.Base == "" {
			return nil, s.Service.RegisterProvider(c.Name, c.Credential)
		}
		return nil, s.Service.RegisterEndpoint(c.Name, c.Base, c.Credential)
	case "default-model":
		return nil, s.Service.SetDefaultModel(c.Name, c.Model)
	case "remove-provider":
		return nil, s.Service.RemoveProvider(c.Name)
	case "check-agent":
		return nil, s.Service.CheckAgent(c.Adapter)
	case "add-agent":
		return nil, s.Service.AddAgent(c.Adapter)
	case "default-agent", "remove-agent":
		return nil, s.Service.ChooseAgent(c.Name, c.Action == "remove-agent")
	case "refresh-models":
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return s.Service.DiscoverModels(ctx, c.Name)
	case "set-data-directory":
		return nil, s.Service.SetDataDirectory(c.Name)
	case "apply-file-write":
		return nil, s.Service.ApplyFileWrite(c.Name, c.Replace)
	case "state":
		return s.Service.Snapshot(), nil
	case "list":
		entries, err := os.ReadDir(s.root)
		if err != nil {
			return nil, err
		}
		names := []string{}
		for _, entry := range entries {
			if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".db") {
				names = append(names, entry.Name())
			}
		}
		return names, nil
	case "delete-project":
		path, err := s.path(c.Name)
		if err != nil {
			return nil, err
		}
		if err := s.Service.DeleteProject(path); err != nil {
			return nil, err
		}
		s.logAction("deleted project", path)
		return nil, nil
	case "copy-project":
		source, err := s.path(c.Source)
		if err != nil {
			return nil, err
		}
		destination, err := s.path(c.Name)
		if err != nil {
			return nil, err
		}
		if err := s.Service.CopySavedProject(source, destination); err != nil {
			return nil, err
		}
		s.logAction("copied saved project", destination)
		return s.Service.Snapshot(), nil
	case "create", "open":
		path, err := s.path(c.Name)
		if err != nil {
			return nil, err
		}
		err = s.Service.Open(path, c.Action == "create")
		if err == nil {
			action := "opened project"
			if c.Action == "create" {
				action = "created project"
			}
			s.logAction(action, path)
		}
		return s.Service.Snapshot(), err
	case "draft-event":
		switch c.Revision.Kind {
		case "created class draft", "created protocol draft", "created method draft",
			"deleted class draft", "deleted protocol draft", "deleted method draft", "closed definition draft":
			s.logAction(c.Revision.Kind, c.Name)
			return nil, nil
		default:
			return nil, errors.New("unknown draft event")
		}
	case "delete-class":
		name, err := s.Service.DeleteClass(c.Revision.Identifier, c.Revision.Version)
		if err == nil {
			s.logAction("staged class deletion", name)
		}
		return nil, err
	case "classes":
		return s.Service.Classes()
	case "library-files", "export-library", "preview-library", "import-library":
		return s.libraryCommand(c)
	case "stage":
		if err := s.Service.Stage(c.Revision); err != nil {
			return nil, err
		}
		s.logAction("staged definition", fmt.Sprintf("%s %s@%d", c.Revision.Kind, c.Revision.Identifier, c.Revision.Version))
		return nil, nil
	case "run-entry", "run-workspace", "run":
		selections := c.Briefs
		if len(selections) == 0 && c.Brief != (agent.Reference{}) {
			selections = []agent.Reference{c.Brief}
		}
		var run *agent.Run
		var err error
		if c.Action == "run-workspace" {
			run, err = s.Service.StartWorkspace(c.Query, c.Source)
		} else if c.Action == "run-entry" {
			run, err = s.Service.StartEntry(c.Query)
		} else {
			run, err = s.Service.StartSourceWithBriefs(c.Agent, c.Query, selections, c.InputRoot)
		}
		if err != nil {
			s.logAction("run submission rejected", fmt.Sprintf("%s@%d", c.Query.Identifier, c.Query.Version))
			return nil, err
		}
		record := run.Snapshot()
		label := fmt.Sprintf("run %d query %s@%d agent %s@%d", record.ID,
			record.Query.Identifier, record.Query.Version, record.Agent.Identifier, record.Agent.Version)
		model := s.runModel(record)
		if model != "" {
			label += " model " + model
		}
		s.logAction("submitted run", label)
		s.runLogs.Go(func() {
			finished, _ := run.Wait(context.Background())
			s.logAction("finished run", fmt.Sprintf("%s state %s", label, finished.State))
		})
		return map[string]any{"Workspace": record.Workspace, "ID": record.ID, "State": record.State, "Agent": record.Agent, "Query": record.Query, "Brief": record.Brief, "Briefs": record.Briefs, "SubmittedAt": record.SubmittedAt, "Model": model}, nil
	case "accept-execution":
		id, err := s.Service.AcceptExecution(c.Name, c.RunID)
		return id, err
	case "accept":
		return nil, s.Service.AcceptResult(c.Name, c.Replace, c.RunID)
	case "inspect":
		preview, err := s.Service.InspectRoot(c.Name)
		if err != nil {
			return nil, err
		}
		return preview, nil
	case "read":
		revision, ok, err := s.Service.Revision(c.Revision.Kind, c.Revision.Identifier, c.Revision.Version)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("exact revision does not exist")
		}
		if !utf8.ValidString(revision.Text) || !utf8.ValidString(revision.Identifier) {
			return nil, errors.New("this revision contains non-UTF-8 bytes and cannot be edited in the browser")
		}
		s.logAction("opened definition", fmt.Sprintf("%s@%d", revision.Identifier, revision.Version))
		return revision, nil
	case "save":
		if err := s.Service.Save(); err != nil {
			return nil, err
		}
		s.logAction("saved project", s.Service.Snapshot().Path)
		return nil, nil
	case "close":
		path := s.Service.Snapshot().Path
		err := s.Service.Close(c.Discard)
		if err == nil {
			s.logAction("closed project", path)
		}
		return nil, err
	case "cancel":
		if err := s.Service.Cancel(); err != nil {
			return nil, err
		}
		if record := s.Service.RunSnapshot(); record != nil {
			s.logAction("requested cancellation", fmt.Sprintf("run %d query %s@%d", record.ID, record.Query.Identifier, record.Query.Version))
		}
		return nil, nil
	case "release":
		return nil, s.Service.Release()
	default:
		return nil, errors.New("unknown workspace command")
	}
}

// runModel reports the configured model for a model-backed source run.
//
// Implements: J-11@2/AC-11.
func (s *Server) runModel(record agent.Record) string {
	if record.Agent.Identifier == "openai-smalltalk" || record.AgentRevision.Text == "smalltalk/openai-executor/v1" {
		return s.Service.ModelConfiguration().Model
	}
	return ""
}

// events streams copied state on a bounded polling interval without borrowing projects.
// Disconnect ends only this observation, never execution. Stop closes all streams.
//
// Implements: J-05@1/AC-07, J-05@1/AC-09, J-10@1/AC-03, J-10@1/AC-05, J-10@7/AC-20, J-11@1/AC-03, J-11@2/AC-11, J-11@3/AC-14, J-11@6/AC-18, J-12@1/AC-05, J-12@1/AC-07, J-12@1/AC-09, J-20@1/AC-03, J-20@1/AC-14, J-20@1/AC-16, J-20@5/AC-25.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		state, record, preview, trace, transcript, modelOutput, completions := s.Service.Observe()
		var run any
		if record != nil {
			problem := ""
			if record.Err != nil {
				problem = record.Err.Error()
			}
			duration := time.Duration(0)
			if !record.StartedAt.IsZero() {
				end := record.FinishedAt
				if end.IsZero() {
					end = time.Now()
				}
				duration = end.Sub(record.StartedAt)
			}
			run = map[string]any{"Workspace": record.Workspace, "ID": record.ID, "SubmittedAt": record.SubmittedAt, "State": record.State, "Agent": record.Agent, "Query": record.Query, "Brief": record.Brief, "Briefs": record.Briefs, "Model": s.runModel(*record), "Result": record.Result, "Verdict": record.Verdict, "VerificationCompleted": record.VerificationCompleted, "Error": problem, "Duration": duration.String(), "Trace": trace, "Completions": completions, "BriefLearning": s.Service.LearningEvaluation(*record)}
		}
		value := map[string]any{"state": state, "run": run, "preview": preview, "transcript": transcript, "modelOutput": modelOutput, "fileWrite": s.Service.PendingFileWrite()}
		if s.direct {
			value = map[string]any{"state": state}
		}
		value["diagnosticsVersion"] = s.Service.DiagnosticsVersion()
		data, _ := json.Marshal(value)
		data = s.Service.FilterObservation(data)
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(3 * time.Second))
		if _, err := fmt.Fprintf(w, "event: workspace\ndata: %s\n\n", data); err != nil {
			return
		}
		flusher.Flush()
		select {
		case <-s.done:
			_, _ = io.WriteString(w, "event: stopped\ndata: {}\n\n")
			flusher.Flush()
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

// Run listens only on IPv4 loopback and serves until context cancellation.
// It prints the capability URL to output and writes lifecycle and HTTP server logs to logOutput.
// On cancellation it stops streams, joins native work, and closes storage.
//
// Implements: J-05@1/AC-01, J-05@1/AC-03, J-09@1/AC-05, J-10@9/AC-26, J-14@1/AC-01, J-17@1/AC-11.
func Run(ctx context.Context, directory string, port int, output, logOutput io.Writer) error {
	return RunStartup(ctx, directory, port, output, logOutput, Startup{})
}

// RunStartup serves the existing workspace with an optional startup project.
//
// Implements: J-17@1/AC-11, J-17@1/AC-13, J-20@4/AC-24.
func RunStartup(ctx context.Context, directory string, port int, output, logOutput io.Writer, start Startup) error {
	projects := filepath.Join(directory, "projects")
	for _, path := range []string{projects, filepath.Join(directory, "briefs"), filepath.Join(directory, "files")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
	}
	if port < 0 || port > 65535 {
		return errors.New("invalid loopback port")
	}
	address := fmt.Sprintf("127.0.0.1:%d", port)
	service := workspace.NewWithSourceExecution(nil)
	key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	model := strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
	if key != "" && model != "" {
		service = workspace.NewWithStreamingModelExecution(nil, model, openai.NewStreamingCompletion(key, model))
	}
	service.UseProjectFileDirectories()
	app, err := New(projects, address, service)
	if err != nil {
		return err
	}
	defer app.Stop()
	app.briefs = filepath.Join(directory, "briefs")
	app.files = filepath.Join(directory, "files")
	if err := service.ConfigureProviders(filepath.Dir(app.root), key); err != nil {
		return err
	}
	app.logger.SetOutput(logOutput)
	if err := app.startup(ctx, start); err != nil {
		return err
	}
	select {
	case <-app.done:
		return nil
	default:
	}
	// A successful direct batch has no browser surface and needs no listening socket.
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	app.host = listener.Addr().String()
	var missing []string
	if key == "" {
		missing = append(missing, "OPENAI_API_KEY")
	}
	if model == "" {
		missing = append(missing, "OPENAI_MODEL")
	}
	if len(missing) > 0 {
		app.logAction("No startup model configured, missing or blank in STAI process", strings.Join(missing, ", "))
	}
	server := &http.Server{Handler: app, ErrorLog: app.logger, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	fmt.Fprintln(output, "Workspace:", app.URL())
	app.logAction("workspace listening", listener.Addr().String())
	select {
	case err := <-finished:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-app.done:
	case <-ctx.Done():
	}
	app.once.Do(func() { close(app.done) })
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = server.Shutdown(shutdown)
	if err != nil {
		_ = server.Close()
	}
	return errors.Join(err, app.Stop())
}

// executionError keeps callback internals behind the diagnostics access check.
//
// Implements: J-20@1/AC-14, J-20@1/AC-16.
func (s *Server) executionError(err error) string {
	if s.direct && !s.details {
		return "Application action failed."
	}
	return s.Service.SafeDiagnosticText(err.Error())
}
