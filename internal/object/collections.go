package object

import (
	"fmt"
	"math"
	"math/big"
)

// valueKey is the fixed kernel equality key for an object.
// Primitive values compare by class and value; all other objects compare by ID.
//
// Implements: J-02@1/AC-03, J-02@1/AC-04.
type valueKey struct {
	class   *Class
	id      ID
	integer int64
	text    string
	boolean bool
}

// key returns a stable key unaffected by changes to instance slots or collections.
//
// Implements: J-02@1/AC-03, J-02@1/AC-04, J-16@1, J-16@14/AC-48.
func key(o *Object) valueKey {
	k := valueKey{class: o.class}
	switch value := o.payload.(type) {
	case *big.Rat:
		k.text = value.RatString()
	case temporal:
		k.text = string(value)
	case float64:
		if math.Trunc(value) == value && !math.IsInf(value, 0) {
			n, _ := big.NewFloat(value).Int(nil)
			if n.IsInt64() {
				k.class = o.runtime.classes["Integer"]
				k.integer = n.Int64()
			} else {
				k.class = o.runtime.classes["LargeInteger"]
				k.text = n.String()
			}
		} else {
			if math.IsInf(value, 0) || math.IsNaN(value) {
				k.integer = int64(math.Float64bits(value))
			} else {
				k.class = o.runtime.classes["Fraction"]
				k.text = rational(o).RatString()
			}
		}
	case int64:
		k.integer = value
	case *big.Int:
		k.text = value.Text(10)
	case decimal:
		canonical := value.normalized()
		if canonical.scale == 0 {
			if canonical.coefficient.IsInt64() {
				k.class = o.runtime.classes["Integer"]
				k.integer = canonical.coefficient.Int64()
			} else {
				k.class = o.runtime.classes["LargeInteger"]
				k.text = canonical.coefficient.Text(10)
			}
		} else {
			k.class = o.runtime.classes["Fraction"]
			k.text = rational(o).RatString()
		}
	case string:
		k.text = value
	case bool:
		k.boolean = value
	default:
		k.id = o.id
	}
	return k
}

// equal compares validated objects using fixed primitive-value or object-identity rules.
//
// Implements: J-02@1/AC-03, J-02@1/AC-04.
func equal(left, right *Object) bool { return key(left) == key(right) }

// dictionaryEntry retains both objects so keys remain part of the object graph.
//
// Implements: J-02@1/AC-03.
type dictionaryEntry struct {
	key   *Object
	value *Object
}

// dictionary stores key-value entries indexed by immutable kernel equality keys.
//
// Implements: J-02@1/AC-03.
type dictionary map[valueKey]dictionaryEntry

// set stores one representative per kernel equality key.
//
// Implements: J-02@1/AC-04.
type set map[valueKey]*Object

// orderedCollection preserves insertion order and allows duplicate elements.
//
// Implements: J-02@1/AC-05.
type orderedCollection struct{ elements []*Object }

// DictionaryStringEntry looks up an owned dictionary entry without allocating a runtime key.
//
// Implements: J-10@1/AC-04.
func (r *Runtime) DictionaryStringEntry(o *Object, text string) *Object {
	if !r.Owns(o) {
		return nil
	}
	values, ok := o.payload.(dictionary)
	if !ok {
		return nil
	}
	return values[valueKey{class: r.classes["String"], text: text}].value
}

// Dictionary creates an empty mutable dictionary with fixed kernel key equality.
//
// Implements: J-02@1/AC-03.
func (r *Runtime) Dictionary() *Object {
	return r.newObject(r.classes["Dictionary"], make(dictionary))
}

// Set creates an empty mutable set with fixed kernel element equality.
//
// Implements: J-02@1/AC-04.
func (r *Runtime) Set() *Object { return r.newObject(r.classes["Set"], make(set)) }

// OrderedCollection creates an empty mutable sequence with one-based message indices.
//
// Implements: J-02@1/AC-05.
func (r *Runtime) OrderedCollection() *Object {
	return r.newObject(r.classes["OrderedCollection"], &orderedCollection{})
}

// installCollections installs the minimal dictionary, set, and sequence protocols.
// Equality ignores user-defined = methods so mutable keys remain findable.
//
// Implements: J-02@1/AC-03, J-02@1/AC-04, J-02@1/AC-05, J-07@1/AC-04.
func (r *Runtime) installCollections() {
	d := r.classes["Dictionary"]
	r.addNative(d, "keysAndValuesDo:", 1, r.keysAndValuesDo)
	r.addNative(d, "at:put:", 2, func(a *Activation) (*Object, error) {
		values := a.receiver.payload.(dictionary)
		k := key(a.args[0])
		entry, exists := values[k]
		if !exists {
			entry.key = a.args[0]
		}
		entry.value = a.args[1]
		values[k] = entry
		return a.args[1], nil
	})
	r.addNative(d, "at:", 1, func(a *Activation) (*Object, error) {
		entry, ok := a.receiver.payload.(dictionary)[key(a.args[0])]
		if !ok {
			return nil, ErrKey
		}
		return entry.value, nil
	})
	r.addNative(d, "includesKey:", 1, func(a *Activation) (*Object, error) {
		_, ok := a.receiver.payload.(dictionary)[key(a.args[0])]
		return r.Boolean(ok), nil
	})
	r.addNative(d, "size", 0, func(a *Activation) (*Object, error) {
		return r.Integer(int64(len(a.receiver.payload.(dictionary)))), nil
	})
	s := r.classes["Set"]
	r.addNative(s, "do:", 1, r.setDo)
	r.addNative(s, "add:", 1, func(a *Activation) (*Object, error) {
		values := a.receiver.payload.(set)
		k := key(a.args[0])
		if _, exists := values[k]; !exists {
			values[k] = a.args[0]
		}
		return a.args[0], nil
	})
	r.addNative(s, "includes:", 1, func(a *Activation) (*Object, error) {
		_, ok := a.receiver.payload.(set)[key(a.args[0])]
		return r.Boolean(ok), nil
	})
	r.addNative(s, "size", 0, func(a *Activation) (*Object, error) {
		return r.Integer(int64(len(a.receiver.payload.(set)))), nil
	})
	c := r.classes["OrderedCollection"]
	r.addNative(c, "do:", 1, r.collectionDo)
	r.addNative(c, "add:", 1, func(a *Activation) (*Object, error) {
		values := a.receiver.payload.(*orderedCollection)
		values.elements = append(values.elements, a.args[0])
		return a.args[0], nil
	})
	r.addNative(c, "at:", 1, func(a *Activation) (*Object, error) {
		values := a.receiver.payload.(*orderedCollection)
		index, err := collectionIndex(a.args[0], len(values.elements))
		if err != nil {
			return nil, err
		}
		return values.elements[index], nil
	})
	r.addNative(c, "at:put:", 2, func(a *Activation) (*Object, error) {
		values := a.receiver.payload.(*orderedCollection)
		index, err := collectionIndex(a.args[0], len(values.elements))
		if err != nil {
			return nil, err
		}
		values.elements[index] = a.args[1]
		return a.args[1], nil
	})
	r.addNative(c, "size", 0, func(a *Activation) (*Object, error) {
		return r.Integer(int64(len(a.receiver.payload.(*orderedCollection).elements))), nil
	})
	for _, selector := range []string{"do:", "at:", "at:put:", "size"} {
		r.classes["Array"].methods[selector] = c.methods[selector]
	}
	r.addNative(d, "do:", 1, r.dictionaryDo)
}

// collectionIndex checks a one-based integer index before converting it to Go's index.
//
// Implements: J-02@1/AC-05.
func collectionIndex(value *Object, length int) (int, error) {
	index, ok := value.Integer()
	if !ok {
		return 0, fmt.Errorf("%w: index must be an Integer", ErrType)
	}
	if index < 1 || index > int64(length) {
		return 0, fmt.Errorf("%w: %d for size %d", ErrIndex, index, length)
	}
	return int(index - 1), nil
}

// collectionDo visits a snapshot of the original elements in collection order.
//
// Implements: J-07@1/AC-04, J-07@1/AC-05.
func (r *Runtime) collectionDo(a *Activation) (*Object, error) {
	block := a.args[0]
	if _, err := checkBlock(block, 1); err != nil {
		return nil, err
	}
	ctx := a.Context()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	elements := append([]*Object(nil), a.receiver.payload.(*orderedCollection).elements...)
	return r.visitElements(a, elements)
}

// setDo visits each original Set member once in unspecified order.
//
// Implements: J-07@1/AC-04, J-07@1/AC-05.
func (r *Runtime) setDo(a *Activation) (*Object, error) {
	if _, err := checkBlock(a.args[0], 1); err != nil {
		return nil, err
	}
	ctx := a.Context()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	members := a.receiver.payload.(set)
	elements := make([]*Object, 0, len(members))
	for _, member := range members {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		elements = append(elements, member)
	}
	return r.visitElements(a, elements)
}

// visitElements sends each snapshotted element to the validated block and returns the receiver.
//
// Implements: J-07@1/AC-04, J-07@1/AC-05.
func (r *Runtime) visitElements(a *Activation, elements []*Object) (*Object, error) {
	ctx := a.Context()
	block := a.args[0]
	for _, element := range elements {
		if _, err := r.SendContext(ctx, block, "value:", element); err != nil {
			return nil, err
		}
	}
	return a.receiver, ctx.Err()
}

// dictionaryDo visits the initial Dictionary values, one per entry, in unspecified order.
//
// Implements: J-08@1/AC-02.
func (r *Runtime) dictionaryDo(a *Activation) (*Object, error) {
	if _, err := checkBlock(a.args[0], 1); err != nil {
		return nil, err
	}
	ctx := a.Context()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d := a.receiver.payload.(dictionary)
	values := make([]*Object, 0, len(d))
	for _, entry := range d {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		values = append(values, entry.value)
	}
	return r.visitElements(a, values)
}

// keysAndValuesDo visits a snapshot of dictionary pairs in unspecified order.
//
// Implements: J-07@1/AC-04, J-07@1/AC-05.
func (r *Runtime) keysAndValuesDo(a *Activation) (*Object, error) {
	block := a.args[0]
	if _, err := checkBlock(block, 2); err != nil {
		return nil, err
	}
	ctx := a.Context()
	values := a.receiver.payload.(dictionary)
	entries := make([]dictionaryEntry, 0, len(values))
	for _, entry := range values {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	for _, entry := range entries {
		if _, err := r.SendContext(ctx, block, "value:value:", entry.key, entry.value); err != nil {
			return nil, err
		}
	}
	return a.receiver, ctx.Err()
}
