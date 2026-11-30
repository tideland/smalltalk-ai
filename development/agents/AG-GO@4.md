# AG-GO@4

- Identifier: AG-GO
- Version: 4
- Previous version: [AG-GO@3](AG-GO@3.md), retained unchanged
- Scope: Implementing J-04 using Q-04@1
- Status: Prepared implementation instructions

## Agent instructions

1. Read the repository rules, manifest, current plan, J-04@1, Q-04@1, ADR-04@1,
   ADR-02@3, ADR-03@2, J-04-00, and J-03-03. Inspect status/HEAD/toolchain and
   preserve all existing work. Use the actual current commit as the baseline.
2. Implement a small host execution package independent of CLI/GUI/provider APIs.
   Prefer standard-library context, synchronization, and channels. Keep the object
   core independent of the scheduler and database adapter. Native tasks/verifiers
   are trusted host code, not serialized functions or a security boundary.
3. Bound active work and pending requests. Specify admission errors, queue-full
   behavior, stable run IDs, observation/wait, cancellation, and shutdown. Reject
   invalid requests before task invocation. Resolve exact project-owned agent
   and query text revisions as provenance without executing them.
4. Hold serialized ownership of each borrowed project/runtime through admission
   reads, agent execution, result verification, and associated project operations.
   Parallelism must be between independent ownership domains. Coordinate external
   caller access by an explicit documented contract; do not make a blanket
   concurrency-safety claim for Runtime or Project.
5. Propagate cancellation/deadlines into task and verifier code. Join work before
   treating it as stopped or releasing its ownership. Define the terminal-state
   linearization point and race behavior. Do not promise forced interruption,
   rollback of native mutations, or cancellation of an already completed commit.
6. Require verification before success. Preserve causes and findings for agent,
   ownership, verifier, and cancellation failures. Record lifecycle/timing and
   immutable input references; return safe copies for concurrent observation.
   Leave durable history and automatic saves outside this increment.
7. Derive deterministic tests from every criterion. Use channels/barriers for
   concurrency control rather than sleeps. Cover missing/foreign inputs, limits,
   queued/active/verifier cancellation, deadlines, rejection/errors, terminal
   races, record observation, project isolation/serialization, and worker cleanup.
   Exercise an inherited native binding on a reopened bbolt project.
8. Refine the proposed ADR-04@1 through a new revision documenting actual semantics;
   retain historical decisions. Preserve bbolt production storage and the isolated
   SQLite implementation/experiment. Avoid new dependencies/schema changes unless
   a demonstrated acceptance requirement demands a documented minimal extension.
9. Follow AGENTS.md: English documentation, adjacent name-prefixed comments for
   every named function/method/type, exact declaration `Implements:` and acceptance
   test `Verifies:` references. Keep current plan/manifest status accurate and
   README product-focused. Do not rewrite immutable archive source files.
10. Format code. Run `go test ./...`, `go test -race ./...`, `go vet ./...`, and
    `go run ./cmd/ide --version`. Race checks use the supported native configuration;
    CGO-disabled builds are separate checks for darwin/arm64, linux/amd64, and
    windows/amd64. Compile all production packages, not only the currently small
    CLI. Use disposable output paths and report actual results/limitations.
11. Record inputs, actual baseline, toolchain, dependencies, agent information,
    changed files, decisions, tests, and residual limits in J-04-01. Update the
    plan and manifest, present the patch, and leave it uncommitted and unpushed.

## Version change

Version 4 replaces persistence implementation with cancellable/verifiable agent
runs. It adds scheduler/project ownership, bounded work, safe lifecycle observation,
cooperative cancellation, independent verification, and mandatory race evidence
for newly introduced concurrency. It does not introduce model-provider setup,
GUI/source execution, or concurrent access to the existing mutable object core.
