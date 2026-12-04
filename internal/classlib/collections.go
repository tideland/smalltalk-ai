package classlib

import (
	"context"
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// installCollectionProtocols registers transformations and Integer interval constructors.
//
// Implements: J-08@1/AC-02, J-11@5/AC-17.
func installCollectionProtocols(r *object.Runtime) {
	r.InstallLibraryMethod("Collection", "collect:", 1, func(a *object.Activation) (*object.Object, error) {
		return transformCollection(r, a, false)
	})
	r.InstallLibraryMethod("Collection", "select:", 1, func(a *object.Activation) (*object.Object, error) {
		return transformCollection(r, a, true)
	})
	r.InstallLibraryMethod("Integer", "to:", 1, func(a *object.Activation) (*object.Object, error) {
		return intervalFrom(r, a, 1)
	})
	r.InstallLibraryMethod("Integer", "to:by:", 2, func(a *object.Activation) (*object.Object, error) {
		argument, _ := a.Argument(1)
		step, ok := argument.Integer()
		if !ok {
			return nil, fmt.Errorf("%w: Interval step must be an Integer", object.ErrType)
		}
		return intervalFrom(r, a, step)
	})
}

// intervalFrom constructs an interval from an Integer receiver and an Integer endpoint.
//
// Implements: J-08@1/AC-02.
func intervalFrom(r *object.Runtime, a *object.Activation, step int64) (*object.Object, error) {
	start, _ := a.Self().Integer()
	argument, _ := a.Argument(0)
	stop, ok := argument.Integer()
	if !ok {
		return nil, fmt.Errorf("%w: Interval endpoint must be an Integer", object.ErrType)
	}
	return r.Interval(start, stop, step)
}

// transformCollection builds a sequence by mapping or filtering through the receiver's do: protocol.
//
// Implements: J-08@1/AC-02.
func transformCollection(r *object.Runtime, a *object.Activation, filter bool) (*object.Object, error) {
	block, _ := a.Argument(0)
	if err := r.ValidateBlock(block, 1); err != nil {
		return nil, err
	}
	result := r.OrderedCollection()
	visitor, err := r.NewBlock(1, func(ctx context.Context, args []*object.Object) (*object.Object, error) {
		value, err := r.SendContext(ctx, block, "value:", args[0])
		if err != nil {
			return nil, err
		}
		if filter {
			keep, ok := value.Boolean()
			if !ok {
				return nil, fmt.Errorf("%w: select: requires a Boolean block result", object.ErrType)
			}
			if !keep {
				return r.Nil(), nil
			}
			value = args[0]
		}
		_, err = r.SendContext(ctx, result, "add:", value)
		return r.Nil(), err
	})
	if err != nil {
		return nil, err
	}
	if _, err := r.SendContext(a.Context(), a.Self(), "do:", visitor); err != nil {
		return nil, err
	}
	return result, nil
}
