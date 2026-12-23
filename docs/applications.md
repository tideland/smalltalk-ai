# Launching and distributing STAI applications

## Give each user a working copy

From the repository root, build a matching executable and saved initial project.
Run `npm ci --prefix frontend` once if frontend dependencies are missing.
Use `make dist` for repeat builds. It rebuilds the frontend, executable and
DemoBank starter, then backs up the previous pair under
`dist/before-update.XXXXXX/` before replacing them. Launch scripts and
other project files stay in place.

```sh
make dist
```

The two files are `dist/stai` and `dist/DemoBank.db`. The latter contains
[DemoBank](demos.md#demobank) classes, Briefs and MCP definitions. To build
another pair from existing embedded assets in a fresh directory, run
`make distribution DIST_DIR=dist-next`. To create just
the starter from an installed binary, run
`stai --export-demobank DemoBank.db`. Export refuses an existing file.

Distribute the executable for the recipient's platform and its matching
database together. Use a private, writable data directory for working
copies. From inside the distribution directory, launch the first copy
with the following command.

```sh
./stai --data-dir "$HOME/stai" --project Travel --copy-from ./DemoBank.db --run
```

Open the printed local URL. Keep its capability token private. The application
opens inside STAI. Choose **Done** to save and end the process. On subsequent
launches omit `--copy-from`.

```sh
./stai --data-dir "$HOME/stai" --project Travel --run
```

For another independent project use a new name, for example
`--project TravelTwo --copy-from ./DemoBank.db`. The source is read as a
saved database. The destination receives a fresh project identity, saved
classes and objects, full Brief histories, and project configuration.
The copy command refuses to overwrite an existing destination. It does
not clone the host's provider registry, ACP settings or external files.
Keep the initial file outside the working `projects/` directory. Only use
trusted initial databases. Review any explicit file paths and MCP endpoints
before sharing a custom project. Saved objects and Briefs can contain
private information.

## Select the Workbench or a direct entry

| Command | Behavior |
| --- | --- |
| `stai --web` | Start the Workbench without opening a project. |
| `stai --project Travel` | Open `projects/Travel.db` in the Workbench. |
| `stai --project Travel --run` | Run `DemoApplication new run` directly. |
| `stai --project Travel --run --entry MonthlyReport` | Run `MonthlyReport new run` directly. |

Add the same `--data-dir` to each command. The default is the current
directory. Project names may include the `.db` suffix. Entry names are
case-sensitive Smalltalk class names. The latest visible saved class
revision must declare a parameterless `run` method. Missing projects and
invalid entries fail startup. If a copy succeeded before an entry error,
open that copy in the Workbench to correct it.

To prepare your own initial project, save it in the Workbench and close
it before distributing the saved `.db`. Include the command naming the
entry class. Rebuild the initial project when changing incompatible
pre-beta versions.

## Save, reconnect and exit

A direct batch saves and exits after verification. An interactive
[application](internal-ui.md) can request an intermediate save with
`panel save` in a callback. STAI commits after the callback succeeds.
Closing the outer panel with **×**, Escape or `panel close` saves later
changes and ends direct execution. If storage fails, correct the cause
and retry the save or close. A failed batch save offers a retry without
running the batch again.

In Workbench mode, closing the application leaves verified changes staged.
Use **Save project** to commit or close the project and explicitly discard
the staged work. A browser disconnect is not a request to save or exit.
Reconnect using the original URL while STAI is running. Stopping the
process can lose unsaved work. Cancellation cannot reverse external effects.

## Application diagnostics

Applications opened from the Workbench provide **Diagnostics** beside
**Settings** and in the error dialog. Direct launches show concise errors
by default. To investigate a saved Travel project, opt in at startup.

```sh
./stai --data-dir "$HOME/stai" --project Travel --run --diagnostics
```

Use **Interactions** to select a completed callback, including a successful
one. **Diagnostics** shows the failure and executing source. **Inspector**
shows the selected frame or explicit snapshot. See the [Workbench guide](workbench.md#diagnostics)
for examples and retention limits. Close the diagnostics view to return
to the application or its previous dialog. The application keeps exclusive
control of the project. Reading or clearing history cannot repeat a request,
approve a write, save changes or exit the application.

## Application settings

In a full-screen application, choose **Settings** beside **×** in the
title bar. The same dialog opens on direct and Workbench launches. Wait
for the current action to finish and close any child dialog first. While
Settings is open, the application keeps the project and waits for you.
Closing Settings returns to the current view with your unsent input intact.
It does not run the application again or submit a pending search.

| Tab | What you can do | What survives a restart |
| --- | --- | --- |
| [Models](ai.md#models) | Add a provider, enter a session key, retrieve models and select a default. | Provider name, endpoint and default in the STAI data directory. Re-enter session keys after restarting. |
| [Agents](ai.md#register-an-adapter) | Register a local ACP adapter, test it, change the default or remove a registration. | Agent name, executable path, arguments and environment variable names in the STAI data directory. |
| [MCP](ai.md#mcp-connections) | Add or edit a named connection, test it and inspect its tools. | Endpoint and token variable name in the project after the next project save. |

Models and agents are shared by all projects using this data directory.
Changes take effect for subsequent requests. Saving a registration leaves
application data untouched. **Stage Connection** changes the current
project immediately. Save the project to keep that edit. Closing Settings
leaves completed actions in place. Cancelling an editor discards its draft.

### First launch without credentials

[DemoBank](demos.md) can open before you have a model. Choose **Settings →
Models → Add provider**, retrieve the catalog and choose **Use model**.
Return to DemoBank and choose **Fetch**. For OpenAI you can also supply
`OPENAI_API_KEY` and `OPENAI_MODEL` when starting STAI. A batch or entry
method that makes calls before displaying a panel needs its configuration
at startup.

You can [add an agent while Travel is open](demos.md#add-hermes-while-travel-is-open).
The agent prepares flight search arguments. Fetch and the default Questions
workflow still need a model. Kiwi supplies the offers and requires network
access. Keep the same data directory when you reopen Travel to reuse the
agent registration.
