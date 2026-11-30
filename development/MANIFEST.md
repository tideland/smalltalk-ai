# Smalltalk AI development manifest

## Goal

Build a cross-platform IDE in Go for creating, composing, running, inspecting,
and versioning AI queries and agents as Smalltalk objects. Project workspaces
preserve objects and their relationships between uses. Development decisions,
requirements, implementation, and verification remain traceable in the repository.

The product is a local development environment for exploring AI behavior. A
production agent-hosting service, distributed orchestration, multi-tenancy, and
deployment infrastructure are outside the initial goal.

## Idea

Use an interactive object environment as the common model for queries, agents,
context, tools, results, and execution state. Classes and message sends provide
composition; private state and persistent identities let those objects evolve
without losing their relationships. Native Go adapters provide the current
execution boundary. Smalltalk source execution, model/tool integration, live
inspection, and a graphical workspace are capabilities to introduce incrementally.

Keep execution independent of the user interface. Prefer a single executable
for macOS, Linux, and Windows, with justified dependencies. The current project
store is embedded bbolt; the full SQLite alternative remains runnable in the
[development archive](archive/sqlite-project/README.md).

## Development approach

Evolve a working system through small, verifiable changes. Specify the next
increment's intent, behavior, acceptance criteria, and constraints before its
implementation; refine later plans from experience. Current specifications grow
with the software. Architectural decisions are recorded when actual work makes
them necessary, with earlier revisions retained as history.

Use versioned queries and agent instructions to make work reviewable and
reproducible. Record the input baseline, changes, and actual verification results.
Keep human review and control over commits and publication. Distinct design,
implementation, verification, and review responsibilities can be performed as
needed; this does not require an orchestration engine or parallel agents.

## Planning

The [plan index](plan/README.md) is the current roadmap and status entry point.
Each adopted `J-xx` job or `INC-xxxx` increment has its own record there. Retain
identifiers when plans change; record supersession instead of reusing IDs.
A planned item is not an implementation assignment until its scope and acceptance
criteria are prepared. Mark unknown scope explicitly rather than inventing it.

J-01 established the Go entry point, J-02 the native object core, and J-03 durable
project storage. The current patch implements J-03 with bbolt and is awaiting
review/commit. Later work adds cancellable/verifiable agent runs, the desktop project workflow,
and an end-to-end Smalltalk query whose result is saved. These later jobs retain
their roadmap titles but still need concrete implementation assignments.
[INC-0001](plan/INC-0001.md) establishes this documentation/traceability structure.

The earlier design's numbered INC examples were illustrative, not adopted work
items. They are not aliases for the J identifiers. INC-0001 is the first adopted
record in the separate increment sequence.

## Repository knowledge

| Location | Purpose |
| --- | --- |
| [plan/](plan/README.md) | Current job/increment records, status, dependencies, acceptance references |
| `jobs/` | Preserved versioned job specifications used as implementation inputs |
| `queries/` | Versioned requests and implementation assignments |
| `agents/` | Versioned instructions used for development work |
| `decisions/` | Architectural decisions and their retained revisions |
| `runs/` | Historical execution evidence and verification results |
| `spikes/` | Isolated, reproducible experiments |
| `archive/` | Preserved alternatives and instructions for possible reuse |

Current storage semantics are in [ADR-02@3](decisions/ADR-02@3.md); runtime,
identity, and native binding semantics are in [ADR-03@2](decisions/ADR-03@2.md).
The earlier records explain how those decisions evolved; they do not override
current decisions or imply that an old pending status remains current.

## Source traceability

Go declaration comments begin with the declaration name and explain behavior.
A separate paragraph records `Implements: J-xx@version/AC-xx` or
`Implements: INC-xxxx/AC-xx`, using the smallest relevant set of references.
A whole-job reference is suitable for shared scaffolding or support declarations.
Tests and executable examples use `Verifies:` with the acceptance criteria they
actually exercise. Test setup helpers may reference the job they support through
`Implements:`. Package comments can additionally identify applicable decisions.

Resolve identifiers through the plan index, then follow the record's versioned
specification and evidence links. Keep references current when behavior or tests
change. Historical archive sources remain unchanged; adjacent package documentation
provides their provenance and traceability.

README.md describes the product, its current use, and its requirements. This
manifest and the development records hold planning and history so readers do not
need access to an earlier conversation. Permanent maintenance rules are in
[AGENTS.md](../AGENTS.md).
