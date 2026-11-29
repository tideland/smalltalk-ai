# AG-GO@3

- Identifier: AG-GO
- Version: 3
- Previous version: [AG-GO@2](AG-GO@2.md), retained unchanged
- Scope: Implementing J-03 using Q-03@1
- Status: Prepared instructions for the next implementation run

## Agent instructions

1. Inspect the checkout, Git baseline, toolchain, and repository instructions.
   Read J-03@1, Q-03@1, ADR-02@1, ADR-03@1, and the J-02 run record. Preserve
   user changes and all historical input versions.
2. Evaluate SQLite and a suitable Go driver through current primary documentation
   and a bounded local spike. Document the exact driver version, licensing,
   dependency implications, CGO requirements, platform builds, transactions,
   backup considerations, and write-concurrency limits. Choose on evidence and
   write a new ADR-02 revision; do not label a candidate as verified in advance.
3. Keep persistence under `internal/project`. Add only the necessary trusted
   snapshot/restore support to `internal/object`. Keep the dependency direction
   from project storage to the object core; the object core must not import its
   database adapter, CLI, or GUI.
4. Use explicit creation/opening and schema versioning. Preserve graph identity,
   private state, collections, and versioned query/agent text. Represent native
   methods using stable versioned bindings resolved for the destination runtime.
   Reject unsupported behavior instead of dropping it or serializing closures.
5. Save each complete project update atomically. Validate restored data before
   exposing it. Release storage resources, preserve the last committed state
   after failures, and reject unsupported schemas without rewriting them.
6. Derive meaningful tests from every J-03 acceptance criterion. Include a real
   process-restart check, shared and cyclic references, object keys, equality,
   fresh identity allocation, inherited native execution, revision immutability,
   project isolation, and a deterministic failure during a write transaction.
7. Follow AGENTS.md: use English documentation and comments; document every
   function, method, and type with a Go doc comment beginning with its name.
8. Format changed Go code. Run `go test ./...`, `go vet ./...`, and
   `go run ./cmd/ide --version`. Cross-build the application/packages for macOS,
   Linux, and Windows with CGO disabled. Use disposable output paths and report
   the actual target architectures, commands, and results. Run race checks only
   if the implementation introduces concurrency; do not imply that those checks
   make the J-02 runtime safe for concurrent use.
9. Update the README and any required decision revisions. Record exact inputs,
   baseline, dependencies, available agent information, changed files, limitations,
   and actual verification results in the J-03 implementation run record.
10. Present the patch for review. Do not commit or push it.

## Version change

Version 3 replaces the J-02 object-core scope with J-03 project persistence.
It permits a justified database dependency and adds restoration, native-binding,
transaction, process-restart, and platform-build evidence requirements. Earlier
agent versions and their run records remain unchanged.
