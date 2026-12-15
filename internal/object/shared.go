package object

import "fmt"

// DeclareShared adds shared bindings without resetting existing values.
//
// Implements: J-16@1/AC-03.
func (c *Class) DeclareShared(names []string) error {
	if c.builtin {
		return fmt.Errorf("cannot change kernel class %s", c.name)
	}
	next := make(map[string]*Object)
	for _, name := range names {
		for _, child := range c.runtime.classes {
			if child.shared[name] == nil && !child.slots[name] {
				continue
			}
			for p := child.superclass; p != nil; p = p.superclass {
				if p == c {
					return fmt.Errorf("class variable %s conflicts with %s", name, child.name)
				}
			}
		}
		for parent := c.superclass; parent != nil; parent = parent.superclass {
			if parent.shared[name] != nil || parent.slots[name] {
				return fmt.Errorf("inherited class variable %s", name)
			}
		}
		if name == "" || next[name] != nil || c.slots[name] {
			return fmt.Errorf("invalid class variable %s", name)
		}
		next[name] = c.shared[name]
		if next[name] == nil {
			next[name] = c.runtime.Nil()
		}
	}
	for name := range c.shared {
		if next[name] == nil {
			return fmt.Errorf("cannot remove class variable %s", name)
		}
	}
	c.shared = next
	return nil
}

// Shared reads a lexical class binding or updates it when value is supplied.
//
// Implements: J-16@1/AC-03.
func (a *Activation) Shared(name string, value *Object) *Object {
	for c := a.owner; c != nil; c = c.superclass {
		if c.shared[name] != nil {
			if value != nil && value.runtime == c.runtime {
				c.shared[name] = value
			}
			return c.shared[name]
		}
	}
	return nil
}
