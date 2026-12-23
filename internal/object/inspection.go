package object

import (
	"fmt"
	"iter"
	"math/big"
	"strings"
	"unicode/utf8"
)

// Inspection copies bounded object graphs with identities local to one observation.
// Discard the traversal after collecting the detached PreviewNodes.
//
// Implements: J-20@1/AC-07, J-20@1/AC-08.
type Inspection struct {
	seen             map[*Object]ID
	active           map[*Object]bool
	remaining, bytes int
}

// NewInspection allocates a traversal shared by the bindings of one frame or observation.
//
// Implements: J-20@1/AC-07, J-20@1/AC-08.
func NewInspection() *Inspection {
	return &Inspection{seen: map[*Object]ID{}, active: map[*Object]bool{}, remaining: 256, bytes: 32768}
}

// Inspect copies a value without sending messages or dereferencing host capabilities.
//
// Implements: J-20@1/AC-08.
func (s *Inspection) Inspect(o *Object) *PreviewNode { return s.visit(o, 0) }

// text copies a bounded UTF-8 prefix and marks omissions on the enclosing node.
//
// Implements: J-20@1/AC-08.
func (s *Inspection) text(n *PreviewNode, text string) string {
	size := min(4096, s.bytes, len(text))
	if size < len(text) {
		n.Truncated = true
		for size > 0 && !utf8.RuneStart(text[size]) {
			size--
		}
	}
	s.bytes -= size
	return strings.Clone(text[:size])
}

// visit expands only known runtime payloads, with independent path and traversal limits.
//
// Implements: J-20@1/AC-07, J-20@1/AC-08.
func (s *Inspection) visit(o *Object, depth int) *PreviewNode {
	if o == nil {
		return &PreviewNode{Value: "unavailable"}
	}
	n := &PreviewNode{ID: s.seen[o]}
	n.Class = s.text(n, o.class.name)
	if s.remaining == 0 {
		n.Truncated = true
		return n
	}
	s.remaining--
	if depth >= 7 {
		n.Truncated = true
		return n
	}
	if n.ID != 0 {
		n.Reference = true
		n.Value = fmt.Sprintf("shared → #%d", n.ID)
		if s.active[o] {
			n.Value = fmt.Sprintf("cycle → #%d", n.ID)
		}
		return n
	}
	n.ID = ID(len(s.seen) + 1)
	s.seen[o] = n.ID
	s.active[o] = true
	defer delete(s.active, o)
	room := func() bool {
		if len(n.Children) >= 32 || s.remaining == 0 {
			n.Truncated = true
			return false
		}
		return true
	}
	add := func(name string, v *Object) bool {
		if !room() {
			return false
		}
		n.Children = append(n.Children, PreviewEntry{Name: s.text(n, name), Value: s.visit(v, depth+1)})
		return true
	}
	field := func(name, text string) bool {
		if !room() {
			return false
		}
		s.remaining--
		item := &PreviewNode{Class: "String"}
		item.Value = s.text(item, text)
		n.Children = append(n.Children, PreviewEntry{Name: name, Value: item})
		return true
	}
	for c := o.class; c != nil; c = c.superclass {
		for name := range c.slots {
			if !add(name, o.slotValue(name)) {
				return n
			}
		}
	}
	switch v := o.payload.(type) {
	case nil:
		if o == o.runtime.Nil() {
			n.Value = "nil"
		}
	case temporal:
		n.Value = string(v)
	case int64, bool:
		n.Value = fmt.Sprint(v)
	case float64:
		n.Value = floatText(v)
	case *big.Int:
		if v.BitLen() > 14000 {
			n.Truncated = true
			break
		}
		n.Value = s.text(n, v.String())
	case decimal:
		if v.coefficient.BitLen() > 14000 || v.scale > 4096 {
			n.Truncated = true
			break
		}
		n.Value = s.text(n, v.text())
	case *big.Rat:
		if v.Num().BitLen()+v.Denom().BitLen() > 14000 {
			n.Truncated = true
			break
		}
		n.Value = s.text(n, v.RatString())
	case string:
		n.Value = s.text(n, v)
	case documentText:
		n.Value = s.text(n, string(v))
	case interval:
		n.Value = fmt.Sprintf("%d to: %d by: %d", v.start, v.stop, v.step)
	case jsonDocument:
		add("document", v.root)
	case *orderedCollection:
		for i, item := range v.elements {
			if !add(fmt.Sprint(i+1), item) {
				break
			}
		}
	case set:
		for _, item := range v {
			if !add("member", item) {
				break
			}
		}
	case dictionary:
		for _, item := range v {
			if !room() {
				break
			}
			n.Children = append(n.Children, PreviewEntry{Name: "entry", Key: s.visit(item.key, depth+1), Value: s.visit(item.value, depth+1)})
		}
	case *uiControl:
		n.Value = s.text(n, v.Value)
		for i, row := range v.rows {
			for j, item := range row {
				if !add(fmt.Sprintf("row %d, %s", i+1, v.Items[j]), item) {
					return n
				}
			}
		}
	case *prompt:
		field("task", v.task)
		field("output", v.output)
		for _, b := range v.briefs {
			name := "brief (latest)"
			if b.Version > 0 {
				name = fmt.Sprintf("brief (revision %d)", b.Version)
			}
			if !field(name, b.Name) {
				return n
			}
			if b.Improvement != "" {
				field("improvement", b.Improvement)
			}
		}
		for _, input := range v.inputs {
			if !field("input", input) {
				return n
			}
		}
		for _, rule := range v.rules {
			if !field("rule", rule) {
				return n
			}
		}
	case blockClosure:
		n.Value = fmt.Sprintf("arity %d", v.arity)
		if v.captures != nil {
			v.captures(add)
		}
	default:
		n.Value = "unavailable"
	}
	return n
}

// Variables yields instance slots and lexical class bindings for immediate inspection.
//
// Implements: J-20@1/AC-07.
func (a *Activation) Variables() iter.Seq2[string, *Object] {
	return func(yield func(string, *Object) bool) {
		for c := a.owner; c != nil; c = c.superclass {
			for name := range c.slots {
				if !yield("instance "+name, a.receiver.slotValue(name)) {
					return
				}
			}
			for name, v := range c.shared {
				if !yield("class "+name, v) {
					return
				}
			}
		}
	}
}
