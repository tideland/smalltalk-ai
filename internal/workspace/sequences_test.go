package workspace

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestCollectionSubclassWorkflow verifies catalog eligibility, source execution and durable collection payloads.
//
// Verifies: J-08@1/AC-01, J-08@1/AC-02, J-08@1/AC-03, J-08@1/AC-04.
func TestCollectionSubclassWorkflow(t *testing.T) {
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	path := filepath.Join(t.TempDir(), "collections.db")
	check(t, s.Open(path, true))
	classes, err := s.Classes()
	check(t, err)
	catalog := make(map[string]ClassRevision)
	for _, entry := range classes {
		catalog[entry.Class] = entry
	}
	if array, ordered := catalog["Array"], catalog["OrderedCollection"]; !array.Builtin || array.CanSubclass ||
		!ordered.Builtin || !ordered.CanSubclass || array.Superclass != "SequenceableCollection" {
		t.Fatalf("unexpected built-in catalog: %v", catalog)
	}
	_, localAgent, err := ExampleDefinition()
	check(t, err)
	check(t, s.Stage(localAgent))
	source := `| result list array range |
list := NamedSequence new.
list title: 'saved'.
array := Array new: 2.
array at: 2 put: 'second'.
range := 5 to: 1 by: -2.
list add: (range select: [:n | n = 3]).
list add: (array collect: [:each | each]).
result := Dictionary new.
result at: 'list' put: list.
result at: 'array' put: array.
result at: 'range' put: range.
result`
	def := smalltalk.Definition{Schema: smalltalk.Schema, Class: "NamedSequence", Superclass: "OrderedCollection", Slots: []string{"title"},
		Methods: []smalltalk.Method{
			{Protocol: "accessing", Selector: "title", Source: "title\n ^ title"},
			{Protocol: "accessing", Selector: "title:", Source: "title: value\n title := value"},
		},
		Workspace: source,
	}
	text, err := smalltalk.Encode(def)
	check(t, err)
	query := project.Revision{Kind: "query", Identifier: "named-sequence", Version: 1, Text: text}
	check(t, s.Stage(query))
	run, err := s.StartSource(
		agent.Reference{Identifier: localAgent.Identifier, Version: localAgent.Version},
		agent.Reference{Identifier: query.Identifier, Version: query.Version},
	)
	check(t, err)
	record, err := run.Wait(context.Background())
	check(t, err)
	check(t, s.Release())
	check(t, s.AcceptResult("collections", false, record.ID))
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	rt := s.project.Runtime()
	root, _ := s.project.Root("collections")
	list, err := rt.Send(root, "at:", rt.String("list"))
	check(t, err)
	title, err := rt.Send(list, "title")
	check(t, err)
	selected, err := rt.Send(list, "at:", rt.Integer(1))
	check(t, err)
	three, err := rt.Send(selected, "at:", rt.Integer(1))
	check(t, err)
	transformed, err := rt.Send(list, "at:", rt.Integer(2))
	check(t, err)
	mapped, err := rt.Send(transformed, "at:", rt.Integer(2))
	check(t, err)
	array, err := rt.Send(root, "at:", rt.String("array"))
	check(t, err)
	empty, err := rt.Send(array, "at:", rt.Integer(1))
	check(t, err)
	second, err := rt.Send(array, "at:", rt.Integer(2))
	check(t, err)
	rangeValue, err := rt.Send(root, "at:", rt.String("range"))
	check(t, err)
	last, err := rt.Send(rangeValue, "at:", rt.Integer(3))
	check(t, err)
	name, _ := title.Text()
	gotThree, _ := three.Integer()
	gotLast, _ := last.Integer()
	if name != "saved" || gotThree != 3 || gotLast != 1 || empty != rt.Nil() ||
		second != mapped || list.Class().Name() != "NamedSequence" {
		t.Fatal("reopened collections did not retain their values, shared references or class")
	}
}
