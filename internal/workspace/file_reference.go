package workspace

import (
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// fileReferences describes the path and stream protocols in the Class Browser.
//
// Implements: J-13@1/AC-08, J-13@1/AC-09.
func fileReferences(class string, protocols ...[]string) []object.MethodReference {
	var methods []object.MethodReference
	for _, protocol := range protocols {
		for _, header := range protocol[1:] {
			parts := strings.Fields(header)
			selector := parts[0]
			for i := 2; i < len(parts); i += 2 {
				selector += parts[i]
			}
			methods = append(methods, object.MethodReference{
				Protocol: protocol[0], Selector: selector, Header: header, Owner: class,
			})
		}
	}
	return methods
}
