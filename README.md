# smalltalk-ai

An incremental Go implementation of the Smalltalk AI IDE.
The `cmd/ide` entry point provides a local Web UI, version output, and help. The object core under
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

Start the local workspace with an existing project directory:

```sh
go run ./cmd/ide --web --projects /path/to/projects --port 8080
```

Open the complete capability URL printed by the executable. It binds only to
127.0.0.1 and serves all assets locally. Omit `--port` to choose an available port.
Press Ctrl+C to stop; shutdown does not automatically save. The project directory
must be controlled by you. The browser selects direct regular `.db` files there;
creating a project never overwrites an existing file. No upload or recursive file
browser is provided. Tabs using the same launch URL share one project workspace.

The Project, Definition Editor, and Activity panels can be docked, split, and
arranged as tabs. Their tool containers persist; Close document clears a document
after protecting modified text. Choose kind, identifier, and revision explicitly
when loading or staging a definition. Stage creates an immutable revision in
project memory. Save staged project commits it durably. Editing alone does neither.
To change already-staged text, select a new revision number. Close requires
explicit discard of staged changes. Errors leave editing buffers available.

Browser-local drafts retain text/identity separately from the saved panel layout.
Reset layout retains editor state and undo while rebuilding the panels; corrupt
layouts fall back to defaults. Use a fixed port to reuse the same browser storage
across server restarts. Draft recovery does not recover project changes lost by
unsaved shutdown. Browser revisions must contain valid UTF-8 text.

Activity observes copied native run metadata. Disconnecting the browser never
cancels a run. Cancel run signals cancellation; Release execution also joins the
runner and returns project ownership. While execution owns a project, even after
terminal completion, save/close/revision access remains busy until release. Native
runs currently start through the Go host API; source execution remains future work.

Browser acceptance tests are supplied but have not passed in the restricted
implementation environment. Frontend development/build instructions are in
[frontend/README.md](frontend/README.md); ordinary Go builds use retained embedded
assets and require neither Node nor npm.

Project storage is also available as a Go host API:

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
parsing and execution remain future work.

The coordinated `internal/workspace` host service owns one project and serializes
create/open, immutable revision staging, save, and explicit discard/close. It blocks
project access while its native runner borrows the project, including after runs
become terminal. `Release` joins runner shutdown before returning project access;
service `Shutdown` joins execution and closes storage without saving. Browser buffers remain separate from staged project state.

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
