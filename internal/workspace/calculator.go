package workspace

import (
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// StageCalculator packages editable sources without configuring any service.
//
// Implements: J-18@1/AC-07, J-18@1/AC-15, J-19@1/AC-15.
func (s *Service) StageCalculator(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if id != s.project.ID() {
		return project.ErrConflict
	}
	var revisions []project.Revision
	for _, d := range []smalltalk.Definition{
		{Class: "Demo", Superclass: "Object", Workspace: "Demo new", Methods: []smalltalk.Method{}},
		{Class: "DemoCalculator", Superclass: "Demo", ClassVariables: []string{"History", "Results", "NextID"}, Workspace: "DemoCalculator new", Methods: calculatorMethods},
		{Class: "DemoTableCalculator", Superclass: "Demo", Imports: []string{"DemoCalculator"}, Workspace: "DemoTableCalculator new run", Methods: calculatorUI},
		{Class: "DemoCalculatorTest", Superclass: "TestCase", Imports: []string{"DemoCalculator"}, Workspace: "DemoCalculatorTest new", Methods: calculatorTests},
	} {
		d.Schema = smalltalk.Schema
		text, err := smalltalk.Encode(d)
		if err != nil {
			return err
		}
		rev := project.Revision{Kind: "query", Identifier: d.Class, Version: 1, Text: text}
		if err = s.validateStage(rev); err != nil {
			return err
		}
		if prev, ok := s.project.Revision(rev.Kind, rev.Identifier, rev.Version); ok && prev != rev {
			return fmt.Errorf("%w: %s already exists", project.ErrConflict, d.Class)
		}
		revisions = append(revisions, rev)
	}
	for _, rev := range revisions {
		if err := s.putStage(rev); err != nil {
			return err
		}
	}
	return nil
}

var calculatorMethods = []smalltalk.Method{
	{Protocol: "history", Selector: "exportCSV", Source: `exportCSV
    "Propose a CSV copy without changing the saved values or references."
    ^ (FileSystem workingDirectory / 'history.csv') writeStreamDo: [:stream |
        CSVEncoder write: {'Reference'. 'Timestamp'. 'Type'. 'Result'} on: stream.
        self history do: [:entry |
            CSVEncoder write: {entry at: 1. (entry at: 2) localShortString. (entry at: 3) className. (entry at: 3) asString} on: stream
        ]
    ]`},
	{Protocol: "history", Selector: "clear", Source: `clear
    "Reset all successful results and restart automatic numbering."
    History := OrderedCollection new.
    Results := Dictionary new.
    NextID := 1`},
	{Protocol: "history", Selector: "history", Source: `history
    "Read completed entries in execution order."
    (History = nil) ifTrue: [self clear].
    ^ History`},
	{Protocol: "history", Selector: "resolve:", Source: `resolve: text
    "Read the original typed result for a dollar reference."
    | key |
    ^ ((text findString: '$') = 1) ifTrue: [
        key := text copyFrom: 2 to: text size.
        (Results includesKey: key) ifFalse: [self error: 'Unknown reference ' , text].
        Results at: key
    ] ifFalse: [text]`},
	{Protocol: "conversion", Selector: "convert:to:", Source: `convert: value to: kind
    "Apply exactly one selected conversion. Both integer choices promote automatically."
    | conversions |
    conversions := Dictionary new.
    conversions at: 'String' put: [value asString].
    conversions at: 'Integer' put: [value asInteger].
    conversions at: 'LargeInteger' put: [value asInteger].
    conversions at: 'Fraction' put: [value asFraction].
    conversions at: 'Float' put: [value asFloat].
    conversions at: 'Decimal' put: [value asDecimal].
    conversions at: 'Automatic' put: [value].
    ^ self finite: (conversions at: kind) value`},
	{Protocol: "conversion", Selector: "finite:", Source: `finite: value
    "Reject infinities and NaN before storing or printing a result."
    (value className = 'Float') ifTrue: [
        value isFinite ifFalse: [self error: 'Expected a finite result']
    ].
    ^ value`},
	{Protocol: "conversion", Selector: "infer:", Source: `infer: text
    "Infer a literal for arithmetic on text without evaluating source."
    | kind |
    kind := 'Integer'.
    (text includesSubstring: '.') ifTrue: [kind := 'Decimal'].
    (text includesSubstring: '/') ifTrue: [kind := 'Fraction'].
    (text asLowercase includesSubstring: 'e') ifTrue: [kind := 'Float'].
    ^ self convert: text to: kind`},
	{Protocol: "operations", Selector: "binary:", Source: `binary: operation
    "Determine whether the second input participates."
    | found |
    found := false.
    {'Add'. 'Subtract'. 'Multiply'. 'Divide'. 'Integer divide'. 'Remainder'. 'Power'} do: [:item | (item = operation) ifTrue: [found := true]].
    ^ found`},
	{Protocol: "operations", Selector: "apply:to:with:", Source: `apply: operation to: left with: right
    "Resolve numeric text locally, preserving the selected numeric partner."
    | a b actions |
    a := left.
    b := right.
    (left className = 'String') ifTrue: [
        a := ((right = nil) ifTrue: [true] ifFalse: [right className = 'String'])
            ifTrue: [self infer: left] ifFalse: [self convert: left to: right className]
    ].
    (right className = 'String') ifTrue: [
        b := (left className = 'String')
            ifTrue: [self infer: right] ifFalse: [self convert: right to: left className]
    ].
    actions := Dictionary new.
    actions at: 'Add' put: [a + b].
    actions at: 'Subtract' put: [a - b].
    actions at: 'Multiply' put: [a * b].
    actions at: 'Divide' put: [b isZero ifTrue: [nil] ifFalse: [a / b]].
    actions at: 'Integer divide' put: [a // b].
    actions at: 'Remainder' put: [a \\ b].
    actions at: 'Power' put: [(a className = 'Float') ifTrue: [a raisedTo: b] ifFalse: [a raisedToInteger: b]].
    actions at: 'Negate' put: [a negated].
    actions at: 'Absolute' put: [a abs].
    actions at: 'Reciprocal' put: [a reciprocal].
    actions at: 'Square' put: [a squared].
    actions at: 'Square root' put: [a sqrt].
    actions at: 'Round' put: [a rounded].
    actions at: 'Truncate' put: [a truncated].
    actions at: 'Floor' put: [a floor].
    actions at: 'Ceiling' put: [a ceiling].
    ^ self finite: (actions at: operation) value`},
	{Protocol: "history", Selector: "execute:", Source: `execute: draft
    "Report a zero divisor as a failed application callback."
    ^ self execute: draft ifZero: [self error: 'Division by zero']`},
	{Protocol: "history", Selector: "execute:ifZero:", Source: `execute: draft ifZero: failure
    "Return the failure block value for zero division and record only successful results."
    | name left right operation result output entry binary |
    self history.
    name := draft at: 1.
    (name = '') ifTrue: [name := NextID asString] ifFalse: [
        name isIdentifier ifFalse: [self error: 'Start with a letter and use only letters, digits and underscores']
    ].
    (Results includesKey: name) ifTrue: [self error: 'Duplicate reference ' , name].
    operation := draft at: 4.
    output := draft at: 7.
    binary := self binary: operation.
    left := self resolve: (draft at: 2).
    binary ifTrue: [right := self resolve: (draft at: 5)].
    left := self convert: left to: (draft at: 3).
    binary ifTrue: [right := self convert: right to: (draft at: 6)].
    result := (operation = 'Convert') ifTrue: [left] ifFalse: [self apply: operation to: left with: right].
    ^ (result = nil) ifTrue: [failure value] ifFalse: [
        result := (output = 'Decimal')
            ifTrue: [result asDecimal: (draft at: 8) asInteger rounding: (draft at: 9) asSymbol]
            ifFalse: [self convert: result to: output].
        entry := {name. DateTime now. result. draft}.
        History add: entry.
        Results at: name put: result.
        ((draft at: 1) = '') ifTrue: [NextID := NextID + 1].
        entry
    ]`},
}

var calculatorUI = []smalltalk.Method{
	{Protocol: "interface", Selector: "choice:items:default:", Source: `choice: label items: items default: initial
    "Build a labeled choice with an explicit initial value."
    | box |
    box := UIDropdown new text: label.
    items do: [:item | box addItem: item].
    ^ box value: initial`},
	{Protocol: "interface", Selector: "append:to:", Source: `append: entry to: table
    "Present a completed entry without converting the result to display text."
    | result |
    result := entry at: 3.
    table addRow: {entry at: 1. entry at: 2. result className. result}`},
	{Protocol: "interface", Selector: "confirm:", Source: `confirm: action
    "Clear only on explicit confirmation in a child dialog."
    | dialog yes no |
    dialog := UIPanel new text: 'Clear all calculation history?'.
    dialog columns: 2 rows: 1.
    dialog paddingX: 30 y: 40.
    yes := UIButton new text: 'Clear history'.
    no := UIButton new text: 'Cancel'.
    yes onAction: [action value. dialog close].
    no onAction: [dialog close].
    dialog add: no column: 1 row: 1 width: 1 height: 1.
    dialog add: yes column: 2 row: 1 width: 1 height: 1.
    ^ dialog`},
	{Protocol: "interface", Selector: "run", Source: `run
    "Rebuild transient controls over the saved calculator history."
    | model panel types name left first op right second execute output scale mode table clear done save status export |
    model := DemoCalculator new.
    panel := UIPanel new application.
    panel text: 'DemoTableCalculator'.
    panel columns: 28 rows: 11.
    types := {'String'. 'Integer'. 'LargeInteger'. 'Fraction'. 'Decimal'. 'Float'}.
    name := UITextInput new text: 'Reference'.
    left := UITextInput new text: 'Left value'.
    first := self choice: 'Left type' items: types default: 'String'.
    op := self choice: 'Operation' items: {'Add'. 'Subtract'. 'Multiply'. 'Divide'. 'Integer divide'. 'Remainder'. 'Power'. 'Convert'. 'Negate'. 'Absolute'. 'Reciprocal'. 'Square'. 'Square root'. 'Round'. 'Truncate'. 'Floor'. 'Ceiling'} default: 'Add'.
    right := UITextInput new text: 'Right value'.
    second := self choice: 'Right type' items: types default: 'String'.
    op onSelect: [:item | (model binary: item)
        ifTrue: [right enable. second enable]
        ifFalse: [right disable. second disable]].
    execute := UIButton new text: 'EXECUTE AS'.
    output := self choice: 'Result type' items: types default: 'String'.
    output addItem: 'Automatic'.
    output value: 'Automatic'.
    scale := UITextInput new text: 'Decimal scale'.
    scale value: '2'.
    mode := self choice: 'Rounding' items: {'down'. 'up'. 'halfUp'. 'halfDown'. 'halfEven'. 'ceiling'. 'floor'} default: 'halfEven'.
    status := UIStatus new text: 'Select a row to reuse its result.'.
    table := UITable new text: 'Calculation history'.
    table headers: {'Reference'. 'Timestamp'. 'Type'. 'Result'}.
    table column: 2 align: #center format: [:stamp | stamp localShortString].
    table column: 4 align: #right format: [:value | value asString].
    model history do: [:entry | self append: entry to: table].
    table onSelect: [:index :fields |
        name value: ''.
        left value: '$' , (fields at: 1).
        first value: (fields at: 4) className.
        status text: 'Selected ' , left value
    ].
    execute onAction: [
        | entry |
        entry := model execute: {name value. left value. first value. op value. right value. second value. output value. scale value. mode value}.
        self append: entry to: table.
        name value: ''.
        left value: ''.
        first value: 'String'.
        op value: 'Add'.
        right enable.
        right value: ''.
        second enable.
        second value: 'String'.
        output value: 'Automatic'.
        status text: ('Saved ${1} = {2}' format: {entry at: 1. entry at: 3})
    ].
    clear := UIButton new text: 'Clear history'.
    clear onAction: [self confirm: [model clear. table clearRows. status text: 'History cleared']].
    done := UIButton new text: 'Done'.
    done onAction: [panel close].
    panel add: name column: 1 row: 1 width: 3 height: 1.
    panel add: left column: 4 row: 1 width: 4 height: 1.
    panel add: first column: 8 row: 1 width: 3 height: 1.
    panel add: op column: 11 row: 1 width: 4 height: 1.
    panel add: right column: 15 row: 1 width: 4 height: 1.
    panel add: second column: 19 row: 1 width: 3 height: 1.
    panel add: execute column: 22 row: 1 width: 4 height: 1.
    panel add: output column: 26 row: 1 width: 3 height: 1.
    panel add: (UILabel new text: 'Decimal scale') column: 1 row: 2 width: 3 height: 1.
    panel add: scale column: 4 row: 2 width: 2 height: 1.
    panel add: mode column: 6 row: 2 width: 4 height: 1.
    panel add: status column: 10 row: 2 width: 7 height: 1.
    panel add: clear column: 20 row: 2 width: 4 height: 1.
    panel add: done column: 27 row: 2 width: 2 height: 1.
    panel add: table column: 1 row: 3 width: 28 height: 9.
    panel direct ifTrue: [
        save := UIButton new text: 'Save'.
        save onAction: [panel save].
        panel add: save column: 24 row: 2 width: 3 height: 1
    ].
    export := UIButton new text: 'Export CSV'.
    export onAction: [model exportCSV].
    panel add: export column: 17 row: 2 width: 3 height: 1.
    ^ panel`},
}

var calculatorTests = []smalltalk.Method{
	{Protocol: "tests", Selector: "testWalkthrough", Source: `testWalkthrough
    "Exercise typed references, rounding, promotion and text without any widgets."
    | calculator check |
    calculator := DemoCalculator new.
    calculator clear.
    check := [:draft :expected | self assert: ((calculator execute: draft) at: 3) asString equals: expected].
    check value: {'price'. '12.5'. 'String'. 'Add'. '150'. 'Decimal'. 'Float'. '2'. 'halfEven'} value: '162.5'.
    check value: {'total'. '$price'. 'Decimal'. 'Multiply'. '10'. 'Integer'. 'Decimal'. '2'. 'halfEven'} value: '1625.00'.
    check value: {''. '$total'. 'Decimal'. 'Divide'. '3'. 'Integer'. 'Fraction'. '2'. 'halfEven'} value: '1625/3'.
    check value: {''. '$1'. 'Fraction'. 'Convert'. '$missing'. 'String'. 'Decimal'. '2'. 'halfEven'} value: '541.67'.
    check value: {''. '$1'. 'Fraction'. 'Multiply'. '3'. 'Integer'. 'Automatic'. '2'. 'halfEven'} value: '1625'.
    check value: {''. '9223372036854775807'. 'Integer'. 'Add'. '1'. 'Integer'. 'Automatic'. '2'. 'halfEven'} value: '9223372036854775808'.
    self assert: (calculator resolve: '$4') className equals: 'LargeInteger'.
    check value: {''. '$3'. 'Integer'. 'Convert'. ''. 'String'. 'String'. '2'. 'halfEven'} value: '1625'.
    self assert: (calculator resolve: '$5') className equals: 'String'.
    self assert: (calculator execute: {''. '4'. 'Integer'. 'Divide'. '0'. 'Integer'. 'Automatic'. '2'. 'halfEven'} ifZero: ['failed']) equals: 'failed'.
    self assert: calculator history size equals: 7.
    check value: {''. '4'. 'Integer'. 'Divide'. '2'. 'Integer'. 'Automatic'. '2'. 'halfEven'} value: '2'.
    self assert: (calculator resolve: '$6') equals: 2`},
}
