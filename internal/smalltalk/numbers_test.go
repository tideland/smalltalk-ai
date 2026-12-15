package smalltalk

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// TestExactNumbers exercises integer promotion, exact decimals and canonical dictionary keys.
func TestExactNumbers(t *testing.T) {
	rt := classlib.NewRuntime()
	for source, want := range map[string]string{
		"(9223372036854775807 + 1) asString":                                                                            "9223372036854775808",
		"(-9223372036854775808 - 1) asString":                                                                           "-9223372036854775809",
		"(9223372036854775807 * 2) asString":                                                                            "18446744073709551614",
		"(-9223372036854775808 // -1) asString":                                                                         "9223372036854775808",
		"(-9223372036854775809 // 2) asString":                                                                          "-4611686018427387905",
		`(-9223372036854775809 \\ 2) asString`:                                                                          "1",
		"(-9223372036854775808 negated) asString":                                                                       "9223372036854775808",
		"('9223372036854775808' asInteger) asString":                                                                    "9223372036854775808",
		"((Decimal fromString: '0.10') + (Decimal fromString: '0.2')) asString":                                         "0.30",
		"(2 * (Decimal fromString: '12.30')) asString":                                                                  "24.60",
		"((Decimal fromString: '12.30') normalized) asString":                                                           "12.3",
		"((Decimal fromString: '1.2') roundToScale: 4 rounding: #down) asString":                                        "1.2000",
		"((Decimal fromInteger: 1) divideBy: 3 scale: 4 rounding: #halfEven) asString":                                  "0.3333",
		"((Decimal fromString: '9223372036854775808.00') asIntegerExact) asString":                                      "9223372036854775808",
		"| d | d := Dictionary new. d at: (Decimal fromString: '1.20') put: 'found'. d at: (Decimal fromString: '1.2')": "found",
		"| d | d := Dictionary new. d at: 2 put: 'found'. d at: (Decimal fromString: '2.00')":                           "found",
	} {
		result, err := Execute(context.Background(), rt, source, "numbers@1")
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		if value, ok := result.Text(); !ok || value != want {
			t.Errorf("%s = %q, want %q", source, value, want)
		}
	}
	for source, class := range map[string]string{
		"9223372036854775807 + 1":  "LargeInteger",
		"9223372036854775808 - 1":  "Integer",
		"-9223372036854775809 + 1": "Integer",
	} {
		result, err := Execute(context.Background(), rt, source, "numbers@1")
		if err != nil || result.Class().Name() != class {
			t.Fatalf("%s: want %s, error %v", source, class, err)
		}
	}
	for _, source := range []string{
		"Decimal fromString: '+-1.0'",
		"(Decimal fromString: '0.1') asIntegerExact",
		"(Decimal fromInteger: 1) divideBy: 0 scale: 2 rounding: #down",
		"(Decimal fromInteger: 1) roundToScale: 2 rounding: #unknown",
	} {
		if _, err := Execute(context.Background(), rt, source, "numbers@1"); err == nil {
			t.Errorf("%s should fail", source)
		}
	}
}

// TestDecimalRounding checks tie behavior for all rounding policies and both signs.
func TestDecimalRounding(t *testing.T) {
	rt := classlib.NewRuntime()
	for mode, want := range map[string][4]string{
		"down":     {"2", "-2", "3", "-3"},
		"up":       {"3", "-3", "4", "-4"},
		"halfUp":   {"3", "-3", "4", "-4"},
		"halfDown": {"2", "-2", "3", "-3"},
		"halfEven": {"2", "-2", "4", "-4"},
		"ceiling":  {"3", "-2", "4", "-3"},
		"floor":    {"2", "-3", "3", "-4"},
	} {
		for i, input := range []string{"2.5", "-2.5", "3.5", "-3.5"} {
			source := fmt.Sprintf("((Decimal fromString: '%s') roundToScale: 0 rounding: #%s) asString", input, mode)
			result, err := Execute(context.Background(), rt, source, "numbers@1")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := result.Text(); got != want[i] {
				t.Errorf("%s: got %s, want %s", source, got, want[i])
			}
		}
	}
}

// TestExactNumbersReopen verifies exact numbers through the project database.
//
// Verifies: J-16@14/AC-48.
func TestExactNumbersReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "numbers.db")
	p, err := project.Create(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for name, source := range map[string]string{
		"fraction": "-6 / 8", "integer": "9223372036854775807 + 1",
		"decimal": "Decimal fromString: '9223372036854775808.0300'",
	} {
		value, err := Execute(context.Background(), p.Runtime(), source, "numbers@1")
		if err != nil {
			t.Fatal(err)
		}
		if err := p.SetRoot(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	p, err = project.Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for name, want := range map[string]string{"fraction": "-3/4", "integer": "9223372036854775808", "decimal": "9223372036854775808.0300"} {
		value, ok := p.Root(name)
		if !ok {
			t.Fatalf("missing root %s", name)
		}
		text, err := p.Runtime().Send(value, "asString")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := text.Text(); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
}
