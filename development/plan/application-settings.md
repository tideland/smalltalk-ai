# Settings inside a running application

**Status** Adopted by [INC-0002](INC-0002.md). [J-18](J-18.md) and [J-19](J-19.md) remain outlines.

## The Travel scenario

A user opens a saved Travel project directly. They can set up their first
model before fetching the statement. Later they install Hermes, configure
it to use Ollama and want to try it on an itinerary already entered.

1. Choose **Settings** in the application title bar. The statement,
   selected tab, unsent itinerary and scroll position stay in place.
2. Open **Agents** and choose **Add agent**. Enter `Hermes`, the absolute
   path returned by `command -v hermes`, and `["acp"]` as arguments.
   Leave optional environment names empty unless the adapter needs them.
   See the [Hermes ACP guide](https://hermesagent.com/docs/user-guide/features/acp)
   and [Ollama setup](https://docs.ollama.com/integrations/hermes).
3. Review the executable, arguments, inherited environment names and
   scope. Confirm that STAI may run this local program with the user's
   permissions. The first agent becomes the default. When adding another,
   keep the existing default unless the user selects **Make default**.
4. Choose **Save agent**, then **Return to Travel**. The previously
   entered itinerary remains editable. **Search with Agent** now appears
   alongside **Search with Model**. Nothing has been sent yet.
5. Choose a search action. Hermes or the model prepares arguments.
   Kiwi supplies flights. Savings comparisons stay local. An agent does
   not replace the model used by **Fetch**.
6. Choose **Done** to save and exit direct execution. Reopen with
   `./dist/stai --data-dir ./smalltalk-data --project Travel --run`.
   Use the same data directory and omit `--copy-from`. The statement
   and savings come from Travel. STAI resolves Hermes from host settings
   again. Unsaved input fields need only survive the settings dialog.

If Hermes was installed after Travel started, registration by absolute path
must work in the current process. Changes to the parent shell's environment
may require restarting STAI. A model downloaded through Ollama alone
does not supply an ACP executable.

## One host dialog

Reserve a persistent **Settings** button beside the outer close control
for interactive applications launched directly or from the Workbench.
Keep it outside the Smalltalk grid and reachable by keyboard. Use the
Workbench's styled modal, focus containment and Escape behavior. Show
the project name and the scope of each change. Keep the dialog available
even when every list is empty. Batch runs have no dialog.

| Section | User actions | Where changes live |
| --- | --- | --- |
| Models | Add a provider, enter a session key, retrieve models, select a default | Endpoint and default in host settings, key in process memory |
| Agents | Add, test, choose a default or remove a trusted adapter | Alias, executable, arguments and environment names in host settings |
| MCP | Inspect, test, list tools or repair a named connection | Endpoint and token variable name staged in the current project |

Host settings affect all projects using this data directory. Show that
scope before each save or removal. Keep the existing environment overrides
and [credential rules](../../docs/ai.md). A project copy carries MCP
definitions. It cannot install an agent, supply an executable or export
host settings. Do not copy a session key to a new endpoint.

Use separate actions such as **Save agent** and **Stage connection**.
Cancel discards the current draft. Closing the dialog preserves successful
actions. Confirm before discarding an edited draft. A host save never
commits unrelated application work. Show staged MCP changes as pending
until the normal application save. Preserve existing alias references
when repairing a connection. Defer MCP rename and deletion to the
Workbench initially. Travel always resolves `Kiwi` by name. Selecting
a row for inspection does not redirect an application's traffic.

## Ownership and recovery

Follow [ADR-09](../decisions/ADR-09@1.md). Settings temporarily owns
input within the running application. The application retains the project.

- Open only at an idle outer panel. During a callback, nested dialog,
  Agent question, save or close, disable Settings and explain why.
  Never interrupt a running turn to change its configuration.
- Bind the dialog to the current project, application instance, owning
  view and a short-lived dialog identifier. Validate these and the
  expected settings revision on the server for every operation. Reject
  other tabs, stale requests and normal application events while it is open.
- Keep fields in the mounted application view. Send no application form
  values to Settings. On return, refresh capability flags and restore
  focus without dispatching a Smalltalk callback or replaying a request.
- On transport loss, cancel probes, expire the dialog on owner recovery
  and discard secret drafts. Resume the application at its last verified
  state. Never treat a disconnect as **Done**. Report completed saves
  from authoritative state if an acknowledgement was lost.
- On validation or write failure, retain the previous configuration and
  keep the editor open for correction. A failed project save keeps the
  application open for retry. Closing a Workbench application leaves
  changes staged. Direct close saves before exit.

## Implementation approach

1. **Extract shared editors.** Separate provider, agent and MCP dialogs
   in [app.js](../../frontend/app.js) from Dockview selectors. Supply
   Workbench and application command handlers. Render host controls in
   the application shell. Never take executable paths, dialog content
   or settings commands from project code.
2. **Add a narrow owner operation.** Extend the command gate in
   [webui.go](../../internal/webui/webui.go) and lifecycle in
   [ui.go](../../internal/workspace/ui.go). Retain the existing busy
   checks on general Workbench actions. Reuse validation and storage in
   [providers.go](../../internal/workspace/providers.go),
   [agent_settings.go](../../internal/workspace/agent_settings.go) and
   [mcp.go](../../internal/workspace/mcp.go) behind the owner check.
   Snapshot before slow I/O, release locks, then revalidate ownership
   and revision before publishing results.
3. **Separate validation from tests.** Checking an executable path never
   launches it. An explicit, confirmed **Test agent** starts a bounded
   ACP initialization in a disposable process and closes it. Report
   launch, protocol and authentication errors separately. A handshake
   cannot guarantee a successful model turn. Model discovery and MCP
   initialization are explicit network operations. Show the destination
   before testing. Never send the statement, itinerary, credentials for
   another endpoint or a paid test prompt. Redact diagnostics.
4. **Refresh availability without rerunning application code.** Propose
   a declarative button condition such as `agentButton requires: #Agent`.
   Compute effective visibility from the application's own visibility
   and the host's current capability flags at initial render and return.
   Check again on dispatch. Expose only availability to the widget.
   In [DemoBank](../../internal/workspace/bank.go), construct both
   buttons once and reserve stable grid positions. Keep the statement
   prerequisite and the runtime availability check. If a capability
   disappears, preserve the draft and explain the available alternative.
   Resolve defaults on the next request. Existing explicit Agent sessions
   retain their original adapter until closed.
5. **Ship a fresh demo and documentation.** Update the widget reference,
   application launch guide, AI setup, examples and distribution. Follow
   the pre-beta policy. Test save and reopen with the same build.

## Verification scenarios

| Exercise | Expected evidence |
| --- | --- |
| Direct Travel, no credentials or agent | Settings opens before Fetch. Configure a fixture model and fetch successfully. |
| Add first agent with an itinerary typed | Agent button appears immediately. Same panel, tab, balance and input. No completion or flight request until the user chooses one. |
| Switch defaults and remove the last agent | Subsequent calls use the selected alias. Old sessions keep their adapter. Model search stays usable. |
| Test a broken path, timeout, malformed ACP or authentication challenge | Precise recoverable message, no orphan process, no automatic fallback or secret in logs. |
| Repair Kiwi, cancel another edit, fail a save and retry | Only confirmed changes survive. The next search resolves the repaired endpoint. |
| Try a second tab, stale request, nested form and reconnect | No overlapping callback, settings mutation by another view or unintended exit. |
| Reopen directly, then open a separate project and copy to a clean data directory | Statement survives reopen. Host defaults are shared locally. Project copies carry no agent registration or session key. |
| Workbench launch, keyboard navigation and batch execution | Return focus correctly, retain staged work and leave unattended execution unchanged. |

Use deterministic ACP, provider and MCP fixtures for service and browser
tests. Add an optional local Hermes/Ollama smoke test with synthetic travel
data. Record live service results separately from fixture evidence.

## Suggested delivery order

Start with the dialog, ownership checks, Agent registration and Travel
refresh. Then add model setup and MCP repair using the same lifecycle.
The adopted button protocol is `requires: #Agent`.
