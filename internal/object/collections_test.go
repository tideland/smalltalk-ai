package object_test

import (
	"errors"
	"math"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestDictionary verifies value keys, identity keys, replacement, and absent keys for J-02.
//
// Verifies: J-02@1/AC-03.
func TestDictionary(t *testing.T) {
	r := object.NewRuntime()
	d := r.Dictionary()
	wantInteger(t, send(t, r, d, "size"), 0)
	first, replacement := r.String("first"), r.String("replacement")
	if got := send(t, r, d, "at:put:", r.String("name"), first); got != first {
		t.Fatal("put did not return value")
	}
	if got := send(t, r, d, "at:", r.String("name")); got != first {
		t.Fatal("equal string key missed")
	}
	send(t, r, d, "at:put:", r.String("name"), replacement)
	wantInteger(t, send(t, r, d, "size"), 1)
	if got := send(t, r, d, "at:", r.String("name")); got != replacement {
		t.Fatal("put did not replace")
	}
	wantBoolean(t, send(t, r, d, "includesKey:", r.String("name")), true)
	wantBoolean(t, send(t, r, d, "includesKey:", r.String("missing")), false)
	if _, err := r.Send(d, "at:", r.String("missing")); !errors.Is(err, object.ErrKey) {
		t.Fatalf("missing key error = %v", err)
	}
	send(t, r, d, "at:put:", r.Integer(7), first)
	if send(t, r, d, "at:", r.Integer(7)) != first {
		t.Fatal("equal integer key missed")
	}
	send(t, r, d, "at:put:", r.String("7"), replacement)
	if send(t, r, d, "at:", r.Integer(7)) != first {
		t.Fatal("String and Integer keys collided")
	}
	send(t, r, d, "at:put:", r.Nil(), r.Nil())
	if send(t, r, d, "at:", r.Nil()) != r.Nil() {
		t.Fatal("nil key/value not retained")
	}
	wantBoolean(t, send(t, r, d, "includesKey:", r.Nil()), true)
	key := r.OrderedCollection()
	send(t, r, d, "at:put:", key, first)
	send(t, r, key, "add:", r.Integer(1))
	if send(t, r, d, "at:", key) != first {
		t.Fatal("mutable key lost identity")
	}
	wantBoolean(t, send(t, r, d, "includesKey:", r.OrderedCollection()), false)
	other := r.Dictionary()
	wantInteger(t, send(t, r, other, "size"), 0)
	send(t, r, d, "at:put:", d, d)
	if send(t, r, d, "at:", d) != d {
		t.Fatal("self-reference was not retained")
	}
}

// TestSet verifies J-02 uniqueness by primitive value and object identity.
//
// Verifies: J-02@1/AC-04.
func TestSet(t *testing.T) {
	r := object.NewRuntime()
	s := r.Set()
	wantInteger(t, send(t, r, s, "size"), 0)
	values := []*object.Object{r.Integer(1), r.Integer(1), r.String("1"), r.String("1"), r.Boolean(true), r.Boolean(true), r.Boolean(false), r.Nil(), r.Nil()}
	for _, value := range values {
		if send(t, r, s, "add:", value) != value {
			t.Fatal("add did not return argument")
		}
		wantBoolean(t, send(t, r, s, "includes:", value), true)
	}
	wantInteger(t, send(t, r, s, "size"), 5)
	wantBoolean(t, send(t, r, s, "includes:", r.Integer(2)), false)
	first, second := r.Dictionary(), r.Dictionary()
	send(t, r, s, "add:", first)
	send(t, r, s, "add:", second)
	send(t, r, s, "add:", first)
	send(t, r, first, "at:put:", r.String("x"), r.Integer(2))
	wantInteger(t, send(t, r, s, "size"), 7)
	wantBoolean(t, send(t, r, s, "includes:", first), true)
	wantBoolean(t, send(t, r, s, "includes:", r.Dictionary()), false)
	wantInteger(t, send(t, r, r.Set(), "size"), 0)
}

// TestOrderedCollection verifies insertion order, duplicate retention, and one-based indexing.
//
// Verifies: J-02@1/AC-05.
func TestOrderedCollection(t *testing.T) {
	r := object.NewRuntime()
	c := r.OrderedCollection()
	wantInteger(t, send(t, r, c, "size"), 0)
	first, second := r.String("first"), r.String("second")
	for _, value := range []*object.Object{first, second, first, r.Nil()} {
		if send(t, r, c, "add:", value) != value {
			t.Fatal("add did not return value")
		}
	}
	wantInteger(t, send(t, r, c, "size"), 4)
	for index, want := range []*object.Object{first, second, first, r.Nil()} {
		if got := send(t, r, c, "at:", r.Integer(int64(index+1))); got != want {
			t.Fatalf("position %d lost order or identity", index+1)
		}
	}
	if got := send(t, r, c, "at:put:", r.Integer(2), first); got != first {
		t.Fatal("put did not return value")
	}
	if send(t, r, c, "at:", r.Integer(2)) != first {
		t.Fatal("put did not replace element")
	}
	wantInteger(t, send(t, r, c, "size"), 4)
	for _, index := range []int64{math.MinInt64, -1, 0, 5, math.MaxInt64} {
		for _, selector := range []string{"at:", "at:put:"} {
			args := []*object.Object{r.Integer(index)}
			if selector == "at:put:" {
				args = append(args, second)
			}
			if _, err := r.Send(c, selector, args...); !errors.Is(err, object.ErrIndex) {
				t.Fatalf("%s %d: %v", selector, index, err)
			}
		}
	}
	for _, selector := range []string{"at:", "at:put:"} {
		args := []*object.Object{r.String("1")}
		if selector == "at:put:" {
			args = append(args, second)
		}
		if _, err := r.Send(c, selector, args...); !errors.Is(err, object.ErrType) {
			t.Fatalf("noninteger %s: %v", selector, err)
		}
	}
	if send(t, r, c, "at:", r.Integer(2)) != first {
		t.Fatal("rejected write mutated sequence")
	}
	if _, err := r.Send(r.OrderedCollection(), "at:", r.Integer(1)); !errors.Is(err, object.ErrIndex) {
		t.Fatalf("empty collection read: %v", err)
	}
	wantInteger(t, send(t, r, r.OrderedCollection(), "size"), 0)
}

// TestEquality verifies fixed kernel equality, including mutable user-defined keys.
//
// Verifies: J-02@1/AC-03, J-02@1/AC-04.
func TestEquality(t *testing.T) {
	r := object.NewRuntime()
	root, _ := r.Class("Object")
	c := defineClass(t, r, "Query", root, "state")
	first, second := newInstance(t, r, c), newInstance(t, r, c)
	cases := []struct {
		left, right *object.Object
		want        bool
	}{
		{r.Integer(7), r.Integer(7), true}, {r.Integer(7), r.Integer(8), false},
		{r.String("x"), r.String("x"), true}, {r.String("x"), r.String("X"), false},
		{r.Integer(7), r.String("7"), false}, {r.Boolean(false), r.Integer(0), false},
		{r.Boolean(true), r.Boolean(true), true}, {r.Boolean(true), r.Boolean(false), false},
		{r.Nil(), r.Nil(), true}, {r.Nil(), first, false},
		{first, first, true}, {first, second, false}, {r.Set(), r.Set(), false},
	}
	for _, tt := range cases {
		wantBoolean(t, send(t, r, tt.left, "=", tt.right), tt.want)
	}
	defineMethod(t, r, c, "=", 1, func(a *object.Activation) (*object.Object, error) { return r.Boolean(true), nil })
	defineMethod(t, r, c, "state:", 1, func(a *object.Activation) (*object.Object, error) {
		value, err := a.Argument(0)
		if err != nil {
			return nil, err
		}
		return a.Self(), a.SetSlot("state", value)
	})
	wantBoolean(t, send(t, r, first, "=", second), true)
	d := r.Dictionary()
	s := r.Set()
	for _, instance := range []*object.Object{first, second} {
		send(t, r, d, "at:put:", instance, instance)
		send(t, r, s, "add:", instance)
	}
	send(t, r, first, "state:", r.String("changed"))
	if send(t, r, d, "at:", first) != first {
		t.Fatal("slot mutation invalidated dictionary key")
	}
	wantInteger(t, send(t, r, d, "size"), 2)
	wantInteger(t, send(t, r, s, "size"), 2)
	wantBoolean(t, send(t, r, s, "includes:", first), true)
}

// TestCollectionValidation verifies all collection protocols reject foreign values before mutation.
//
// Verifies: J-02@1/AC-03, J-02@1/AC-04, J-02@1/AC-05, J-02@1/AC-06.
func TestCollectionValidation(t *testing.T) {
	r := object.NewRuntime()
	foreign := object.NewRuntime().String("foreign")
	d, s, c := r.Dictionary(), r.Set(), r.OrderedCollection()
	for _, tt := range []struct {
		receiver *object.Object
		selector string
		args     []*object.Object
	}{
		{d, "at:put:", []*object.Object{foreign, r.Nil()}},
		{d, "at:put:", []*object.Object{r.Nil(), foreign}},
		{d, "at:", []*object.Object{foreign}},
		{s, "add:", []*object.Object{foreign}},
		{c, "add:", []*object.Object{foreign}},
		{c, "at:put:", []*object.Object{r.Integer(1), foreign}},
	} {
		if _, err := r.Send(tt.receiver, tt.selector, tt.args...); !errors.Is(err, object.ErrObject) {
			t.Fatalf("%s error = %v", tt.selector, err)
		}
	}
	for _, collection := range []*object.Object{d, s, c} {
		wantInteger(t, send(t, r, collection, "size"), 0)
		if _, err := r.Send(collection, "size", r.Nil()); !errors.Is(err, object.ErrArity) {
			t.Fatalf("size arity error: %v", err)
		}
	}
}
