# Smalltalk AI development manifest

## Goal

Smalltalk AI (STAI) is an interactive environment for composing, running
and improving reusable workflows with Models, ACP Agents, Briefs and MCP
services. Users write Smalltalk glue to prepare prompts, coordinate work,
validate replies, transform data and present results. Workflows may also
run without AI. The Workbench supports development and inspection.
Project workspaces preserve objects and their relationships between uses.
Development decisions, requirements and verification remain traceable.

The local environment supports batch work and internal interactions.
[J-17](plan/J-17.md) extends these with full-screen applications and direct
launch using the same runtime. Production agent hosting, distributed
orchestration and multi-tenancy are outside the goal.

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

The selected J-05 interface is a Web UI served by the Go executable, with embedded
templates and browser assets. Dockview supplies docked panels, tabs, split views,
and layout restoration. Its panel containers and active editors must survive
targeted content updates. The supporting implementation choices are recorded in ADR-05@2 and J-05@1;
exact frontend versions and assets are now retained under ADR-05@3. The adopted direction
and technical consequences are in [ADR-05@1](decisions/ADR-05@1.md).

## Development approach

> Every new language or runtime capability must enable or substantially simplify a concrete STAI application.

Start with the user's workflow and the result they need. Explain what
existing Smalltalk code and libraries can already do, where they fall short
and how the application will demonstrate the improvement. Keep application
policy in Smalltalk and justify any new native support in the job record.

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
project storage. J-03 with bbolt and INC-0001 are reviewed and committed at
`7f7012ed74a05489c07f0af0f122e32312d0396c`. J-04 implements bounded,
cancellable native agent runs with mandatory verification and is committed at
`d098e57082cdc5d6918d55ea755e4b064eeb08af`; separate review/publication state was
not independently checked. J-05 has a versioned assignment and implemented embedded Web UI with verified
service/HTTP behavior and reproducible frontend assets. Real browser acceptance
is blocked by execution restrictions; see [J-05-01](runs/J-05-01.md). J-05 is committed locally at `871c3adeb9fdd89c79d44fcf252f47a6cd9a805c`;
remote publication and separate human review were not independently checked.
J-06 has a [versioned assignment](jobs/J-06@1.md) for bounded Smalltalk source
execution through verification and explicit saved results, with a browser inspired
by the project/protocol/method/editor/workspace sketch. Its implementation and
verification limits are recorded in [J-06-01](runs/J-06-01.md) and
[J-06-02](runs/J-06-02.md). The owner reports testing Chrome and initially accepts
Firefox, WebKit, and Safari. J-06 is committed at `71594bc`; separate human review
was not independently checked.
[INC-0001](plan/INC-0001.md) establishes this documentation/traceability structure.

The earlier design's numbered INC examples were illustrative, not adopted work
items. They are not aliases for the J identifiers. INC-0001 is the first adopted
record in the separate increment sequence.
[INC-0002](plan/INC-0002.md) adds host-managed application settings under
the active application owner. Provider and agent preferences belong to the
data directory. MCP changes remain staged with the project.

## Repository knowledge

| Location | Purpose |
| --- | --- |
| [plan/](plan/README.md) | Current job/increment records, status, dependencies, acceptance references |
| `jobs/` | Preserved versioned job specifications used as implementation inputs |
| `queries/` | Versioned requests and implementation assignments |
| `agents/` | Versioned instructions used for development work |
| `decisions/` | Architectural decisions and their retained revisions |
| `runs/` | Historical execution evidence and verification results |
| `handover/` | Self-contained continuation inputs and prompts |
| `spikes/` | Isolated, reproducible experiments |
| `archive/` | Preserved alternatives and instructions for possible reuse |

Current storage semantics are in [ADR-02@3](decisions/ADR-02@3.md); runtime,
identity, and native binding semantics are in [ADR-03@2](decisions/ADR-03@2.md).
The earlier records explain how those decisions evolved; they do not override
current decisions or imply that an old pending status remains current.

Agent lifecycle and ownership are in [ADR-04@2](decisions/ADR-04@2.md), refining
the preserved proposal. A fixed worker pool borrows actual project/runtime handles
exclusively until shutdown. Shared projects are serialized through validation,
execution, and verification; independent projects may run concurrently within
positive work/queue limits. Context cancellation is cooperative, result acceptance
is explicit, and run snapshots carry immutable revision provenance. Admission is
nonblocking; project-dependent validation happens under worker ownership before
callbacks execute. Callers keep borrowed projects open and avoid external access
until shutdown joins workers. Runs neither automatically save nor roll back
native mutations, and history remains in memory. Evidence and limitations are in
[J-04-01](runs/J-04-01.md).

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

## Coordinated workspace boundary

`internal/workspace` owns one project and exposes copied metadata and immutable
revision values. Stage changes project memory; Save commits it; Close requires
explicit discard of staged changes. It supplies the project internally to trusted
native callbacks. While a runner borrows the project, all project-dependent
operations return busy until explicit Release joins Shutdown, including after
terminal runs. Service Shutdown joins execution before closing without saving.
Browser buffers, HTTP access, layout restoration/reset, embedded assets, and
SSE observation are implemented under [ADR-05@3](decisions/ADR-05@3.md). Browser
acceptance remains unverified because the sandbox blocks listeners and browser
startup. Object and project packages have no HTTP or browser dependencies.

## Source execution increment

[J-06](plan/J-06.md) implements a bounded Smalltalk dialect, immutable source
envelopes, context/budget-aware runtime dispatch, and source binding reconstruction
before project restore. [ADR-03@3](decisions/ADR-03@3.md) describes the implemented
source-binding direction; ADR-03@2 remains authoritative for existing native runtime
and storage behavior. Current implementation and outstanding evidence are in
[J-06-01](runs/J-06-01.md).
[ADR-06@1](decisions/ADR-06@1.md) specifies the execution/result ownership and browser
workflow. The deterministic ArchitectureReview example needs no model service.

The browser uses three Dockview columns for project tree/settings, a vertical
class/protocol/method browser, and a tabbed workbench. The class browser loads
the latest staged source revisions and shows inheritance. Class staging and
workspace expression staging have separate controls. Both still produce immutable
source envelopes for exact execution. CodeMirror provides the two editors. Buffers, staged definitions, active source methods, verified
results, accepted roots and durable saves remain explicit separate states. Source
methods must save/reopen without serializing closures or executing during Open.
J-06 excluded providers, credentials, full language, and a stepping debugger.
[J-06@2](jobs/J-06@2.md) records the interactive refinements and replay baseline. The
[handover](handover/J-06.md) preserves the implementation entry point.

[J-07](plan/J-07.md) implements lexical blocks, lazy Boolean conditionals, and
collection iteration under [ADR-07@1](decisions/ADR-07@1.md). Closures retain
lexical bindings during a source execution and share its cancellation and limits.
Source revisions and bbolt encoding are unchanged. Save rejects live closures
reachable from project roots. See [J-07-01](runs/J-07-01.md) for implementation
and verification evidence. Product changes are tracked in the root
[changelog](../CHANGELOG.md).

[J-08](plan/J-08.md) introduces an inspectable built-in class hierarchy,
shared collection transformations and source-defined OrderedCollection
subclasses. The object snapshot advances to version 2 within the same bbolt
layout. The version 1 upgrade was retired in J-16. See [J-08-01](runs/J-08-01.md).

[J-09](plan/J-09.md) implements the first model-backed query. The ReviewNotes
example uses an explicit `Model complete:` send, with OpenAI behind a Go adapter
under [ADR-08@1](decisions/ADR-08@1.md). [J-09@2](jobs/J-09@2.md) adds a tab-free
Project panel with dedicated Settings views and one-level tree disclosure.
Implementation and verification evidence are in [J-09-01](runs/J-09-01.md).

[J-10](plan/J-10.md) implements [navigation to staged definitions](jobs/J-10@1.md)
and inspection of the exact revisions behind the latest run and saved accepted
results. [J-10@2](jobs/J-10@2.md) adds provider and model lists and expands
the OpenAI ReviewNotes demo with independent queries that inherit their
completion method. Later revisions add scalar protocols, Class Browser tabs,
JSON documents, and Transcript. [J-10@9](jobs/J-10@9.md) records the current
Project View and opt-in file logging. The [J-10 run record](runs/J-10-01.md) tracks verification.

[J-11](plan/J-11.md) stores named Context text as immutable project revisions.
A run resolves its explicit selection before transferring ownership to the
runner. The selected revision is available as source input, and accepted
results retain its identity. Model requests still use explicitly composed
text. The job also introduces explicit JSON field maps for typed object
graphs and a fixed Markdown review workflow. See [J-11-01](runs/J-11-01.md)
for implementation and verification evidence.


The [J-11 filesystem increment](jobs/J-11@3.md) adds DataSource and FileSystem
as transient host service classes. The workspace persists the selected data
directory per project and injects file operations for the duration of a source
run. The run can propose a write for explicit approval after verification.

[J-11@5](jobs/J-11@5.md) separates language execution from library assembly.
`internal/smalltalk` parses and evaluates source and meters execution.
`internal/object` owns representations, dispatch, storage-backed primitives,
and snapshots. `internal/classlib` provides standard protocols using the
object API and installs them for new projects and before saved native
bindings are restored. Model and filesystem callbacks remain per-run host
capabilities.

[J-12@1](jobs/J-12@1.md) adopts a single left Workbench group, explicit
per-completion model and Context selection, project Context revision and
learning workflows, UTF-8 semantics, and live foreground model output.
See the [plan](plan/J-12.md) for implementation status.

[J-13](plan/J-13.md) adds run-scoped project source management and application
roots. Generated class and method revisions, root bindings, and rooted object
mutations become staged after successful verification. Project Save persists
staged changes. Failure or cancellation restores the pre-run project state.
Filesystem operations stay inside the configured project data directory.
A run can propose a single file or directory mutation for separate owner
approval after verification.

[J-14](plan/J-14.md) defines a fixed daemon data directory for project and
Brief exchange files, active Brief titles backed by immutable histories,
and independent copies of saved projects. Smalltalk programs can return a
transient modal grid interface with callbacks that run through project
ownership and verification. The job includes a Traffic Signal game to
exercise both launch paths.


[J-15](plan/J-15.md) names the executable `stai` and uses three Workbench
modes to control the left tab group without recreating the editors.
MCP connection definitions are staged in project memory and committed with
the bbolt snapshot transaction. The workspace passes a detached view of those
definitions to the source runner. Explicit Smalltalk sends invoke a
Streamable HTTP client. Bearer credentials come from the daemon environment
and are bound there to an endpoint. Daily Plan uses a separate fixture server.

[J-16](plan/J-16.md) renders structured Prompt fields before resolving
per-completion Briefs. Class variables are graph roots owned by the
declaring class and included in runtime checkpoints and snapshots.
Encoding and Net are transient service hierarchies. HTTP blocks execute
on the owning interpreter thread. Listener shutdown precedes return to
the caller. Project rollback cannot undo external requests.

[J-16@2](jobs/J-16@2.md) adds an embedded synthetic MCP bank and
progress snapshots for bounded, serialized UI callbacks. The open panel
owns the temporary interaction after the entry run completes.

[J-16@3](jobs/J-16@3.md) leaves DemoBank as the sole bundled demo. Earlier workflows survive as test fixtures and saved project source.

[J-16@4](jobs/J-16@4.md) adds an optional ACP v1 stdio client. The daemon
owns an ordered allowlist of adapters. The interpreter shares Prompt and
Brief composition with direct completions. A run or panel owns transient
sessions. Persist only answers and completion metadata. Tool permissions
are denied, and project MCP definitions stay in STAI. External processes
require host trust. The earlier Template proposal was withdrawn during J-17 planning.

[J-16@5](jobs/J-16@5.md) separates DemoBankUI from the application and
services. DemoTravel uses a fresh agent session for itinerary translation
and fare extraction. Smalltalk controls the search tool, retains the
ledger and compares prices in Decimal.

[J-16@6](jobs/J-16@6.md) adds live provider discovery and ACP registration
in AI → Models. The STAI data directory owns defaults and launch settings.
Session keys remain in memory. Active sessions retain process ownership.

[J-16@7](jobs/J-16@7.md) makes schema discovery recovery explicit in
Smalltalk. DemoTravel handles refusal before invoking an agent and keeps
the bank panel usable. Remote availability remains provider-controlled.

[J-16@8](jobs/J-16@8.md) switches the staged bank to USD and flight
search to Kiwi. A frozen ECB series supplies historical USD per EUR.
The travel agent translates itinerary text. Smalltalk reads structured
offers and compares fares locally. Older bank calls retain their EUR default.

[J-16@9](jobs/J-16@9.md) supersedes the fixed euro report. The model
selects the target from the question. DemoBank supplies historical units
per USD and DemoAnalyst converts each row before requesting the answer.

[J-16@10](jobs/J-16@10.md) distinguishes ACP authentication failures
from flight provider errors. The bank retains the loaded statement and
offers an explicit choice of agent or direct model for itinerary translation.

[J-16@11](jobs/J-16@11.md) shares adapter validation between the
registration wizard and final save. Checking an executable never runs it.

[J-16@12](jobs/J-16@12.md) places Integer, Float and Decimal below the
abstract Number class. LargeInteger remains an Integer subclass. Shared
squaring dispatches multiplication to the original receiver. Snapshot
restore requires the current hierarchy.

## Pre-beta compatibility

Class hierarchy and method changes may break earlier projects until beta.
Keep bundled demos, examples and documentation current. Verify save and
reopen within the current version. Add migrations or legacy compatibility
only when explicitly requested.
This supersedes earlier upgrade requirements under [J-16@13](jobs/J-16@13.md).

[J-16@14](jobs/J-16@14.md) adds Fraction under Number. Reduced ratios
use immutable big.Rat values and canonical text in snapshots. ReadStream
and FileStream share run-local Unicode cursors. Typed reads advance after
conversion succeeds. Pharo provides selector ideas. STAI defines the
behavior and its tests independently.

## Application roadmap

J-16 was committed at `df09e76`. [J-17@4](jobs/J-17@4.md) was committed
at `1058403`. CodeMirror handles presentation and indentation.
A stateless parser check accepts drafts without executing project code. See the [run](runs/J-17-01.md) for verification limits.
[ADR-09@1](decisions/ADR-09@1.md) defines exclusive internal
application ownership, automatic staging on Workbench return and saving
on direct exit. Reusable initial projects provide independent working
copies. A fixed grid and modal dialog stack retain one active input surface.
The workspace validates each callback under exclusive ownership. A
failed callback restores durable state and the preceding presentation.
Versioned events prevent duplicate delivery. Direct launch uses the same
entry execution path and database, with a different save and exit policy.
The host can receive single-use ACP form replies outside the command
lock while the synchronous callback waits. Unattended entries decline
to advertise form support. Standard Smalltalk printing replaces the
proposed formatting mask. Character is durable and streams are transient.

[J-18](plan/J-18.md) implements public conversions and typed tables for DemoBank and
DemoTableCalculator under [ADR-10@1](decisions/ADR-10@1.md). The runtime retains typed fields and sends display text and stable row IDs to the browser. Calculator history and operations live in editable project methods.
J-18 was committed at `748907a`. [J-19](plan/J-19.md) was committed at
`d0e3b42` and includes additive instance variable changes alongside the
Encoding hierarchy, JSON, CSV, Markdown, stream behavior and individual
class exchange under [ADR-11](decisions/ADR-11@1.md). Document values
are durable. CSV callbacks consume bounded records from open project files.
Applications present verified write proposals against the current panel
and version. Class imports stage one definition with local numbering and
separate origin metadata. Developers manage
dependencies themselves. PostgreSQL integration waits for Tideland Go PgMCP.
[J-20](plan/J-20.md) implements read-only failure snapshots and session-local
interaction history under [ADR-12](decisions/ADR-12@1.md). The design
preserves application ownership and avoids suspending execution.
An execution-scoped recorder follows the invocation chain independently
of lexical lookup. The workspace holds bounded, detached records in memory
until eviction, clearing or project close. The application opens a nested
host view. Direct launch requires `--diagnostics` for capture and access.
See the [verification record](runs/J-20-01.md) for browser limitations.

[J-20@3](jobs/J-20@3.md) replaces the single-class exchange file of
J-19 with a library. A library is a portable selection of staged classes
and optional Briefs. The workspace validates a preview against the current
destination and stages the confirmed subset under one rollback boundary.
Class origin metadata remains separate from local numbering. Projects
have no package registry or ongoing relationship with a library file.
[J-20@4](jobs/J-20@4.md) places shared library files under `files/` in
the daemon data directory, alongside `projects/` and `briefs/`.

[J-20@5](jobs/J-20@5.md) evaluates Workspace drafts through the cancellable
execution service. A staged class can provide context without giving the
draft a saved revision identity.

J-20 was committed at `baf23c6`. The next three jobs are agreed outlines.
[J-21](plan/J-21.md) introduces concurrent research under Smalltalk control
with isolated Actors, Futures, TaskGroups and Supervisors using Tideland
Actor v1.3.1. The plan retires application globals and class variables.
[J-22](plan/J-22.md) adds immediately durable timestamped State. Applications
decide when to reuse evidence. [J-23](plan/J-23.md) extends the Research
Assistant with controlled source discovery, multidimensional reporting
and reusable libraries. PostgreSQL integration remains deferred pending
Tideland Go PgMCP and a separate scope decision.
