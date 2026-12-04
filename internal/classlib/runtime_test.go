package classlib

import (
	"testing"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestBuiltinMethodReference verifies that every advertised runtime method has usable reference text.
//
// Verifies: J-08@2/AC-05, J-11@5/AC-17.
func TestBuiltinMethodReference(t *testing.T) {
	rt := NewRuntime()
	for _, class := range rt.BuiltinClasses() {
		methods := class.BuiltinMethods()
		seen := map[string]bool{}
		for _, method := range methods {
			if method.Protocol == "" || method.Header == "" || method.Description == "" || method.Owner == "" || seen[method.Selector] {
				t.Fatalf("invalid reference on %s: %+v", class.Name(), method)
			}
			seen[method.Selector] = true
		}
		if !seen["yourself"] {
			t.Fatalf("missing Object protocol on %s", class.Name())
		}
		switch class.Name() {
		case "Dictionary":
			if !seen["keysAndValuesDo:"] || !seen["collect:"] {
				t.Fatal("missing Dictionary protocol")
			}
		case "Array":
			if !seen["new:"] || !seen["at:put:"] || seen["add:"] {
				t.Fatal("incorrect Array protocol")
			}
		}
	}
}

// TestRestoreInstallsLibraryBeforeBinding checks that a trusted binding factory
// can use library methods while reopening a persisted runtime.
//
// Verifies: J-11@5/AC-17.
func TestRestoreInstallsLibraryBeforeBinding(t *testing.T) {
	r := NewRuntime()
	root, _ := r.Class("Object")
	class, err := r.NewClass("LibraryProbe", root)
	if err != nil {
		t.Fatal(err)
	}
	value, err := r.New(class)
	if err != nil {
		t.Fatal(err)
	}
	binding := object.Binding{Name: "library-probe", Version: 1}
	registry := object.Bindings{binding: {
		Bind: func(rt *object.Runtime) object.NativeMethod {
			result, err := rt.Send(rt.Integer(2), "+", rt.Integer(3))
			if err != nil {
				t.Fatal(err)
			}
			return func(*object.Activation) (*object.Object, error) { return result, nil }
		},
	}}
	if err := r.DefineBoundMethod(class, "result", binding, registry); err != nil {
		t.Fatal(err)
	}
	snapshot, err := r.Capture(map[string]*object.Object{"probe": value})
	if err != nil {
		t.Fatal(err)
	}
	restored, roots, err := Restore(snapshot, registry)
	if err != nil {
		t.Fatal(err)
	}
	result, err := restored.Send(roots["probe"], "result")
	if err != nil {
		t.Fatal(err)
	}
	if number, ok := result.Integer(); !ok || number != 5 {
		t.Fatalf("unexpected result: %v", result)
	}
}
