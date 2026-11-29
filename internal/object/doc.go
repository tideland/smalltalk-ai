// Package object provides the J-02 Smalltalk object core and collections.
//
// A Runtime owns its classes and objects. It dispatches messages to native Go
// methods, looking through superclasses, and grants each method access only to
// the slots declared by its defining class. Instances and classes have stable,
// runtime-local identities. A runtime requires serialized use by its caller.
//
// Implements: J-02@1, Q-02@1, ADR-03@1.
package object
