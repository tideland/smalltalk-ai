package workspace

import (
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const localStrategy = "smalltalk/local-executor/v1"
const modelStrategy = "smalltalk/openai-executor/v1"
const modelExample = "review-notes-model"

// NewWithModelExecution creates a source workspace with a trusted OpenAI
// completion adapter supplied by the host.
//
// Implements: J-09@1/AC-01, J-09@1/AC-02, J-09@1/AC-06.
func NewWithModelExecution(bindings object.Bindings, model string, complete smalltalk.TextCompletion) *Service {
	s := NewWithSourceExecution(bindings)
	s.model = model
	s.complete = complete
	return s
}

// ModelExampleDefinition returns the model-backed ReviewNotes source and agent.
//
// Implements: J-09@1/AC-01, J-09@1/AC-05.
func ModelExampleDefinition() (project.Revision, project.Revision, error) {
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ModelReviewNotes", Superclass: "Object",
		Methods: []smalltalk.Method{
			{Protocol: "review", Selector: "summarize:", Source: `summarize: prompt
    ^ Model complete: prompt`},
		},
		Workspace: `ModelReviewNotes new summarize: 'Summarize these release review notes in two short bullets:
Check the backup procedure.
Document the rollback procedure.'`,
	}
	text, err := smalltalk.Encode(definition)
	if err != nil {
		return project.Revision{}, project.Revision{}, err
	}
	return project.Revision{Kind: "query", Identifier: modelExample, Version: 1, Text: text},
		project.Revision{Kind: "agent", Identifier: "openai-smalltalk", Version: 1, Text: modelStrategy}, nil
}
