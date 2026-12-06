package workspace

import (
	"context"
	"fmt"
	"strings"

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

// StreamingCompletion sends one foreground request and reports bounded UTF-8 deltas.
//
// Implements: J-12@1/AC-09.
type StreamingCompletion func(context.Context, string, func(string)) (string, error)

// NewWithStreamingModelExecution configures model execution with foreground output.
//
// Implements: J-12@1/AC-09.
func NewWithStreamingModelExecution(bindings object.Bindings, model string, stream StreamingCompletion) *Service {
	s := NewWithModelExecution(bindings, model, func(ctx context.Context, prompt string) (string, error) {
		return stream(ctx, prompt, func(string) {})
	})
	s.stream = stream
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

const riskReviewExample = "review-notes-model-risks"
const followUpReviewExample = "review-notes-model-follow-ups"

// ModelExampleSuite returns the original demo, its specialized queries, and their shared agent.
//
// Implements: J-10@2/AC-09, J-10@5/AC-17, J-10@8/AC-23.
func ModelExampleSuite() ([]project.Revision, project.Revision, error) {
	base, executionAgent, err := ModelExampleDefinition()
	if err != nil {
		return nil, project.Revision{}, err
	}
	queries := []project.Revision{base}
	for _, query := range []struct {
		identifier, class, selector, prompt string
	}{
		{riskReviewExample, "ModelRiskReviewNotes", "reviewRisks", `Review these release notes for operational risks. Give each risk and one mitigation.
The restore test is still pending.
The schema migration locks the orders table.
The rollback window is 30 minutes.`},
		{followUpReviewExample, "ModelFollowUpReviewNotes", "planFollowUps", `Turn these release notes into a follow-up checklist. Include owners only where stated.
Operations will rerun the restore test.
The rollback checklist needs updating.
Support will prepare the customer notice.`},
	} {
		definition := smalltalk.Definition{
			Schema: smalltalk.Schema, Class: query.class, Superclass: "ModelReviewNotes",
			Methods: []smalltalk.Method{{
				Protocol: "review", Selector: query.selector,
				Source: query.selector + "\n    ^ self summarize: '" + query.prompt + "'",
			}},
			Workspace: query.class + " new " + query.selector,
		}
		text, err := smalltalk.Encode(definition)
		if err != nil {
			return nil, project.Revision{}, err
		}
		queries = append(queries, project.Revision{Kind: "query", Identifier: query.identifier, Version: 1, Text: text})
	}
	const riskPrompt = `Review these release notes for operational risks.
Return only a JSON object with a "risks" array. Each entry must have a "description" String and a "mitigation" String. Use an empty array when there are no risks. Do not wrap the JSON in Markdown.
The restore test is still pending.
The schema migration locks the orders table.
The rollback window is 30 minutes.`
	structuredRisk, err := smalltalk.Encode(smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ModelRiskReviewNotes", Superclass: "ModelReviewNotes",
		Methods: []smalltalk.Method{{Protocol: "review", Selector: "reviewRisks", Source: `reviewRisks
    | reply decoded risks mitigations report |
    reply := self summarize: '` + riskPrompt + `'.
    decoded := JSON decode: reply.
    risks := decoded at: 'risks'.
    mitigations := OrderedCollection new.
    risks do: [:risk | mitigations add: (risk at: 'mitigation')].
    report := Dictionary new.
    report at: 'risks' put: risks.
    report at: 'mitigations' put: mitigations.
    report at: 'riskCount' put: risks size.
    ^ report`}},
		Workspace: "ModelRiskReviewNotes new reviewRisks",
	})
	if err != nil {
		return nil, project.Revision{}, err
	}
	queries = append(queries, project.Revision{Kind: "query", Identifier: riskReviewExample, Version: 2, Text: structuredRisk})
	withTranscript, err := smalltalk.Encode(smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ModelRiskReviewNotes", Superclass: "ModelReviewNotes",
		Methods: []smalltalk.Method{{Protocol: "review", Selector: "reviewRisks", Source: `reviewRisks
    | reply document risks mitigations report |
    Transcript show: 'Requesting a risk review...'.
    reply := self summarize: '` + riskPrompt + `'.
    document := JSON decode: reply.
    risks := document jsonDocumentAt: 'risks'.
    mitigations := OrderedCollection new.
    risks at: '' keysAndValuesDo: [:index :risk |
        mitigations add: (risk at: 'mitigation')
    ].
    report := Dictionary new.
    report at: 'risks' put: risks asObject.
    report at: 'mitigations' put: mitigations.
    report at: 'riskCount' put: mitigations size.
    Transcript show: 'Risks found: ' , (mitigations size asString).
    ^ report`}},
		Workspace: "ModelRiskReviewNotes new reviewRisks",
	})
	if err != nil {
		return nil, project.Revision{}, err
	}
	queries = append(queries, project.Revision{Kind: "query", Identifier: riskReviewExample, Version: 3, Text: withTranscript})
	return queries, executionAgent, nil
}

// StageModelExample stages all bundled definitions together under the project ownership guard.
// A conflicting existing revision prevents the suite from being staged.
//
// Implements: J-10@2/AC-09.
func (s *Service) StageModelExample() (project.Revision, project.Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return project.Revision{}, project.Revision{}, err
	}
	queries, executionAgent, err := ModelExampleSuite()
	if err != nil {
		return project.Revision{}, project.Revision{}, err
	}
	entries := make([]project.Revision, 0, 3)
	for _, revision := range []project.Revision{queries[0], queries[2], queries[len(queries)-1]} {
		entry, err := WithDemoEntry(revision)
		if err != nil {
			return project.Revision{}, project.Revision{}, err
		}
		entries = append(entries, entry)
	}
	riskEntry := entries[len(entries)-1]
	riskDefinition, _, err := smalltalk.Decode(riskEntry.Text)
	if err != nil {
		return project.Revision{}, project.Revision{}, err
	}
	riskDefinition.Methods[0].Source = strings.ReplaceAll(riskDefinition.Methods[0].Source,
		"Transcript show: 'Requesting a risk review...'.", "Transcript show: 'Requesting a risk review...'.\n    Transcript cr.")
	riskEntry.Version++
	riskEntry.Text, err = smalltalk.Encode(riskDefinition)
	if err != nil {
		return project.Revision{}, project.Revision{}, err
	}
	entries = append(entries, riskEntry)
	queries = append(queries, entries...)
	revisions := append(queries, executionAgent)
	for _, revision := range revisions {
		if err := s.validateStage(revision); err != nil {
			return project.Revision{}, project.Revision{}, err
		}
		if previous, ok := s.project.Revision(revision.Kind, revision.Identifier, revision.Version); ok && previous != revision {
			return project.Revision{}, project.Revision{}, fmt.Errorf("%w: immutable %s %s@%d", project.ErrConflict, revision.Kind, revision.Identifier, revision.Version)
		}
	}
	for _, revision := range revisions {
		if err := s.putStage(revision); err != nil {
			return project.Revision{}, project.Revision{}, err
		}
	}
	return queries[0], executionAgent, nil
}
