# Changelog

## [Unreleased] — J-20

### Added

- Review recent executions in Evaluations, including successful Model,
  ACP Agent, MCP and HTTP interactions. Clear history without affecting
  saved results.
- Capture values in Smalltalk with `Diagnostics inspect:` and
  `Diagnostics inspect:named:`.
- Inspect application callbacks from the title bar or error dialog.
  Direct launches can opt in with `--run --diagnostics`.

### Changed

- Export Library and Import Library replace individual class files. Save
  one or more staged classes with optional Briefs in a `.stai.json` file
  under the shared `files/` directory.
  Review conflicts and stage the selected items together.

- Diagnostics replaces Debugger. Select a failure frame to see its
  executing source and inspect values captured before rollback.

### Fixed

- **Run Workspace** now evaluates the current expression and opens **Run Output**.
  The previous button only tried to navigate to **Run Status**.

### Removed

- Removed the former demo's abstract `Markdown` class and superclass
  migration. Projects can now define their own `Markdown` class.

## J-19 — 2026-12-22 (`d0e3b42`)

### Added

- Add instance variables to staged classes while preserving existing values and subclass instances.

- Open the class under the caret with Cmd-Enter or Ctrl-Enter in a method or Workspace.

- Decode, inspect, save and write JSON, CSV and Markdown documents.
  Process larger CSV files one record at a time.
- Export one staged class and preview its import into another project.
- Export calculator history as CSV with explicit file approval.
  DemoBank displays the Report section of Markdown answers.

### Changed

- Encoding groups encoders, decoders and documents by role. Recreate
  older pre-beta projects if their class layout conflicts.

## J-18 — 2026-12-20 (`748907a`)

### Added

- Navigate from the method breadcrumb to the current class or a superclass.
  Command-click or Ctrl-click class names to open `yourself`.
- Refresh the local executable and DemoBank starter with `make dist`.
  The previous pair is backed up alongside the new build.

- Stage DemoTableCalculator independently. Calculate offline, select stored
  results by name and reuse exact values after saving and reopening.
- Convert numeric text and numbers to exact or explicitly rounded Decimals.
  Inspect the actual class with `className`.
- Display typed rows with column and cell formatting in UITable. Select
  with the mouse or keyboard, replace rows and clear the table.

### Changed

- DemoTableCalculator clears the entry fields and restores default types
  and operation after success. Failed calculations retain the draft.

- DemoBank displays right-aligned signed dollar amounts and shows booking
  details offline when a row is selected.

## J-17 — 2026-12-18 (`1058403`)

### Added

- Discover MCP tools from Smalltalk with `tools`, `toolNames` and
  `descriptionFor:`. Inspect names, descriptions and schemas without
  invoking a tool.
- Read method contracts and Smalltalk usage in the built-in browser.
  DemoBank methods now explain their purpose in the source.
- Highlight Smalltalk source, match brackets, indent blocks and mark
  selected identifiers. Hover over a red underline for a syntax error.
  The Debugger shows read-only source for matching run diagnostics.
- Open Settings beside the close button in a running application. Configure
  models, register and test ACP agents, or repair project MCP connections
  without losing your place. Travel shows **Search with Agent** as soon
  as a default agent is available and a statement is loaded.
- Launch a saved project in the Workbench or run a named entry directly.
  Create independent working copies with `--copy-from`. Build an executable
  and a matching DemoBank database with `make distribution`.
- Build full-screen applications with fixed grids, tabs, menus, nested
  dialogs, tables, CodeMirror source editing, Markdown and local Mermaid
  diagrams. Review and answer ACP Agent forms during a callback.
- Print through `printOn:`, `WriteStream` and `String streamContents:`.
  Use Character literals, integer padding and bases, fixed decimal places,
  dynamic Arrays and named or positional `format:` fields.

### Changed

- Workbench AI mode now has separate Models and Agents tabs.
- DemoBank shows a scrollable ledger, Questions and Travel tabs and
  restores the saved statement and savings on reopen.
- Use a Character for `nextPut:` and a String for `nextPutAll:`. The new
  Character class changes the pre-beta kernel. Create fresh projects.

### Fixed

- Hide empty MCP results. DemoBank preselects Kiwi, identifies it in
  Travel and offers Agent search only when an ACP agent is configured.
- A failed or cancelled application action preserves earlier completed
  edits. A failed direct save leaves the application available for retry.

## J-16 — 2026-12-15 (`df09e76`)

### Added

- Divide exact numbers with `/` and work with reduced Fractions. Float
  fraction conversions now return numbers. Use `numerator` and `denominator`
  in place of collection indices. Division and reciprocals reject zero.
- Parse individual numbers and calendar values from a String-backed
  ReadStream or FileStream. Failed reads leave the cursor unchanged.
- Share numeric operations through Number. Square integers and decimals
  directly, raise them to nonnegative integer powers and use square roots
  and trigonometry across numeric types.
- Configure providers and ACP agents in AI → Models without restarting STAI.
  Discover compatible models, choose defaults and remove registrations.
  Provider keys entered in the Workbench stay in memory.
- Explore 120 dollar bookings and $1,860 in savings. Ask for one of
  160 other currencies using historical rates for each booking date.
  Search Kiwi.com via MCP and compare USD fares locally with savings.
- Find Agent, Agents, AgentSession and MCP in the Classes tree under AI.
- Configure local ACP agents alongside direct models. Send a Prompt with
  `Agent complete:` or reuse a session in a run or across panel callbacks.
  Inspect configured aliases in AI → Models.
- Explore a synthetic bank statement in DemoBank with MCP, editable Briefs,
  progress updates, JSON extraction and follow-up questions.
- Find the JSON classes under Encoding.
- Use binary64 Float, counted Bag collections and UTC Date, DateTime, Time
  and Duration values. Save them with the project.
- Declare shared class variables in Details or source. Explore their
  lifetime in the [shared counter walkthrough](docs/workbench.md#shared-counter).
- Send HTTP requests and handle a single loopback request from Smalltalk.

### Changed

- Pre-beta projects require the current kernel hierarchy. Start a fresh
  project for DemoBank, the only bundled demo. The standalone Daily Plan
  fixture server has been retired. Re-register providers if an older
  settings file contains only a list of IDs.
- Replace Prompt text assembly with `Prompt new task:`, `input:text:`,
  `brief:`, `rule:` and `output:`. Update existing Prompt source using the
  [migration guide](docs/ai.md#updating-existing-source).
- Use JSONEncoder and JSONDecoder alongside JSONDocument under Encoding.
  Replace sends to the retired top-level `JSON` receiver.

### Fixed

- Show specific ACP registration errors in the wizard and retain the
  current step for corrections. Check the executable before launch settings.
- Identify authentication failures by ACP agent name. DemoBank keeps the
  statement open and offers separate agent and model flight searches.
- Keep DemoBank open when flight tool discovery fails. Explain HTTP 403
  browser challenges and allow another search without fetching the statement.

## J-15 — 2026-12-11 (`580c938`)

### Added

- Manage project MCP connections, inspect tools, and call them from Smalltalk.

### Changed

- Build, install, and launch the IDE as `stai`.
- Switch the left Workbench tabs between Classes, AI, and Run. The top bar shows
  the active project and keeps Project Manager available in every mode.
- Stage examples directly from the Demos dropdown.

### Fixed

- Match internal Smalltalk dialogs to the Workbench’s Nord styling.

## J-14 — 2026-12-10 (`5dbc9ff`)

### Added

- Run staged Smalltalk `TestCase` methods individually, by class, or as a
  project suite. See technical test results in Evaluations.
- Promote out-of-range integers to `LargeInteger` and support exact Decimal
  arithmetic, seven rounding modes, and persistence for both numeric types.
- Refer to project roots directly by name in Smalltalk source. Find
  `assignRoot:` and `rootAt:` in the Object reference.
- Create an independent project from a selected project's saved database.
- Import and export Brief histories as UTF-8 JSON. Overwrite or delete active
  Briefs while keeping saved execution references readable.
- Merge guidance from two Briefs into an editable, model-assisted draft.
  The merge prompt requests an uppercase `UNRESOLVED ISSUES` heading
  followed by a blank line when issues remain.
- Build modal Smalltalk interfaces with a grid, inputs, buttons, lists,
  indicators, and progress.

### Changed

- Start the IDE with `--data-dir`, which contains `projects/` and `briefs/`.
  Remove Data Sources from Settings.
- Show project classes by name and inheritance in Project View. Generate
  staging IDs automatically and display instance variables separated by
  spaces in Details.
- Provide a short HelloWorld quickstart and separate guides for the
  Workbench, AI, internal UI, unit testing, and bundled demos.

### Fixed

- Improve the modal close button's contrast and use white labels by default
  on interactive buttons.

## J-13 — 2026-12-09 (`caf8634`)

### Added

- Delete closed project databases from Project Manager after confirmation.
- Fail a Smalltalk run with a developer diagnostic using `error:`.
- Create project classes, install Smalltalk methods during a run, and bind
  mutable instances to write-once project roots.
- Navigate the data directory with FileSystem and read or propose UTF-8
  writes through FileStream. Directory creation also requires approval.

### Changed

- Set an optional class revision identifier in the New Class dialog.
- Show Class Definitions and Executors in Project view. Stage class changes
  without a Kind selector. Show revision controls in Class Details and the
  selected method in the editor toolbar.
- Open a class at its run method when loading it for the first time, when present.
- Widen Project Manager to accommodate longer project names.
- Rename versioned prompt Contexts to Briefs in the Workbench and Smalltalk.
  Existing project data and Smalltalk source remain compatible.
- Show Contexts in a list and keep the open project and creation controls
  visible in Project Manager.
- Show Context learning progress and the staged revision in Run Status.
- Edit Context revisions in the main Workbench Editor tab.
- Show active run status and elapsed time in the Workbench header and Run Status.
- Keep Models and Run Status in their dedicated tabs and simplify Settings.
- Group the bundled Markdown classes below an abstract Markdown parent.

### Fixed

- Return to the Project panel after staging a demo.
- Show background Context learning activity and outcomes in Evaluations.

## J-12 — 2026-12-06 (`2008357`)

### Added

- Attach ordered Context references to individual Prompts and pin exact revisions.
- Accepted executions receive generated identifiers.
- Compose a `Prompt` with appended text and ordered named or pinned Contexts.
  `Model complete:` accepts the Prompt or a String. Accepted runs record the
  model and exact Context revisions for each completion.
- Register OpenAI connections with session credentials and discover models
  on demand. A query can choose the connection and model for each completion.
- Run up to four foreground completions per execution and follow model output
  in the read-only Run Output tab, which also shows the returned result.
- Create and revise Contexts from Smalltalk. Verified changes enter staging
  when the run finishes. Enable Learn per Context to stage background
  improvements with revision provenance.

### Changed

- Match input heights, show entry points in a scrolling list, and give built-in
  references, Inspector, and Evaluations an editor-sized surface.
- Sort class trees, protocols, and methods alphabetically. Reorder and rename
  the left tabs, improve tab contrast, and align Definition Properties controls.
- Manage local projects in one dialog and keep the existing list visible when
  creating a project. Browse Query and Context references without switching
  tabs. Align editor and output backgrounds.
- Use Nord Spaced throughout the Workbench. Group browser references under
  Object, SmalltalkAI, and AI, and display Transcript in its own scrolling tab.
- Launch staged Smalltalk `run` entry points from Run Status. Programs select
  models and Contexts per completion. Accepting results uses generated names.
- Consolidate the left Workbench into six tabs and migrate saved layouts. Create and open projects from dialogs in the Project menu.

## J-11 — 2026-12-04 (`ad45019`)

### Added

- Configure a project data directory and use the FileSystem source service
  to read UTF-8 files or propose writes for approval. FileSystem appears under
  DataSource in the Class Browser.
- Edit, stage, save, and pin Context revisions in the Workbench. Runs record
  the selected revision and Smalltalk source explicitly chooses what to include
  in model prompts.
- Map nested JSON documents to Smalltalk objects with `fromJSON:` and
  `toJSON`. The Markdown demo uses a fixed document and supports successive
  reviews with revised editorial policies.

### Changed

- Show the read-only Model and JSON service entries under Object in the Class
  Browser.

### Fixed

- Show selected run Contexts in an ordered list and allow removal of any entry.
- Increase the Context editor text size and line spacing.
- Show the active query revision, model, and execution phase in Run Status.
  Clarify cancellation and return to the open project without reopening it.

## J-10 — 2026-12-03 (`8e30bb5`)

### Added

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

### Changed

- `JSON decode:` now returns a JSONDocument. Send `asObject` to obtain the
  whole document as ordinary Smalltalk objects.
- The tab-free Project panel opens on Project View. Settings switches the
  panel to Demo, Run Status, or Provider and Model.
- The Class Browser tree shows two levels initially and reveals one level
  per expansion. Larger disclosure controls show the current expansion state.
- Use GitHub Light Spaced in the Workbench with more padding inside the tabs.
- Show the project filename in Project View and Project Files. Clarify project
  actions and the saved result name.

### Fixed

- Project View shows the project name above independently scrollable Queries,
  Agents, and Executions lists styled like the Class Browser. Long class names
  scroll horizontally in the Class Browser.
- Align Project panel text fields and the local-project list with its buttons.
- When file logging is enabled, IDE startup logs identify missing OpenAI
  environment variables by name.
- Consistent row height and spacing in Project View and the Browser lists.
- Web workbench lifecycle logs are opt-in through `--log-file`.

## J-09 — 2026-12-02 (`529f928`)

### Added

- Run the OpenAI-backed ReviewNotes example with explicit confirmation and
  durable provider and model provenance.

### Changed

- Use the tab-free Project tree and switch to Demo or Run Status in Settings.
- Initially show two levels in the Project tree and Class Browser and reveal
  one level at a time with larger disclosure controls.

### Fixed

- OpenAI diagnostics distinguish known API quota and rate-limit errors.

## J-08 — 2026-12-01 (`72de55b`)

### Added

- A read-only built-in class hierarchy, protocol and method reference, and
  superclass picker in the Browser.
- Fixed-size Array, lazy Interval, shared collection transformations, and
  support for project classes that subclass OrderedCollection.

## J-07 — 2026-12-01 (`72de55b`)

### Added

- Smalltalk lexical block closures with up to two arguments and lazy Boolean conditionals.
- Ordered collection and Set iteration with `do:` and Dictionary iteration with `keysAndValuesDo:`.
- A runnable getting-started example that copies an ordered collection and iterates over a Dictionary.

### Changed

- Group Save Project with the other project actions and use full-width
  buttons in Settings.
- The bundled example now loads ReviewNotes from the getting-started guide.

### Fixed

- New method headers start empty. Failed or cancelled source runs return
  ownership so coding can continue.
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
