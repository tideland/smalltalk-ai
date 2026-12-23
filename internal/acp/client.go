// Package acp implements serialized ACP v1 sessions over stdio.
package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/diagnostics"
)

// Adapter describes a trusted host executable. Only Name is public to projects.
//
// Implements: J-16@4/AC-15.
type Adapter struct {
	Name, Command string
	Args, Env     []string
}

var identifier = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")

// Config validates the entire host allowlist before enabling any adapter.
//
// Implements: J-16@4/AC-15.
func Config() ([]Adapter, error) {
	raw := os.Getenv("STAI_ACP_AGENTS")
	if raw == "" {
		return nil, nil
	}
	invalid := errors.New("invalid STAI_ACP_AGENTS configuration")
	var list []Adapter
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&list) != nil || list == nil || d.Decode(new(any)) != io.EOF {
		return nil, invalid
	}
	if err := Validate(list); err != nil {
		return nil, fmt.Errorf("%w. %v", invalid, err)
	}
	return list, nil
}

// Validate checks registration fields without disclosing their contents.
//
// Implements: J-16@6/AC-26, J-16@11/AC-40.
func Validate(list []Adapter) error {
	seen := map[string]bool{}
	for _, a := range list {
		switch {
		case len(a.Name) > 100 || !identifier.MatchString(a.Name):
			return errors.New("Agent name must start with a letter or underscore and contain only ASCII letters, digits or underscores (max 100). Try Claude or Claude_2.")
		case seen[a.Name]:
			return errors.New("Agent name is already registered. Select the existing agent or choose a different name.")
		case !filepath.IsAbs(a.Command) || strings.ContainsRune(a.Command, 0):
			return errors.New("Executable path must be absolute. Enter the full path without quotes, arguments or a ~ shortcut.")
		}
		seen[a.Name] = true
		for i, arg := range a.Args {
			if strings.ContainsRune(arg, 0) {
				return fmt.Errorf("Argument %d contains a null character.", i+1)
			}
		}
		for i, key := range a.Env {
			if !identifier.MatchString(key) {
				return fmt.Errorf("Environment variable name %d is invalid. Enter names like ANTHROPIC_API_KEY without values, dollar signs or quotes.", i+1)
			}
		}
	}
	return nil
}

// Session owns one subprocess and processes one request at a time.
//
// Implements: J-16@4/AC-17, J-17@1/AC-19, J-17@1/AC-20.
type Session struct {
	name       string
	cmd        *exec.Cmd
	input      io.WriteCloser
	output     io.ReadCloser
	lines      chan []byte
	stream     context.Context
	stopStream context.CancelFunc
	forms      bool
	serial     int
	id         string
	write      sync.Mutex
	once       sync.Once
}

// Open initializes a fresh session without exposing project paths or host tools.
//
// Implements: J-16@4/AC-15, J-16@4/AC-17, J-17@1/AC-19, J-17@1/AC-20, INC-0002/AC-03, J-20@1/AC-14.
func Open(ctx context.Context, a Adapter) (*Session, error) {
	s, err := initialize(ctx, a)
	if err != nil {
		return nil, err
	}
	response, err := s.request(ctx, "session/new", fields{"cwd": s.cmd.Dir, "mcpServers": []string{}}, nil, 0)
	if err == nil && response.SessionID == "" {
		err = errors.New("ACP missing session ID")
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	s.id = response.SessionID
	diagnostics.Secret(ctx, s.id)
	return s, nil
}

// Probe checks a trusted adapter's ACP handshake in a disposable process.
// It never opens a conversation, prompts the agent or tests model access.
//
// Implements: INC-0002/AC-03.
func Probe(ctx context.Context, a Adapter) error {
	if err := Validate([]Adapter{a}); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s, err := initialize(ctx, a)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("ACP initialization interrupted: %w", ctx.Err())
		}
		return err
	}
	s.Close()
	return nil
}

// initialize launches a restricted stdio process and negotiates ACP v1.
// On success the caller owns the process and must close it.
//
// Implements: J-16@4/AC-15, J-16@4/AC-17, J-17@1/AC-19, J-17@1/AC-20, INC-0002/AC-03, J-20@1/AC-14.
func initialize(ctx context.Context, a Adapter) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "stai-acp-")
	if err != nil {
		return nil, errors.New("ACP workspace unavailable")
	}
	cmd := exec.Command(a.Command, a.Args...)
	if diagnostics.Enabled(ctx) {
		for _, key := range a.Env {
			diagnostics.Secret(ctx, os.Getenv(key))
		}
	}
	cmd.Dir = dir
	cmd.Env = []string{}
	for _, key := range append([]string{"PATH", "HOME", "TMPDIR", "LANG", "SystemRoot"}, a.Env...) {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.WaitDelay = 250 * time.Millisecond
	s := &Session{cmd: cmd, name: a.Name}
	s.input, err = cmd.StdinPipe()
	if err == nil {
		s.output, err = cmd.StdoutPipe()
	}
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		if s.input != nil {
			s.input.Close()
		}
		if s.output != nil {
			s.output.Close()
		}
		os.RemoveAll(dir)
		return nil, fmt.Errorf("cannot start ACP agent %s", a.Name)
	}
	s.lines = make(chan []byte, 4)
	s.stream, s.stopStream = context.WithCancel(context.Background())
	go s.readLines()
	host, _ := ctx.Value(interactionKey{}).(Interaction)
	caps := fields{}
	s.forms = host.Ask != nil
	if s.forms {
		caps["elicitation"] = fields{"form": fields{}}
	}
	response, err := s.request(ctx, "initialize", fields{"protocolVersion": 1, "clientCapabilities": caps, "clientInfo": fields{"name": "stai", "version": "1"}}, nil, 0)
	if err == nil && response.ProtocolVersion != 1 {
		err = errors.New("ACP agent must support protocol version 1")
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// readLines keeps watching the adapter while a form awaits an answer. The queue
// bounds prefetch and applies backpressure to a verbose process.
//
// Implements: J-17@1/AC-20.
func (s *Session) readLines() {
	defer close(s.lines)
	defer s.stopStream()
	scanner := bufio.NewScanner(s.output)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		select {
		case s.lines <- bytes.Clone(scanner.Bytes()):
		case <-s.stream.Done():
			return
		}
	}
}

// fields builds protocol objects with explicit wire names.
//
// Implements: J-16@4/AC-17.
type fields map[string]any

// result holds the required fields of successful ACP replies.
//
// Implements: J-16@4/AC-17.
type result struct {
	ProtocolVersion       int
	SessionID, StopReason string
}

// message decodes response, permission, elicitation and activity fields.
//
// Implements: J-16@4/AC-17, J-17@1/AC-18, J-17@1/AC-19.
type message struct {
	JSONRPC string
	ID      json.RawMessage
	Method  string
	Error   *struct{ Code int }
	Result  *result
	Params  struct {
		SessionID       string
		Mode, Message   string
		RequestedSchema json.RawMessage
		RequestID       json.RawMessage
		Update          struct {
			SessionUpdate             string
			Title, Status, ToolCallID string
			Entries                   []struct{ Content, Status, Priority string }
			Content                   json.RawMessage
		}
	}
}

// send writes one complete JSON-RPC line, including during cancellation.
//
// Implements: J-16@4/AC-17.
func (s *Session) send(m fields) error {
	s.write.Lock()
	defer s.write.Unlock()
	m["jsonrpc"] = "2.0"
	if json.NewEncoder(s.input).Encode(m) != nil {
		return errors.New("ACP input closed")
	}
	return nil
}

// request correlates replies and routes bounded updates and forms while denying permissions.
//
// Implements: J-16@4/AC-16, J-16@4/AC-17, J-16@10/AC-37, J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20, J-20@1/AC-12.
func (s *Session) request(ctx context.Context, method string, params fields, chunk func(string), limit int) (result, error) {
	s.serial++
	var empty result
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	id := s.id
	stop := context.AfterFunc(ctx, func() {
		timer := time.AfterFunc(100*time.Millisecond, s.abort)
		if id != "" {
			s.send(fields{"method": "session/cancel", "params": fields{"sessionId": id}})
		}
		if timer.Stop() {
			s.abort()
		}
	})
	defer stop()
	if err := s.send(fields{"id": s.serial, "method": method, "params": params}); err != nil {
		return empty, err
	}
	remaining := 8 << 20
	for line := range s.lines {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		remaining -= len(line) + 1
		var m message
		if remaining < 0 || !utf8.Valid(line) || json.Unmarshal(line, &m) != nil || m.JSONRPC != "2.0" {
			return empty, errors.New("invalid or oversized ACP message")
		}
		if m.Method == "" {
			if !bytes.Equal(m.ID, []byte(fmt.Sprint(s.serial))) {
				return empty, errors.New("unexpected ACP response ID")
			}
			if m.Error != nil {
				if m.Error.Code == -32000 {
					return empty, fmt.Errorf("ACP agent %s requires authentication (%s, code -32000). Sign in to the agent on the STAI host or check its configured environment variables.", s.name, method)
				}
				return empty, fmt.Errorf("ACP %s failed (code %d)", method, m.Error.Code)
			}
			if m.Result == nil {
				return empty, errors.New("missing ACP result")
			}
			return *m.Result, ctx.Err()
		}
		if m.ID != nil {
			reply := fields{"id": m.ID}
			if m.Method == "elicitation/create" {
				if method != "session/prompt" {
					return empty, errors.New("ACP form outside active turn")
				}
				a, err := s.elicit(ctx, m)
				if err != nil {
					return empty, err
				}
				reply["result"] = a
			} else if m.Method == "session/request_permission" {
				diagnostics.Event(ctx, "Agent permission", map[string]any{"agent": s.name, "decision": "denied"})
				reply["result"] = fields{"outcome": fields{"outcome": "cancelled"}}
			} else {
				reply["error"] = fields{"code": -32601, "message": "Unsupported client method"}
			}
			if err := s.send(reply); err != nil {
				return empty, err
			}
			continue
		}
		if m.Method != "session/update" || m.Params.SessionID != id || chunk == nil {
			continue
		}
		u := m.Params.Update
		switch u.SessionUpdate {
		case "agent_message_chunk":
			// Only assistant chunks contribute to the reply.
		case "plan", "tool_call", "tool_call_update":
			host, _ := ctx.Value(interactionKey{}).(Interaction)
			u.Content = nil
			diagnostics.Event(ctx, "Agent progress", map[string]any{"agent": s.name, "event": u.SessionUpdate, "title": u.Title, "status": u.Status, "entries": u.Entries})
			if host.Activity != nil {
				if err := host.Activity(s.name, u); err != nil {
					return empty, err
				}
			}
			continue
		default:
			continue
		}
		var block struct{ Type, Text string }
		if json.Unmarshal(u.Content, &block) != nil || block.Type != "text" {
			return empty, errors.New("ACP requires text replies")
		}
		limit -= len(block.Text)
		if limit < 0 {
			return empty, errors.New("ACP reply exceeds response limit")
		}
		chunk(block.Text)
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return empty, errors.New("ACP stream ended or exceeded the message limit")
}

// Complete streams only assistant text and refuses partial or cancelled turns.
//
// Implements: J-16@4/AC-16, J-16@4/AC-17, J-17@1/AC-18, J-17@1/AC-20, J-20@1/AC-14.
func (s *Session) Complete(ctx context.Context, text string, limit int, output func(string)) (string, error) {
	diagnostics.Secret(ctx, s.id)
	host, _ := ctx.Value(interactionKey{}).(Interaction)
	if host.Activity != nil {
		if err := host.Activity(s.name, fields{"Status": "Working"}); err != nil {
			s.Close()
			return "", err
		}
	}
	var answer strings.Builder
	r, err := s.request(ctx, "session/prompt", fields{"sessionId": s.id, "prompt": []fields{{"type": "text", "text": text}}}, func(delta string) {
		answer.WriteString(delta)
		if output != nil {
			output(delta)
		}
	}, limit)
	if err == nil && r.StopReason != "end_turn" {
		err = errors.New("ACP turn stopped before completion")
	}
	if err != nil {
		s.Close()
		return "", err
	}
	return answer.String(), nil
}

// abort unblocks pending pipe operations even if the agent ignores cancellation.
//
// Implements: J-16@4/AC-17.
func (s *Session) abort() {
	s.cmd.Process.Kill()
	s.output.Close()
	s.input.Close()
}

// Close signals EOF and reaps the adapter before removing its temporary directory.
//
// Implements: J-16@4/AC-17, J-17@1/AC-20.
func (s *Session) Close() {
	s.once.Do(func() {
		s.stopStream()
		timer := time.AfterFunc(250*time.Millisecond, s.abort)
		s.input.Close()
		s.output.Close()
		// Join the stdout reader before Wait releases the pipe.
		for range s.lines {
		}
		s.cmd.Wait()
		timer.Stop()
		os.RemoveAll(s.cmd.Dir)
	})
}
