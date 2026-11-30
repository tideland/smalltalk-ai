// Package webui serves the embedded local browser workspace.
//
// Implements: J-05@1.
package webui

import (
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
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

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
// Implements: J-05@1/AC-01, J-05@1/AC-03, J-05@1/AC-07.
type Server struct {
	Service  *workspace.Service
	root     string
	host     string
	token    string
	done     chan struct{}
	once     sync.Once
	commands sync.Mutex
}

// New validates a local directory and exact loopback authority and creates a capability.
//
// Implements: J-05@1/AC-03.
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
	return &Server{Service: service, root: root, host: host, token: hex.EncodeToString(secret[:]), done: make(chan struct{})}, nil
}

// URL returns the local launch URL with its capability in the fragment.
//
// Implements: J-05@1/AC-01, J-05@1/AC-03.
func (s *Server) URL() string { return "http://" + s.host + "/#" + s.token }

// Stop ends event streams before joining execution and closing project storage.
//
// Implements: J-05@1/AC-01, J-05@1/AC-07.
func (s *Server) Stop() error {
	s.once.Do(func() { close(s.done) })
	return s.Service.Shutdown()
}

// ServeHTTP enforces authority, origin, capability, and bounded JSON commands.
//
// Implements: J-05@1/AC-03, J-05@1/AC-07.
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
		_ = page.Execute(w, nil)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/assets/") && r.Method == http.MethodGet {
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
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&command); err != nil {
		http.Error(w, "invalid or oversized command", 400)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		http.Error(w, "one command required", 400)
		return
	}
	s.commands.Lock()
	defer s.commands.Unlock()
	result, err := s.execute(command)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, workspace.ErrBusy) || errors.Is(err, workspace.ErrDirty) || errors.Is(err, workspace.ErrOpen) || errors.Is(err, project.ErrConflict) {
			status = http.StatusConflict
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// command carries one explicit lifecycle or definition operation.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04.
type command struct {
	Action    string
	ProjectID string
	Name      string
	Discard   bool
	Revision  project.Revision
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

// execute routes commands exclusively through the workspace service.
//
// Implements: J-05@1/AC-02, J-05@1/AC-03, J-05@1/AC-04, J-05@1/AC-07.
func (s *Server) execute(c command) (any, error) {
	switch c.Action {
	case "stage", "read", "save", "close", "cancel", "release":
		if current := s.Service.Snapshot(); c.ProjectID == "" || c.ProjectID != current.ID {
			return nil, errors.New("project changed; refresh before applying this command")
		}
	}
	switch c.Action {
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
	case "create", "open":
		path, err := s.path(c.Name)
		if err != nil {
			return nil, err
		}
		err = s.Service.Open(path, c.Action == "create")
		return s.Service.Snapshot(), err
	case "stage":
		return nil, s.Service.Stage(c.Revision)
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
		return revision, nil
	case "save":
		return nil, s.Service.Save()
	case "close":
		return nil, s.Service.Close(c.Discard)
	case "cancel":
		return nil, s.Service.Cancel()
	case "release":
		return nil, s.Service.Release()
	default:
		return nil, errors.New("unknown workspace command")
	}
}

// events streams copied state on a bounded polling interval without borrowing projects.
// Disconnect ends only this observation, never execution. Stop closes all streams.
//
// Implements: J-05@1/AC-07, J-05@1/AC-09.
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
		var run any
		if record := s.Service.RunSnapshot(); record != nil {
			problem := ""
			if record.Err != nil {
				problem = record.Err.Error()
			}
			run = map[string]any{"ID": record.ID, "State": record.State, "Agent": record.Agent, "Query": record.Query, "Result": record.Result, "Verdict": record.Verdict, "Error": problem}
		}
		value := map[string]any{"state": s.Service.Snapshot(), "run": run}
		data, _ := json.Marshal(value)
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
// It prints a capability URL, stops streams, joins native work, and closes storage.
//
// Implements: J-05@1/AC-01, J-05@1/AC-03.
func Run(ctx context.Context, directory string, port int, output io.Writer) error {
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	defer listener.Close()
	app, err := New(directory, listener.Addr().String(), workspace.New(nil))
	if err != nil {
		return err
	}
	defer app.Stop()
	server := &http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	fmt.Fprintln(output, "Workspace:", app.URL())
	select {
	case err := <-finished:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		app.once.Do(func() { close(app.done) })
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := server.Shutdown(shutdown)
		if err != nil {
			_ = server.Close()
		}
		return errors.Join(err, app.Stop())
	}
}
