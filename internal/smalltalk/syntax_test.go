package smalltalk

import (
	"errors"
	"strings"
	"testing"
)

// TestCheckSyntax exercises both grammars without requiring runtime objects.
//
// Verifies: J-17@2/AC-24.
func TestCheckSyntax(t *testing.T) {
	for _, test := range []struct{ kind, src, want string }{
		{"method", "total: n\n    ^ n + 1", ""},
		{"method", "^ 42", "missing method header"},
		{"method", "total:", "keyword header requires an argument"},
		{"workspace", "UnknownClass new. self error: 'Do not execute'.", ""},
		{"workspace", "{ $🌍. #Travel. [ :arg | arg ] }", ""},
		{"workspace", "^ 42", "workspace return is unsupported"},
		{"workspace", "items do: [ :x | x", "expected closing bracket"},
		{"workspace", strings.Repeat("x", MaxSource+1), "source byte limit exceeded"},
	} {
		err := CheckSyntax(test.kind, test.src)
		if test.want == "" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		var d *Diagnostic
		if !errors.As(err, &d) || d.Message != test.want {
			t.Errorf("%s: got %v, want %s", test.kind, err, test.want)
		}
	}
}
