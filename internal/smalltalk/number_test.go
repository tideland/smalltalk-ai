package smalltalk

import (
	"slices"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestNumberProtocol checks result types, exact multiplication and domain boundaries.
//
// Verifies: J-16@12/AC-42, J-16@12/AC-43.
func TestNumberProtocol(t *testing.T) {
	r := classlib.NewRuntime()
	for _, tc := range []struct{ source, kind, text string }{
		{"42 squared", "Integer", "1764"},
		{"9007199254740993 squared", "LargeInteger", "81129638414606699710187514626049"},
		{"9223372036854775808 squared", "LargeInteger", "85070591730234615865843651857942052864"},
		{"-9223372036854775808 abs", "LargeInteger", "9223372036854775808"},
		{"-2 raisedToInteger: 63", "Integer", "-9223372036854775808"},
		{"2 raisedToInteger: 100", "LargeInteger", "1267650600228229401496703205376"},
		{"0 raisedToInteger: 0", "Integer", "1"},
		{"(Decimal fromString: '1.20') squared", "Decimal", "1.4400"},
		{"(Decimal fromString: '-1.20') raisedToInteger: 3", "Decimal", "-1.728000"},
		{"(Decimal fromString: '0.00') raisedToInteger: 0", "Decimal", "1"},
		{"(Decimal fromString: '2.25') sqrt", "Decimal", "1.50"},
		{"(Decimal fromString: '2') sqrt", "Decimal", "1.4142135623730950"},
		{"(Decimal fromString: '3') sqrt", "Decimal", "1.7320508075688773"},
		{"(Decimal fromString: '0.00000000000000000001') sqrt", "Decimal", "0.00000000010000000000"},
		{"(Decimal fromString: '0.50') asFloat", "Float", "0.5"},
		{"(Decimal fromString: '0.00') cos", "Float", "1.0"},
		{"0 sin", "Float", "0.0"},
		{"0 tan", "Float", "0.0"},
		{"81 sqrt", "Float", "9.0"},
		{"2.0 raisedToInteger: -3", "Float", "0.125"},
		{"2.5 squared", "Float", "6.25"},
	} {
		got, err := Execute(t.Context(), r, tc.source, "numbers")
		if err != nil {
			t.Errorf("%s: %v", tc.source, err)
			continue
		}
		out, err := r.Send(got, "asString")
		if err != nil {
			t.Fatal(err)
		}
		text, _ := out.Text()
		if got.Class().Name() != tc.kind || text != tc.text {
			t.Errorf("%s returned %s %q, want %s %q", tc.source, got.Class().Name(), text, tc.kind, tc.text)
		}
	}
	for _, src := range []string{"-1 sqrt isNaN", "Float negativeZero sqrt signBit = 1", "Float negativeZero squared signBit = 0", "Float nan isPositive = false", "(2 raisedToInteger: 1600) sqrt isFinite", "(Decimal fromString: '-0.25') negated isPositive"} {
		v, err := Execute(t.Context(), r, src, "numbers")
		if err != nil || v != r.Boolean(true) {
			t.Errorf("%s: %v", src, err)
		}
	}
	for _, src := range []string{"Number new", "2 raisedToInteger: -1", "2.0 raisedToInteger: 0.5", "2 raisedToInteger: 131072", "(Decimal fromString: '1.00') raisedToInteger: 2049", "(Decimal fromString: '-1') sqrt"} {
		if _, err := Execute(t.Context(), r, src, "numbers"); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

// TestNumberSnapshot checks current identities and rejects outdated hierarchies.
//
// Verifies: J-16@13/AC-47.
func TestNumberSnapshot(t *testing.T) {
	r := classlib.NewRuntime()
	d, err := r.DecimalFromString("1.20")
	if err != nil {
		t.Fatal(err)
	}
	roots := map[string]*object.Object{"i": r.Integer(42), "f": r.Float(2.5), "d": d}
	snap, err := r.Capture(roots)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := r.Class("Object")
	number, _ := r.Class("Number")
	bad := snap
	bad.Classes = slices.DeleteFunc(slices.Clone(snap.Classes), func(c object.ClassState) bool { return c.Name == "Number" })
	if _, _, err := classlib.Restore(bad, nil); err == nil {
		t.Fatal("accepted missing Number")
	}
	bad.Classes = slices.Clone(snap.Classes)
	for i, c := range bad.Classes {
		if c.Super == number.ID() {
			bad.Classes[i].Super = root.ID()
		}
	}
	if _, _, err := classlib.Restore(bad, nil); err == nil {
		t.Fatal("accepted outdated numeric hierarchy")
	}
	for range 2 {
		next, values, err := classlib.Restore(snap, nil)
		if err != nil {
			t.Fatal(err)
		}
		for key, original := range roots {
			v := values[key]
			if v.ID() != original.ID() || v.Class().ID() != original.Class().ID() || v.Class().Superclass().Name() != "Number" {
				t.Fatalf("bad restoration for %s", key)
			}
			if _, err := next.Send(v, "squared"); err != nil {
				t.Fatal(err)
			}
		}
		snap, err = next.Capture(values)
		if err != nil {
			t.Fatal(err)
		}
	}
}
