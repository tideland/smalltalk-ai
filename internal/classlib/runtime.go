// Package classlib supplies standard Smalltalk behavior over the object kernel.
//
// Implements: J-11@5/AC-17.
package classlib

import (
	"cmp"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// NewRuntime creates a runtime with the standard class library installed.
//
// Implements: J-11@5/AC-17.
func NewRuntime() *object.Runtime {
	r := object.NewRuntime()
	install(r)
	return r
}

// Restore reconstructs a project runtime and installs its standard protocols.
//
// Implements: J-11@5/AC-17.
func Restore(snapshot object.Snapshot, bindings object.Bindings) (*object.Runtime, map[string]*object.Object, error) {
	return object.RestoreWithLibrary(snapshot, bindings, install)
}

// install adds protocols that only need the public object API.
//
// Implements: J-10@3/AC-11, J-10@3/AC-12, J-11@5/AC-17.
func install(r *object.Runtime) {
	installIntegerProtocol(r)
	r.InstallDecimalProtocol()
	installStringProtocol(r)
	installCollectionProtocols(r)
	installBooleanProtocol(r)
	installScalarOrdering(r, "Integer", func(left, right *object.Object) (int, bool) {
		if a, ok := left.Integer(); ok {
			if b, ok := right.Integer(); ok {
				return cmp.Compare(a, b), true
			}
		}
		return object.CompareExactNumbers(left, right)
	})
	installScalarOrdering(r, "String", func(left, right *object.Object) (int, bool) {
		b, ok := right.Text()
		return strings.Compare(stringValue(left), b), ok
	})
}
