package object

import "fmt"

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
// Implements: J-02@1/AC-03, J-02@1/AC-04.
func key(o *Object) valueKey {
	k := valueKey{class: o.class}
	switch value := o.payload.(type) {
	case int64:
		k.integer = value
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
// Implements: J-02@1/AC-03, J-02@1/AC-04, J-02@1/AC-05.
func (r *Runtime) installCollections() {
	d := r.classes["Dictionary"]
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
