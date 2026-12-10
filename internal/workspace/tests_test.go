package workspace

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestTechnicalSuite verifies staged discovery, isolation, fixtures, and result classification.
func TestTechnicalSuite(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	if err := s.Open(filepath.Join(t.TempDir(), "tests.db"), true); err != nil {
		t.Fatal(err)
	}
	if err := s.StageNumericTests(); err != nil {
		t.Fatal(err)
	}
	def := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "FixtureTest", Superclass: "TestCase",
		Slots: []string{"fixture"}, Workspace: "FixtureTest new",
		Methods: []smalltalk.Method{
			{Protocol: "fixtures", Selector: "setUp", Source: "setUp\n fixture := Dictionary new. fixture at: #ready put: true. ProjectData at: #counter put: ((ProjectData at: #counter) + 1)"},
			{Protocol: "fixtures", Selector: "tearDown", Source: "tearDown\n self assert: (fixture at: #ready). self error: 'tearDown executed'"},
			{Protocol: "tests", Selector: "testFixture", Source: "testFixture\n self assert: (ProjectData at: #counter) equals: 1. self assert: (fixture at: #ready)"},
			{Protocol: "tests", Selector: "testFailure", Source: "testFailure\n self deny: true"},
		},
	}
	text, err := smalltalk.Encode(def)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Stage(project.Revision{Kind: "query", Identifier: "fixture-test", Version: 1, Text: text}); err != nil {
		t.Fatal(err)
	}
	rt := s.project.Runtime()
	root := rt.Dictionary()
	if _, err := rt.Send(root, "at:put:", rt.Symbol("counter"), rt.Integer(0)); err != nil {
		t.Fatal(err)
	}
	if err := s.project.SetRoot(applicationRootPrefix+"ProjectData", root); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	results, err := s.RunTechnicalTests(context.Background(), "", "")
	if err != nil || len(results) != 5 {
		t.Fatalf("suite: %+v, %v", results, err)
	}
	for _, result := range results {
		switch result.Selector {
		case "testFailure":
			if result.State != "error" || result.Phase != "testFailure" || len(result.Diagnostics) != 2 {
				t.Errorf("failure and tearDown diagnostic: %+v", result)
			}
		case "testFixture":
			if result.State != "error" || result.Phase != "tearDown" {
				t.Errorf("fixture and teardown: %+v", result)
			}
		default:
			if result.State != "passed" {
				t.Errorf("numeric test: %+v", result)
			}
		}
	}
	counter, err := rt.Send(root, "at:", rt.Symbol("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := counter.Integer(); value != 0 || s.Snapshot().Dirty {
		t.Fatal("test suite modified the project")
	}
	def.Methods = append(def.Methods[:1:1], def.Methods[2:]...)
	text, err = smalltalk.Encode(def)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Stage(project.Revision{Kind: "query", Identifier: "fixture-test", Version: 2, Text: text}); err != nil {
		t.Fatal(err)
	}
	results, err = s.RunTechnicalTests(context.Background(), "FixtureTest", "testFailure")
	if err != nil || len(results) != 1 || results[0].State != "failed" {
		t.Fatalf("single assertion failure: %+v, %v", results, err)
	}
}
