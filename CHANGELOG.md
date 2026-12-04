# Changelog

## [Unreleased]

### Added

- Select multiple Contexts in run order and pin each revision individually.
- Reuse accepted JSON results through `QueryInput documentJSON`. Result labels
  are optional and accepted executions receive generated identifiers.

- Use `Model completeWithContext:` to include the selected Context in a model
  request. The Class Browser lists the available `RunInput` messages.

- Configure a project data directory and use the FileSystem source service
  to read UTF-8 files or propose writes for approval. FileSystem appears under
  DataSource in the Class Browser.

- Edit, stage, save, and pin Context revisions in the Workbench. Runs record
  the selected revision and Smalltalk source explicitly chooses what to include
  in model prompts.
- Map nested JSON documents to Smalltalk objects with `fromJSON:` and
  `toJSON`. The Markdown demo uses a fixed document and supports successive
  reviews with revised editorial policies.

- Navigate and iterate a read-only JSON document by path, select
  subdocuments, serialize JSON values, and encode Smalltalk collections with
  `JSON encode:`.

- Use `Transcript show:` to display intermediate run output in the Transcript
  tab between Workspace and Inspector.

- Browse the read-only Model and JSON entries and their supported messages
  in the class tree.

- The OpenAI risk-review demo navigates a JSON subdocument, reports progress
  in Transcript, and returns a structured report with risks, mitigations,
  and a count.

- The class browser has dedicated Class Properties and All Methods tabs.
  All Methods shows each effective selector and identifies its defining class.

- Basic Integer arithmetic, ordering and decimal conversion, plus Unicode-aware
  String operations for processing query results. Both protocols appear in the
  Class Browser.

- Write Web UI logs directly to a file with `--log-file`. Run logs include
  submission and final status with the agent and query revisions.

- Browse staged queries and read-only agent definitions by identifier in the
  Project View. Switching staged queries keeps their editing drafts.
- Open the latest run and saved accepted results in Evaluations to see their
  outcomes and exact agent and query revisions.
- Provider and Model in Settings lists supported providers above the selected
  provider's configured models.

- OpenAI-backed ReviewNotes example using `Model complete:` with explicit run
  confirmation and durable provider and model provenance. The demo includes
  risk-review and follow-up queries that inherit the shared completion method.

- Collapsible branches in the Class Browser.
- Smalltalk lexical block closures with up to two arguments and lazy Boolean conditionals.
- Ordered collection and Set iteration with `do:` and Dictionary iteration with `keysAndValuesDo:`.
- A runnable getting-started example that copies an ordered collection and iterates over a Dictionary.

- A read-only built-in class hierarchy, protocol and method reference, and
  superclass picker in the Browser.
- Fixed-size Array, lazy Interval, shared collection transformations, and
  support for project classes that subclass OrderedCollection.

### Changed

- Show the read-only Model and JSON service entries under Object in the Class
  Browser.

- `JSON decode:` now returns a JSONDocument. Send `asObject` to obtain the
  whole document as ordinary Smalltalk objects.

- The tab-free Project panel opens on Project View. Settings switches the
  panel to Demo, Run Status, or Provider and Model.
- The Class Browser tree shows two levels initially and reveals one level
  per expansion. Larger disclosure controls show the current expansion state.

- Group Save Project with the other project actions and use full-width
  buttons in Settings.

- Use GitHub Light Spaced in the Workbench with more padding inside the tabs.

- Show the project filename in Project View and Project Files. Clarify project
  actions and the saved result name.

- The bundled example now loads ReviewNotes from the getting-started guide.

### Fixed

- Show selected run Contexts in an ordered list and allow removal of any entry.

- Increase the Context editor text size and line spacing.

- Show the active query revision, model, and execution phase in Run Status.
  Clarify cancellation and return to the open project without reopening it.

- Project View shows the project name above independently scrollable Queries,
  Agents, and Executions lists styled like the Class Browser. Long class names
  scroll horizontally in the Class Browser.

- Align Project panel text fields and the local-project list with its buttons.

- OpenAI diagnostics distinguish known API quota and rate-limit errors.

- When file logging is enabled, IDE startup logs identify missing OpenAI
  environment variables by name.

- New method headers start empty. Failed or cancelled source runs return
  ownership so coding can continue.
- Consistent row height and spacing in Project View and the Browser lists.
- Web workbench lifecycle logs are opt-in through `--log-file`.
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
