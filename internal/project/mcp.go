package project

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/mcp"
	bolt "go.etcd.io/bbolt"
)

// MCPConnections returns a detached copy of staged connection definitions.
//
// Implements: J-15@1/AC-03.
func (p *Project) MCPConnections() []mcp.Definition {
	return append([]mcp.Definition{}, p.mcpConnections...)
}

// EditMCP stages an addition, replacement, or deletion of a connection.
//
// Implements: J-15@1/AC-03.
func (p *Project) EditMCP(previous string, next *mcp.Definition) error {
	list := p.mcpConnections
	index := slices.IndexFunc(list, func(d mcp.Definition) bool { return d.Name == previous })
	if previous != "" && index < 0 {
		return fmt.Errorf("%w: MCP connection changed", ErrConflict)
	}
	if next != nil {
		if err := next.Validate(); err != nil {
			return err
		}
		existing := slices.IndexFunc(list, func(d mcp.Definition) bool { return d.Name == next.Name })
		if existing >= 0 && existing != index {
			return fmt.Errorf("%w: MCP connection already exists", ErrConflict)
		}
	}
	switch {
	case index < 0 && next != nil:
		if len(list) >= 64 {
			return fmt.Errorf("MCP connection limit reached")
		}
		list = append(list, *next)
	case index >= 0 && next != nil:
		list[index] = *next
	case index >= 0:
		list = slices.Delete(list, index, index+1)
	default:
		return fmt.Errorf("select an MCP connection")
	}
	slices.SortFunc(list, func(a, b mcp.Definition) int { return strings.Compare(a.Name, b.Name) })
	p.mcpConnections = list
	return nil
}

// loadMCP restores saved definitions and accepts databases created before MCP.
//
// Implements: J-15@1/AC-03.
func (p *Project) loadMCP(meta *bolt.Bucket) error {
	data := meta.Get([]byte("mcp-connections"))
	if data == nil {
		return nil
	}
	var list []mcp.Definition
	if err := json.Unmarshal(data, &list); err != nil || len(list) > 64 {
		return fmt.Errorf("%w: invalid MCP definitions", ErrData)
	}
	p.mcpConnections = nil
	for _, d := range list {
		if err := p.EditMCP("", &d); err != nil {
			return fmt.Errorf("%w: invalid MCP definition: %v", ErrData, err)
		}
	}
	return nil
}

// saveMCP commits definitions as part of the project save transaction.
//
// Implements: J-15@1/AC-03.
func (p *Project) saveMCP(meta *bolt.Bucket) error {
	if len(p.mcpConnections) == 0 {
		return meta.Delete([]byte("mcp-connections"))
	}
	data, err := json.Marshal(p.mcpConnections)
	if err != nil {
		return err
	}
	return meta.Put([]byte("mcp-connections"), data)
}
