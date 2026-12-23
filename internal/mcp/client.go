// Package mcp connects to external MCP tools using Streamable HTTP.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/mcpfixture"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Definition describes a project connection without containing credentials.
//
// Implements: J-15@1/AC-03, J-15@1/AC-04.
type Definition struct {
	Name     string
	Endpoint string
	TokenEnv string
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate checks the connection name, endpoint, and credential reference.
//
// Implements: J-15@1/AC-03, J-15@1/AC-04.
func (d Definition) Validate() error {
	if d.Name == "" || d.Name != strings.TrimSpace(d.Name) || len(d.Name) > 128 {
		return errors.New("enter an MCP connection name of up to 128 bytes")
	}
	u, err := url.Parse(d.Endpoint)
	if err != nil || len(d.Endpoint) > 2048 || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("enter an MCP endpoint URL without credentials, query, or fragment")
	}
	loopback := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return errors.New("MCP requires HTTPS or a loopback HTTP endpoint")
	}
	if d.TokenEnv != "" && (len(d.TokenEnv) > 128 || !envName.MatchString(d.TokenEnv)) {
		return errors.New("enter a valid token environment variable name")
	}
	return nil
}

// Tool describes a capability advertised by an MCP server.
//
// Implements: J-15@1/AC-03.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// Session owns one initialized HTTP protocol session.
//
// Implements: J-15@1/AC-04.
type Session struct {
	client                       *http.Client
	endpoint, token, id, version string
	next                         int
}

// envelope holds the relevant fields of a JSON-RPC response.
//
// Implements: J-15@1/AC-04.
type envelope struct {
	Version string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// Open initializes a tool session and acknowledges initialization.
//
// Implements: J-15@1/AC-04, J-20@1/AC-14.
func Open(ctx context.Context, d Definition) (*Session, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	token := ""
	if d.TokenEnv != "" {
		if os.Getenv(d.TokenEnv+"_ENDPOINT") != d.Endpoint {
			return nil, errors.New("MCP credential is not authorized for this endpoint")
		}
		token = strings.TrimSpace(os.Getenv(d.TokenEnv))
		if token == "" {
			return nil, fmt.Errorf("MCP token environment variable %s is unset", d.TokenEnv)
		}
	}
	diagnostics.Secret(ctx, token)
	s := &Session{endpoint: d.Endpoint, token: token, client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	if d.Endpoint == mcpfixture.BankEndpoint {
		if token != "" {
			return nil, errors.New("DemoBank does not use credentials")
		}
		s.client.Transport = mcpfixture.BankTransport{}
	}
	result, err := s.post(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-11-25", "capabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "stai", "version": "1"},
	}, false)
	if err != nil {
		s.Close(ctx)
		return nil, err
	}
	var init struct {
		ProtocolVersion string
		Capabilities    struct{ Tools json.RawMessage }
	}
	if err := json.Unmarshal(result, &init); err != nil || len(init.Capabilities.Tools) == 0 {
		s.Close(ctx)
		return nil, errors.New("MCP server did not advertise tools")
	}
	s.version = init.ProtocolVersion
	switch s.version {
	case "2025-11-25", "2025-06-18", "2025-03-26":
	default:
		s.Close(ctx)
		return nil, errors.New("unsupported MCP protocol version")
	}
	if _, err := s.post(ctx, "notifications/initialized", nil, true); err != nil {
		s.Close(ctx)
		return nil, err
	}
	return s, nil
}

// Close asks a stateful server to release its session.
//
// Implements: J-15@1/AC-04.
func (s *Session) Close(ctx context.Context) {
	if s.id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.endpoint, nil)
	if err != nil {
		return
	}
	s.headers(req)
	if response, err := s.client.Do(req); err == nil {
		response.Body.Close()
	}
}

// headers attaches authentication and negotiated protocol headers.
//
// Implements: J-15@1/AC-04.
func (s *Session) headers(req *http.Request) {
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	if s.id != "" {
		req.Header.Set("Mcp-Session-Id", s.id)
	}
	if s.version != "" {
		req.Header.Set("Mcp-Protocol-Version", s.version)
	}
}

// Tools retrieves tool descriptions and schemas across bounded pagination.
//
// Implements: J-15@1/AC-03, J-15@1/AC-04.
func (s *Session) Tools(ctx context.Context) ([]Tool, error) {
	tools := []Tool{}
	params := map[string]string{}
	for range 32 {
		result, err := s.post(ctx, "tools/list", params, false)
		if err != nil {
			return nil, err
		}
		var page struct {
			Tools      []Tool
			NextCursor string
		}
		if err := json.Unmarshal(result, &page); err != nil || page.Tools == nil {
			return nil, errors.New("invalid MCP tool list")
		}
		tools = append(tools, page.Tools...)
		if page.NextCursor == "" {
			return tools, nil
		}
		params["cursor"] = page.NextCursor
	}
	return nil, errors.New("MCP tool list exceeded pagination limit")
}

// Call invokes one named tool with explicit JSON arguments.
//
// Implements: J-15@1/AC-04, J-15@1/AC-05.
func (s *Session) Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	result, err := s.post(ctx, "tools/call", map[string]any{"name": name, "arguments": args}, false)
	if err != nil {
		return nil, err
	}
	var reply struct{ IsError bool }
	if err := json.Unmarshal(result, &reply); err != nil {
		return nil, errors.New("invalid MCP tool result")
	}
	if reply.IsError {
		return nil, errors.New("MCP tool reported an error")
	}
	return result, nil
}

// post sends a JSON-RPC request and reads its matching JSON or SSE response.
//
// Implements: J-15@1/AC-04, J-16@7/AC-28, J-20@1/AC-14.
func (s *Session) post(ctx context.Context, method string, params any, notification bool) (json.RawMessage, error) {
	message := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		message["params"] = params
	}
	if !notification {
		s.next++
		message["id"] = s.next
	}
	body, err := json.Marshal(message)
	if err != nil {
		return nil, errors.New("invalid MCP request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid MCP endpoint")
	}
	s.headers(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	response, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("MCP endpoint request failed")
	}
	defer response.Body.Close()
	if notification && response.StatusCode == http.StatusAccepted {
		return nil, nil
	}
	if response.StatusCode == http.StatusForbidden {
		if strings.EqualFold(response.Header.Get("Cf-Mitigated"), "challenge") {
			return nil, fmt.Errorf("MCP %s returned HTTP 403. Cloudflare requires a browser challenge that the MCP client cannot complete.", method)
		}
		return nil, fmt.Errorf("MCP %s returned HTTP 403. The endpoint denied access.", method)
	}
	if response.StatusCode != http.StatusOK || notification {
		return nil, fmt.Errorf("MCP %s returned HTTP %d", method, response.StatusCode)
	}
	if method == "initialize" {
		s.id = response.Header.Get("Mcp-Session-Id")
		diagnostics.Secret(ctx, s.id)
	}
	reader := io.LimitReader(response.Body, 1<<20)
	var reply envelope
	if strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 4096), 1<<20)
		var event strings.Builder
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data:") {
				event.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
				event.WriteByte('\n')
			}
			if line == "" && event.Len() > 0 {
				var candidate envelope
				if json.Unmarshal([]byte(event.String()), &candidate) == nil && candidate.ID == s.next {
					reply = candidate
					break
				}
				event.Reset()
			}
		}
	} else if err := json.NewDecoder(reader).Decode(&reply); err != nil {
		return nil, errors.New("invalid MCP JSON response")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if reply.ID != s.next || reply.Version != "2.0" {
		return nil, errors.New("missing matching MCP response")
	}
	if reply.Error != nil {
		return nil, fmt.Errorf("MCP %s failed with code %d", method, reply.Error.Code)
	}
	if len(reply.Result) == 0 {
		return nil, errors.New("missing MCP result")
	}
	return reply.Result, nil
}
