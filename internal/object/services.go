package object

// installServices installs the durable Character class and transient services.
//
// Implements: J-16@1/AC-06, J-16@1/AC-07, J-16@14/AC-50, J-17@1/AC-01, J-17@1/AC-03.
func (r *Runtime) installServices(root *Class) {
	r.newClass("Character", root, true)
	r.services = make(map[string]*Class)
	for base, names := range map[string][]string{"Stream": {"ReadStream", "WriteStream"}, "Encoding": {"JSONEncoder", "JSONDecoder"}, "Net": {"HTTPClient", "HTTPServer"}} {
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
