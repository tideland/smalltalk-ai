# smalltalk-ai

An incremental Go implementation of the Smalltalk AI IDE.
The `cmd/ide` entry point provides version output and help. The object core under
`internal/object` supports native methods, class inheritance, private instance
slots, and Dictionary, Set, and OrderedCollection objects. `internal/project`
saves and reopens local projects in bbolt databases.

Requires Go 1.27 or later. Project storage uses pinned `go.etcd.io/bbolt v1.5.0`
in pure Go; no database executable, native database library, or CGO is required.

```sh
go test ./...
go vet ./...
go run ./cmd/ide --version
go run ./cmd/ide --help
```

The current version output is `ide dev`. Running without arguments displays help.
Project storage is currently a Go host API, independent of the CLI and future GUI:

- `project.Create(path, bindings)` exclusively creates and saves an empty project.
- `project.Open(path, bindings)` opens an existing project and validates its data.
- `Runtime`, `SetRoot`, `Root`, and `DeleteRoot` manage the in-memory object graph.
- `PutRevision` and `Revision` store immutable query/agent text revisions.
- `Save` atomically commits graph state, roots, allocation state, and revisions.
- `Close` releases storage without saving pending changes.

Project IDs scope stable class/object IDs. Shared references, cycles, private
slots, primitive values, and all three collection types survive reopening.
Successful saves retain the allocation high-water mark even for discarded
objects. Native methods need versioned descriptors installed with
`Runtime.DefineBoundMethod` and trusted adapters supplied again when reopening;
unregistered Go closures cannot be saved. Unsupported schemas, malformed state,
and unresolved bindings return errors before exposing a runtime.

Use one owner per database path and serialize project/runtime operations.
Failed saves retain the last committed database and leave pending memory edits
available. Unsaved state is lost on close or restart. An open project holds an
exclusive file lock; another open returns `ErrLocked` after a one-second wait.
Close the current owner before reopening the same database. Concurrent agent
execution, Smalltalk source parsing, and a graphical workspace remain future work.

Development goals, architecture, and planning are described in the
[development manifest](development/MANIFEST.md).

Run the native query example or the real process-restart test with:

```sh
go test ./internal/object -run ExampleRuntime -v
go test ./internal/project -run TestProcessRestart -v
```

License: [BSD 3-Clause](LICENSE).
