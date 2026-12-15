package object

// ModelHandle identifies a host connection and model without carrying credentials.
//
// Implements: J-12@1/AC-04, J-16@4/AC-16.
type ModelHandle struct{ Connection, Model, Provider string }

// NewModelHandle creates a transient receiver for an explicit model completion.
//
// Implements: J-12@1/AC-04.
func (r *Runtime) NewModelHandle(handle ModelHandle) *Object {
	return r.newObject(r.modelHandleClass, handle)
}

// ModelHandle retrieves this object's model identity if it is a host handle.
//
// Implements: J-12@1/AC-04.
func (o *Object) ModelHandle() (ModelHandle, bool) {
	handle, ok := o.payload.(ModelHandle)
	return handle, ok
}
