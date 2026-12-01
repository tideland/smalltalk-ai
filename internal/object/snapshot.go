package object

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Binding names a stable host implementation and its positive revision.
// The host must retain adapters for every revision it intends to reopen.
//
// Implements: J-03@1/AC-04.
type Binding struct {
	Name    string
	Version int
}

// Adapter constructs an implementation for the destination runtime and fixes its arity.
// Bind is trusted host code and must not return methods capturing another runtime.
//
// Implements: J-03@1/AC-04.
type Adapter struct {
	Arity int
	Bind  func(*Runtime) NativeMethod
}

// Bindings is the trusted registry supplied by the host, never loaded from storage.
//
// Implements: J-03@1/AC-04.
type Bindings map[Binding]Adapter

// Scope returns the durable identifier that scopes this runtime's local IDs.
//
// Implements: J-03@1/AC-03.
func (r *Runtime) Scope() string { return r.scope }

// DefineBoundMethod installs a persistable native method from trusted registrations.
//
// Implements: J-03@1/AC-04.
func (r *Runtime) DefineBoundMethod(c *Class, selector string, binding Binding, registry Bindings) error {
	adapter, ok := registry[binding]
	if !ok || strings.TrimSpace(binding.Name) != binding.Name || binding.Name == "" || binding.Version < 1 || adapter.Bind == nil || adapter.Arity < 0 {
		return fmt.Errorf("%w: unresolved native binding %q version %d", ErrDefinition, binding.Name, binding.Version)
	}
	if err := r.DefineMethod(c, selector, adapter.Arity, adapter.Bind(r)); err != nil {
		return err
	}
	m := c.methods[selector]
	m.binding = &binding
	c.methods[selector] = m
	return nil
}

// RemoveBoundMethodsExcept removes matching local bindings that are absent from keep.
// Inherited methods and unrelated native bindings are preserved.
//
// Implements: J-06@1/AC-02, J-06@1/AC-03.
func (r *Runtime) RemoveBoundMethodsExcept(c *Class, prefix string, keep map[string]bool) {
	if c == nil || c.runtime != r || c.sealed || prefix == "" {
		return
	}
	for selector, method := range c.methods {
		if method.binding != nil && strings.HasPrefix(method.binding.Name, prefix) && !keep[selector] {
			delete(c.methods, selector)
		}
	}
}

// Snapshot is the versioned, database-independent trusted persistence boundary.
// Callers must serialize runtime use while capturing or restoring state.
//
// Implements: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-08.
type Snapshot struct {
	Version   int
	Scope     string
	HighWater ID
	Classes   []ClassState
	Objects   []ObjectState
	Roots     map[string]ID
}

// PreviewNode is a bounded, detached view of an object and its references.
// A repeated identity is represented by Reference and is not recursively expanded.
//
// Implements: J-06@1/AC-10.
type PreviewNode struct {
	ID        ID             `json:"id"`
	Class     string         `json:"class"`
	Value     string         `json:"value,omitempty"`
	Reference bool           `json:"reference,omitempty"`
	Truncated bool           `json:"truncated,omitempty"`
	Children  []PreviewEntry `json:"children,omitempty"`
}

// PreviewEntry names one collection item or declared slot in a detached object preview.
//
// Implements: J-06@1/AC-10.
type PreviewEntry struct {
	Name  string       `json:"name"`
	Key   *PreviewNode `json:"key,omitempty"`
	Value *PreviewNode `json:"value"`
}

// Preview copies a bounded graph view and safely marks cycles or shared identities.
// Limits must be positive; stringLimit is measured in Unicode code points.
//
// Implements: J-06@1/AC-10.
func (r *Runtime) Preview(root *Object, maxNodes, maxDepth, stringLimit int) (*PreviewNode, error) {
	if err := r.checkObject(root); err != nil {
		return nil, err
	}
	if maxNodes < 1 || maxDepth < 1 || stringLimit < 1 {
		return nil, fmt.Errorf("%w: preview limits must be positive", ErrDefinition)
	}
	seen := map[ID]bool{}
	remaining := maxNodes
	var visit func(*Object, int) (*PreviewNode, error)
	visit = func(o *Object, depth int) (*PreviewNode, error) {
		if err := r.checkObject(o); err != nil {
			return nil, err
		}
		n := &PreviewNode{ID: o.id, Class: o.class.name}
		if seen[o.id] {
			n.Reference = true
			return n, nil
		}
		seen[o.id] = true
		remaining--
		if remaining < 0 || depth >= maxDepth {
			n.Truncated = true
			return n, nil
		}
		switch value := o.payload.(type) {
		case int64:
			n.Value = fmt.Sprint(value)
		case string:
			n.Value = truncateRunes(value, stringLimit)
			n.Truncated = len([]rune(value)) > stringLimit
		case bool:
			n.Value = fmt.Sprint(value)
		}
		add := func(name string, key, value *Object) error {
			if remaining <= 0 {
				n.Truncated = true
				return nil
			}
			entry := PreviewEntry{Name: name}
			if key != nil {
				child, err := visit(key, depth+1)
				if err != nil {
					return err
				}
				entry.Key = child
			}
			child, err := visit(value, depth+1)
			if err != nil {
				return err
			}
			entry.Value = child
			n.Children = append(n.Children, entry)
			return nil
		}
		switch payload := o.payload.(type) {
		case dictionary:
			entries := make([]dictionaryEntry, 0, len(payload))
			for _, entry := range payload {
				entries = append(entries, entry)
			}
			sort.Slice(entries, func(i, j int) bool { return entries[i].key.id < entries[j].key.id })
			for _, entry := range entries {
				if err := add("", entry.key, entry.value); err != nil {
					return nil, err
				}
			}
		case set:
			values := make([]*Object, 0, len(payload))
			for _, value := range payload {
				values = append(values, value)
			}
			sort.Slice(values, func(i, j int) bool { return values[i].id < values[j].id })
			for i, value := range values {
				if err := add(fmt.Sprint(i+1), nil, value); err != nil {
					return nil, err
				}
			}
		case *orderedCollection:
			for i, value := range payload.elements {
				if err := add(fmt.Sprint(i+1), nil, value); err != nil {
					return nil, err
				}
			}
		}
		if n.Truncated {
			return n, nil
		}
		names := make([]string, 0, len(o.slots))
		for name := range o.slots {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if err := add(name, nil, o.slots[name]); err != nil {
				return nil, err
			}
		}
		return n, nil
	}
	return visit(root, 0)
}

// truncateRunes limits display strings without cutting a UTF-8 encoding.
//
// Implements: J-06@1/AC-10.
func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

// ClassState preserves a class's identity, layout, superclass, and custom methods.
//
// Implements: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-08.
type ClassState struct {
	ID      ID
	Name    string
	Super   ID
	Slots   []string
	Methods []MethodState
}

// MethodState describes executable behavior without serializing Go functions.
//
// Implements: J-03@1/AC-04.
type MethodState struct {
	Selector string
	Arity    int
	Binding  Binding
}

// EntryState retains actual dictionary key objects as well as their values.
//
// Implements: J-03@1/AC-02.
type EntryState struct{ Key, Value ID }

// ObjectState records one object; its class determines the permitted payload.
// Text is a Go string, including arbitrary bytes; adapters must encode it losslessly.
//
// Implements: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-08.
type ObjectState struct {
	ID       ID
	Class    ID
	Slots    map[string]ID
	Integer  int64
	Text     string
	Boolean  bool
	Entries  []EntryState
	Elements []ID
}

// Capture traverses named roots and singleton values, retaining every class and the allocation high-water mark.
// Unregistered native methods fail explicitly, including methods on unreachable classes.
//
// Implements: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-08.
func (r *Runtime) Capture(roots map[string]*Object) (Snapshot, error) {
	s := Snapshot{Version: 1, Scope: r.scope, HighWater: r.next, Roots: make(map[string]ID)}
	for _, c := range r.classes {
		cs := ClassState{ID: c.id, Name: c.name}
		if c.superclass != nil {
			cs.Super = c.superclass.id
		}
		for name := range c.slots {
			cs.Slots = append(cs.Slots, name)
		}
		sort.Strings(cs.Slots)
		for selector, method := range c.methods {
			if method.kernel {
				continue
			}
			if method.binding == nil {
				return Snapshot{}, fmt.Errorf("%w: %s>>%s has no persistent native binding", ErrDefinition, c.name, selector)
			}
			cs.Methods = append(cs.Methods, MethodState{selector, method.arity, *method.binding})
		}
		sort.Slice(cs.Methods, func(i, j int) bool { return cs.Methods[i].Selector < cs.Methods[j].Selector })
		s.Classes = append(s.Classes, cs)
	}
	sort.Slice(s.Classes, func(i, j int) bool { return s.Classes[i].ID < s.Classes[j].ID })
	queue := []*Object{r.nilObject, r.trueObject, r.falseObject}
	for name, value := range roots {
		if strings.TrimSpace(name) != name || name == "" {
			return Snapshot{}, fmt.Errorf("%w: root name %q", ErrDefinition, name)
		}
		if err := r.checkObject(value); err != nil {
			return Snapshot{}, err
		}
		s.Roots[name] = value.id
		queue = append(queue, value)
	}
	seen := make(map[ID]bool)
	for len(queue) > 0 {
		o := queue[0]
		queue = queue[1:]
		if err := r.checkObject(o); err != nil {
			return Snapshot{}, err
		}
		if seen[o.id] {
			continue
		}
		seen[o.id] = true
		os := ObjectState{ID: o.id, Class: o.class.id, Slots: make(map[string]ID)}
		for name, value := range o.slots {
			os.Slots[name] = value.id
			queue = append(queue, value)
		}
		switch payload := o.payload.(type) {
		case nil:
		case int64:
			os.Integer = payload
		case string:
			os.Text = payload
		case bool:
			os.Boolean = payload
		case dictionary:
			for _, e := range payload {
				os.Entries = append(os.Entries, EntryState{e.key.id, e.value.id})
				queue = append(queue, e.key, e.value)
			}
			sort.Slice(os.Entries, func(i, j int) bool { return os.Entries[i].Key < os.Entries[j].Key })
		case set:
			for _, e := range payload {
				os.Elements = append(os.Elements, e.id)
				queue = append(queue, e)
			}
			sort.Slice(os.Elements, func(i, j int) bool { return os.Elements[i] < os.Elements[j] })
		case *orderedCollection:
			for _, e := range payload.elements {
				os.Elements = append(os.Elements, e.id)
				queue = append(queue, e)
			}
		default:
			return Snapshot{}, fmt.Errorf("%w: unsupported payload on object %d", ErrDefinition, o.id)
		}
		s.Objects = append(s.Objects, os)
	}
	sort.Slice(s.Objects, func(i, j int) bool { return s.Objects[i].ID < s.Objects[j].ID })
	return s, nil
}

// Restore validates the complete snapshot before returning a runtime and its roots.
// References are connected only after allocating every object, preserving cycles.
//
// Implements: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-08.
func Restore(s Snapshot, registry Bindings) (*Runtime, map[string]*Object, error) {
	r, roots, err := restore(s, registry)
	if err != nil {
		if !errors.Is(err, ErrDefinition) {
			err = fmt.Errorf("%w: %w", ErrDefinition, err)
		}
		return nil, nil, fmt.Errorf("restore snapshot: %w", err)
	}
	return r, roots, nil
}

// restore constructs a private candidate and rejects malformed identities, layouts, and payloads.
//
// Implements: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-08.
func restore(s Snapshot, registry Bindings) (*Runtime, map[string]*Object, error) {
	if s.Version != 1 {
		return nil, nil, fmt.Errorf("unsupported snapshot version %d; supported version is 1", s.Version)
	}
	if len(s.Scope) < 26 || len(s.Scope) > 128 || strings.Trim(s.Scope, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return nil, nil, fmt.Errorf("invalid project identity scope %q", s.Scope)
	}
	r := NewRuntime()
	kernel := make(map[ID]*Class)
	for _, c := range r.classes {
		kernel[c.id] = c
	}
	classes := make(map[ID]*Class)
	used := make(map[ID]bool)
	definitions := make(map[ID]ClassState)
	for _, cs := range s.Classes {
		if cs.ID == 0 || cs.ID > s.HighWater || used[cs.ID] {
			return nil, nil, fmt.Errorf("invalid or duplicate class identity %d (high-water %d)", cs.ID, s.HighWater)
		}
		used[cs.ID] = true
		definitions[cs.ID] = cs
		if c := kernel[cs.ID]; c != nil {
			super := ID(0)
			if c.superclass != nil {
				super = c.superclass.id
			}
			if cs.Name != c.name || cs.Super != super || len(cs.Slots) != 0 || (c.sealed && len(cs.Methods) != 0) {
				return nil, nil, fmt.Errorf("incompatible kernel class %s at identity %d", c.name, cs.ID)
			}
			classes[cs.ID] = c
		}
	}
	for id := range kernel {
		if classes[id] == nil {
			return nil, nil, fmt.Errorf("missing kernel class identity %d", id)
		}
	}
	for len(classes) < len(s.Classes) {
		progress := false
		for _, cs := range s.Classes {
			if classes[cs.ID] != nil || classes[cs.Super] == nil {
				continue
			}
			c, err := r.NewClass(cs.Name, classes[cs.Super], cs.Slots...)
			if err != nil {
				return nil, nil, err
			}
			c.id = cs.ID
			classes[cs.ID] = c
			progress = true
		}
		if !progress {
			return nil, nil, fmt.Errorf("%w: missing or cyclic superclass", ErrDefinition)
		}
	}
	objects := make(map[ID]*Object)
	for _, os := range s.Objects {
		c := classes[os.Class]
		if os.ID == 0 || os.ID > s.HighWater || used[os.ID] || c == nil {
			return nil, nil, fmt.Errorf("invalid or duplicate object identity %d, class %d (high-water %d)", os.ID, os.Class, s.HighWater)
		}
		used[os.ID] = true
		objects[os.ID] = &Object{runtime: r, id: os.ID, class: c, slots: make(map[string]*Object)}
	}
	for _, singleton := range []*Object{r.nilObject, r.trueObject, r.falseObject} {
		o := objects[singleton.id]
		if o == nil || o.class != singleton.class {
			return nil, nil, fmt.Errorf("%w: missing singleton", ErrDefinition)
		}
	}
	r.nilObject = objects[r.nilObject.id]
	r.trueObject = objects[r.trueObject.id]
	r.falseObject = objects[r.falseObject.id]
	for _, os := range s.Objects {
		o := objects[os.ID]
		layout := make(map[string]bool)
		for c := o.class; c != nil; c = c.superclass {
			for name := range c.slots {
				layout[name] = true
			}
		}
		if len(os.Slots) != len(layout) {
			return nil, nil, fmt.Errorf("object %d slot layout differs from class %s", os.ID, o.class.name)
		}
		for name, id := range os.Slots {
			if !layout[name] || objects[id] == nil {
				return nil, nil, fmt.Errorf("%w: invalid slot reference on %d", ErrDefinition, os.ID)
			}
			o.slots[name] = objects[id]
		}
		// Only the payload fields used by this class may be nonzero.
		clean := os
		clean.Slots = nil
		clean.ID = 0
		clean.Class = 0
		switch o.class.name {
		case "UndefinedObject":
			if o != r.nilObject {
				return nil, nil, fmt.Errorf("extra nil singleton at identity %d", os.ID)
			}
		case "Boolean":
			if o != r.trueObject && o != r.falseObject || os.Boolean != (o == r.trueObject) {
				return nil, nil, fmt.Errorf("invalid Boolean singleton at identity %d", os.ID)
			}
			o.payload = os.Boolean
			clean.Boolean = false
		case "Integer":
			o.payload = os.Integer
			clean.Integer = 0
		case "String":
			o.payload = os.Text
			clean.Text = ""
		case "Dictionary":
			o.payload = make(dictionary)
			clean.Entries = nil
		case "Set":
			o.payload = make(set)
			clean.Elements = nil
		case "OrderedCollection":
			o.payload = &orderedCollection{}
			clean.Elements = nil
		}
		if !reflect.DeepEqual(clean, ObjectState{}) {
			return nil, nil, fmt.Errorf("%w: unexpected payload on %d", ErrDefinition, os.ID)
		}
	}
	// Populate collections after primitive payloads exist so equality keys are final.
	for _, os := range s.Objects {
		o := objects[os.ID]
		for _, e := range os.Entries {
			k, v := objects[e.Key], objects[e.Value]
			if k == nil || v == nil {
				return nil, nil, fmt.Errorf("%w: dangling dictionary reference", ErrDefinition)
			}
			d := o.payload.(dictionary)
			if _, ok := d[key(k)]; ok {
				return nil, nil, fmt.Errorf("%w: duplicate dictionary key", ErrDefinition)
			}
			d[key(k)] = dictionaryEntry{k, v}
		}
		for _, id := range os.Elements {
			v := objects[id]
			if v == nil {
				return nil, nil, fmt.Errorf("%w: dangling collection reference", ErrDefinition)
			}
			switch values := o.payload.(type) {
			case set:
				if _, ok := values[key(v)]; ok {
					return nil, nil, fmt.Errorf("%w: duplicate set element", ErrDefinition)
				}
				values[key(v)] = v
			case *orderedCollection:
				values.elements = append(values.elements, v)
			}
		}
	}
	roots := make(map[string]*Object)
	for name, id := range s.Roots {
		if name == "" || strings.TrimSpace(name) != name || objects[id] == nil {
			return nil, nil, fmt.Errorf("%w: invalid root %q", ErrDefinition, name)
		}
		roots[name] = objects[id]
	}
	// Reject orphan records: only reachable objects and mandatory singletons are valid.
	seen := make(map[ID]bool)
	queue := []*Object{r.nilObject, r.trueObject, r.falseObject}
	for _, o := range roots {
		queue = append(queue, o)
	}
	for len(queue) > 0 {
		o := queue[0]
		queue = queue[1:]
		if seen[o.id] {
			continue
		}
		seen[o.id] = true
		for _, v := range o.slots {
			queue = append(queue, v)
		}
		switch v := o.payload.(type) {
		case dictionary:
			for _, e := range v {
				queue = append(queue, e.key, e.value)
			}
		case set:
			for _, e := range v {
				queue = append(queue, e)
			}
		case *orderedCollection:
			queue = append(queue, v.elements...)
		}
	}
	if len(seen) != len(objects) {
		return nil, nil, fmt.Errorf("%w: unreachable object record", ErrDefinition)
	}
	r.scope = s.Scope
	r.next = s.HighWater
	// Resolve host code only after structural validation has succeeded.
	for id, cs := range definitions {
		selectors := make(map[string]bool)
		for _, ms := range cs.Methods {
			if selectors[ms.Selector] {
				return nil, nil, fmt.Errorf("duplicate method selector %q in class %s", ms.Selector, cs.Name)
			}
			selectors[ms.Selector] = true
			adapter, ok := registry[ms.Binding]
			if !ok || adapter.Arity != ms.Arity {
				return nil, nil, fmt.Errorf("%w: unresolved binding %q version %d (arity %d)", ErrDefinition, ms.Binding.Name, ms.Binding.Version, ms.Arity)
			}
			if err := r.DefineBoundMethod(classes[id], ms.Selector, ms.Binding, registry); err != nil {
				return nil, nil, err
			}
		}
	}
	return r, roots, nil
}
