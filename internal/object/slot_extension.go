package object

import (
	"fmt"
	"maps"
)

// ExtendSlots adds private storage without shrinking a newer layout when
// historical methods are activated. Replacing the map preserves checkpoints.
//
// Implements: J-19@2/AC-18, J-19@2/AC-19.
func (c *Class) ExtendSlots(names []string) error {
	if c.builtin {
		return fmt.Errorf("cannot change kernel class %s", c.name)
	}
	next := maps.Clone(c.slots)
	for _, name := range names {
		if next[name] {
			continue
		}
		for _, other := range c.runtime.classes {
			if !other.slots[name] && other.shared[name] == nil {
				continue
			}
			if c.descendsFrom(other) || other.descendsFrom(c) {
				return fmt.Errorf("instance variable %s conflicts with %s", name, other.name)
			}
		}
		next[name] = true
	}
	c.slots = next
	return nil
}

// descendsFrom includes the receiver itself in the ancestry check.
//
// Implements: J-19@2/AC-18.
func (c *Class) descendsFrom(parent *Class) bool {
	for ; c != nil; c = c.superclass {
		if c == parent {
			return true
		}
	}
	return false
}

// slotValue supplies Smalltalk nil for slots added after this object was allocated.
//
// Implements: J-19@2/AC-19.
func (o *Object) slotValue(name string) *Object {
	if value := o.slots[name]; value != nil {
		return value
	}
	return o.runtime.Nil()
}

// currentSlots enumerates the full layout for inspection and persistence,
// including untouched additions, without retaining a registry of live instances.
//
// Implements: J-19@2/AC-19.
func (o *Object) currentSlots() map[string]*Object {
	count := 0
	for c := o.class; c != nil; c = c.superclass {
		count += len(c.slots)
	}
	if count == len(o.slots) {
		return o.slots
	}
	values := make(map[string]*Object, count)
	for c := o.class; c != nil; c = c.superclass {
		for name := range c.slots {
			values[name] = o.slotValue(name)
		}
	}
	return values
}
