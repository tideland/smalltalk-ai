package smalltalk

import (
	"errors"
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// site resolves the active expression lazily so ordinary evaluation need not scan source.
//
// Implements: J-20@1/AC-04, J-20@1/AC-10.
func (f *frame) site() diagnostics.Site {
	d := diagnostic(f.source, f.document, f.revision, f.pos, "")
	return diagnostics.Site{Class: f.owner, Document: f.document, Revision: f.revision, Line: d.Line, Column: d.Column, Selector: f.selector, Block: f.parent != nil}
}

// enter records dynamic callers independently from retained lexical bindings.
//
// Implements: J-20@1/AC-04, J-20@1/AC-07, J-20@1/AC-10.
func (f *frame) enter() func() {
	b := f.budget
	b.active = append(b.active, f)
	restore := diagnostics.SetSite(f.ctx, f.site)
	return func() {
		restore()
		b.active[len(b.active)-1] = nil
		b.active = b.active[:len(b.active)-1]
	}
}

// bindings walks lexical scopes from nearest to outermost and labels shadowed declarations.
//
// Implements: J-20@1/AC-07, J-20@1/AC-08.
func (f *frame) bindings(yield func(string, *object.Object) bool) {
	if f.activation != nil {
		if !yield("self", f.activation.Self()) {
			return
		}
		for name, v := range f.activation.Variables() {
			if !yield(name, v) {
				return
			}
		}
	}
	level := 0
	for scope := f; scope != nil; scope = scope.parent {
		prefix := ""
		if level > 0 {
			prefix = fmt.Sprintf("capture %d ", level)
		}
		for name, v := range scope.args {
			if !yield(prefix+"argument "+name, v) {
				return
			}
		}
		for name, v := range scope.locals {
			if !yield(prefix+"temporary "+name, v) {
				return
			}
		}
		level++
	}
}

// captureFailure detaches the innermost source and bindings before any frame unwinds.
//
// Implements: J-20@1/AC-04, J-20@1/AC-07, J-20@1/AC-08.
func (f *frame) captureFailure(err error) {
	if !diagnostics.Enabled(f.ctx) {
		return
	}
	var frames []diagnostics.Frame
	active := f.budget.active
	for i := len(active) - 1; i >= 0; i-- {
		if len(frames) == 24 {
			diagnostics.Truncated(f.ctx)
			break
		}
		caller := active[i]
		bindings := []object.PreviewEntry{}
		inspection := object.NewInspection()
		for name, v := range caller.bindings {
			if len(bindings) >= 48 {
				bindings = append(bindings, object.PreviewEntry{Name: "More bindings", Value: &object.PreviewNode{Truncated: true}})
				break
			}
			bindings = append(bindings, object.PreviewEntry{Name: name, Value: inspection.Inspect(v)})
		}
		frames = append(frames, diagnostics.Frame{Site: caller.site(), Source: caller.source, Bindings: bindings})
	}
	diagnostics.Failure(f.ctx, err, frames)
}

// inspectMessage evaluates each operand once and returns the original value regardless of capture.
//
// Implements: J-20@1/AC-09.
func (f *frame) inspectMessage(e expr, depth int) (*object.Object, error) {
	value, err := f.eval(e.args[1], depth+1)
	if err != nil {
		return nil, err
	}
	label := ""
	if e.text == "inspect:named:" {
		name, err := f.eval(e.args[2], depth+1)
		if err != nil {
			return nil, err
		}
		if name.Class().Name() != "String" {
			return nil, errors.New("Diagnostics inspect:named: requires a String label")
		}
		label, _ = name.Text()
	}
	if diagnostics.CanInspect(f.ctx) {
		diagnostics.Inspect(f.ctx, label, object.NewInspection().Inspect(value))
	}
	return value, nil
}
