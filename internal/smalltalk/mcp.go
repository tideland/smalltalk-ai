package smalltalk

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// MCPResolver selects a connection from the execution's staged project.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22.
type MCPResolver func(string) (MCPCall, error)

// MCPCall distinguishes metadata requests from explicit tool invocations.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22, J-17@4/AC-26.
type MCPCall func(ctx context.Context, selector, tool string, arguments json.RawMessage) (json.RawMessage, error)

// mcpConnection creates a transient receiver scoped to the current execution.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22, J-20@1/AC-10, J-20@1/AC-13.
func (f *frame) mcpConnection(arg expr, depth int) (*object.Object, error) {
	resolve := f.budget.briefAccess.MCP
	if resolve == nil {
		return nil, errors.New("MCP is unavailable in this execution")
	}
	value, err := f.eval(arg, depth)
	if err != nil {
		return nil, err
	}
	name, ok := value.Text()
	if !ok || value.Class().Name() != "String" {
		return nil, errors.New("MCP connectionNamed: requires a String")
	}
	call, err := resolve(name)
	if err != nil {
		return nil, err
	}
	receiver := f.rt.NewMCPHandle()
	if f.budget.mcp == nil {
		f.budget.mcp = make(map[*object.Object]MCPCall)
	}
	f.budget.mcp[receiver] = func(ctx context.Context, selector, tool string, arguments json.RawMessage) (json.RawMessage, error) {
		if !diagnostics.CanInspect(ctx) {
			return call(ctx, selector, tool, arguments)
		}
		finish := diagnostics.Start(ctx, "MCP", map[string]any{"connection": name, "operation": selector, "tool": tool, "arguments": mcpDetails(ctx, arguments)})
		reply, err := call(ctx, selector, tool, arguments)
		finish(map[string]any{"result": mcpDetails(ctx, reply)}, err)
		return reply, err
	}
	return receiver, nil
}

// callMCP encodes a Dictionary and decodes the response within source limits.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22.
func (f *frame) callMCP(call MCPCall, args []*object.Object) (*object.Object, error) {
	tool, ok := args[0].Text()
	if !ok || args[0].Class().Name() != "String" || tool == "" || args[1].Class().Name() != "Dictionary" {
		return nil, errors.New("MCP callTool:arguments: requires a tool name String and a Dictionary")
	}
	encoded, err := f.rt.EncodeJSON(args[1])
	if err != nil {
		return nil, err
	}
	data, _ := encoded.Text()
	reply, err := call(f.ctx, "callTool:arguments:", tool, json.RawMessage(data))
	if err != nil {
		return nil, err
	}
	return f.decodeMCP(reply)
}

// discoverMCP returns ordinary Smalltalk collections or a named description.
//
// Implements: J-17@4/AC-26.
func (f *frame) discoverMCP(call MCPCall, selector string, args []*object.Object) (*object.Object, error) {
	var tool string
	if selector == "descriptionFor:" {
		tool, _ = args[0].Text()
		if args[0].Class().Name() != "String" || tool == "" {
			return nil, errors.New("descriptionFor: requires a tool name String")
		}
	}
	reply, err := call(f.ctx, selector, tool, nil)
	if err != nil {
		return nil, err
	}
	doc, err := f.decodeMCP(reply)
	if err != nil {
		return nil, err
	}
	return f.rt.SendContext(f.ctx, doc, "asObject")
}

// decodeMCP charges discovery and call results to the same execution budget.
//
// Implements: J-17@4/AC-26, J-15@1/AC-05.
func (f *frame) decodeMCP(reply json.RawMessage) (*object.Object, error) {
	return classlib.DecodeJSON(f.ctx, f.rt, f.rt.String(string(reply)), MaxSource, MaxDepth, func() bool {
		if f.budget.steps <= 0 {
			return false
		}
		f.budget.steps--
		return true
	})
}

// mcpDetails decodes bounded JSON for nested credential filtering and browsing.
// Malformed and oversized messages remain subject to normal execution checks.
//
// Implements: J-20@1/AC-02, J-20@1/AC-13, J-20@1/AC-14.
func mcpDetails(ctx context.Context, raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	if len(raw) > 64<<10 {
		diagnostics.Truncated(ctx)
		return "[truncated: MCP data exceeds 64 KiB]"
	}
	var data any
	if json.Unmarshal(raw, &data) != nil {
		return "[unavailable: invalid JSON]"
	}
	return data
}
