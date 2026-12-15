package object

// AgentHandle identifies a transient ACP receiver without storing its process.
//
// Implements: J-16@4/AC-16, J-16@4/AC-17.
type AgentHandle struct {
	Name    string
	Session bool
}

// NewAgentHandle allocates a sealed receiver outside the persistent class graph.
//
// Implements: J-16@4/AC-17.
func (r *Runtime) NewAgentHandle(h AgentHandle) *Object {
	c := r.agentClass
	if h.Session {
		c = r.sessionClass
	}
	return r.newObject(c, h)
}

// AgentHandle distinguishes agent selections and session identities from model handles.
//
// Implements: J-16@4/AC-16.
func (o *Object) AgentHandle() (AgentHandle, bool) {
	h, ok := o.payload.(AgentHandle)
	return h, ok
}
