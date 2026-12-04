package smalltalk

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestBlockValues verifies invocation, lexical capture and shadowing, and lazy branch selection.
//
// Verifies: J-07@1/AC-01, J-07@1/AC-02, J-07@1/AC-03.
func TestBlockValues(t *testing.T) {
	rt := classlib.NewRuntime()
	for source, want := range map[string]*object.Object{
		"[] value":             rt.Nil(),
		"[:x | x] value: true": rt.Boolean(true),
		"[:x :y | x = y] value: true value: false":         rt.Boolean(false),
		"([:x | [x]] value: true) value":                   rt.Boolean(true),
		"| x | x := true. [x := false] value. x":           rt.Boolean(false),
		"| x | x := true. [:x | x] value: false. x":        rt.Boolean(true),
		"| x | x := false. [| x | x] value":                rt.Nil(),
		"| x b | b := [x]. x := true. b value":             rt.Boolean(true),
		"true ifTrue: [true] ifFalse: [missingVariable]":   rt.Boolean(true),
		"false ifTrue: [missingVariable] ifFalse: [false]": rt.Boolean(false),
		"false ifTrue: [missingVariable]":                  rt.Nil(),
		"true ifFalse: [missingVariable]":                  rt.Nil(),
		"false ifFalse: [true]":                            rt.Boolean(true),
		"('|]' = (['|]'] value))":                          rt.Boolean(true),
	} {
		got, err := Execute(context.Background(), rt, source, "block-values@1")
		if err != nil || got != want {
			t.Errorf("%s: got %v, want %v, error %v", source, got, want, err)
		}
	}
}

// TestBlockDiagnostics verifies malformed declarations, non-local returns and located invocation errors.
//
// Verifies: J-07@1/AC-01, J-07@1/AC-02, J-07@1/AC-03, J-07@1/AC-05.
func TestBlockDiagnostics(t *testing.T) {
	rt := classlib.NewRuntime()
	for source, want := range map[string]string{
		"[:x x]":                 "expected |",
		"[:x :x | x]":            "invalid block argument",
		"[:x :y :z | x]":         "invalid block argument",
		"[:x | | x | x]":         "duplicate block declaration",
		"[\n ^ 1]":               "non-local returns",
		"[:x | x := 1] value: 0": "cannot assign to x",
		"[:x | x] value":         "block expects 1, got 0",
		"[] value: 1":            "block expects 0, got 1",
		"true ifTrue: 1":         "expected a block",
		"true ifFalse: [:x | x]": "block expects 1, got 0",
		"[\n    unknown] value":  "unknown variable",
	} {
		_, err := Execute(context.Background(), rt, source, "diagnostics@2")
		var d *Diagnostic
		if !errors.As(err, &d) || d.Document != "workspace" || d.Revision != "diagnostics@2" || !strings.Contains(d.Message, want) {
			t.Errorf("%q: got %v, want located %q", source, err, want)
		} else if strings.Contains(source, "\n") && d.Line != 2 {
			t.Errorf("%q: got line %d, want 2", source, d.Line)
		}
	}
}

// TestIterationSnapshot verifies receiver results and mutation visibility on later traversals.
//
// Verifies: J-07@1/AC-02, J-07@1/AC-04.
func TestIterationSnapshot(t *testing.T) {
	for name, source := range map[string]string{
		"ordered": `| original copy result |
original := OrderedCollection new.
original add: 1.
original add: 2.
copy := OrderedCollection new.
result := original do: [:value |
    copy add: value.
    original at: 2 put: 9.
    original add: 8
].
(result = original) ifTrue: [
    ((copy at: 1) = 1) ifTrue: [
        ((copy at: 2) = 2) ifTrue: [(copy size) = 2]
    ]
]`,
		"set": `| members visited result |
members := Set new.
members add: 'first'.
members add: 'first'.
members add: 'second'.
visited := OrderedCollection new.
result := members do: [:member |
    visited add: member.
    members add: 'third'
].
(result = members) ifTrue: [
    ((visited size) = 2) ifTrue: [
        ((visited at: 1) = (visited at: 2)) ifFalse: [
            (members size) = 3
        ]
    ]
]`,
		"dictionary": `| original copy result |
original := Dictionary new.
original at: 'first' put: 1.
original at: 'second' put: 2.
copy := Dictionary new.
result := original keysAndValuesDo: [:key :value |
    copy at: key put: value.
    original at: 'first' put: 9.
    original at: 'second' put: 9.
    original at: 'third' put: 3
].
(result = original) ifTrue: [
    ((copy at: 'first') = 1) ifTrue: [
        ((copy at: 'second') = 2) ifTrue: [(copy size) = 2]
    ]
]`,
	} {
		t.Run(name, func(t *testing.T) {
			rt := classlib.NewRuntime()
			got, err := Execute(context.Background(), rt, source, "iteration@1")
			if err != nil || got != rt.Boolean(true) {
				t.Fatalf("iteration result=%v, error=%v", got, err)
			}
		})
	}
}

// TestBlockExecutionLimits verifies bounded recursive calls and empty iteration callbacks.
//
// Verifies: J-07@1/AC-05.
func TestBlockExecutionLimits(t *testing.T) {
	rt := classlib.NewRuntime()
	for source, want := range map[string]string{
		"| recur | recur := [recur value]. recur value": "source call depth exceeded",
		"| items | items := OrderedCollection new.\n" + strings.Repeat("items add: nil.\n", 400) +
			"items do: [:outer | items do: [:inner | ]]": "step budget exhausted",
	} {
		_, err := Execute(context.Background(), rt, source, "limits@1")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q, got %v", want, err)
		}
	}
}

// TestBlockIterationCancellation cancels a source run from inside its first callback.
//
// Verifies: J-07@1/AC-05.
func TestBlockIterationCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rt := classlib.NewRuntime()
	root, _ := rt.Class("Object")
	class, err := rt.NewClass("CancelRun", root)
	if err != nil {
		t.Fatal(err)
	}
	err = rt.DefineMethod(class, "stop", 0, func(a *object.Activation) (*object.Object, error) {
		cancel()
		return a.Self(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	source := "| items | items := OrderedCollection new. items add: nil. items add: nil. items do: [:each | CancelRun new stop]"
	_, err = Execute(ctx, rt, source, "cancel@1")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
