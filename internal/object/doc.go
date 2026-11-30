// Package object provides the Smalltalk object core, collections, and snapshots.
//
// A Runtime owns its classes and objects. It dispatches messages to native Go
// methods, looking through superclasses, and grants each method access only to
// the slots declared by its defining class. Instances and classes have stable
// identities scoped by a durable runtime identifier. Capture and Restore expose
// validated state to trusted persistence adapters, including versioned native
// binding descriptors. A runtime requires serialized use by its caller.
//
// Implements: J-02@1, J-03@1.
// Decisions: ADR-03@2.
package object
