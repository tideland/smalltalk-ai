# smalltalk-ai

Go project scaffold for `github.com/tideland/smalltalk-ai`.
The `cmd/ide` entry point currently provides version output and help.

Requires Go 1.27 or later. There are no external dependencies.

```sh
go test ./...
go run ./cmd/ide --version
go run ./cmd/ide --help
```

The current version output is `ide dev`. Running without arguments displays help.
Additional IDE features have not been implemented yet.

The query, agent instructions, and run record for J-01 are in
[`development/`](development/). License: [BSD 3-Clause](LICENSE).
