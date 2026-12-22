package object

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// jsonField defines the slot, value type, and presence rules for a JSON key.
//
// Implements: J-11@1/AC-06, J-11@1/AC-07.
type jsonField struct {
	slot, kind         string
	required, nullable bool
}

// installJSONMapping exposes the shared object mapping protocol.
//
// Implements: J-11@1/AC-06, J-11@1/AC-07.
func (r *Runtime) installJSONMapping(root *Class) {
	r.addNative(root, "fromJSON:", 1, r.hydrateJSON)
	r.addNative(root, "toJSON", 0, r.exportJSON)
}

// hydrateJSON validates all candidate fields before changing the receiving object.
//
// Implements: J-11@1/AC-06, J-11@1/AC-07.
func (r *Runtime) hydrateJSON(a *Activation) (*Object, error) {
	doc, ok := a.args[0].payload.(jsonDocument)
	if !ok {
		return nil, fmt.Errorf("fromJSON: requires a JSONDocument")
	}
	receiver := a.receiver
	candidate := r.newObject(receiver.class, receiver.payload)
	candidate.slots = maps.Clone(receiver.slots)
	mapping := jsonMapping{runtime: r, ctx: a.Context(), remaining: maxJSONOutput, path: make(map[*Object]bool), hydrating: true}
	fields, err := mapping.fields(candidate)
	if err != nil {
		return nil, err
	}
	if _, err = mapping.convertObject(candidate, doc.root, fields, "$", 0); err != nil {
		return nil, err
	}
	receiver.slots = candidate.slots
	return receiver, nil
}

// exportJSON converts the mapped object graph into a bounded JSON document.
//
// Implements: J-11@1/AC-06, J-11@1/AC-07.
func (r *Runtime) exportJSON(a *Activation) (*Object, error) {
	mapping := jsonMapping{runtime: r, ctx: a.Context(), remaining: maxJSONOutput, path: make(map[*Object]bool)}
	result, err := mapping.convert(a.receiver, a.receiver.class.name, "$", 0)
	if err != nil {
		return nil, err
	}
	if _, err = r.EncodeJSON(result); err != nil {
		return nil, err
	}
	return r.NewJSONDocument(result), nil
}

// jsonMapping tracks a single bounded traversal and its ancestor path.
//
// Implements: J-11@1/AC-06, J-11@1/AC-07.
type jsonMapping struct {
	runtime   *Runtime
	ctx       context.Context
	remaining int
	path      map[*Object]bool
	hydrating bool
}

// fields reads each class's own map, so subclasses inherit and can override keys.
//
// Implements: J-11@1/AC-06.
func (m *jsonMapping) fields(receiver *Object) (map[string]jsonField, error) {
	// Field maps are declarations. Evaluate them on a fresh instance to leave
	// both the receiver and its existing object graph untouched.
	declaration := m.runtime.newObject(receiver.class, nil)
	classes := []*Class{}
	for class := receiver.class; class != nil; class = class.superclass {
		classes = append(classes, class)
	}
	fields := make(map[string]jsonField)
	declared := false
	for _, class := range slices.Backward(classes) {
		method, ok := class.methods["jsonFieldMap"]
		if !ok {
			continue
		}
		declared = true
		value, err := method.run(&Activation{runtime: m.runtime, receiver: declaration, owner: class, context: m.ctx})
		if err != nil {
			return nil, err
		}
		if !m.runtime.Owns(value) {
			return nil, fmt.Errorf("%s>>jsonFieldMap returned a foreign value", class.name)
		}
		entries, ok := value.payload.(dictionary)
		if !ok {
			return nil, fmt.Errorf("%s>>jsonFieldMap must return a Dictionary", class.name)
		}
		for _, entry := range entries {
			key, kok := entry.key.Text()
			spec, sok := entry.value.Text()
			parts := strings.Fields(spec)
			if !kok || !sok || len(parts) != 4 || !class.slots[parts[0]] ||
				(parts[2] != "required" && parts[2] != "optional") || (parts[3] != "nullable" && parts[3] != "nonNull") {
				return nil, fmt.Errorf("invalid %s JSON field declaration for %q", class.name, key)
			}
			fields[key] = jsonField{slot: parts[0], kind: parts[1], required: parts[2] == "required", nullable: parts[3] == "nullable"}
		}
	}
	if !declared {
		return nil, fmt.Errorf("%s does not declare jsonFieldMap", receiver.class.name)
	}
	slots := map[string]bool{}
	for _, field := range fields {
		if slots[field.slot] {
			return nil, fmt.Errorf("duplicate JSON mapping for slot %s", field.slot)
		}
		slots[field.slot] = true
	}
	return fields, nil
}

// convert validates and converts a typed scalar, ordered array, or mapped object.
//
// Implements: J-11@1/AC-06, J-11@1/AC-07.
func (m *jsonMapping) convert(value *Object, kind, path string, depth int) (*Object, error) {
	if err := m.ctx.Err(); err != nil {
		return nil, err
	}
	if depth >= 64 || m.remaining <= 0 {
		return nil, fmt.Errorf("%s exceeds JSON mapping limits", path)
	}
	m.remaining--
	if m.path[value] {
		return nil, fmt.Errorf("%s contains a cycle", path)
	}
	m.path[value] = true
	defer delete(m.path, value)
	r := m.runtime
	if element, ok := strings.CutPrefix(kind, "[]"); ok {
		collection, ok := value.payload.(*orderedCollection)
		if !ok {
			return nil, fmt.Errorf("%s requires an ordered array", path)
		}
		result := r.OrderedCollection()
		for i, item := range collection.elements {
			child, err := m.convert(item, element, fmt.Sprintf("%s[%d]", path, i+1), depth+1)
			if err != nil {
				return nil, err
			}
			data := result.payload.(*orderedCollection)
			data.elements = append(data.elements, child)
		}
		return result, nil
	}
	switch kind {
	case "String", "Integer", "Boolean":
		if value.class.name != kind {
			return nil, fmt.Errorf("%s requires %s", path, kind)
		}
		if text, ok := value.Text(); ok {
			m.remaining -= len(text)
		}
		if m.remaining < 0 {
			return nil, fmt.Errorf("%s exceeds JSON mapping size limit", path)
		}
		return value, nil
	}
	class, ok := r.Class(kind)
	if !ok || class.builtin {
		return nil, fmt.Errorf("%s has unknown mapped type %s", path, kind)
	}
	target := value
	if m.hydrating {
		var err error
		target, err = r.New(class)
		if err != nil {
			return nil, err
		}
	} else if value.class != class {
		return nil, fmt.Errorf("%s requires %s", path, kind)
	}
	fields, err := m.fields(target)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m.convertObject(target, value, fields, path, depth)
}

// convertObject applies an explicit set of fields to one JSON object.
//
// Implements: J-11@1/AC-06, J-11@1/AC-07, J-19@2/AC-19.
func (m *jsonMapping) convertObject(target, value *Object, fields map[string]jsonField, path string, depth int) (*Object, error) {
	r := m.runtime
	result := target
	if m.hydrating {
		data, ok := value.payload.(dictionary)
		if !ok {
			return nil, fmt.Errorf("%s requires a JSON object", path)
		}
		for _, entry := range data {
			key, _ := entry.key.Text()
			if _, known := fields[key]; !known {
				return nil, fmt.Errorf("%s[%s] is unknown", path, strconv.Quote(key))
			}
		}
	} else {
		result = r.Dictionary()
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		field := fields[key]
		childPath := path + "[" + strconv.Quote(key) + "]"
		m.remaining -= len(key)
		if m.remaining < 0 {
			return nil, fmt.Errorf("%s exceeds JSON mapping size limit", childPath)
		}
		child := target.slotValue(field.slot)
		if m.hydrating {
			child = r.DictionaryStringEntry(value, key)
		}
		if child == nil || (!m.hydrating && child == r.Nil() && !field.nullable && !field.required) {
			if field.required {
				return nil, fmt.Errorf("%s is required", childPath)
			}
			continue
		}
		if child == r.Nil() {
			if !field.nullable {
				return nil, fmt.Errorf("%s cannot be null", childPath)
			}
		} else {
			var err error
			child, err = m.convert(child, field.kind, childPath, depth+1)
			if err != nil {
				return nil, err
			}
		}
		if m.hydrating {
			target.slots[field.slot] = child
		} else {
			if _, err := r.SendContext(m.ctx, result, "at:put:", r.String(key), child); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}
