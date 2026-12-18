package object_test

import (
	"strings"
	"testing"
	"unicode"

	"github.com/tideland/smalltalk-ai/internal/classlib"
)

// TestReferenceSyntax checks every visible kernel header and rejects descriptions that just repeat selectors.
//
// Verifies: J-17@3/AC-25.
func TestReferenceSyntax(t *testing.T) {
	for _, class := range classlib.NewRuntime().BuiltinClasses() {
		for _, ref := range class.BuiltinMethods() {
			label := ref.Owner + " " + ref.Selector
			if ref.Description == "" || strings.Contains(ref.Description, "Evaluate "+ref.Selector+" on a ") || strings.Contains(ref.Description, " class message ") || strings.Contains(ref.Description, " in binary64 and return a Float.") {
				t.Errorf("%s lacks explanatory text: %q", label, ref.Description)
			}
			fields := strings.Fields(ref.Header)
			arity := strings.Count(ref.Selector, ":")
			if arity == 0 {
				if !strings.ContainsFunc(ref.Selector, unicode.IsLetter) {
					arity = 1
				}
				if len(fields) != 1+arity || fields[0] != ref.Selector {
					t.Errorf("%s: wrong header %q", label, ref.Header)
				}
				continue
			}
			if len(fields) != 2*arity {
				t.Errorf("%s: missing arguments in %q", label, ref.Header)
				continue
			}
			var selector string
			for i := 0; i < len(fields); i += 2 {
				selector += fields[i]
				if !strings.HasSuffix(fields[i], ":") || strings.Contains(fields[i+1], ":") {
					t.Errorf("%s: malformed keyword pair in %q", label, ref.Header)
				}
			}
			if selector != ref.Selector {
				t.Errorf("%s: wrong selector in %q", label, ref.Header)
			}
		}
	}
}
