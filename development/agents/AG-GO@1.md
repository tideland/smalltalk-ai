# AG-GO@1

- Identifier: AG-GO
- Version: 1
- Scope: Implementing J-01 using Q-01@1
- Origin: Working instructions derived from the user's request for this run

## Agent instructions

1. Before making changes, inspect the branch, working tree, starting commit,
   remote, existing files, and applicable repository instructions.
2. Preserve existing files and user changes. Use the module path
   `github.com/tideland/smalltalk-ai` and the local Go toolchain.
3. Create a small scaffold using the Go standard library: `go.mod`,
   `cmd/ide`, version output via `--version`, a CLI test, and a short README.
   Do not implement additional IDE features yet.
4. Format Go code with `gofmt`. Run `go test ./...` and
   `go run ./cmd/ide --version`, and check the diff for formatting errors.
5. Record Q-01@1 and these instructions, AG-GO@1, as versioned inputs.
   Document the starting commit, toolchain version, input versions, all changed
   files, and actual verification results in the run record.
6. Show the complete diff, including new files, for review.
   Do not create a commit or push changes.
7. Always write documentation and code comments in English, as requested in
   the user's follow-up instruction and recorded in the root `AGENTS.md`.
8. Document every exported and unexported function, method, and type using Go
   doc comments immediately before their declarations. Start each comment with
   the declared name and explain its purpose and relevant behavior in complete
   sentences, as required by the additional follow-up instruction.
