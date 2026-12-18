package smalltalk

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// writer allocates an empty memory stream in the current execution.
//
// Implements: J-17@1/AC-01.
func (f *frame) writer() *object.Object {
	if f.budget.streams == nil {
		f.budget.streams = make(map[*object.Object]*fileStream)
	}
	w := f.rt.NewFileCapability("WriteStream")
	f.budget.streams[w] = &fileStream{write: true}
	return w
}

// printString separates raw conversion from override-aware printable output.
//
// Implements: J-17@1/AC-02, J-17@1/AC-03, J-17@1/AC-06.
func (f *frame) printString(o *object.Object, raw bool) (*object.Object, error) {
	if o.Understands("printOn:") && (!raw || !o.Understands("asString")) {
		w := f.writer()
		defer delete(f.budget.streams, w)
		if err := f.printOn(o, w); err != nil {
			return nil, err
		}
		return f.streamMessage(w, f.budget.streams[w], "contents", nil)
	}
	if o.Understands("asString") {
		text, err := f.rt.SendContext(f.ctx, o, "asString")
		if err != nil {
			return nil, err
		}
		if t, ok := text.Text(); !ok || text.Class().Name() != "String" || len(t) > maxFileText {
			return nil, fmt.Errorf("asString must return bounded text")
		}
		return text, nil
	}
	if t, ok := o.Text(); ok {
		if !raw {
			switch o.Class().Name() {
			case "String":
				t = "'" + strings.ReplaceAll(t, "'", "''") + "'"
			case "Symbol":
				t = "#" + t
			case "Character":
				t = "$" + t
			}
		}
		if len(t) > maxFileText {
			return nil, fmt.Errorf("printing limit exceeded")
		}
		return f.rt.String(t), nil
	}
	if b, ok := o.Boolean(); ok {
		return f.rt.String(strconv.FormatBool(b)), nil
	}
	if o == f.rt.Nil() {
		return f.rt.String("nil"), nil
	}
	if i, ok := o.ExactInteger(); ok {
		return f.rt.String(i.String()), nil
	}
	return f.rt.String("a " + o.Class().Name()), nil
}

// printOn sends a project override or writes the scalar representation.
//
// Implements: J-17@1/AC-02, J-17@1/AC-06.
func (f *frame) printOn(o, w *object.Object) error {
	stream := f.budget.streams[w]
	if stream == nil || stream.closed || !stream.write {
		return fmt.Errorf("expected open writable stream")
	}
	if o.Understands("printOn:") {
		_, err := f.rt.SendContext(f.ctx, o, "printOn:", w)
		return err
	}
	text, err := f.printString(o, false)
	if err != nil {
		return err
	}
	_, err = f.streamMessage(w, stream, "nextPutAll:", []*object.Object{text})
	return err
}

// interpolate resolves literal fields without evaluating replacement text.
//
// Implements: J-17@1/AC-07.
func (f *frame) interpolate(pattern, values *object.Object) (*object.Object, error) {
	t, _ := pattern.Text()
	if len(t) > maxFileText {
		return nil, fmt.Errorf("format limit exceeded")
	}
	switch values.Class().Name() {
	case "Array", "OrderedCollection", "Dictionary":
	default:
		return nil, fmt.Errorf("format: requires an Array, OrderedCollection or Dictionary")
	}
	var b strings.Builder
	for len(t) > 0 {
		if b.Len() >= maxFileText {
			return nil, fmt.Errorf("format limit exceeded")
		}
		if t[0] != '{' && t[0] != '}' {
			b.WriteByte(t[0])
			t = t[1:]
			continue
		}
		if len(t) > 1 && t[0] == t[1] {
			b.WriteByte(t[0])
			t = t[2:]
			continue
		}
		end := strings.IndexByte(t, '}')
		if end < 2 || t[0] != '{' {
			return nil, fmt.Errorf("malformed format field")
		}
		key := t[1:end]
		t = t[end+1:]
		var v *object.Object
		if values.Class().Name() == "Dictionary" && identifier(key) {
			v = f.rt.DictionaryStringEntry(values, key)
		} else if n, err := strconv.ParseInt(key, 10, 32); err == nil && n > 0 && strconv.FormatInt(n, 10) == key && (values.Class().Name() == "Array" || values.Class().Name() == "OrderedCollection") {
			v, _ = f.rt.SendContext(f.ctx, values, "at:", f.rt.Integer(n))
		}
		if v == nil {
			return nil, fmt.Errorf("invalid or missing format field %q", key)
		}
		text, err := f.printString(v, true)
		if err != nil {
			return nil, err
		}
		part, ok := text.Text()
		if !ok || len(part)+b.Len() > maxFileText {
			return nil, fmt.Errorf("invalid or oversized replacement")
		}
		b.WriteString(part)
	}
	return f.rt.String(b.String()), nil
}
