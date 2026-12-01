package object

import (
	"context"
	"fmt"
	"math"
	"slices"
)

const maxArraySize = 100000

// interval stores an inclusive arithmetic progression without materializing its elements.
//
// Implements: J-08@1/AC-02, J-08@1/AC-04.
type interval struct {
	start, stop, step int64
	size              int64
}

// installCollectionClasses extends the kernel hierarchy after legacy identities are allocated.
//
// Implements: J-08@1/AC-02, J-08@1/AC-03, J-08@1/AC-04.
func (r *Runtime) installCollectionClasses(root *Class) {
	collection := r.newClass("Collection", root, false)
	sequence := r.newClass("SequenceableCollection", collection, false)
	collection.abstract, sequence.abstract = true, true
	r.classes["Dictionary"].superclass = collection
	r.classes["Set"].superclass = collection
	ordered := r.classes["OrderedCollection"]
	ordered.superclass, ordered.sealed = sequence, false
	r.newClass("Array", sequence, true)
	r.newClass("Interval", sequence, true)
}

// BuiltinClasses returns the named kernel classes in name order.
//
// Implements: J-08@1/AC-01.
func (r *Runtime) BuiltinClasses() []*Class {
	var classes []*Class
	for _, c := range r.classes {
		if c.builtin {
			classes = append(classes, c)
		}
	}
	slices.SortFunc(classes, func(a, b *Class) int {
		if a.name < b.name {
			return -1
		}
		if a.name > b.name {
			return 1
		}
		return 0
	})
	return classes
}

// CanSubclass reports whether the runtime permits a project subclass.
//
// Implements: J-08@1/AC-01.
func (c *Class) CanSubclass() bool { return !c.sealed }

// Array creates a fixed-size sequence initialized with nil references.
//
// Implements: J-08@1/AC-02.
func (r *Runtime) Array(size int64) (*Object, error) {
	if size < 0 || size > maxArraySize {
		return nil, fmt.Errorf("%w: Array size must be between 0 and %d", ErrIndex, maxArraySize)
	}
	elements := make([]*Object, int(size))
	for i := range elements {
		elements[i] = r.Nil()
	}
	return r.newObject(r.classes["Array"], &orderedCollection{elements: elements}), nil
}

// makeInterval computes an exact bounded cardinality for the requested progression.
//
// Implements: J-08@1/AC-02, J-08@1/AC-04.
func makeInterval(start, stop, step int64) (interval, error) {
	in := interval{start: start, stop: stop, step: step}
	if step == 0 {
		return in, fmt.Errorf("%w: Interval step must be nonzero", ErrDefinition)
	}
	if step > 0 && start <= stop {
		count := (uint64(stop) - uint64(start)) / uint64(step)
		if count >= math.MaxInt64 {
			return in, fmt.Errorf("%w: Interval size exceeds Integer range", ErrDefinition)
		}
		in.size = int64(count + 1)
	}
	if step < 0 && start >= stop {
		count := (uint64(start) - uint64(stop)) / (0 - uint64(step))
		if count >= math.MaxInt64 {
			return in, fmt.Errorf("%w: Interval size exceeds Integer range", ErrDefinition)
		}
		in.size = int64(count + 1)
	}
	return in, nil
}

// Interval creates a lazy sequence using inclusive endpoints and a nonzero step.
//
// Implements: J-08@1/AC-02.
func (r *Runtime) Interval(start, stop, step int64) (*Object, error) {
	value, err := makeInterval(start, stop, step)
	if err != nil {
		return nil, err
	}
	return r.newObject(r.classes["Interval"], value), nil
}

// installSequenceProtocols installs common transformations and lazy interval operations.
//
// Implements: J-08@1/AC-02.
func (r *Runtime) installSequenceProtocols() {
	collection := r.classes["Collection"]
	r.addNative(collection, "collect:", 1, func(a *Activation) (*Object, error) {
		return r.transformCollection(a, false)
	})
	r.addNative(collection, "select:", 1, func(a *Activation) (*Object, error) {
		return r.transformCollection(a, true)
	})
	integer := r.classes["Integer"]
	r.addNative(integer, "to:", 1, func(a *Activation) (*Object, error) {
		return r.intervalFrom(a, 1)
	})
	r.addNative(integer, "to:by:", 2, func(a *Activation) (*Object, error) {
		step, ok := a.args[1].Integer()
		if !ok {
			return nil, fmt.Errorf("%w: Interval step must be an Integer", ErrType)
		}
		return r.intervalFrom(a, step)
	})
	in := r.classes["Interval"]
	r.addNative(in, "size", 0, func(a *Activation) (*Object, error) {
		return r.Integer(a.receiver.payload.(interval).size), nil
	})
	r.addNative(in, "at:", 1, func(a *Activation) (*Object, error) {
		value := a.receiver.payload.(interval)
		index, ok := a.args[0].Integer()
		if !ok {
			return nil, fmt.Errorf("%w: index must be an Integer", ErrType)
		}
		if index < 1 || index > value.size {
			return nil, ErrIndex
		}
		return r.Integer(value.start + (index-1)*value.step), nil
	})
	r.addNative(in, "do:", 1, r.intervalDo)
}

// intervalFrom constructs an interval from an Integer receiver and an Integer endpoint.
//
// Implements: J-08@1/AC-02.
func (r *Runtime) intervalFrom(a *Activation, step int64) (*Object, error) {
	start, _ := a.receiver.Integer()
	stop, ok := a.args[0].Integer()
	if !ok {
		return nil, fmt.Errorf("%w: Interval endpoint must be an Integer", ErrType)
	}
	return r.Interval(start, stop, step)
}

// intervalDo generates each element and invokes the block with the caller's context.
//
// Implements: J-08@1/AC-02.
func (r *Runtime) intervalDo(a *Activation) (*Object, error) {
	block := a.args[0]
	if _, err := checkBlock(block, 1); err != nil {
		return nil, err
	}
	value := a.receiver.payload.(interval)
	ctx := a.Context()
	for i := int64(0); i < value.size; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, err := r.SendContext(ctx, block, "value:", r.Integer(value.start+i*value.step)); err != nil {
			return nil, err
		}
	}
	return a.receiver, ctx.Err()
}

// transformCollection builds a sequence by mapping or filtering through the receiver's do: protocol.
//
// Implements: J-08@1/AC-02.
func (r *Runtime) transformCollection(a *Activation, filter bool) (*Object, error) {
	block := a.args[0]
	if _, err := checkBlock(block, 1); err != nil {
		return nil, err
	}
	result := r.OrderedCollection()
	values := result.payload.(*orderedCollection)
	visitor, err := r.NewBlock(1, func(ctx context.Context, args []*Object) (*Object, error) {
		value, err := r.SendContext(ctx, block, "value:", args[0])
		if err != nil {
			return nil, err
		}
		if filter {
			keep, ok := value.Boolean()
			if !ok {
				return nil, fmt.Errorf("%w: select: requires a Boolean block result", ErrType)
			}
			if !keep {
				return r.Nil(), nil
			}
			value = args[0]
		}
		values.elements = append(values.elements, value)
		return r.Nil(), nil
	})
	if err != nil {
		return nil, err
	}
	if _, err := r.SendContext(a.Context(), a.receiver, "do:", visitor); err != nil {
		return nil, err
	}
	return result, nil
}
