package workspace

import (
	"fmt"
	"time"

	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const dailyPlanRun = `run
    ^ self planFor: '%s'`

const dailyPlan = `planFor: date
    | connection arguments meetings tasks result |
    connection := MCP connectionNamed: 'Planning'.
    arguments := Dictionary new.
    arguments at: 'date' put: date.
    meetings := (connection callTool: 'calendar_list' arguments: arguments) at: 'structuredContent/items'.
    meetings := meetings select: [:meeting | (meeting at: 'date') = date].
    arguments at: 'tag' put: 'work'.
    tasks := (connection callTool: 'notes_search' arguments: arguments) at: 'structuredContent/items'.
    tasks := tasks select: [:task | ((task at: 'date') = date) ifTrue: [
        ((task at: 'tag') = 'work') ifTrue: [(task at: 'done') = false] ifFalse: [false]
    ] ifFalse: [false]].
    result := '# Daily Plan — ' , date , '

## Meetings
'.
    result := result , (self linesFor: (self ordered: meetings)).
    result := result , '
## Tasks
'.
    ^ result , (self linesFor: (self ordered: tasks))`

const dailyPlanSort = `ordered: rows
    | best original |
    (1 to: rows size) do: [:i |
        best := i.
        ((i + 1) to: rows size) do: [:j |
            (((rows at: j) at: 'minute') < ((rows at: best) at: 'minute'))
                ifTrue: [best := j]
        ].
        original := rows at: i.
        rows at: i put: (rows at: best).
        rows at: best put: original
    ].
    ^ rows`

const dailyPlanLines = `linesFor: rows
    | output |
    output := ''.
    rows do: [:row |
        output := output , '- ' , (row at: 'time') , ' ' , (row at: 'title') , '
'
    ].
    ^ output`

// StageDailyPlan stages the reference workflow with a selected ISO date and supplies the
// loopback fixture connection when the project has no Planning connection.
//
// Implements: J-15@1/AC-06.
func (s *Service) StageDailyPlan(id, date string) error {
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return fmt.Errorf("enter a planning date as YYYY-MM-DD")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if s.project.ID() != id {
		return project.ErrConflict
	}
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "DailyPlan", Superclass: "Object",
		Methods: []smalltalk.Method{
			{Protocol: "execution", Selector: "run", Source: fmt.Sprintf(dailyPlanRun, date)},
			{Protocol: "planning", Selector: "planFor:", Source: dailyPlan},
			{Protocol: "planning", Selector: "ordered:", Source: dailyPlanSort},
			{Protocol: "formatting", Selector: "linesFor:", Source: dailyPlanLines},
		},
	}
	text, err := smalltalk.Encode(definition)
	if err != nil {
		return err
	}
	revision := project.Revision{Kind: "query", Identifier: "daily-plan-example", Version: 1, Text: text}
	for _, existing := range s.project.Revisions() {
		if existing.Kind == revision.Kind && existing.Identifier == revision.Identifier && existing.Version >= revision.Version {
			revision.Version = existing.Version + 1
		}
	}
	if err := s.validateStage(revision); err != nil {
		return err
	}
	for _, connection := range s.project.MCPConnections() {
		if connection.Name == "Planning" {
			return s.putStage(revision)
		}
	}
	connection := mcp.Definition{Name: "Planning", Endpoint: "http://127.0.0.1:8091/mcp"}
	if err := s.project.EditMCP("", &connection); err != nil {
		return err
	}
	if err := s.putStage(revision); err != nil {
		_ = s.project.EditMCP(connection.Name, nil)
		return err
	}
	return nil
}
