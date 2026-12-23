package object

import (
	"context"
	"fmt"
	"iter"
)

// BlockBody evaluates a transient block with the invoking context and checked arguments.
//
// Implements: J-07@1/AC-02, J-07@1/AC-05.
type BlockBody func(context.Context, []*Object) (*Object, error)

// blockClosure holds the invocation contract for one transient object.
//
// Implements: J-07@1/AC-02, J-07@1/AC-06, J-20@1/AC-08.
type blockClosure struct {
	captures iter.Seq2[string, *Object]
	arity    int
	body     BlockBody
}

var blockSelectors = [...]string{"value", "value:", "value:value:"}

// NewBlock creates a runtime-owned closure with an arity between zero and two.
//
// Implements: J-07@1/AC-02.
func (r *Runtime) NewBlock(arity int, body BlockBody) (*Object, error) {
	return r.NewLexicalBlock(arity, body, nil)
}

// NewLexicalBlock retains a read-only enumerator over the source block's lexical environment.
//
// Implements: J-20@1/AC-08.
func (r *Runtime) NewLexicalBlock(arity int, body BlockBody, captures iter.Seq2[string, *Object]) (*Object, error) {
	if arity < 0 || arity >= len(blockSelectors) || body == nil {
		return nil, fmt.Errorf("%w: invalid block definition", ErrDefinition)
	}
	return r.newObject(r.blockClass, blockClosure{arity: arity, body: body, captures: captures}), nil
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

// installBlocks registers value sends without allocating a persistent class identity.
//
// Implements: J-07@1/AC-02, J-07@1/AC-05, J-07@1/AC-06.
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
}

// ValidateBlock checks the ownership and arity of a native callback operand.
//
// Implements: J-07@1/AC-02, J-11@5/AC-17.
func (r *Runtime) ValidateBlock(value *Object, arity int) error {
	if err := r.checkObject(value); err != nil {
		return err
	}
	_, err := checkBlock(value, arity)
	return err
}
