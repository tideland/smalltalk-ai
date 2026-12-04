package object

// installDataSources creates transient service classes outside the persistent registry.
// They provide class-side host operations and have no durable instances.
//
// Implements: J-11@3/AC-13, J-11@3/AC-15.
func (r *Runtime) installDataSources(root *Class) {
	r.dataSourceClass = &Class{runtime: r, name: "DataSource", superclass: root, builtin: true, sealed: true, abstract: true}
	r.fileSystemClass = &Class{runtime: r, name: "FileSystem", superclass: r.dataSourceClass, builtin: true, sealed: true}
}

// IsDataSourceService identifies a host service class rather than a same-named
// class supplied by an existing project.
//
// Implements: J-11@3/AC-13, J-11@3/AC-15.
func (c *Class) IsDataSourceService() bool {
	return c != nil && c.runtime != nil && (c == c.runtime.dataSourceClass || c == c.runtime.fileSystemClass)
}
