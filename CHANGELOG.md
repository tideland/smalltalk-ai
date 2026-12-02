# Changelog

## [Unreleased]

### Added

- OpenAI-backed ReviewNotes example using `Model complete:` with explicit run
  confirmation and durable provider and model provenance.

- Collapsible branches in the Project tree and class hierarchy.
- Smalltalk lexical block closures with up to two arguments and lazy Boolean conditionals.
- Ordered collection and Set iteration with `do:` and Dictionary iteration with `keysAndValuesDo:`.
- A runnable getting-started example that copies an ordered collection and iterates over a Dictionary.

- A read-only built-in class hierarchy, protocol and method reference, and
  superclass picker in the Browser.
- Fixed-size Array, lazy Interval, shared collection transformations, and
  support for project classes that subclass OrderedCollection.

### Changed

- The tab-free Project panel opens on the project tree. A Settings menu switches
  the panel to Demo or Run Status.
- Project and Browser trees show two levels initially and reveal one level per
  expansion. Larger disclosure controls show the current expansion state.

- Group Save Project with the other project actions and use full-width
  buttons in Settings.

- Use the GitHub Light Spaced theme throughout the workbench.

- Show the project filename in Settings and clarify project actions, the
  Structure tab, and the saved result name.

- The bundled example now loads ReviewNotes from the getting-started guide.

### Fixed

- OpenAI diagnostics distinguish known API quota and rate-limit errors.

- IDE startup logs identify missing OpenAI environment variables by name.

- New method headers start empty. Failed or cancelled source runs return
  ownership so coding can continue.
- Consistent row height and spacing in the Project tree and Browser lists.
- Web workbench lifecycle logs always go to process stderr.
- Scrolling past the end of a workbench panel no longer shifts the browser page.

## J-06 — 2026-12-01 (`71594bc`)

### Added

- A Smalltalk interpreter for source-defined classes, methods, and workspace
  expressions, with source locations for errors and bounded execution.
- A class, protocol, and method browser with separate editors for method source
  and workspace expressions. Class and workspace changes can be staged as
  immutable revisions.
- Execution of exact staged source revisions, with result verification, an
  Inspector preview, and an evaluation trace. Verified results can be accepted
  under a name and saved explicitly with their execution provenance.
- Restoration of saved source methods from their exact revisions when a project
  is reopened.
- A local ArchitectureReview example and a getting-started guide for building
  and running a query class.

## J-05 — 2026-11-30 (`871c3ad`)

### Added

- A local Web UI embedded in the IDE executable and launched with `--web`.
- Project creation, opening, saving, and closing from the browser, with an
  explicit save or discard workflow for staged changes.
- Dockview panels with layout restoration and reset, CodeMirror editing with
  browser-local drafts, and live project and execution notifications.

## J-04 — 2026-11-30 (`d098e57`)

### Added

- A bounded runner for native agent tasks, with cancellation, deadlines, and
  mandatory result verification.
- Inspectable run records that identify the exact query and agent revisions
  used. Runs sharing a project are serialized, while independent projects can
  execute concurrently.

## J-03 — 2026-11-30 (`7f7012e`)

### Added

- Local project databases with explicit create, save, close, and reopen
  operations. Storage uses embedded bbolt and works without CGO.
- Atomic saves of named roots, object graphs, and immutable query and agent
  revisions. Reopening preserves project-scoped object identities, shared
  references, and cycles, and restores registered native methods.

## J-02 — 2026-11-29 (`5cdd374`)

### Added

- A native Smalltalk object runtime with stable identities, class inheritance,
  message dispatch, and private instance slots.
- Dictionary, Set, and OrderedCollection objects.

## J-01 — 2026-11-29 (`d28bc49`)

### Added

- The initial Go module and `cmd/ide` command with usage and version output.

## Initial repository — 2026-11-29 (`7576906`)

### Added

- The BSD 3-Clause license.
