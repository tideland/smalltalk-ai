package object

import (
	"errors"
	"fmt"
)

// ErrAssertion marks an assertion failure separately from an execution error.
var ErrAssertion = errors.New("assertion failed")

// installTestCase registers the fixture base class and technical assertions.
func (r *Runtime) installTestCase(root *Class) {
	class := r.newClass("TestCase", root, false)
	for _, selector := range []string{"setUp", "tearDown"} {
		r.addNative(class, selector, 0, func(a *Activation) (*Object, error) {
			return a.receiver, nil
		})
	}
	for _, selector := range []string{"assert:", "deny:"} {
		r.addNative(class, selector, 1, func(a *Activation) (*Object, error) {
			value, ok := a.args[0].Boolean()
			if !ok {
				return nil, fmt.Errorf("%s requires a Boolean", selector)
			}
			if value != (selector == "assert:") {
				return nil, fmt.Errorf("%w: %s received %t", ErrAssertion, selector, value)
			}
			return a.receiver, nil
		})
	}
	r.addNative(class, "assert:equals:", 2, func(a *Activation) (*Object, error) {
		if !equal(a.args[0], a.args[1]) {
			return nil, fmt.Errorf("%w: actual and expected values differ", ErrAssertion)
		}
		return a.receiver, nil
	})
}
