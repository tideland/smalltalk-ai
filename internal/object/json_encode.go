package object

import (
	"encoding/json"
	"fmt"
	"math/big"
	"unicode/utf8"
)

const maxJSONOutput = 256 << 10

// EncodeJSON serializes supported values, accepting shared references but rejecting cycles.
//
// Implements: J-10@8/AC-22.
func (r *Runtime) EncodeJSON(value *Object) (*Object, error) {
	if err := r.checkObject(value); err != nil {
		return nil, err
	}
	if document, ok := value.payload.(jsonDocument); ok {
		value = document.root
	}
	remaining := maxJSONOutput
	data, err := r.jsonEncodingValue(value, map[*Object]bool{}, 0, &remaining)
	if err != nil {
		return nil, err
	}
	text, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	if len(text) > maxJSONOutput {
		return nil, fmt.Errorf("JSON output exceeds %d bytes", maxJSONOutput)
	}
	return r.String(string(text)), nil
}

// jsonEncodingValue builds a bounded tree of Go JSON values from runtime objects.
//
// Implements: J-10@8/AC-22, J-16@1/AC-06.
func (r *Runtime) jsonEncodingValue(value *Object, ancestors map[*Object]bool, depth int, remaining *int) (any, error) {
	if depth >= 64 || *remaining <= 0 {
		return nil, fmt.Errorf("JSON encoding exceeds the size or depth limit")
	}
	if ancestors[value] {
		return nil, fmt.Errorf("JSON encoding encountered a cycle")
	}
	*remaining--
	switch node := value.payload.(type) {
	case *big.Int:
		return json.Number(node.String()), nil
	case int64, float64, bool:
		return node, nil
	case string:
		*remaining -= len(node)
		if *remaining < 0 || !utf8.ValidString(node) {
			return nil, fmt.Errorf("JSON encoding requires UTF-8 Strings within the size limit")
		}
		return node, nil
	case dictionary:
		if len(node) > *remaining {
			return nil, fmt.Errorf("JSON encoding exceeds the size limit")
		}
		ancestors[value] = true
		defer delete(ancestors, value)
		entries := make(map[string]any, len(node))
		for _, entry := range node {
			key, ok := entry.key.Text()
			if !ok || !utf8.ValidString(key) {
				return nil, fmt.Errorf("JSON encoding requires UTF-8 String dictionary keys")
			}
			*remaining -= len(key)
			item, err := r.jsonEncodingValue(entry.value, ancestors, depth+1, remaining)
			if err != nil {
				return nil, err
			}
			entries[key] = item
		}
		return entries, nil
	case *orderedCollection:
		if len(node.elements) > *remaining {
			return nil, fmt.Errorf("JSON encoding exceeds the size limit")
		}
		ancestors[value] = true
		defer delete(ancestors, value)
		items := make([]any, len(node.elements))
		for i, item := range node.elements {
			child, err := r.jsonEncodingValue(item, ancestors, depth+1, remaining)
			if err != nil {
				return nil, err
			}
			items[i] = child
		}
		return items, nil
	}
	if value == r.Nil() {
		return nil, nil
	}
	return nil, fmt.Errorf("JSON encoding does not support %s", value.Class().Name())
}
