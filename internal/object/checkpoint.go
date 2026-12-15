package object

import (
	"maps"
	"slices"
)

// Checkpoint retains registered definitions and the state reachable from project
// roots. The returned function restores the state in the same runtime.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07, J-16@1/AC-03.
func (r *Runtime) Checkpoint(roots map[string]*Object) func() {
	classes := maps.Clone(r.classes)
	layouts := make(map[*Class]Class, len(classes))
	for _, class := range classes {
		copy := *class
		copy.shared = maps.Clone(class.shared)
		copy.methods = maps.Clone(class.methods)
		layouts[class] = copy
	}
	states := make(map[*Object]Object)
	queue := slices.Collect(maps.Values(roots))
	for _, c := range classes {
		queue = append(queue, slices.Collect(maps.Values(c.shared))...)
	}
	for len(queue) != 0 {
		value := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if _, seen := states[value]; seen {
			continue
		}
		state := *value
		state.slots = maps.Clone(value.slots)
		queue = append(queue, slices.Collect(maps.Values(value.slots))...)
		switch payload := value.payload.(type) {
		case dictionary:
			state.payload = maps.Clone(payload)
			for _, entry := range payload {
				queue = append(queue, entry.key, entry.value)
			}
		case set:
			state.payload = maps.Clone(payload)
			queue = append(queue, slices.Collect(maps.Values(payload))...)
		case *orderedCollection:
			state.payload = &orderedCollection{elements: slices.Clone(payload.elements)}
			queue = append(queue, payload.elements...)
		}
		states[value] = state
	}
	return func() {
		r.classes = classes
		for class, layout := range layouts {
			*class = layout
		}
		for value, state := range states {
			*value = state
		}
	}
}
