package workspace

import (
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestCounterReopen checks shared state, failure rollback and independent test execution.
//
// Verifies: J-16@1/AC-03, J-16@1/AC-08.
func TestCounterReopen(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "counter.db")
	check(t, s.Open(path, true))
	check(t, s.StageNumericTests())
	text, err := smalltalk.Encode(smalltalk.Definition{Schema: smalltalk.Schema, Class: "CounterFailure", Superclass: "NumericCounter", Workspace: "1", Methods: []smalltalk.Method{{Selector: "run", Protocol: "execution", Source: "run\n Count := 23. self error: 'rollback'"}}})
	check(t, err)
	check(t, s.Stage(project.Revision{Kind: "query", Identifier: "CounterFailure", Version: 1, Text: text}))
	run := func(name, want string) {
		t.Helper()
		r, err := s.StartEntry(agent.Reference{Identifier: name, Version: 1})
		check(t, err)
		if want == "" {
			waitModelRun(t, s, r, agent.Failed)
		} else {
			waitModelRun(t, s, r, agent.Succeeded)
			if p := s.ExecutionPreview(); p == nil || p.Value != want {
				t.Fatalf("%s: %+v", name, p)
			}
		}
		check(t, s.Release())
	}
	dynamic := smalltalk.Definition{Schema: smalltalk.Schema, Class: "BuildMeter", Superclass: "Object", Workspace: "1", Methods: []smalltalk.Method{{Selector: "run", Protocol: "execution", Source: "run\n Object subclass: #Meter instanceVariableNames: 'label' classVariableNames: 'Reading'.\n Meter addProtocol: #accessing method: 'reading ^ Reading'.\n Meter addProtocol: #accessing method: 'set Reading := 7'.\n (Meter new reading = nil) ifFalse: [self error: 'expected nil'].\n Meter new set.\n ^ Meter new reading"}}}
	source, err := smalltalk.Encode(dynamic)
	check(t, err)
	check(t, s.Stage(project.Revision{Kind: "query", Identifier: "BuildMeter", Version: 1, Text: source}))
	run("BuildMeter", "7")
	run("CounterIncrement", "1")
	run("CounterFailure", "")
	run("CounterRead", "1")
	_, err = s.RunTechnicalTests(t.Context(), "", "")
	check(t, err)
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	run("CounterRead", "1")
	run("CounterIncrement", "2")
}

// TestNumberClasses checks inherited method ownership before and after a project save.
//
// Verifies: J-16@12/AC-42, J-16@14/AC-51, J-17@1/AC-01, J-17@1/AC-22.
func TestNumberClasses(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "numbers.db")
	check(t, s.Open(path, true))
	for range 2 {
		list, err := s.Classes()
		check(t, err)
		parents := map[string]string{"Number": "Object", "Integer": "Number", "LargeInteger": "Integer", "Decimal": "Number", "Float": "Number", "Fraction": "Number", "ReadStream": "Stream"}
		for _, c := range list {
			parent, ok := parents[c.Class]
			if !ok {
				continue
			}
			if c.Superclass != parent || !c.Builtin || c.CanSubclass {
				t.Fatalf("incorrect class %s", c.Class)
			}
			for _, m := range c.Methods {
				if c.Class == "ReadStream" && m.Selector == "on:" {
					delete(parents, c.Class)
				}
				if m.Selector == "squared" && m.Owner == "Number" {
					delete(parents, c.Class)
				}
			}
		}
		if len(parents) != 0 {
			t.Fatal(parents)
		}
		check(t, s.Save())
		check(t, s.Close(false))
		check(t, s.Open(path, false))
	}
}
