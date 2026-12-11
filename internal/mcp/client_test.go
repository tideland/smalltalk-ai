package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// roundTripFunc supplies synthetic HTTP responses to the client.
//
// Implements: J-15@1.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip implements HTTP transport with the supplied function.
//
// Implements: J-15@1.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// TestStreamableSession verifies SSE, protocol headers, pagination, and cleanup.
//
// Verifies: J-15@1/AC-04.
func TestStreamableSession(t *testing.T) {
	var methods []string
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		header := make(http.Header)
		if req.Method == http.MethodDelete {
			methods = append(methods, "DELETE")
			if req.Header.Get("Mcp-Session-Id") != "fixture-session" {
				t.Error("missing session during cleanup")
			}
			return &http.Response{StatusCode: 204, Header: header, Body: http.NoBody}, nil
		}
		var request struct {
			ID     int
			Method string
			Params map[string]any
		}
		if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
			return nil, err
		}
		methods = append(methods, request.Method)
		if request.Method != "initialize" && (req.Header.Get("Mcp-Session-Id") != "fixture-session" || req.Header.Get("Mcp-Protocol-Version") != "2025-11-25") {
			t.Error("missing negotiated headers")
		}
		status, result := 200, ""
		switch request.Method {
		case "initialize":
			header.Set("Mcp-Session-Id", "fixture-session")
			result = `{"protocolVersion":"2025-11-25","capabilities":{"tools":{}}}`
		case "notifications/initialized":
			status = 202
		case "tools/list":
			result = `{"tools":[{"name":"first","inputSchema":{"type":"object"}}],"nextCursor":"page2"}`
			if request.Params["cursor"] == "page2" {
				result = `{"tools":[{"name":"second","inputSchema":{"type":"object"}}]}`
			}
		case "tools/call":
			result = `{"content":[],"structuredContent":{"ok":true}}`
		}
		var responseBody io.ReadCloser = http.NoBody
		if result != "" {
			header.Set("Content-Type", "text/event-stream; charset=utf-8")
			data := fmt.Sprintf(": ping\n\ndata: {\n"+"data: \"jsonrpc\":\"2.0\",\"id\":%d,\"result\":%s}\n\n", request.ID, result)
			responseBody = io.NopCloser(strings.NewReader(data))
		}
		return &http.Response{StatusCode: status, Header: header, Body: responseBody}, nil
	})
	ctx := context.Background()
	session, err := Open(ctx, Definition{Name: "Fixture", Endpoint: "https://fixture.invalid/mcp"})
	if err != nil {
		t.Fatal(err)
	}
	tools, err := session.Tools(ctx)
	if err != nil || len(tools) != 2 || tools[1].Name != "second" {
		t.Fatalf("tools = %+v, %v", tools, err)
	}
	reply, err := session.Call(ctx, "second", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(string(reply), `"ok":true`) {
		t.Fatalf("call: %s, %v", reply, err)
	}
	session.Close(ctx)
	if got := strings.Join(methods, ","); got != "initialize,notifications/initialized,tools/list,tools/list,tools/call,DELETE" {
		t.Fatal(got)
	}
}

// TestCredentialEndpointBinding rejects an endpoint change before any HTTP request.
//
// Verifies: J-15@1/AC-04.
func TestCredentialEndpointBinding(t *testing.T) {
	t.Setenv("STAI_TEST_TOKEN", "secret")
	t.Setenv("STAI_TEST_TOKEN_ENDPOINT", "https://expected.invalid/mcp")
	_, err := Open(context.Background(), Definition{Name: "Changed", Endpoint: "https://changed.invalid/mcp", TokenEnv: "STAI_TEST_TOKEN"})
	if err == nil || !strings.Contains(err.Error(), "not authorized") {
		t.Fatalf("unexpected error: %v", err)
	}
}
