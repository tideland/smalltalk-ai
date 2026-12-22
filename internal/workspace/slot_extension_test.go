package workspace

import (
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestSlotExtension exercises a staged parent change over saved parent and
// child instances, including rejection, rollback and historical activation.
//
// Verifies: J-19@2/AC-18, J-19@2/AC-19.
func TestSlotExtension(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "slots.db")
	check(t, s.Open(path, true))
	revision := func(d smalltalk.Definition, n int) project.Revision {
		t.Helper()
		text, err := smalltalk.Encode(d)
		check(t, err)
		return project.Revision{Kind: "query", Identifier: d.Class, Version: n, Text: text}
	}
	parent := smalltalk.Definition{Schema: smalltalk.Schema, Class: "Contact", Superclass: "Object", Slots: []string{"name"}, Methods: []smalltalk.Method{
		{Protocol: "access", Selector: "name", Source: "name\n ^ name"},
		{Protocol: "access", Selector: "name:", Source: "name: value\n name := value"},
	}}
	child := smalltalk.Definition{Schema: smalltalk.Schema, Class: "Customer", Superclass: "Contact", Slots: []string{"number"}, ClassVariables: []string{"Count"}}
	first := revision(parent, 1)
	check(t, s.Stage(first))
	sub := revision(child, 1)
	check(t, s.Stage(sub))
	for _, slots := range [][]string{nil, {"renamed"}, {"name", "number"}, {"name", "Count"}} {
		bad := parent
		bad.Slots = slots
		if s.Stage(revision(bad, 2)) == nil {
			t.Fatal("accepted", slots)
		}
	}
	_, _, err := activateSource(s.project, sub)
	check(t, err)
	ids := map[string]object.ID{}
	for _, name := range []string{"Contact", "Customer"} {
		rt := s.project.Runtime()
		c, _ := rt.Class(name)
		v, err := rt.New(c)
		check(t, err)
		_, err = rt.Send(v, "name:", rt.String(name))
		check(t, err)
		check(t, s.project.SetRoot(name, v))
		ids[name] = v.ID()
	}
	reopen := func() { t.Helper(); check(t, s.Save()); check(t, s.Close(false)); check(t, s.Open(path, false)) }
	reopen()
	parent.Slots = []string{"name", "email"}
	parent.Methods = append(parent.Methods, smalltalk.Method{Protocol: "access", Selector: "email", Source: "email\n ^ email"}, smalltalk.Method{Protocol: "access", Selector: "email:", Source: "email: value\n email := value"})
	second := revision(parent, 2)
	check(t, s.Stage(second))
	child.Slots = append(child.Slots, "email")
	if s.Stage(revision(child, 2)) == nil {
		t.Fatal("shadowed inherited slot")
	}
	rollback := s.project.SourceRollback()
	_, _, err = activateSource(s.project, second)
	check(t, err)
	rollback()
	c, _ := s.project.Runtime().Class("Contact")
	if len(c.DeclaredSlots()) != 1 {
		t.Fatal("rollback retained new slot")
	}
	_, _, err = activateSource(s.project, sub)
	check(t, err)
	for name := range ids {
		v, _ := s.project.Root(name)
		got, err := s.project.Runtime().Send(v, "email")
		check(t, err)
		if got != s.project.Runtime().Nil() {
			t.Fatal("added slot must default to nil")
		}
	}
	v, _ := s.project.Root("Customer")
	_, err = s.project.Runtime().Send(v, "email:", s.project.Runtime().String("user@example.org"))
	check(t, err)
	_, _, err = activateSource(s.project, first)
	check(t, err)
	_, _, err = activateSource(s.project, second)
	check(t, err)
	reopen()
	for name, id := range ids {
		v, _ := s.project.Root(name)
		got, err := s.project.Runtime().Send(v, "name")
		check(t, err)
		if text, _ := got.Text(); text != name || v.ID() != id {
			t.Fatal("lost original value or identity")
		}
		got, err = s.project.Runtime().Send(v, "email")
		check(t, err)
		text, _ := got.Text()
		if name == "Customer" && text != "user@example.org" || name == "Contact" && got != s.project.Runtime().Nil() {
			t.Fatal("lost extended slot", name)
		}
	}
}
