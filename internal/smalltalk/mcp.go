package smalltalk

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// MCPResolver selects a connection from the execution's staged project.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22.
type MCPResolver func(string) (MCPCall, error)

// MCPCall invokes a tool with JSON arguments or returns its schema for nil arguments.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22.
type MCPCall func(context.Context, string, json.RawMessage) (json.RawMessage, error)

// mcpConnection creates a transient receiver scoped to the current execution.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22.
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
	f.budget.mcp[receiver] = call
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
	reply, err := call(f.ctx, tool, json.RawMessage(data))
	if err != nil {
		return nil, err
	}
	return classlib.DecodeJSON(f.ctx, f.rt, f.rt.String(string(reply)), MaxSource, MaxDepth, func() bool {
		if f.budget.steps <= 0 {
			return false
		}
		f.budget.steps--
		return true
	})
}
