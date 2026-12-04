package object

import (
	"strings"
	"testing"
)

// TestMappedJSON validates inherited fields, atomic failure, nullable values,
// and serialization of cyclic and shared references.
//
// Verifies: J-11@1/AC-06, J-11@1/AC-07.
func TestMappedJSON(t *testing.T) {
	r := NewRuntime()
	root, _ := r.Class("Object")
	base, err := r.NewClass("MappedBase", root, "title")
	if err != nil {
		t.Fatal(err)
	}
	node, err := r.NewClass("MappedNode", base, "children", "note")
	if err != nil {
		t.Fatal(err)
	}
	send := func(receiver *Object, message string, args ...*Object) *Object {
		t.Helper()
		value, err := r.Send(receiver, message, args...)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	makeMap := func(class *Class, specs map[string]string) {
		t.Helper()
		err := r.DefineMethod(class, "jsonFieldMap", 0, func(*Activation) (*Object, error) {
			fields := r.Dictionary()
			for key, spec := range specs {
				send(fields, "at:put:", r.String(key), r.String(spec))
			}
			return fields, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	makeMap(base, map[string]string{"heading": "title String required nonNull"})
	makeMap(node, map[string]string{"children": "children []MappedNode required nonNull", "note": "note String optional nullable"})

	doc := func(title string, withUnknown bool) *Object {
		result := r.Dictionary()
		send(result, "at:put:", r.String("heading"), r.String(title))
		send(result, "at:put:", r.String("children"), r.OrderedCollection())
		send(result, "at:put:", r.String("note"), r.Nil())
		if withUnknown {
			send(result, "at:put:", r.String("unexpected"), r.Integer(1))
		}
		return r.NewJSONDocument(result)
	}
	receiver, err := r.New(node)
	if err != nil {
		t.Fatal(err)
	}
	if got := send(receiver, "fromJSON:", doc("parent", false)); got != receiver {
		t.Fatal("hydrate returned another object")
	}
	if _, err := r.Send(receiver, "fromJSON:", doc("wrong", true)); err == nil || !strings.Contains(err.Error(), `$["unexpected"]`) {
		t.Fatalf("unknown field: %v", err)
	}
	if title, _ := receiver.slots["title"].Text(); title != "parent" {
		t.Fatal("failed hydration mutated receiver")
	}

	child, err := r.New(node)
	if err != nil {
		t.Fatal(err)
	}
	send(child, "fromJSON:", doc("shared", false))
	children := receiver.slots["children"]
	send(children, "add:", child)
	send(children, "add:", child)
	text, _ := send(send(receiver, "toJSON"), "asJSONString").Text()
	if strings.Count(text, `"heading":"shared"`) != 2 || !strings.Contains(text, `"note":null`) {
		t.Fatal(text)
	}
	send(child.slots["children"], "add:", receiver)
	if _, err := r.Send(receiver, "toJSON"); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle: %v", err)
	}
}
