package object

// installServices registers transient service hierarchies outside the durable class table.
//
// Implements: J-16@1/AC-06, J-16@1/AC-07, J-16@14/AC-50.
func (r *Runtime) installServices(root *Class) {
	r.services = map[string]*Class{"ReadStream": {runtime: r, name: "ReadStream", superclass: root, builtin: true, sealed: true}}
	for base, names := range map[string][]string{"Encoding": {"JSONEncoder", "JSONDecoder"}, "Net": {"HTTPClient", "HTTPServer"}} {
		parent := &Class{runtime: r, name: base, superclass: root, builtin: true, sealed: true, abstract: true}
		r.services[base] = parent
		for _, name := range names {
			r.services[name] = &Class{runtime: r, name: name, superclass: parent, builtin: true, sealed: true}
		}
	}
}

// IsService distinguishes transient receivers from same-named project classes.
//
// Implements: J-16@1/AC-06, J-16@1/AC-07.
func (c *Class) IsService() bool {
	return c != nil && c.runtime != nil && c.runtime.services[c.name] == c
}
