# smalltalk-ai

Use Smalltalk AI (STAI) to build reusable workflows with Smalltalk objects,
Models, ACP Agents, Briefs and MCP services. AI is optional. Develop a
workflow in the Workbench, then run it as a batch or as an interactive
application in the same local runtime.

**Pre-beta projects** can break across builds when classes or methods change.
Save and reopen projects with the same build. Start a fresh project for
either current demo. If STAI reports invalid provider settings after an update,
move the old `.providers.json` out of the data directory and register providers again.

Read [Data types and exchange](docs/data-types.md) and [Streams](docs/streams.md)
to work with JSON, CSV and Markdown. Use [Export Library and Import Library](docs/workbench.md#reuse-a-library)
to reuse one or more staged classes and optional Briefs in another project.

For an offline introduction, choose **Demos → Stage DemoTableCalculator**
and run **DemoTableCalculator run**. [Calculate with named results](docs/demos.md#demotablecalculator),
reuse exact ratios and compare [numeric conversions](internal/smalltalk/README.md#conversion-matrix).
Both demos are editable Smalltalk applications using the same [read-only table](docs/internal-ui.md#present-data).

Try [DemoBank](docs/demos.md#demobank) to fetch a fictional statement over
MCP, extract 120 bookings with two Briefs and ask questions in a full-screen application.
Ask about dollar bookings, then try “Show in GBP” to use the rate on each booking date.
Use your model or an ACP agent to [compare Kiwi.com flights against savings](docs/demos.md#search-for-flights).

The `cmd/stai` entry point provides a local Web UI, version output, and help. The object core under
`internal/object` supports native methods, class inheritance, private instance
slots, shared class variables, and Dictionary, Set, Bag, and OrderedCollection objects. `internal/project`
saves and reopens local projects in bbolt databases.
`internal/agent` executes bounded, cancellable native tasks with mandatory result
verification and inspectable in-memory run records.

Use [ACP agents](docs/ai.md#acp-agents) for one-shot requests or multi-turn
sessions through trusted local adapters. Direct model access remains available.

Build [structured prompts](docs/ai.md#prompts) with named inputs, rules,
Briefs and an output format. See the [API migration guide](docs/ai.md#updating-existing-source)
for saved queries. Try the [shared counter](docs/workbench.md#shared-counter)
or explore [Number, Float, calendar values and local HTTP](internal/smalltalk/README.md#number).
[Discover MCP tools](docs/ai.md#discover-a-tool-and-its-arguments) with `tools`, `toolNames` and `descriptionFor:` before making a call.

Read model or MCP text one value at a time with [ReadStream](internal/smalltalk/README.md#typed-text-reads).
Use [Fraction](internal/smalltalk/README.md#fraction) for exact ratios such as `1 / 3`.
Use `42 squared` for exact integer arithmetic and `42 sqrt` for a Float result.

Requires Go 1.27 or later. Project storage uses pinned `go.etcd.io/bbolt v1.5.0`
in pure Go; no database executable, native database library, or CGO is required.

```sh
go test ./...
go vet ./...
go build -o stai ./cmd/stai
./stai --version
./stai --help
```

For the full development test run, including Chromium, use `make test` after
[setting up Playwright](frontend/README.md#standard-repository-test-run).

Install `stai` into your Go binary directory with `go install ./cmd/stai`.
The current version output is `stai dev`. Running without arguments displays help.

Start the local workspace with a data directory:

```sh
./stai --web --data-dir ./smalltalk-data --port 8080
```

STAI creates `projects/`, `briefs/` and `files/` below `--data-dir`. All projects
using that data directory can import libraries from `files/`.

Open the complete capability URL printed by the executable. It binds only to
127.0.0.1 and serves all assets locally. Omit `--port` to choose an available port.
Press Ctrl+C to stop; shutdown does not automatically save. The project directory
must be controlled by you. The browser selects direct regular `.db` files there;
creating a project never overwrites an existing file. No upload or recursive file
browser is provided. Tabs using the same launch URL share one project workspace.

To launch an independent copy of the bundled application from a fresh build,
run the following commands from the repository root.

```sh
make dist
./dist/stai --data-dir ./smalltalk-data --project Travel --copy-from ./dist/DemoBank.db --run
```

Open the printed URL. Choose [Settings](docs/applications.md#application-settings)
beside **×** to set up a model before **Fetch**. You can also add a local
ACP agent or test the Kiwi connection while Travel stays open.

**Save** commits verified changes and keeps the
application running. **Done** saves and exits. For subsequent launches,
omit `--copy-from`. Omit `--run` to open the saved copy in the Workbench.
See [launch and distribution](docs/applications.md) for entry selection,
host dependencies, recovery and custom initial projects.

Start with [HelloWorld](docs/getting-started.md), then see the
[Workbench](docs/workbench.md), [AI](docs/ai.md), [internal UI](docs/internal-ui.md),
[unit testing](docs/unit-testing.md), and [demo](docs/demos.md) guides.

Use **Mode** in the top bar to switch among **Classes**, **AI**, and **Run**.
**Classes** is the default. **Project Manager** and the active project name
are available in every mode. Switch modes without closing the project or
discarding editor drafts.

| Mode | Left-hand tabs |
| --- | --- |
| AI | Models, Agents, Briefs, [MCP](docs/ai.md#mcp-connections) |
| Classes | Project, Classes, Details |
| Run | Run Status |

The right group has **Editor**, **Workspace**, **Inspector**,
**Diagnostics**, and **Evaluations**. **Transcript** and **Run Output** follow **Workspace**.
Use [execution diagnostics](docs/workbench.md#diagnostics) to locate a
failure or inspect a successful request and its reply. Capture a value
with `Diagnostics inspect: reply named: 'Original reply'`. History is
private to the open project session and may contain sensitive text.
For [direct applications](docs/applications.md#application-diagnostics)
add `--diagnostics` to `--run` to enable it.
The [Smalltalk editors](docs/workbench.md#editor) colour source, match brackets,
indent blocks and underline syntax errors as you type. Hover over the
underline for the parser message.

Built-in method comments explain what each message does and show how to send it.
The Class Browser groups references under Object, SmalltalkAI, and AI.

Create a class and choose its superclass, then add a protocol and method. A
protocol is persisted with its first method. **Stage class changes** creates an
immutable revision containing the class and its methods. **Save Project** commits
it durably. Choose **Run Workspace** to evaluate the current text in an open
project and see the result in **Run Output**. No staging or entry point is
required. The Workspace has a separate draft and a **Stage workspace expression**
action, which creates a revision of the same source envelope when the class is
clean. The class browser lists the latest staged revision of each class.
Built-in classes show their protocols and a read-only reference with method
headers and descriptions. The superclass picker offers
eligible built-ins and staged project classes. Older revisions and plain text
definitions remain available via **Details → Class Revision**.

In **Class Details**, choose the superclass before the first stage.
You can add instance variables later by staging a new revision.
Existing instances start with `nil` in the added variables. Its method list labels each selector with its defining class
and whether it is own or inherited. Class deletion is staged and
requires deleting any subclasses first. Deleting a method or protocol edits the
class draft. A protocol deletion removes its methods, so stage the class before
saving. Historical revisions and existing instances are retained. STAI prints the
launch URL to stdout and startup errors to stderr. Use `--log-file PATH` to
record optional Web UI logs in a file.
Tab and Shift+Tab indent and unindent in both editors. Press Escape before Tab
to move keyboard focus out of an editor.

In **AI → Models**, choose [Add provider](docs/ai.md#models), enter a session
key, retrieve the catalog and choose **Use model**. Choose **AI → Agents → Add agent**
to register a trusted local ACP adapter. These settings apply across projects.
Re-enter provider keys after restarting STAI.

To run [DemoBank](docs/demos.md) in the Workbench, open a project, choose
**Demos → Stage DemoBank**, select **DemoApplication run** in **Run Status**
and click **Run**. If you have no default model yet, choose **Settings →
Models**. Choose **Fetch** to populate the table. Use the **Questions**
and **Travel** tabs, then choose **Done** to return to the Workbench.
Save the project to keep the classes, Briefs, MCP connections, verified
statement and savings. Workbench application exit stages changes for review.

Use [text streams and printing](internal/smalltalk/README.md#printing-and-text-streams)
to prepare values for display. In Workspace, this expression returns
`Booking 0042 · USD 12.50`.

```smalltalk
'Booking {1} · USD {2}' format: {
    42 printPaddedWith: $0 to: 4.
    (25 / 2) printShowingDecimalPlaces: 2
}
```

For an explicit model, register a named
connection and choose it by connection ID and exact model ID in Smalltalk.
See [model selection and Prompt composition](internal/smalltalk/README.md#run-inputs-and-json-object-mapping).

The [source dialect](internal/smalltalk/README.md) includes lexical blocks, lazy
Boolean conditionals, and ordered collection and Dictionary iteration. The
[getting-started guide](docs/getting-started.md) walks through a runnable example.
Open rebuilds source methods from exact immutable query revisions without
evaluating them. Save rejects live block closures reachable from project roots.

Browser-local drafts retain text/identity separately from the saved panel layout.
Reset layout retains editor state and undo while rebuilding the panels; corrupt
layouts fall back to defaults. Use a fixed port to reuse the same browser storage
across server restarts. Draft recovery does not recover project changes lost by
unsaved shutdown. Browser revisions must contain valid UTF-8 text.

Activity observes copied run metadata. Disconnecting the browser never cancels a
run. Cancel run signals cancellation; Release execution joins the runner and
returns project ownership. While execution owns a project, even after terminal
completion, save/close/revision access remains busy until release. Local runs
have a five-second deadline and model runs share a 45-second deadline across
up to four foreground completions. Source, AST, step, depth, preview, and
trace limits also apply.

Browser acceptance tests are supplied but have not passed in the restricted
implementation environment because loopback listeners are denied. Frontend
development/build instructions are in
[frontend/README.md](frontend/README.md); ordinary Go builds use retained embedded
assets and require neither Node nor npm.

Project storage is also available as a Go host API:

- `project.Create(path, bindings)` exclusively creates and saves an empty project.
- `project.Open(path, bindings)` opens an existing project and validates its data.
- `Runtime`, `SetRoot`, `Root`, and `DeleteRoot` manage the in-memory object graph.
- `PutRevision` and `Revision` store immutable query/agent text revisions.
- `Save` atomically commits graph state, roots, allocation state, and revisions.
- `Close` releases storage without saving pending changes.

Project IDs scope stable class/object IDs. Shared references, cycles, private
slots, primitive values, and all three collection types survive reopening.
Successful saves retain the allocation high-water mark even for discarded
objects. Native methods need versioned descriptors installed with
`Runtime.DefineBoundMethod` and trusted adapters supplied again when reopening;
unregistered Go closures cannot be saved. Unsupported schemas, malformed state,
and unresolved bindings return errors before exposing a runtime.

Use one owner per database path and serialize project/runtime operations.
Failed saves retain the last committed database and leave pending memory edits
available. Unsaved state is lost on close or restart. An open project holds an
exclusive file lock; another open returns `ErrLocked` after a one-second wait.
Close the current owner before reopening the same database. Source-backed methods
are registered by the trusted host builder; native-only project APIs remain valid.

The coordinated `internal/workspace` host service owns one project and serializes
create/open, immutable revision staging, save, and explicit discard/close. It blocks
project access while its native runner borrows the project, including after runs
become terminal. `Release` joins runner shutdown before returning project access;
service `Shutdown` joins execution and closes storage without saving. Browser buffers remain separate from staged project state.

Agent execution is also a Go host API:

- `agent.New(agent.Config{Workers: 2, Queue: 16}, projects...)` borrows open
  projects exclusively until shutdown. Limits must be positive.
- `Submit(ctx, agent.Request{...})` selects exact agent/query revision identities,
  project-owned inputs, a context-aware task, and a mandatory verifier.
- `Run.Snapshot()` returns copied metadata; `Run.Wait(ctx)` waits for completion.
  Cancelling a waiter does not cancel its run. `Run.Cancel(cause)` cancels the run.
- `Shutdown()` rejects submissions, cancels work, joins workers, and releases
  ownership. Projects stay open and caller-owned.

Tasks from independent projects can run in parallel. Runs sharing a project or
runtime are serialized through verification. Do not access borrowed projects or
runtimes outside callbacks until shutdown returns, and do not close them from
callbacks. Both stored text revisions are provenance; native callbacks execute
explicitly and source text is not interpreted. Missing revisions and foreign
inputs fail under project ownership before callbacks run. Submission itself is
nonblocking; a full queue returns `agent.ErrFull`.

Only a `Succeeded` record means that verification passed. Cancellation is
cooperative: callbacks must return and join their child work before ownership can
be released. Uncooperative callbacks delay shutdown. Runs do not automatically
save, retain durable history, or roll back native mutations on failure/cancellation.

Development goals, architecture, and planning are described in the
[development manifest](development/MANIFEST.md).

Run the native query example or the real process-restart test with:

```sh
go test ./internal/object -run ExampleRuntime -v
go test ./internal/project -run TestProcessRestart -v
```

License: [BSD 3-Clause](LICENSE).
