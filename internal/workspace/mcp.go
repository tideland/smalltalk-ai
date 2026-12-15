package workspace

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// MCPConnections returns the active project's staged definitions.
//
// Implements: J-15@1/AC-03.
func (s *Service) MCPConnections(id string) ([]mcp.Definition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	if s.project.ID() != id {
		return nil, project.ErrConflict
	}
	return s.project.MCPConnections(), nil
}

// EditMCP changes staged definitions and marks the active project dirty.
//
// Implements: J-15@1/AC-03.
func (s *Service) EditMCP(id, previous string, next *mcp.Definition) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if s.project.ID() != id {
		return project.ErrConflict
	}
	if err := s.project.EditMCP(previous, next); err != nil {
		return err
	}
	s.state.Dirty = true
	return nil
}

// InspectMCP tests initialization and optionally retrieves advertised tools.
//
// Implements: J-15@1/AC-03, J-15@1/AC-04.
func (s *Service) InspectMCP(ctx context.Context, id, name string, list bool) ([]mcp.Tool, error) {
	definitions, err := s.MCPConnections(id)
	if err != nil {
		return nil, err
	}
	d, err := findMCP(definitions, name)
	if err != nil {
		return nil, err
	}
	session, err := mcp.Open(ctx, d)
	if err != nil {
		return nil, err
	}
	defer session.Close(ctx)
	if list {
		return session.Tools(ctx)
	}
	return nil, nil
}

// findMCP resolves a named connection without exposing any credentials.
//
// Implements: J-15@1/AC-03, J-15@1/AC-05.
func findMCP(definitions []mcp.Definition, name string) (mcp.Definition, error) {
	for _, d := range definitions {
		if d.Name == name {
			return d, nil
		}
	}
	return mcp.Definition{}, fmt.Errorf("MCP connection %q does not exist", name)
}

// sourceMCP exposes the borrowed project's connection definitions for one execution.
//
// Implements: J-15@1/AC-05, J-16@5/AC-22.
func sourceMCP(p *project.Project) (smalltalk.MCPResolver, func(context.Context)) {
	definitions := p.MCPConnections()
	sessions := make(map[string]*mcp.Session)
	resolve := func(name string) (smalltalk.MCPCall, error) {
		d, err := findMCP(definitions, name)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, tool string, args json.RawMessage) (json.RawMessage, error) {
			session := sessions[name]
			if session == nil {
				opened, err := mcp.Open(ctx, d)
				if err != nil {
					return nil, err
				}
				session = opened
				sessions[name] = session
			}
			if args == nil {
				tools, err := session.Tools(ctx)
				if err != nil {
					return nil, err
				}
				for _, candidate := range tools {
					if candidate.Name == tool && len(candidate.InputSchema) > 0 {
						return candidate.InputSchema, nil
					}
				}
				return nil, fmt.Errorf("MCP connection %q does not advertise %q", name, tool)
			}
			return session.Call(ctx, tool, args)
		}, nil
	}
	closeSessions := func(ctx context.Context) {
		for _, session := range sessions {
			session.Close(ctx)
		}
	}
	return resolve, closeSessions
}
