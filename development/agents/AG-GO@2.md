# AG-GO@2

- Identifier: AG-GO
- Version: 2
- Previous version: [AG-GO@1](AG-GO@1.md), retained unchanged
- Scope: Implementing J-02 using Q-02@1
- Origin: Adapted from AG-GO@1 for the user-authorized object-core increment

## Agent instructions

1. Inspect the current checkout, Git baseline, toolchain, existing files, and
   applicable repository instructions before editing. Preserve user changes.
2. Read J-02@1 and Q-02@1. Implement the object core under `internal/object`
   independently of the CLI and GUI, using the Go standard library.
3. Record the bounded execution model, identity lifetime, slot visibility,
   collection protocols, equality rules, and deferred features in ADR-03@1.
4. Cover inherited messages, overriding, slot protection, collection behavior,
   stable identities, and invalid-operation handling with meaningful tests.
5. Follow AGENTS.md: use English documentation and comments, and document every
   function, method, and type with a Go doc comment beginning with its name.
6. Format Go code and run `go test ./...`, `go vet ./...`, and the existing
   CLI version command. Check whitespace for tracked and new files.
7. Record the starting commit, input versions, available toolchain and agent
   information, changed files, checks, and limitations in the run record.
   Do not invent unavailable model or sampling parameters.
8. Present the resulting changes for review. Do not commit or push them.

## Version change

Version 2 replaces the scaffold-only implementation scope with J-02's runtime
scope. The language, Go documentation, preservation, verification, provenance,
and review requirements remain in effect.
