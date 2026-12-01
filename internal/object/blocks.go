package object

import (
	"context"
	"fmt"
)

// BlockBody evaluates a transient block with the invoking context and checked arguments.
//
// Implements: J-07@1/AC-02, J-07@1/AC-05.
type BlockBody func(context.Context, []*Object) (*Object, error)

// blockClosure holds the invocation contract for one transient object.
//
// Implements: J-07@1/AC-02, J-07@1/AC-06.
type blockClosure struct {
	arity int
	body  BlockBody
}

var blockSelectors = [...]string{"value", "value:", "value:value:"}

// NewBlock creates a runtime-owned closure with an arity between zero and two.
//
// Implements: J-07@1/AC-02.
func (r *Runtime) NewBlock(arity int, body BlockBody) (*Object, error) {
	if arity < 0 || arity >= len(blockSelectors) || body == nil {
		return nil, fmt.Errorf("%w: invalid block definition", ErrDefinition)
	}
	return r.newObject(r.blockClass, blockClosure{arity: arity, body: body}), nil
}

// checkBlock validates a callback even when its branch or iteration is skipped.
//
// Implements: J-07@1/AC-02, J-07@1/AC-03, J-07@1/AC-04.
func checkBlock(value *Object, arity int) (blockClosure, error) {
	block, ok := value.payload.(blockClosure)
	if !ok {
		return blockClosure{}, fmt.Errorf("%w: expected a block, got %s", ErrDefinition, value.class.name)
	}
	if block.arity != arity {
		return blockClosure{}, fmt.Errorf("%w: block expects %d, got %d", ErrArity, block.arity, arity)
	}
	return block, nil
}

// installBlocks registers value sends and Boolean conditionals without allocating a persistent class identity.
//
// Implements: J-07@1/AC-02, J-07@1/AC-03, J-07@1/AC-05, J-07@1/AC-06.
func (r *Runtime) installBlocks(root *Class) {
	r.blockClass = &Class{runtime: r, name: "BlockClosure", superclass: root, methods: make(map[string]nativeMethod), sealed: true}
	for arity, selector := range blockSelectors {
		r.addNative(r.blockClass, selector, arity, func(a *Activation) (*Object, error) {
			block, err := checkBlock(a.receiver, arity)
			if err != nil {
				return nil, err
			}
			if err := a.Context().Err(); err != nil {
				return nil, err
			}
			return block.body(a.Context(), a.args)
		})
	}
	boolean := r.classes["Boolean"]
	r.addNative(boolean, "ifTrue:", 1, func(a *Activation) (*Object, error) {
		return r.conditional(a, a.receiver.payload.(bool))
	})
	r.addNative(boolean, "ifFalse:", 1, func(a *Activation) (*Object, error) {
		return r.conditional(a, !a.receiver.payload.(bool))
	})
	r.addNative(boolean, "ifTrue:ifFalse:", 2, func(a *Activation) (*Object, error) {
		return r.conditional(a, a.receiver.payload.(bool))
	})
}

// conditional invokes the selected branch after validating zero-argument block operands.
//
// Implements: J-07@1/AC-03.
func (r *Runtime) conditional(a *Activation, first bool) (*Object, error) {
	for _, branch := range a.args {
		if _, err := checkBlock(branch, 0); err != nil {
			return nil, err
		}
	}
	if first {
		return r.SendContext(a.Context(), a.args[0], "value")
	}
	if len(a.args) == 2 {
		return r.SendContext(a.Context(), a.args[1], "value")
	}
	return r.Nil(), nil
}
