package object

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// The error values identify failures without requiring callers to parse messages.
var (
	ErrDefinition = errors.New("invalid definition")
	ErrClass      = errors.New("invalid or foreign class")
	ErrObject     = errors.New("invalid or foreign object")
	ErrMessage    = errors.New("message not understood")
	ErrArity      = errors.New("wrong number of arguments")
	ErrSlot       = errors.New("slot is not accessible")
	ErrType       = errors.New("unexpected value type")
	ErrKey        = errors.New("dictionary key not found")
	ErrIndex      = errors.New("collection index out of bounds")
)

// ID identifies a class or object for its lifetime within one runtime.
// IDs are nonzero and never reused; Runtime.Scope scopes durable identities.
//
// Implements: J-02@1/AC-06, J-03@1/AC-03.
type ID uint64

// Class describes a named class with a fixed superclass and extensible private slots.
// Its zero value is invalid; create classes through Runtime.NewClass.
//
// Implements: J-02@1/AC-06, J-08@1/AC-01, J-14@1/AC-07, J-16@1, J-19@2/AC-19.
type Class struct {
	shared     map[string]*Object
	runtime    *Runtime
	id         ID
	name       string
	superclass *Class
	slots      map[string]bool
	methods    map[string]nativeMethod
	sealed     bool
	builtin    bool
	abstract   bool
}

// ID returns the class's stable runtime-local identity.
//
// Implements: J-02@1/AC-06, J-03@1/AC-03.
func (c *Class) ID() ID { return c.id }

// Name returns the class name, which is unique within its runtime.
//
// Implements: J-02@1/AC-06.
func (c *Class) Name() string { return c.name }

// Superclass returns the superclass, or nil for Object.
//
// Implements: J-02@1/AC-01.
func (c *Class) Superclass() *Class { return c.superclass }

// DeclaredSlots returns the sorted private slot names declared directly by this class.
//
// Implements: J-06@1/AC-02, J-06@1/AC-03.
func (c *Class) DeclaredSlots() []string {
	names := make([]string, 0, len(c.slots))
	for name := range c.slots {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Object is an instance with private slots and an optional kernel-owned payload.
// Its zero value is invalid; create instances through their owning runtime.
//
// Implements: J-02@1/AC-02, J-02@1/AC-06.
type Object struct {
	runtime *Runtime
	id      ID
	class   *Class
	slots   map[string]*Object
	payload any
}

// ID returns the object's stable runtime-local identity.
//
// Implements: J-02@1/AC-06, J-03@1/AC-03.
func (o *Object) ID() ID { return o.id }

// Class returns the object's class.
//
// Implements: J-02@1/AC-06, J-14@1/AC-07.
func (o *Object) Class() *Class { return o.class }

// Integer returns the immutable integer payload and whether it is present.
//
// Implements: J-02@1/AC-06.
func (o *Object) Integer() (int64, bool) {
	v, ok := o.payload.(int64)
	return v, ok
}

// Text returns the immutable string payload and whether it is present.
//
// Implements: J-02@1/AC-06.
func (o *Object) Text() (string, bool) {
	v, ok := o.payload.(string)
	return v, ok
}

// Boolean returns the immutable boolean payload and whether it is present.
//
// Implements: J-02@1/AC-06.
func (o *Object) Boolean() (bool, bool) {
	v, ok := o.payload.(bool)
	return v, ok
}

// NativeMethod implements a message using a class-scoped activation.
// It must return an object owned by the same runtime or an error. Go adapters
// are trusted host code; the runtime does not recover their panics.
//
// Implements: J-02@1/AC-01.
type NativeMethod func(*Activation) (*Object, error)

// nativeMethod records the arity and implementation of one native message.
//
// Implements: J-02@1/AC-01, J-03@1/AC-04.
type nativeMethod struct {
	arity   int
	run     NativeMethod
	binding *Binding
	kernel  bool
}

// Activation provides a method's receiver, arguments, and private slot access.
// Its defining class controls slot visibility even for inherited method calls.
//
// Implements: J-02@1/AC-01, J-02@1/AC-02.
type Activation struct {
	runtime  *Runtime
	receiver *Object
	owner    *Class
	args     []*Object
	context  context.Context
}

// Context returns the context attached to this method activation.
//
// Implements: J-06@1/AC-02, J-06@1/AC-06.
func (a *Activation) Context() context.Context {
	if a.context == nil {
		return context.Background()
	}
	return a.context
}

// Self returns the message receiver.
//
// Implements: J-02@1/AC-01.
func (a *Activation) Self() *Object { return a.receiver }

// Argument returns the zero-based native argument or ErrArity if it is absent.
//
// Implements: J-02@1/AC-01, J-02@1/AC-06.
func (a *Activation) Argument(index int) (*Object, error) {
	if index < 0 || index >= len(a.args) {
		return nil, fmt.Errorf("%w: argument %d", ErrArity, index)
	}
	return a.args[index], nil
}

// Slot reads a slot declared by the method's defining class.
// Uninitialized slots contain the runtime's nil object.
//
// Implements: J-02@1/AC-02, J-19@2/AC-19.
func (a *Activation) Slot(name string) (*Object, error) {
	if !a.owner.slots[name] {
		return nil, fmt.Errorf("%w: %s in %s", ErrSlot, name, a.owner.name)
	}
	return a.receiver.slotValue(name), nil
}

// SetSlot changes a slot declared by the method's defining class.
// It rejects inaccessible slots and foreign values before making a change.
//
// Implements: J-02@1/AC-02, J-02@1/AC-06.
func (a *Activation) SetSlot(name string, value *Object) error {
	if !a.owner.slots[name] {
		return fmt.Errorf("%w: %s in %s", ErrSlot, name, a.owner.name)
	}
	if err := a.runtime.checkObject(value); err != nil {
		return err
	}
	a.receiver.slots[name] = value
	return nil
}

// Runtime owns the class registry, identities, primitive values, and dispatcher.
// Use NewRuntime to initialize it, and do not copy it after initialization.
// Its operations are not concurrency-safe.
//
// Implements: J-02@1, J-03@1, J-07@1/AC-02, J-13@1/AC-05, J-13@1/AC-09, J-16@1, J-16@4/AC-16.
type Runtime struct {
	services                                          map[string]*Class
	scope                                             string
	next                                              ID
	classes                                           map[string]*Class
	nilObject                                         *Object
	trueObject                                        *Object
	falseObject                                       *Object
	blockClass                                        *Class
	uiClasses                                         map[string]*Class
	agentClass, sessionClass                          *Class
	promptClass, modelHandleClass                     *Class
	jsonClass                                         *Class
	dataSourceClass, fileSystemClass, fileStreamClass *Class
}

// NewRuntime creates the object kernel, including its storage-backed primitives.
//
// Implements: J-02@1/AC-01, J-02@1/AC-06, J-03@1/AC-03, J-07@1/AC-06, J-08@1/AC-02, J-10@8/AC-21, J-11@1/AC-06, J-11@3/AC-13, J-12@1/AC-04, J-12@1/AC-05, J-13@1/AC-01, J-13@1/AC-04, J-13@1/AC-05, J-14@1/AC-07, J-16@1, J-16@4/AC-16, J-16@12/AC-42, J-16@14/AC-48, J-18@1/AC-01, J-19@1/AC-01.
func NewRuntime() *Runtime {
	r := &Runtime{scope: rand.Text(), classes: make(map[string]*Class)}
	root := r.newClass("Object", nil, false)
	for _, name := range []string{"UndefinedObject", "Boolean", "Integer", "String", "Dictionary", "Set", "OrderedCollection"} {
		r.newClass(name, root, true)
	}
	r.nilObject = r.newObject(r.classes["UndefinedObject"], nil)
	r.trueObject = r.newObject(r.classes["Boolean"], true)
	r.falseObject = r.newObject(r.classes["Boolean"], false)
	r.addNative(root, "yourself", 0, func(a *Activation) (*Object, error) { return a.Self(), nil })
	r.addNative(root, "=", 1, func(a *Activation) (*Object, error) {
		return r.Boolean(equal(a.receiver, a.args[0])), nil
	})
	r.installCollectionClasses(root)
	r.installBlocks(root)
	r.installPrompt(root)
	r.agentClass = &Class{runtime: r, name: "Agent", superclass: root, sealed: true}
	r.sessionClass = &Class{runtime: r, name: "AgentSession", superclass: root, sealed: true}
	r.modelHandleClass = &Class{runtime: r, name: "Model", superclass: root, sealed: true}
	r.installServices(root)
	encoding := r.newClass("Encoding", root, true)
	encoding.abstract = true
	for _, role := range []string{"Encoder", "Decoder", "Document"} {
		parent := r.newClass(role, encoding, true)
		parent.abstract = true
		for _, format := range []string{"JSON", "CSV", "Markdown"} {
			if format+role == "JSONDocument" {
				r.installJSONDocument(parent)
			} else {
				r.newClass(format+role, parent, true)
			}
		}
	}
	r.installDataSources(root)
	r.installUI(root)
	r.installJSONMapping(root)
	r.installCollections()
	r.installSequenceProtocols()
	r.newClass("Markdown", root, false).abstract = true
	r.newClass("Symbol", root, true)
	r.newClass("LargeInteger", r.classes["Integer"], true)
	r.newClass("Decimal", root, true)
	r.installTestCase(root)
	r.installFloat(root)
	r.installBag()
	r.installCalendar(root)
	r.installNumber(root)
	r.installFraction()
	r.installConversions(root)
	r.addNative(root, "error:", 1, func(a *Activation) (*Object, error) {
		text, ok := a.args[0].Text()
		if !ok || a.args[0].class != r.classes["String"] {
			return nil, errors.New("error: requires a String diagnostic")
		}
		return nil, errors.New(text)
	})

	return r
}

// nextID allocates a nonzero identity shared by objects and classes.
//
// Implements: J-02@1/AC-06, J-03@1/AC-03.
func (r *Runtime) nextID() ID {
	if r.next == ^ID(0) {
		panic("object identity space exhausted")
	}
	r.next++
	return r.next
}

// newClass registers a kernel-validated class and allocates its identity.
//
// Implements: J-02@1/AC-06.
func (r *Runtime) newClass(name string, superclass *Class, sealed bool) *Class {
	c := &Class{runtime: r, id: r.nextID(), name: name, superclass: superclass, sealed: sealed, builtin: true,
		slots: make(map[string]bool), methods: make(map[string]nativeMethod)}
	r.classes[name] = c
	return c
}

// Class finds a registered class by its exact name.
//
// Implements: J-02@1/AC-06, J-11@3/AC-13, J-13@1/AC-09, J-14@1/AC-07, J-16@1.
func (r *Runtime) Class(name string) (*Class, bool) {
	if c := r.classes[name]; c != nil {
		return c, true
	}
	if c := r.services[name]; c != nil {
		return c, true
	}
	if c := r.uiClasses[name]; c != nil {
		return c, true
	}
	switch name {
	case "DataSource":
		return r.dataSourceClass, true
	case "FileSystem":
		return r.fileSystemClass, true
	case "FileStream":
		return r.fileStreamClass, true
	default:
		return nil, false
	}
}

// NewClass defines a class under an existing unsealed superclass.
// Class names must be unique; slot names must be nonempty, unique, and absent
// from all superclasses. Invalid definitions leave the registry unchanged.
//
// Implements: J-02@1/AC-02, J-02@1/AC-06, J-08@1/AC-03.
func (r *Runtime) NewClass(name string, superclass *Class, slots ...string) (*Class, error) {
	if err := r.checkClass(superclass); err != nil {
		return nil, err
	}
	if superclass.sealed {
		return nil, fmt.Errorf("%w: %s is sealed", ErrClass, superclass.name)
	}
	if strings.TrimSpace(name) != name || name == "" || r.classes[name] != nil {
		return nil, fmt.Errorf("%w: class name %q", ErrDefinition, name)
	}
	declared := make(map[string]bool)
	for _, slot := range slots {
		if strings.TrimSpace(slot) != slot || slot == "" || declared[slot] {
			return nil, fmt.Errorf("%w: slot %q", ErrDefinition, slot)
		}
		for c := superclass; c != nil; c = c.superclass {
			if c.slots[slot] || c.shared[slot] != nil {
				return nil, fmt.Errorf("%w: inherited slot %q", ErrDefinition, slot)
			}
		}
		declared[slot] = true
	}
	c := r.newClass(name, superclass, false)
	c.slots = declared
	c.builtin = false
	return c, nil
}

// checkClass rejects nil, zero-value, or foreign classes.
//
// Implements: J-02@1/AC-06.
func (r *Runtime) checkClass(c *Class) error {
	if c == nil || c.runtime != r || r.classes[c.name] != c {
		return ErrClass
	}
	return nil
}

// checkObject rejects nil, zero-value, or foreign objects.
//
// Implements: J-02@1/AC-06.
func (r *Runtime) checkObject(o *Object) error {
	if o == nil || o.runtime != r {
		return ErrObject
	}
	return nil
}

// Owns reports whether an object belongs to this runtime without sending messages.
//
// Implements: J-03@1/AC-03.
func (r *Runtime) Owns(o *Object) bool { return r.checkObject(o) == nil }

// newObject allocates an instance and initializes inherited slots to nil.
//
// Implements: J-02@1/AC-02, J-02@1/AC-06.
func (r *Runtime) newObject(c *Class, payload any) *Object {
	o := &Object{runtime: r, id: r.nextID(), class: c, slots: make(map[string]*Object), payload: payload}
	for current := c; current != nil; current = current.superclass {
		for name := range current.slots {
			o.slots[name] = r.nilObject
		}
	}
	return o
}

// New allocates an ordinary object or an ordered collection with initialized storage.
//
// Implements: J-02@1/AC-02, J-02@1/AC-06, J-08@1/AC-03, J-14@1/AC-07, J-16@1/AC-04.
func (r *Runtime) New(c *Class) (*Object, error) {
	if c != nil && r.uiClasses[c.name] == c && !c.abstract {
		return r.newUI(c), nil
	}
	if err := r.checkClass(c); err != nil {
		return nil, err
	}
	if c == r.classes["Bag"] {
		return r.newObject(c, make(dictionary)), nil
	}
	if c.sealed || c.abstract {
		return nil, fmt.Errorf("%w: %s does not support new", ErrClass, c.name)
	}
	for parent := c; parent != nil; parent = parent.superclass {
		if parent == r.classes["OrderedCollection"] {
			return r.newObject(c, &orderedCollection{}), nil
		}
	}
	return r.newObject(c, nil), nil
}

// Nil returns the runtime's singleton undefined object, distinct from Go nil.
//
// Implements: J-02@1/AC-02, J-02@1/AC-06.
func (r *Runtime) Nil() *Object { return r.nilObject }

// Boolean returns one of the runtime's two immutable boolean singletons.
//
// Implements: J-02@1/AC-06.
func (r *Runtime) Boolean(value bool) *Object {
	if value {
		return r.trueObject
	}
	return r.falseObject
}

// Integer creates an immutable signed 64-bit integer object.
//
// Implements: J-02@1/AC-06.
func (r *Runtime) Integer(value int64) *Object { return r.newObject(r.classes["Integer"], value) }

// Symbol creates an immutable identifier distinct from a String.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07.
func (r *Runtime) Symbol(name string) *Object { return r.newObject(r.classes["Symbol"], name) }

// String creates an immutable string object whose equality uses exact Go strings.
//
// Implements: J-02@1/AC-06.
func (r *Runtime) String(value string) *Object { return r.newObject(r.classes["String"], value) }

// DefineMethod installs or replaces a native instance method on an ordinary class.
// The explicit nonnegative arity is checked before dispatch. Kernel class methods
// are sealed; selector syntax and Smalltalk source parsing are outside J-02.
//
// Implements: J-02@1/AC-01, J-03@1/AC-04, J-08@1/AC-01.
func (r *Runtime) DefineMethod(c *Class, selector string, arity int, method NativeMethod) error {
	if err := r.checkClass(c); err != nil {
		return err
	}
	if c.builtin && c.name != "Object" {
		return fmt.Errorf("%w: %s is sealed", ErrClass, c.name)
	}
	if selector == "" || strings.TrimSpace(selector) != selector || arity < 0 || method == nil {
		return fmt.Errorf("%w: method %q", ErrDefinition, selector)
	}
	r.addNative(c, selector, arity, method)
	m := c.methods[selector]
	m.kernel = false
	c.methods[selector] = m
	return nil
}

// addNative installs a kernel-validated method, including on sealed classes.
//
// Implements: J-02@1/AC-01, J-03@1/AC-04.
func (r *Runtime) addNative(c *Class, selector string, arity int, method NativeMethod) {
	c.methods[selector] = nativeMethod{arity: arity, run: method, kernel: true}
}

// Send dispatches a message to the nearest method in the receiver's hierarchy.
// It validates receiver and arguments before invoking the method, preserves the
// defining class's slot scope, and rejects nil or foreign successful results.
//
// Implements: J-02@1/AC-01, J-02@1/AC-02, J-02@1/AC-06.
func (r *Runtime) Send(receiver *Object, selector string, args ...*Object) (*Object, error) {
	return r.SendContext(context.Background(), receiver, selector, args...)
}

// checkTextOperand rejects malformed bytes when a String is used as text.
//
// Implements: J-12@1/AC-08.
func checkTextOperand(value *Object) error {
	if text, ok := value.Text(); ok && !utf8.ValidString(text) {
		return fmt.Errorf("%w: String contains invalid UTF-8", ErrType)
	}
	return nil
}

// SendContext dispatches a message while making the supplied context available to methods.
// It otherwise preserves Send ownership, arity, inheritance, and result checks.
//
// Implements: J-06@1/AC-02, J-06@1/AC-05, J-06@1/AC-06, J-12@1/AC-08, J-16@1/AC-02, J-16@14/AC-48.
func (r *Runtime) SendContext(ctx context.Context, receiver *Object, selector string, args ...*Object) (*Object, error) {
	if ctx == nil {
		return nil, fmt.Errorf("%w: nil context", ErrDefinition)
	}
	if err := r.checkObject(receiver); err != nil {
		return nil, err
	}
	for _, arg := range args {
		if err := r.checkObject(arg); err != nil {
			return nil, err
		}
	}
	// Native objects can carry legacy byte strings. Validate on String sends,
	// while allowing storage and transport of existing values unchanged.
	if _, textReceiver := receiver.Text(); textReceiver {
		if err := checkTextOperand(receiver); err != nil {
			return nil, err
		}
		for _, arg := range args {
			if err := checkTextOperand(arg); err != nil {
				return nil, err
			}
		}
	}
	if len(args) == 1 && strings.Contains(" + - * / // = ~= < <= > >= ", " "+selector+" ") {
		switch receiver.class.name {
		case "Integer", "LargeInteger", "Decimal":
			switch args[0].class.name {
			case "Fraction":
				return r.ratioBinary(receiver, selector, args[0])
			case "Float":
				return r.floatBinary(receiver, selector, args[0])
			}
		}
	}
	for c := receiver.class; c != nil; c = c.superclass {
		method, ok := c.methods[selector]
		if !ok {
			continue
		}
		if len(args) != method.arity {
			return nil, fmt.Errorf("%w: %s expects %d, got %d", ErrArity, selector, method.arity, len(args))
		}
		activation := &Activation{runtime: r, receiver: receiver, owner: c, args: append([]*Object(nil), args...), context: ctx}
		result, err := method.run(activation)
		if err != nil {
			return nil, fmt.Errorf("send %s: %w", selector, err)
		}
		if err := r.checkObject(result); err != nil {
			return nil, fmt.Errorf("send %s result: %w", selector, err)
		}
		return result, nil
	}
	return nil, fmt.Errorf("%w: %s>>%s", ErrMessage, receiver.class.name, selector)
}
