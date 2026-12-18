package object

import "errors"

// ErrFileCapability indicates an attempt to persist a run-scoped file receiver.
var ErrFileCapability = errors.New("file paths and streams are confined to their run")

// fileCapability marks a transient file receiver.
//
// Implements: J-13@1/AC-08, J-13@1/AC-09.
type fileCapability struct{}

// installDataSources creates transient service classes outside the persistent registry.
// They provide class-side host operations and have no durable instances.
//
// Implements: J-11@3/AC-13, J-11@3/AC-15, J-13@1/AC-08, J-13@1/AC-09, J-17@1/AC-01.
func (r *Runtime) installDataSources(root *Class) {
	r.dataSourceClass = &Class{runtime: r, name: "DataSource", superclass: root, builtin: true, sealed: true, abstract: true}
	r.fileSystemClass = &Class{runtime: r, name: "FileSystem", superclass: r.dataSourceClass, builtin: true, sealed: true}
	r.fileStreamClass = &Class{runtime: r, name: "FileStream", superclass: r.services["Stream"], builtin: true, sealed: true}
}

// IsDataSourceService identifies a host service class rather than a same-named
// class supplied by an existing project.
//
// Implements: J-11@3/AC-13, J-11@3/AC-15, J-13@1/AC-09.
func (c *Class) IsDataSourceService() bool {
	return c != nil && c.runtime != nil && (c == c.runtime.dataSourceClass || c == c.runtime.fileSystemClass || c == c.runtime.fileStreamClass)
}

// NewFileCapability creates a transient path or stream receiver.
//
// Implements: J-13@1/AC-08, J-13@1/AC-09, J-16@14/AC-50, J-17@1/AC-01.
func (r *Runtime) NewFileCapability(class string) *Object {
	if class == "ReadStream" || class == "WriteStream" {
		return r.newObject(r.services[class], fileCapability{})
	}
	if class == "FileStream" {
		return r.newObject(r.fileStreamClass, fileCapability{})
	}
	return r.newObject(r.fileSystemClass, fileCapability{})
}
