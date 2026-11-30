# smalltalk-ai

An incremental Go implementation of the Smalltalk AI IDE.
The `cmd/ide` entry point provides version output and help. The object core under
`internal/object` supports native methods, class inheritance, private instance
slots, and Dictionary, Set, and OrderedCollection objects. `internal/project`
saves and reopens local projects in bbolt databases.
`internal/agent` executes bounded, cancellable native tasks with mandatory result
verification and inspectable in-memory run records.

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
Close the current owner before reopening the same database. Smalltalk source
parsing and a graphical workspace remain future work.

Agent execution is also a Go host API:

- `agent.New(agent.Config{Workers: 2, Queue: 16}, projects...)` borrows open
  projects exclusively until shutdown. Limits must be positive.
- `Submit(ctx, agent.Request{...})` selects exact agent/query revision identities,
  project-owned inputs, a context-aware task, and a mandatory verifier.
- `Run.Snapshot()` returns copied metadata; `Run.Wait(ctx)` waits for completion.
  Cancelling a waiter does not cancel its run. `Run.Cancel(cause)` cancels the run.
- `Shutdown()` rejects submissions, cancels work, joins workers, and releases
  ownership. Projects stay open and caller-owned.

Tasks from independent projects can run in parallel. Runs sharing a project or
runtime are serialized through verification. Do not access borrowed projects or
runtimes outside callbacks until shutdown returns, and do not close them from
callbacks. Both stored text revisions are provenance; native callbacks execute
explicitly and source text is not interpreted. Missing revisions and foreign
inputs fail under project ownership before callbacks run. Submission itself is
nonblocking; a full queue returns `agent.ErrFull`.

Only a `Succeeded` record means that verification passed. Cancellation is
cooperative: callbacks must return and join their child work before ownership can
be released. Uncooperative callbacks delay shutdown. Runs do not automatically
save, retain durable history, or roll back native mutations on failure/cancellation.

Development goals, architecture, and planning are described in the
[development manifest](development/MANIFEST.md).

Run the native query example or the real process-restart test with:

```sh
go test ./internal/object -run ExampleRuntime -v
go test ./internal/project -run TestProcessRestart -v
```

License: [BSD 3-Clause](LICENSE).
