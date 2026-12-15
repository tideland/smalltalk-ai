package workspace

import (
	"fmt"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
	"strings"
)

// WithDemoEntry creates a new demo revision with an explicit run method.
// The bundled example expressions all end in a single-line result expression.
//
// Implements: J-12@1/AC-10.
func WithDemoEntry(revision project.Revision) (project.Revision, error) {
	def, _, err := smalltalk.Decode(revision.Text)
	if err != nil {
		return project.Revision{}, err
	}
	lines := strings.Split(strings.TrimSpace(def.Workspace), "\n")
	if revision.Identifier == modelExample {
		lines[0] = "^ " + lines[0]
	} else {
		lines[len(lines)-1] = "^ " + lines[len(lines)-1]
	}
	def.Methods = append(def.Methods, smalltalk.Method{Protocol: "execution", Selector: "run", Source: "run\n    " + strings.Join(lines, "\n    ")})
	revision.Version++
	revision.Text, err = smalltalk.Encode(def)
	return revision, err
}

// reviewFixture returns the ReviewNotes class and workspace from the getting-started guide.
//
// Implements: J-08@3/AC-07.
func reviewFixture() (project.Revision, project.Revision, error) {
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ReviewNotes", Superclass: "Object",
		Slots: []string{"title", "findings"},
		Methods: []smalltalk.Method{
			{Protocol: "initialization", Selector: "initialize", Source: `initialize
    title := 'Untitled review'.
    findings := OrderedCollection new.
    ^ self`},
			{Protocol: "accessing", Selector: "title", Source: `title
    ^ title`},
			{Protocol: "accessing", Selector: "title:", Source: `title: aString
    title := aString.
    ^ self`},
			{Protocol: "accessing", Selector: "addFinding:", Source: `addFinding: aString
    findings add: aString.
    ^ self`},
			{Protocol: "accessing", Selector: "findingAt:", Source: `findingAt: anIndex
    ^ findings at: anIndex`},
			{Protocol: "accessing", Selector: "findingCount", Source: `findingCount
    ^ findings size`},
			{Protocol: "accessing", Selector: "copyFindings", Source: `copyFindings
    | copy |
    copy := OrderedCollection new.
    findings do: [:finding |
        copy add: finding
    ].
    ^ copy`},
		},
		Workspace: `| review byCategory report |
review := ReviewNotes new initialize.
review addFinding: 'Check the backup procedure'.
review addFinding: 'Document the rollback procedure'.
byCategory := Dictionary new.
byCategory at: 'release' put: review copyFindings.
report := Dictionary new.
byCategory keysAndValuesDo: [:category :entries |
    report at: category put: entries size
].
report at: 'firstFinding' put: (review copyFindings at: 1).
report`,
	}
	text, err := smalltalk.Encode(definition)
	if err != nil {
		return project.Revision{}, project.Revision{}, err
	}
	return project.Revision{Kind: "query", Identifier: "review-notes", Version: 1, Text: text},
		project.Revision{Kind: "agent", Identifier: "local-smalltalk", Version: 1, Text: localStrategy}, nil
}

// StageNumericTests installs an example suite for integer promotion and decimal rounding.
//
// Implements: J-16@1/AC-03.
func (s *Service) StageNumericTests() error {
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ExactNumbersTest", Superclass: "TestCase",
		Workspace: "ExactNumbersTest new",
		Methods: []smalltalk.Method{
			{Protocol: "tests", Selector: "testIntegerPromotion", Source: "testIntegerPromotion\n    self assert: (9223372036854775807 + 1) asString equals: '9223372036854775808'"},
			{Protocol: "tests", Selector: "testFloorDivision", Source: "testFloorDivision\n    self assert: (-9223372036854775809 // 2) equals: -4611686018427387905"},
			{Protocol: "tests", Selector: "testDecimalRounding", Source: "testDecimalRounding\n    | amount |\n    amount := Decimal fromString: '2.5'.\n    self assert: (amount roundToScale: 0 rounding: #halfEven) asString equals: '2'"},
		},
	}
	text, err := smalltalk.Encode(definition)
	if err != nil {
		return err
	}
	revisions := []project.Revision{{Kind: "query", Identifier: "exact-numbers-test", Version: 1, Text: text}}
	for _, d := range []smalltalk.Definition{
		{Class: "NumericCounter", Superclass: "Object", ClassVariables: []string{"Count"}},
		{Class: "CounterIncrement", Superclass: "NumericCounter", Methods: []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: "run\n    (Count = nil) ifTrue: [ Count := 0 ].\n    Count := Count + 1.\n    ^ Count"}}},
		{Class: "CounterRead", Superclass: "NumericCounter", Methods: []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: "run\n    ^ Count"}}},
	} {
		d.Schema = smalltalk.Schema
		d.Workspace = d.Class + " new"
		source, err := smalltalk.Encode(d)
		if err != nil {
			return err
		}
		revisions = append(revisions, project.Revision{Kind: "query", Identifier: d.Class, Version: 1, Text: source})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	for _, rev := range revisions {
		if err := s.validateStage(rev); err != nil {
			return err
		}
		if prior, ok := s.project.Revision(rev.Kind, rev.Identifier, rev.Version); ok && prior != rev {
			return fmt.Errorf("%w: immutable %s", project.ErrConflict, rev.Identifier)
		}
	}
	for _, rev := range revisions {
		if err := s.putStage(rev); err != nil {
			return err
		}
	}
	return nil
}

// StageUIGame stages the example with both Workspace and Run Status entry points.
//
// Implements: J-14@1/AC-08.
func (s *Service) StageUIGame() error {
	def := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "TrafficSignalGame", Superclass: "Object",
		Workspace: "TrafficSignalGame new run",
		Methods:   []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: trafficSignalGame}},
	}
	value, err := smalltalk.Encode(def)
	if err != nil {
		return err
	}
	return s.Stage(project.Revision{Kind: "query", Identifier: "traffic-signal-game", Version: 1, Text: value})
}

const trafficSignalGame = `run
    | panel light score output red amber green choose round expected |
    panel := UIPanel new.
    panel text: 'Traffic Signal'.
    panel columns: 6 rows: 4.
    light := UIIndicator new.
    light text: 'Red'.
    light background: '#b42318'.
    light foreground: 'white'.
    output := UITextOutput new.
    output text: 'Choose the action that matches the signal.'.
    score := UIProgressBar new.
    score maximum: 3.
    score text: 'Signals matched'.
    round := 0.
    expected := 'Stop'.
    choose := [:guess |
        round < 3 ifTrue: [
            (guess = expected)
                ifTrue: [
                    round := round + 1.
                    score progress: round.
                    round = 1 ifTrue: [
                        light text: 'Green'.
                        light background: '#18713d'.
                        expected := 'Go'.
                        output text: 'Correct. Match the next signal.'].
                    round = 2 ifTrue: [
                        light text: 'Amber'.
                        light background: '#a15c00'.
                        expected := 'Wait'.
                        output text: 'Correct. One signal left.'].
                    round = 3 ifTrue: [output text: 'You matched all three signals.']]
                ifFalse: [output text: 'Try again. Match the current signal.']]].
    red := UIButton new.
    red text: 'Stop'.
    red onAction: [choose value: 'Stop'].
    amber := UIButton new.
    amber text: 'Wait'.
    amber onAction: [choose value: 'Wait'].
    green := UIButton new.
    green text: 'Go'.
    green onAction: [choose value: 'Go'].
    panel add: light column: 1 row: 1 width: 6 height: 1.
    panel add: red column: 1 row: 2 width: 2 height: 1.
    panel add: amber column: 3 row: 2 width: 2 height: 1.
    panel add: green column: 5 row: 2 width: 2 height: 1.
    panel add: output column: 1 row: 3 width: 6 height: 1.
    panel add: score column: 1 row: 4 width: 6 height: 1.
    ^ panel`

// ModelExampleDefinition returns the model-backed ReviewNotes source and agent.
//
// Implements: J-09@1/AC-01, J-09@1/AC-05, J-16@1/AC-01.
func ModelExampleDefinition() (project.Revision, project.Revision, error) {
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ModelReviewNotes", Superclass: "Object",
		Methods: []smalltalk.Method{
			{Protocol: "review", Selector: "summarize:", Source: `summarize: prompt
    ^ Model complete: (Prompt new task: prompt)`},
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

// ModelExampleSuite returns the original demo, its specialized queries, and their shared agent.
//
// Implements: J-10@2/AC-09, J-10@5/AC-17, J-10@8/AC-23, J-16@1/AC-01.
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
    decoded := JSONDecoder decode: reply.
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
    document := JSONDecoder decode: reply.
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
// Implements: J-10@2/AC-09, J-16@1/AC-01.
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
