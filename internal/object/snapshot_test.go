package object

import (
	"errors"
	"testing"
)

// snapshotFixture captures a graph with inherited slots, each collection, and primitive values.
//
// Implements: J-03@1.
func snapshotFixture(t *testing.T) Snapshot {
	t.Helper()
	r := NewRuntime()
	base, _ := r.Class("Object")
	c, err := r.NewClass("Parent", base, "private")
	if err != nil {
		t.Fatal(err)
	}
	child, err := r.NewClass("Child", c, "own")
	if err != nil {
		t.Fatal(err)
	}
	o, err := r.New(child)
	if err != nil {
		t.Fatal(err)
	}
	d, set, order := r.Dictionary(), r.Set(), r.OrderedCollection()
	for _, call := range []struct {
		receiver *Object
		selector string
		args     []*Object
	}{
		{d, "at:put:", []*Object{r.Integer(1), o}},
		{set, "add:", []*Object{r.String("a")}},
		{order, "add:", []*Object{o}},
	} {
		if _, err := r.Send(call.receiver, call.selector, call.args...); err != nil {
			t.Fatal(err)
		}
	}
	s, err := r.Capture(map[string]*Object{"ordinary": o, "dictionary": d, "set": set, "order": order})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// classState finds a mutable test record by exact class name.
//
// Implements: J-03@1.
func classState(t *testing.T, s *Snapshot, name string) *ClassState {
	t.Helper()
	for i := range s.Classes {
		if s.Classes[i].Name == name {
			return &s.Classes[i]
		}
	}
	t.Fatal("missing class", name)
	return nil
}

// objectState finds the first mutable test record whose class has the given name.
//
// Implements: J-03@1.
func objectState(t *testing.T, s *Snapshot, name string) *ObjectState {
	t.Helper()
	id := classState(t, s, name).ID
	for i := range s.Objects {
		if s.Objects[i].Class == id {
			return &s.Objects[i]
		}
	}
	t.Fatal("missing instance", name)
	return nil
}

// TestMalformedSnapshots rejects invalid graphs before returning any runtime or roots.
//
// Verifies: J-03@1/AC-08.
func TestMalformedSnapshots(t *testing.T) {
	cases := map[string]func(*testing.T, *Snapshot){
		"version":                func(t *testing.T, s *Snapshot) { s.Version++ },
		"scope":                  func(t *testing.T, s *Snapshot) { s.Scope = "not-a-project-scope" },
		"high-water":             func(t *testing.T, s *Snapshot) { s.HighWater = 1 },
		"duplicate-class-id":     func(t *testing.T, s *Snapshot) { s.Classes[1].ID = s.Classes[0].ID },
		"duplicate-class-name":   func(t *testing.T, s *Snapshot) { classState(t, s, "Child").Name = "Parent" },
		"kernel-id":              func(t *testing.T, s *Snapshot) { classState(t, s, "Integer").ID = s.HighWater },
		"kernel-layout":          func(t *testing.T, s *Snapshot) { classState(t, s, "Integer").Slots = []string{"bad"} },
		"sealed-superclass":      func(t *testing.T, s *Snapshot) { classState(t, s, "Child").Super = classState(t, s, "Integer").ID },
		"missing-superclass":     func(t *testing.T, s *Snapshot) { classState(t, s, "Child").Super = s.HighWater + 100 },
		"cyclic-superclass":      func(t *testing.T, s *Snapshot) { classState(t, s, "Parent").Super = classState(t, s, "Child").ID },
		"inherited-slot":         func(t *testing.T, s *Snapshot) { classState(t, s, "Child").Slots = []string{"private"} },
		"invalid-slot-name":      func(t *testing.T, s *Snapshot) { classState(t, s, "Child").Slots = []string{" "} },
		"duplicate-slot":         func(t *testing.T, s *Snapshot) { classState(t, s, "Child").Slots = []string{"own", "own"} },
		"duplicate-object-id":    func(t *testing.T, s *Snapshot) { s.Objects[1].ID = s.Objects[0].ID },
		"zero-object-id":         func(t *testing.T, s *Snapshot) { s.Objects[0].ID = 0 },
		"class-object-collision": func(t *testing.T, s *Snapshot) { s.Objects[0].ID = s.Classes[0].ID },
		"missing-class":          func(t *testing.T, s *Snapshot) { s.Objects[0].Class = s.HighWater + 100 },
		"missing-singleton":      func(t *testing.T, s *Snapshot) { s.Objects = s.Objects[1:] },
		"duplicate-nil": func(t *testing.T, s *Snapshot) {
			s.HighWater++
			s.Objects = append(s.Objects, ObjectState{ID: s.HighWater, Class: classState(t, s, "UndefinedObject").ID})
		},
		"false-true-singleton":     func(t *testing.T, s *Snapshot) { objectState(t, s, "Boolean").Boolean = false },
		"missing-slot":             func(t *testing.T, s *Snapshot) { delete(objectState(t, s, "Child").Slots, "private") },
		"extra-slot":               func(t *testing.T, s *Snapshot) { objectState(t, s, "Child").Slots["extra"] = s.Objects[0].ID },
		"dangling-slot":            func(t *testing.T, s *Snapshot) { objectState(t, s, "Child").Slots["private"] = s.HighWater + 100 },
		"wrong-payload":            func(t *testing.T, s *Snapshot) { objectState(t, s, "Child").Text = "bad" },
		"wrong-collection-payload": func(t *testing.T, s *Snapshot) { objectState(t, s, "Integer").Elements = []ID{s.Objects[0].ID} },
		"dangling-key":             func(t *testing.T, s *Snapshot) { objectState(t, s, "Dictionary").Entries[0].Key = s.HighWater + 100 },
		"dangling-value":           func(t *testing.T, s *Snapshot) { objectState(t, s, "Dictionary").Entries[0].Value = s.HighWater + 100 },
		"duplicate-key": func(t *testing.T, s *Snapshot) {
			o := objectState(t, s, "Dictionary")
			o.Entries = append(o.Entries, o.Entries[0])
		},
		"duplicate-equal-key": func(t *testing.T, s *Snapshot) {
			original := *objectState(t, s, "Integer")
			s.HighWater++
			original.ID = s.HighWater
			s.Objects = append(s.Objects, original)
			o := objectState(t, s, "Dictionary")
			o.Entries = append(o.Entries, EntryState{original.ID, o.Entries[0].Value})
		},
		"dangling-element": func(t *testing.T, s *Snapshot) { objectState(t, s, "Set").Elements[0] = s.HighWater + 100 },
		"dangling-order": func(t *testing.T, s *Snapshot) {
			objectState(t, s, "OrderedCollection").Elements[0] = s.HighWater + 100
		},
		"duplicate-set-element": func(t *testing.T, s *Snapshot) {
			o := objectState(t, s, "Set")
			o.Elements = append(o.Elements, o.Elements[0])
		},
		"invalid-root": func(t *testing.T, s *Snapshot) { s.Roots["bad"] = s.HighWater + 100 },
		"blank-root":   func(t *testing.T, s *Snapshot) { s.Roots[""] = s.Objects[0].ID },
		"orphan": func(t *testing.T, s *Snapshot) {
			s.HighWater++
			s.Objects = append(s.Objects, ObjectState{ID: s.HighWater, Class: classState(t, s, "Integer").ID})
		},
		"sealed-method": func(t *testing.T, s *Snapshot) {
			classState(t, s, "Integer").Methods = []MethodState{{Selector: "x", Binding: Binding{"x", 1}}}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := snapshotFixture(t)
			mutate(t, &s)
			r, roots, err := Restore(s, nil)
			if !errors.Is(err, ErrDefinition) || r != nil || roots != nil {
				t.Fatalf("malformed snapshot exposed state: runtime=%p roots=%v error=%v", r, roots, err)
			}
		})
	}
}

// TestNativeDescriptors verifies registry resolution, exact versions and arities, and persistent Object overrides.
//
// Verifies: J-03@1/AC-04, J-03@1/AC-08.
func TestNativeDescriptors(t *testing.T) {
	binding := Binding{"host.yourself", 1}
	registry := Bindings{binding: {Arity: 0, Bind: func(r *Runtime) NativeMethod {
		return func(a *Activation) (*Object, error) { return r.String("destination"), nil }
	}}}
	r := NewRuntime()
	c, _ := r.Class("Object")
	o, _ := r.New(c)
	if err := r.DefineBoundMethod(c, "yourself", binding, registry); err != nil {
		t.Fatal(err)
	}
	s, err := r.Capture(map[string]*Object{"object": o})
	if err != nil {
		t.Fatal(err)
	}
	destination, roots, err := Restore(s, registry)
	if err != nil {
		t.Fatal(err)
	}
	result, err := destination.Send(roots["object"], "yourself")
	if err != nil || !destination.Owns(result) || r.Owns(result) {
		t.Fatalf("wrong destination: %v", err)
	}
	cases := map[string]func(*Snapshot){
		"missing-binding":    func(s *Snapshot) { classState(t, s, "Object").Methods[0].Binding.Name = "unknown" },
		"unknown-version":    func(s *Snapshot) { classState(t, s, "Object").Methods[0].Binding.Version++ },
		"invalid-version":    func(s *Snapshot) { classState(t, s, "Object").Methods[0].Binding.Version = 0 },
		"wrong-arity":        func(s *Snapshot) { classState(t, s, "Object").Methods[0].Arity++ },
		"empty-selector":     func(s *Snapshot) { classState(t, s, "Object").Methods[0].Selector = "" },
		"duplicate-selector": func(s *Snapshot) { c := classState(t, s, "Object"); c.Methods = append(c.Methods, c.Methods[0]) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s, err := r.Capture(map[string]*Object{"object": o})
			if err != nil {
				t.Fatal(err)
			}
			mutate(&s)
			restored, roots, err := Restore(s, registry)
			if err == nil || restored != nil || roots != nil {
				t.Fatal("bad descriptor accepted")
			}
		})
	}
	if err := r.DefineBoundMethod(c, "unknown", Binding{"missing", 1}, registry); !errors.Is(err, ErrDefinition) {
		t.Fatal("unknown binding installed")
	}
	if err := r.DefineMethod(c, "raw", 0, func(a *Activation) (*Object, error) { return a.Self(), nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Capture(nil); !errors.Is(err, ErrDefinition) {
		t.Fatal("raw function silently persisted")
	}
}

// TestSlotCyclesAndHighWater restores private slot cycles and never reuses discarded object or class IDs.
//
// Verifies: J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-08.
func TestSlotCyclesAndHighWater(t *testing.T) {
	r := NewRuntime()
	base, _ := r.Class("Object")
	node, err := r.NewClass("Node", base, "next")
	if err != nil {
		t.Fatal(err)
	}
	first, _ := r.New(node)
	second, _ := r.New(node)
	// These writes exercise the trusted snapshot boundary; ordinary access remains activation-scoped.
	first.slots["next"] = second
	second.slots["next"] = first
	retired := r.String("retired")
	s, err := r.Capture(map[string]*Object{"first": first})
	if err != nil {
		t.Fatal(err)
	}
	restored, roots, err := Restore(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := roots["first"]
	b := a.slots["next"]
	if a == first || b == second || b.slots["next"] != a || a.ID() != first.ID() || b.ID() != second.ID() {
		t.Fatal("private cyclic slot graph changed")
	}
	if restored.String("fresh").ID() <= retired.ID() {
		t.Fatal("retired object ID reused")
	}
	later, err := restored.NewClass("Later", a.Class())
	if err != nil {
		t.Fatal(err)
	}
	if later.ID() <= retired.ID() {
		t.Fatal("class allocation reused an old identity")
	}
	if _, err := restored.Capture(map[string]*Object{"foreign": first}); !errors.Is(err, ErrObject) {
		t.Fatal("foreign root captured")
	}
	if _, err := restored.Capture(map[string]*Object{"": a}); !errors.Is(err, ErrDefinition) {
		t.Fatal("blank root captured")
	}
}
