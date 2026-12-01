package object

import (
	"slices"
	"testing"
)

// TestLegacyCollectionSnapshot upgrades the original hierarchy without changing durable identities.
//
// Verifies: J-08@1/AC-04.
func TestLegacyCollectionSnapshot(t *testing.T) {
	s := snapshotFixture(t)
	s.Version = 1
	objectID := classState(t, &s, "Object").ID
	firstProjectID := classState(t, &s, "Parent").ID
	s.Classes = slices.DeleteFunc(s.Classes, func(c ClassState) bool {
		switch c.Name {
		case "Array", "Interval", "Collection", "SequenceableCollection":
			return true
		}
		return false
	})
	for _, name := range []string{"Dictionary", "Set", "OrderedCollection"} {
		classState(t, &s, name).Super = objectID
	}
	// Close the four-ID gap left by removing the new built-ins so old objects and
	// classes occupy the same IDs as the provisional new kernel classes.

	rebase := func(id ID) ID {
		if id >= firstProjectID {
			return id - 4
		}
		return id
	}
	for i := range s.Classes {
		s.Classes[i].ID = rebase(s.Classes[i].ID)
		s.Classes[i].Super = rebase(s.Classes[i].Super)
	}
	for i := range s.Objects {
		o := &s.Objects[i]
		o.ID, o.Class = rebase(o.ID), rebase(o.Class)
		for name, id := range o.Slots {
			o.Slots[name] = rebase(id)
		}
		for j := range o.Elements {
			o.Elements[j] = rebase(o.Elements[j])
		}
		for j := range o.Entries {
			e := &o.Entries[j]
			e.Key, e.Value = rebase(e.Key), rebase(e.Value)
		}
	}
	for name, id := range s.Roots {
		s.Roots[name] = rebase(id)
	}
	s.HighWater = rebase(s.HighWater)
	rt, roots, err := Restore(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range s.Roots {
		if roots[name].ID() != id {
			t.Fatalf("changed root identity for %s", name)
		}
	}
	for _, old := range s.Classes {
		if current, ok := rt.Class(old.Name); !ok || current.ID() != old.ID {
			t.Fatalf("changed class identity for %s", old.Name)
		}
	}
	upgraded, err := rt.Capture(roots)
	if err != nil || upgraded.Version != 2 || upgraded.HighWater <= s.HighWater {
		t.Fatalf("upgrade version=%d, high water=%d, error=%v", upgraded.Version, upgraded.HighWater, err)
	}
	if _, _, err := Restore(upgraded, nil); err != nil {
		t.Fatal(err)
	}
}

// TestBuiltinMethodReference verifies that every advertised runtime method has usable reference text.
//
// Verifies: J-08@2/AC-05.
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
