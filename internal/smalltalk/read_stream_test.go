package smalltalk

import (
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
)

// TestFractionProtocol checks reduction, mixed sends, approximation and zero diagnostics.
//
// Verifies: J-16@14/AC-48, J-16@14/AC-49.
func TestFractionProtocol(t *testing.T) {
	r := classlib.NewRuntime()
	for _, src := range []string{
		"(1 / 3) + (1 / 6) = (1 / 2)", "(1 / 3) * 3 = 1", "(12 / 4) asString = '3'",
		"(6 / -8) asString = '-3/4'", "(1 / 3) squared = (1 / 9)", "(1 / 3) reciprocal = 3",
		"1 - (1 / 3) = (2 / 3)", "1 < (4 / 3)", "(-1 / 3) floor = -1", "(-1 / 3) // 2 = -1",
		"(1 / 3) negated abs = (1 / 3)", "((1 / 3) raisedToInteger: 3) = (1 / 27)",
		"(Decimal fromString: '0.25') + (1 / 4) = (1 / 2)", "(1 / 2) + 0.25 = 0.75",
		"0.5 * (1 / 2) = 0.25", "(1 / 10) < 0.1",
		"(Float pi asApproximateFractionAtOrder: 1) = (22 / 7)",
		"(Float pi asApproximateFractionAtOrder: 3) = (355 / 113)",
		"0.1 asTrueFraction = (3602879701896397 / 36028797018963968)",
		"0.1 asMinimalDecimalFraction = (1 / 10)", "-0.3333333333333333 asApproximateFraction = (-1 / 3)",
		"| d | d := Dictionary new. d at: (2 / 4) put: 5. (d at: 0.5) = 5",
	} {
		v, err := Execute(t.Context(), r, src, "ratio")
		if err != nil || v != r.Boolean(true) {
			t.Errorf("%s: %v", src, err)
		}
	}
	for _, src := range []string{"Float nan asTrueFraction", "Float infinity asApproximateFraction", "0.1 asApproximateFractionAtOrder: -1", "0.1 asApproximateFractionAtOrder: 1025"} {
		if _, err := Execute(t.Context(), r, src, "invalid"); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
	for _, src := range []string{"1 / 0", "1 // 0", "0 reciprocal", "1.0 / Float negativeZero", "1.0 // 0.0", "0.0 reciprocal", "(1 / 2) / 0", "Fraction fromString: '1/0'", "(Decimal fromString: '2') / 0"} {
		if _, err := Execute(t.Context(), r, src, "zero"); err == nil || !strings.Contains(err.Error(), "division by zero") {
			t.Errorf("%s: %v", src, err)
		}
	}
}

// TestTypedReads checks Unicode positions, separators, repeated reads and recovery.
//
// Verifies: J-16@14/AC-50.
func TestTypedReads(t *testing.T) {
	r := classlib.NewRuntime()
	for _, src := range []string{
		"| s a b | s := ReadStream on: '12.75 42.50 17.25'. a := Float readFrom: s. b := Float readFrom: s. a + b + (Float readFrom: s) = 72.5",
		"| s | s := ReadStream on: 'ä😃; 2026-12-15;123.45;USD'. s upTo: ';'. Date readFrom: s. s next. Decimal readFrom: s. s next. s upToEnd = 'USD'",
		"| s | s := ReadStream on: ' 1/0'. Fraction readFrom: s ifFail: [ 7 ]. s position = 0",
		"| s | s := ReadStream on: ' 1e+'. Float readFrom: s ifFail: [ 7 ]. s position = 0",
		"| s | s := ReadStream on: ' -1.5e+2;'. Float readFrom: s. s peek = ';'",
		"| s | s := ReadStream on: '1h5µs;'. Duration readFrom: s. s position = 5",
		"| s | s := ReadStream on: '2026-12-15T00:00:00+02:00 12:30:45.123'. DateTime readFrom: s. Time readFrom: s. s atEnd",
		"| s | s := ReadStream on: '1/3 3'. (Fraction readFrom: s) * (Integer readFrom: s) = 1",
		"(Integer readFrom: '3;4' ifFail: [ 8 ]) = 8",
		"| s | s := ReadStream on: ''. (Float readFrom: s ifFail: [ 7 ]) = 7",
	} {
		v, err := Execute(t.Context(), r, src, "stream")
		if err != nil || v != r.Boolean(true) {
			t.Errorf("%s: %v", src, err)
		}
	}
}
