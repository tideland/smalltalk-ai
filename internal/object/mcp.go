package object

// mcpHandle marks a transient receiver that cannot be serialized.
//
// Implements: J-15@1/AC-05.
type mcpHandle struct{}

// NewMCPHandle allocates a unique receiver for a run-local connection.
//
// Implements: J-15@1/AC-05.
func (r *Runtime) NewMCPHandle() *Object {
	return r.newObject(r.classes["Object"], mcpHandle{})
}
