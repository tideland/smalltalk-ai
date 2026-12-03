package object

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// jsonDocument retains a private tree decoded by the source interpreter.
//
// Implements: J-10@8/AC-21.
type jsonDocument struct{ root *Object }

// NewJSONDocument takes ownership of a decoded JSON tree for the read-only protocol.
// The caller must not retain an editable reference to that tree.
//
// Implements: J-10@8/AC-21.
func (r *Runtime) NewJSONDocument(root *Object) *Object {
	return r.newObject(r.jsonClass, jsonDocument{root: root})
}

// installJSONDocument registers the transient JSON document protocol.
//
// Implements: J-10@8/AC-21, J-10@8/AC-22.
func (r *Runtime) installJSONDocument(root *Class) {
	c := &Class{runtime: r, name: "JSONDocument", superclass: root, methods: make(map[string]nativeMethod), sealed: true}
	r.jsonClass = c
	r.addNative(c, "asObject", 0, func(a *Activation) (*Object, error) {
		return r.copyJSONValue(a.receiver.payload.(jsonDocument).root), nil
	})
	r.addNative(c, "asJSONString", 0, func(a *Activation) (*Object, error) {
		return r.EncodeJSON(a.receiver)
	})
	r.addNative(c, "at:", 1, func(a *Activation) (*Object, error) {
		value, err := r.jsonAt(a)
		if err != nil || value == nil {
			return r.Nil(), err
		}
		return r.copyJSONValue(value), nil
	})
	r.addNative(c, "includesPath:", 1, func(a *Activation) (*Object, error) {
		value, err := r.jsonAt(a)
		return r.Boolean(value != nil), err
	})
	r.addNative(c, "jsonDocumentAt:", 1, func(a *Activation) (*Object, error) {
		value, err := r.jsonAt(a)
		if err != nil || value == nil {
			return r.Nil(), err
		}
		return r.NewJSONDocument(value), nil
	})
	r.addNative(c, "jsonAt:", 1, func(a *Activation) (*Object, error) {
		value, err := r.jsonAt(a)
		if err != nil || value == nil {
			return r.Nil(), err
		}
		return r.EncodeJSON(value)
	})
	r.addNative(c, "at:keysAndValuesDo:", 2, r.jsonKeysAndValuesDo)
}

var jsonPathEscapeTokens = strings.NewReplacer("~0", "", "~1", "")
var jsonPathUnescape = strings.NewReplacer("~1", "/", "~0", "~")

// jsonAt traverses dictionary keys and one-based sequence indexes according to node type.
//
// Implements: J-10@8/AC-21.
func (r *Runtime) jsonAt(a *Activation) (*Object, error) {
	path, ok := a.args[0].Text()
	if !ok {
		return nil, fmt.Errorf("%w: JSON path must be a String", ErrType)
	}
	value := a.receiver.payload.(jsonDocument).root
	if path == "" {
		return value, nil
	}
	path = strings.TrimPrefix(path, "/")
	for segment := range strings.SplitSeq(path, "/") {
		if strings.Contains(jsonPathEscapeTokens.Replace(segment), "~") {
			return nil, fmt.Errorf("%w: invalid JSON path escape", ErrDefinition)
		}
		segment = jsonPathUnescape.Replace(segment)
		if value == nil {
			continue
		}
		switch node := value.payload.(type) {
		case dictionary:
			value = node[valueKey{class: r.classes["String"], text: segment}].value
		case *orderedCollection:
			index, err := strconv.ParseUint(segment, 10, 64)
			if err != nil || index == 0 || index > uint64(len(node.elements)) {
				value = nil
			} else {
				value = node.elements[index-1]
			}
		default:
			value = nil
		}
	}
	return value, nil
}

// copyJSONValue detaches mutable containers while sharing immutable scalar values.
//
// Implements: J-10@8/AC-21.
func (r *Runtime) copyJSONValue(value *Object) *Object {
	switch node := value.payload.(type) {
	case dictionary:
		copy := r.Dictionary()
		for key, entry := range node {
			copy.payload.(dictionary)[key] = dictionaryEntry{key: entry.key, value: r.copyJSONValue(entry.value)}
		}
		return copy
	case *orderedCollection:
		copy := r.OrderedCollection()
		elements := make([]*Object, len(node.elements))
		for i, child := range node.elements {
			elements[i] = r.copyJSONValue(child)
		}
		copy.payload.(*orderedCollection).elements = elements
		return copy
	default:
		return value
	}
}

// jsonKeysAndValuesDo iterates a node using detached values and returns the document.
//
// Implements: J-10@8/AC-21.
func (r *Runtime) jsonKeysAndValuesDo(a *Activation) (*Object, error) {
	value, err := r.jsonAt(a)
	if err != nil || value == nil {
		return r.Nil(), err
	}
	block := a.args[1]
	if _, err := checkBlock(block, 2); err != nil {
		return nil, err
	}
	switch node := value.payload.(type) {
	case dictionary:
		keys := make([]string, 0, len(node))
		for k := range node {
			keys = append(keys, k.text)
		}
		slices.Sort(keys)
		for _, k := range keys {
			entry := node[valueKey{class: r.classes["String"], text: k}]
			if _, err := r.SendContext(a.Context(), block, "value:value:", entry.key, r.copyJSONValue(entry.value)); err != nil {
				return nil, err
			}
		}
	case *orderedCollection:
		for i, child := range node.elements {
			if _, err := r.SendContext(a.Context(), block, "value:value:", r.Integer(int64(i+1)), r.copyJSONValue(child)); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("%w: JSON iteration requires an object or array", ErrType)
	}
	return a.receiver, nil
}
