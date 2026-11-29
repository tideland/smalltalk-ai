# smalltalk-ai

An incremental Go implementation of the Smalltalk AI IDE.
The `cmd/ide` entry point provides version output and help. The object core under
`internal/object` supports native methods, class inheritance, private instance
slots, and Dictionary, Set, and OrderedCollection objects.

Requires Go 1.27 or later. There are no external dependencies.

```sh
go test ./...
go run ./cmd/ide --version
go run ./cmd/ide --help
```

The current version output is `ide dev`. Running without arguments displays help.
The object core is currently exercised through Go tests and an executable
example. It is independent of the CLI and future GUI. Smalltalk source parsing,
persistence, agent execution, and a graphical workspace are planned later steps.

The query, agent instructions, and run records are in
[`development/`](development/). The current increment is
[J-02: Object core and collections](development/jobs/J-02@1.md), with runtime
semantics recorded in [ADR-03@1](development/decisions/ADR-03@1.md).

The next prepared increment is
[J-03: Save and reopen projects](development/jobs/J-03@1.md). Its
[implementation assignment](development/queries/Q-03@1.md) covers persistent
object graphs, versioned query/agent definitions, and atomic project saves.
Database evaluation and implementation are pending.

Run the native query example with:

```sh
go test ./internal/object -run ExampleRuntime -v
```

License: [BSD 3-Clause](LICENSE).
