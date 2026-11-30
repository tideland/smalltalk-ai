package object_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// defineClass creates a test class and fails immediately on a definition error.
//
// Implements: J-02@1.
func defineClass(t *testing.T, r *object.Runtime, name string, parent *object.Class, slots ...string) *object.Class {
	t.Helper()
	c, err := r.NewClass(name, parent, slots...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// defineMethod installs a native test method and fails on a definition error.
//
// Implements: J-02@1.
func defineMethod(t *testing.T, r *object.Runtime, c *object.Class, selector string, arity int, method object.NativeMethod) {
	t.Helper()
	if err := r.DefineMethod(c, selector, arity, method); err != nil {
		t.Fatal(err)
	}
}

// newInstance creates a test instance and fails immediately on an allocation error.
//
// Implements: J-02@1.
func newInstance(t *testing.T, r *object.Runtime, c *object.Class) *object.Object {
	t.Helper()
	o, err := r.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// send dispatches a test message and fails immediately on an unexpected error.
//
// Implements: J-02@1.
func send(t *testing.T, r *object.Runtime, receiver *object.Object, selector string, args ...*object.Object) *object.Object {
	t.Helper()
	value, err := r.Send(receiver, selector, args...)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// wantInteger checks that an object contains the expected integer value.
//
// Implements: J-02@1.
func wantInteger(t *testing.T, value *object.Object, want int64) {
	t.Helper()
	got, ok := value.Integer()
	if !ok || got != want {
		t.Fatalf("Integer() = (%d, %t), want (%d, true)", got, ok, want)
	}
}

// wantBoolean checks that an object contains the expected boolean value.
//
// Implements: J-02@1.
func wantBoolean(t *testing.T, value *object.Object, want bool) {
	t.Helper()
	got, ok := value.Boolean()
	if !ok || got != want {
		t.Fatalf("Boolean() = (%t, %t), want (%t, true)", got, ok, want)
	}
}

// TestQueryObject verifies J-02's inherited query behavior and class-private slots.
//
// Verifies: J-02@1/AC-01, J-02@1/AC-02, J-02@1/AC-03.
func TestQueryObject(t *testing.T) {
	r := object.NewRuntime()
	root, _ := r.Class("Object")
	query := defineClass(t, r, "Query", root, "source")
	defineMethod(t, r, query, "source:", 1, func(a *object.Activation) (*object.Object, error) {
		value, err := a.Argument(0)
		if err != nil {
			return nil, err
		}
		return a.Self(), a.SetSlot("source", value)
	})
	defineMethod(t, r, query, "source", 0, func(a *object.Activation) (*object.Object, error) {
		return a.Slot("source")
	})
	defineMethod(t, r, query, "label", 0, func(a *object.Activation) (*object.Object, error) {
		return r.String("base"), nil
	})
	defineMethod(t, r, query, "execute", 0, func(a *object.Activation) (*object.Object, error) {
		source, err := a.Slot("source")
		if err != nil {
			return nil, err
		}
		label, err := r.Send(a.Self(), "label")
		if err != nil {
			return nil, err
		}
		result := r.Dictionary()
		if _, err := r.Send(result, "at:put:", r.String("source"), source); err != nil {
			return nil, err
		}
		if _, err := r.Send(result, "at:put:", r.String("label"), label); err != nil {
			return nil, err
		}
		return result, nil
	})
	special := defineClass(t, r, "SpecialQuery", query, "options")
	leaf := defineClass(t, r, "ConcreteQuery", special)
	defineMethod(t, r, special, "label", 0, func(a *object.Activation) (*object.Object, error) {
		return r.String("special"), nil
	})
	defineMethod(t, r, special, "readPrivateSource", 0, func(a *object.Activation) (*object.Object, error) {
		return a.Slot("source")
	})
	defineMethod(t, r, special, "writePrivateSource", 0, func(a *object.Activation) (*object.Object, error) {
		return a.Self(), a.SetSlot("source", r.String("unauthorized"))
	})
	defineMethod(t, r, query, "readSubclassOptions", 0, func(a *object.Activation) (*object.Object, error) {
		return a.Slot("options")
	})
	defineMethod(t, r, special, "options:", 1, func(a *object.Activation) (*object.Object, error) {
		value, err := a.Argument(0)
		if err != nil {
			return nil, err
		}
		return a.Self(), a.SetSlot("options", value)
	})
	defineMethod(t, r, special, "options", 0, func(a *object.Activation) (*object.Object, error) {
		return a.Slot("options")
	})
	instance := newInstance(t, r, leaf)
	other := newInstance(t, r, leaf)
	if send(t, r, instance, "source") != r.Nil() {
		t.Fatal("new inherited slot is not nil")
	}
	source := r.String("project name")
	if send(t, r, instance, "source:", source) != instance {
		t.Fatal("setter lost self")
	}
	send(t, r, instance, "options:", r.Set())
	if send(t, r, instance, "options") == r.Nil() {
		t.Fatal("own slot write was lost")
	}
	result := send(t, r, instance, "execute")
	if got := send(t, r, result, "at:", r.String("source")); got != source {
		t.Fatal("inherited method lost private slot")
	}
	label, ok := send(t, r, result, "at:", r.String("label")).Text()
	if !ok || label != "special" {
		t.Fatalf("dynamic override returned %q", label)
	}
	if send(t, r, other, "source") != r.Nil() {
		t.Fatal("instances share private slots")
	}
	if send(t, r, instance, "yourself") != instance {
		t.Fatal("root lookup lost receiver")
	}
	for _, selector := range []string{"readPrivateSource", "writePrivateSource", "readSubclassOptions"} {
		if _, err := r.Send(instance, selector); !errors.Is(err, object.ErrSlot) {
			t.Fatalf("%s: %v, want ErrSlot", selector, err)
		}
	}
	if send(t, r, instance, "source") != source {
		t.Fatal("rejected private write changed source")
	}
	if _, err := r.Send(instance, "optionsSlot"); !errors.Is(err, object.ErrMessage) {
		t.Fatalf("implicit slot access: %v", err)
	}
	if leaf.Superclass() != special || special.Superclass() != query || root.Superclass() != nil {
		t.Fatal("incorrect hierarchy")
	}
}

// TestIdentitiesAndValues verifies stable IDs and primitive access without interning assumptions.
//
// Verifies: J-02@1/AC-06.
func TestIdentitiesAndValues(t *testing.T) {
	r := object.NewRuntime()
	root, _ := r.Class("Object")
	c := defineClass(t, r, "Query", root)
	first, second := newInstance(t, r, c), newInstance(t, r, c)
	seen := make(map[object.ID]bool)
	for _, id := range []object.ID{root.ID(), c.ID(), first.ID(), second.ID(), r.Nil().ID(), r.Boolean(true).ID(), r.Boolean(false).ID()} {
		if id == 0 || seen[id] {
			t.Fatalf("invalid or reused ID %d", id)
		}
		seen[id] = true
	}
	before := first.ID()
	send(t, r, first, "yourself")
	if first.ID() != before || first.Class() != c || c.Name() != "Query" {
		t.Fatal("identity or class changed")
	}
	if found, ok := r.Class("Query"); !ok || found != c {
		t.Fatal("class registry lost class")
	}
	if _, ok := r.Class("Absent"); ok {
		t.Fatal("unknown class found")
	}
	if r.Nil() != r.Nil() || r.Boolean(true) != r.Boolean(true) || r.Boolean(false) != r.Boolean(false) {
		t.Fatal("singleton identity changed")
	}
	wantInteger(t, r.Integer(-42), -42)
	if _, ok := r.String("42").Integer(); ok {
		t.Fatal("String accepted as Integer")
	}
	if _, ok := r.Integer(42).Text(); ok {
		t.Fatal("Integer accepted as String")
	}
	if _, ok := r.Nil().Boolean(); ok {
		t.Fatal("nil accepted as Boolean")
	}
}

// TestDefinitionValidation verifies invalid layouts cannot corrupt the class registry.
//
// Verifies: J-02@1/AC-02, J-02@1/AC-06.
func TestDefinitionValidation(t *testing.T) {
	r := object.NewRuntime()
	root, _ := r.Class("Object")
	parent := defineClass(t, r, "Query", root, "source")
	foreignRoot, _ := object.NewRuntime().Class("Object")
	integer, _ := r.Class("Integer")
	cases := []struct {
		name   string
		parent *object.Class
		slots  []string
		want   error
	}{
		{"", root, nil, object.ErrDefinition},
		{" Query ", root, nil, object.ErrDefinition},
		{"Query", root, nil, object.ErrDefinition},
		{"Duplicate", root, []string{"x", "x"}, object.ErrDefinition},
		{"EmptySlot", root, []string{""}, object.ErrDefinition},
		{"SpacedSlot", root, []string{" x "}, object.ErrDefinition},
		{"InheritedSlot", parent, []string{"source"}, object.ErrDefinition},
		{"NoParent", nil, nil, object.ErrClass},
		{"Foreign", foreignRoot, nil, object.ErrClass},
		{"Zero", &object.Class{}, nil, object.ErrClass},
		{"NativeSubclass", integer, nil, object.ErrClass},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := r.NewClass(tt.name, tt.parent, tt.slots...); !errors.Is(err, tt.want) {
				t.Fatalf("NewClass error = %v, want %v", err, tt.want)
			}
			if tt.name != "Query" {
				if _, ok := r.Class(tt.name); ok {
					t.Fatal("invalid class was registered")
				}
			}
		})
	}
	for _, c := range []*object.Class{nil, &object.Class{}, foreignRoot, integer} {
		if _, err := r.New(c); !errors.Is(err, object.ErrClass) {
			t.Fatalf("New error = %v", err)
		}
	}
	native := func(a *object.Activation) (*object.Object, error) { return a.Self(), nil }
	for _, c := range []*object.Class{nil, &object.Class{}, foreignRoot, integer} {
		if err := r.DefineMethod(c, "test", 0, native); !errors.Is(err, object.ErrClass) {
			t.Fatalf("DefineMethod class error = %v", err)
		}
	}
	for _, tt := range []struct {
		selector string
		arity    int
		method   object.NativeMethod
	}{
		{"", 0, native}, {" test ", 0, native}, {"test", -1, native}, {"test", 0, nil},
	} {
		if err := r.DefineMethod(parent, tt.selector, tt.arity, tt.method); !errors.Is(err, object.ErrDefinition) {
			t.Fatalf("DefineMethod definition error = %v", err)
		}
	}
}

// TestDispatchErrors verifies input validation precedes invocation and preserves error causes.
//
// Verifies: J-02@1/AC-01, J-02@1/AC-02, J-02@1/AC-06.
func TestDispatchErrors(t *testing.T) {
	r := object.NewRuntime()
	root, _ := r.Class("Object")
	c := defineClass(t, r, "Query", root, "source")
	o := newInstance(t, r, c)
	foreign := object.NewRuntime().String("foreign")
	called := false
	defineMethod(t, r, c, "store:", 1, func(a *object.Activation) (*object.Object, error) {
		called = true
		return a.Self(), nil
	})
	for _, receiver := range []*object.Object{nil, {}, foreign} {
		if _, err := r.Send(receiver, "yourself"); !errors.Is(err, object.ErrObject) {
			t.Fatalf("receiver error = %v", err)
		}
	}
	for _, arg := range []*object.Object{nil, {}, foreign} {
		if _, err := r.Send(o, "store:", arg); !errors.Is(err, object.ErrObject) {
			t.Fatalf("argument error = %v", err)
		}
	}
	for _, args := range [][]*object.Object{nil, {r.Nil(), r.Nil()}} {
		if _, err := r.Send(o, "store:", args...); !errors.Is(err, object.ErrArity) {
			t.Fatalf("arity error = %v", err)
		}
	}
	if called {
		t.Fatal("invalid send invoked method")
	}
	if _, err := r.Send(o, "unknown"); !errors.Is(err, object.ErrMessage) {
		t.Fatalf("missing message error = %v", err)
	}
	for _, result := range []*object.Object{nil, {}, foreign} {
		defineMethod(t, r, c, "badResult", 0, func(a *object.Activation) (*object.Object, error) { return result, nil })
		if _, err := r.Send(o, "badResult"); !errors.Is(err, object.ErrObject) {
			t.Fatalf("result error = %v", err)
		}
	}
	defineMethod(t, r, c, "badSlotValue", 0, func(a *object.Activation) (*object.Object, error) {
		return a.Self(), a.SetSlot("source", foreign)
	})
	if _, err := r.Send(o, "badSlotValue"); !errors.Is(err, object.ErrObject) {
		t.Fatalf("foreign slot value: %v", err)
	}
	defineMethod(t, r, c, "source", 0, func(a *object.Activation) (*object.Object, error) { return a.Slot("source") })
	if send(t, r, o, "source") != r.Nil() {
		t.Fatal("invalid write changed slot")
	}
	for _, index := range []int{-1, 0, 1} {
		defineMethod(t, r, c, "badArgument", 0, func(a *object.Activation) (*object.Object, error) { return a.Argument(index) })
		if _, err := r.Send(o, "badArgument"); !errors.Is(err, object.ErrArity) {
			t.Fatalf("argument bounds error = %v", err)
		}
	}
	cause := errors.New("native failure")
	defineMethod(t, r, c, "fail", 0, func(a *object.Activation) (*object.Object, error) { return nil, cause })
	if _, err := r.Send(o, "fail"); !errors.Is(err, cause) {
		t.Fatalf("native cause lost: %v", err)
	}
	defineMethod(t, r, c, "version", 0, func(a *object.Activation) (*object.Object, error) { return r.Integer(1), nil })
	wantInteger(t, send(t, r, o, "version"), 1)
	defineMethod(t, r, c, "version", 0, func(a *object.Activation) (*object.Object, error) { return r.Integer(2), nil })
	wantInteger(t, send(t, r, o, "version"), 2)
}

// ExampleRuntime demonstrates a native query object returning an inherited slot value.
//
// Verifies: J-02@1/AC-01, J-02@1/AC-02, J-02@1/AC-03.
func ExampleRuntime() {
	r := object.NewRuntime()
	root, _ := r.Class("Object")
	query, err := r.NewClass("Query", root, "source")
	if err != nil {
		panic(err)
	}
	err = r.DefineMethod(query, "source:", 1, func(a *object.Activation) (*object.Object, error) {
		source, err := a.Argument(0)
		if err != nil {
			return nil, err
		}
		return a.Self(), a.SetSlot("source", source)
	})
	if err != nil {
		panic(err)
	}
	err = r.DefineMethod(query, "execute", 0, func(a *object.Activation) (*object.Object, error) { return a.Slot("source") })
	if err != nil {
		panic(err)
	}
	special, err := r.NewClass("ProjectQuery", query)
	if err != nil {
		panic(err)
	}
	instance, err := r.New(special)
	if err != nil {
		panic(err)
	}
	if _, err := r.Send(instance, "source:", r.String("project name")); err != nil {
		panic(err)
	}
	result, err := r.Send(instance, "execute")
	if err != nil {
		panic(err)
	}
	text, _ := result.Text()
	fmt.Println(text)
	// Output: project name
}
