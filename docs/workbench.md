# The Workbench

The Workbench keeps project editing and execution in the same browser
window. The left panels select what you work on. The right panels provide
the editor and the views for checking a run.

## Workbench modes

Use the top-bar **Mode** menu to choose the left-hand tabs. The right-hand
panels, active project, and editor drafts stay available as you switch.
The top bar always shows **Project Manager** and the open project name.

| Mode | Tabs |
| --- | --- |
| AI | Models, Agents, Briefs, MCP |
| Classes (default) | Project, Classes, Details |
| Run | Run Status |

## Project and configuration panels

### Project

Use **Project Manager** to create, open, save, close, copy, or delete projects.
**Create from Selected** copies the selected project's last saved state to
a new project. In **Project**, open project-defined classes, Briefs, or
saved executions. Class definitions appear by name and inheritance.

Most changes go through three steps:

1. **Edit.** Source changes start as browser drafts.
2. **Stage.** Staging makes a revision available to the open project and
   to subsequent runs. Runs use staged source.
3. **Save.** **Project Manager → Save** commits staged changes to the project
   database. To keep a verified result, accept it before saving. To keep
   a revised Brief, stage its draft before saving.

### Classes

The class browser displays both built-in and project-defined classes.
Select a class, then a protocol and method. The **New** controls create
a class, protocol, or method. A new class gets a superclass, and its own
methods can override inherited behavior. Built-in methods open as
reference material. Use the class-specific protocol and method lists to
locate source and the available messages.

With an open project, expand **AI** in the Classes tree for `Agent`,
`Agents`, `AgentSession` and `MCP`. The **AI** mode in the top bar
contains the configuration panels.

### Details

The **Class variables** field below **Instance variables** accepts
space-separated names. Inherited class variables show the declaring
class in parentheses and are read-only. Add new names to the declaring
class. Staged declarations cannot be removed.

### Numeric classes

Expand **Object → Number** in Classes. Integer, Decimal and Float inherit
`squared`, `sqrt` and `raisedToInteger:` from Number. Expand Integer to see
LargeInteger. In Workspace try `9007199254740993 squared`. The result is
`81129638414606699710187514626049` without any conversion to Float.
See the [numeric protocol](../internal/smalltalk/README.md#number).

### Shared counter

Create `NumericCounter` under `Object`. Enter `Count` in **Class variables**
and stage the class. Create two subclasses. Leave their class variable
fields empty and check that Details shows `Count (NumericCounter)`.

Give `CounterIncrement` this method and stage it.

```smalltalk
run
    (Count = nil) ifTrue: [ Count := 0 ].
    Count := Count + 1.
    ^ Count
```

Give `CounterRead` its own `run` method containing `^ Count`.
In **Run Status**, run the reader, incrementer and reader in order.
Finish each run before starting the next. Expect `nil`, `1`, then `1`.
Save, close and reopen. The next increment returns `2`.


Use **Details** to inspect the class name, superclass, instance variables,
and revision. To extend a staged class, append space-separated names to
**Instance variables** and choose **Stage class changes**. For example,
change `name address` to `name address email`. The next activation preserves
existing values and gives existing instances, including subclass instances,
`nil` for `email`. Use **Save Project** to keep changes. Names must remain
distinct from instance and class variables along the inheritance chain.
You cannot remove or rename staged variables or change the superclass.

For a
project class, **Load exact revision** opens the selected revision for
inspection or as a starting point for a new edit.

### Models

Choose **Add provider** to connect, enter a session key and retrieve models.
**Use model** sets the default for all projects. Choose **Set API key** after
restarting STAI.

### Agents

Use **Add agent** to register an
installed adapter, **Make default** to select it or **Remove agent** to
forget it. Both lists are available without opening a project.
See [models](ai.md#models) and [agent configuration](ai.md#acp-agents).

### Briefs

Use **Briefs** to create, select, and edit reusable model instructions. Pick
a revision to read its text. Stage a draft in the Editor to create a new
revision. **Learn** enables optional model-proposed improvements.

Import and export exchange revision history and Learn settings as UTF-8
JSON. On an import name collision, choose **Overwrite**, **Import as…**,
or **Cancel**. Saved executions keep their original Brief references after
overwrite or deletion. **Merge Briefs** opens a proposal in the editor for
you to review and stage. See the [AI guide](ai.md#briefs).

### MCP

In **AI → MCP**, select a connection to view its endpoint and authentication
reference. Add, edit, or remove connections to stage the changes in the opened
project. **Test Connection** initializes the selected connection and
**Inspect Tools** lists its advertised tools and input schemas. Use
**Project Manager → Save** to persist staged changes. See
[MCP connections](ai.md#mcp-connections) for authentication and Smalltalk usage.

### Run Status

Select a staged class that declares a parameterless `run` and click **Run**.
Run Status shows progress and the final outcome. You can cancel an active
run. A returned panel opens automatically. A [full-screen application](internal-ui.md#run-a-full-screen-application)
owns the project until it closes. Use [Settings](applications.md#application-settings)
beside **×** to configure providers, agents or MCP connections while the
application is open. Closing a child dialog restores the parent. Closing the application returns you to the Workbench with verified
changes staged. Use Project Manager to save or discard them.

After a successful batch run, use **Finish run** to regain project access.
Use **Accept verified result** if you want to stage its result and execution
record, then save them. Technical tests are launched separately from
**Technical tests** on the same panel.

## Editing and execution panels

### Editor

The breadcrumb above the method shows the superclass chain, current
class, protocol and selector. Click the current class to expand its path
and scroll it into view in Classes. Click an ancestor to open its own
implementation of the current selector, or `yourself` if it has none.

In a method or Workspace, Command-click a highlighted class name on macOS
or Ctrl-click it on other platforms. With the caret on the class name or
the name selected, press **Cmd-Enter** on macOS or **Ctrl-Enter** elsewhere. For example, clicking `MyClass` in
`myThing := MyClass new.` opens `MyClass >> yourself`. An inherited
`yourself` appears read-only with its owner identified. The destination
class stays selected. Choose a method or **Back to editor** to resume editing.
Normal clicks position the caret. Comments and strings are ignored.

Edit the selected method or Brief. **Stage class changes** stages the
class definition, including method edits. **Stage Brief revision** stages
the text in the Brief editor. Switching to a built-in method displays its
read-only reference. Read the header for argument order, the opening
comment for behaviour and the **Usage** line for a Smalltalk send. Replace
`receiver` with an instance. Class messages show the class name directly.
For a worked example, select **MCP** and **inputSchemaFor:**.

CodeMirror highlights Smalltalk in methods and Workspace. Look for cyan
selectors, blue class names, green strings and yellow Symbols. Select an
identifier to see other occurrences. Place the caret next to a bracket
to find its partner. Enter inside a block to indent the next line.

After a pause, the local Go parser checks the draft. Hover over a red
wavy underline to read the first syntax error. Fixing it reveals any
next error. This check neither runs the code nor stages a revision.
Name resolution, message lookup and execution errors can still surface
later. Brief text stays plain.

### Workspace

The Workspace contains a Smalltalk expression associated with the selected
class. **Stage workspace expression** records it in the class revision.
**Open interface** evaluates the expression to open a `UIPanel`. To run
a class entry point, open **Run Status** and select its `run` method.

### Transcript

**Transcript** shows messages written by Smalltalk, for example
`Transcript show: 'Preparing report'. Transcript cr.` Use it for progress,
intermediate values, or text such as a table of contents.

### Run Output

**Run Output** shows incoming model text while a completion streams, and
displays the returned result after the run. Use Transcript for the
program's own progress messages and Evaluations for run provenance.

### Inspector

**Inspector** shows the returned Smalltalk object's type, fields, and
nested values. For example, read a returned Dictionary preview to inspect keys,
values, or collections inside it.

### Debugger

When a failed run points to a method or Workspace expression in the
loaded, unchanged revision, the Debugger shows a read-only snapshot with
the location selected. Use Evaluations for execution details. Stepping
and breakpoints remain unavailable.

### Evaluations

**Evaluations** shows the current execution or a selected saved record.
Keep it open during a model run to follow the phase and inspect the
model and exact Brief revisions as completion records become available.
It also shows verification, source diagnostics, and technical test results.
Open **Run Output** when you want to read the streamed reply itself.

## Use files in a project

Daemon projects have a private sibling file directory, for example
`projects/review.db.files/` for `projects/review.db`. An explicit directory
already saved in a project takes precedence. A project copy preserves that
explicit reference and uses its own private file directory otherwise.

Source uses paths relative to that directory.

```smalltalk
FileSystem readText: 'notes.md'.
FileSystem writeText: 'review.md' contents: 'Review complete.'
```

A successful run can propose one write. Choose **Finish run**, then **Apply
proposed file write…** in Run Status. The confirmation shows the destination
and whether the action creates or replaces the file. Starting another run or
closing the project discards a pending proposal.

## Exchange Briefs and copy projects

Use **Export Brief** to write the selected history to the daemon's shared
`briefs/` directory. **Import Brief** previews a JSON file before staging it.
When its title is already active, choose **Overwrite**, **Import as…**, or
cancel. Saved executions keep links to their exact original revisions. Select
**Save Project** to keep an import or a confirmed deletion.

To merge two Briefs, select the newer Brief and choose **Merge Briefs**. Pick
the older Brief and use the configured model. Resolve any issues in the
proposal, stage the edited draft, and save the project.

In **Project Manager**, select a saved project, enter a different filename,
and choose **Create from Selected**. Staged changes in the source are outside
the copied snapshot. The copy has a fresh project identity and opens in
the Workbench.


## Exchange one class

1. In **Mode → Classes**, select a project class. **Export Class** names
   the latest staged revision. Confirm to download a UTF-8 JSON file.
   Unstaged edits stay in the browser.
2. Open the destination project, choose **Import Class** and select that
   file. Review the class, superclass, original identifier and revision,
   and proposed local revision. Cancel to leave the project unchanged.
3. **Stage Class** creates a local revision. A matching class keeps its
   previous revisions. An open draft stays associated with its original
   revision. Select the class again to open the imported version. If you
   just created a class of the same name, stage that new draft first so
   the import can use a separate revision.
4. Review the source and use **Save Project** to keep it. Import runs
   neither the methods nor the Workspace expression.

The file uses format `stai-class`, version 1. Its `definition` contains
the class name, superclass, imports, slots, class variable declarations,
protocols, selectors, exact method sources including comments, and
Workspace text. The file limit is 512 KiB and the source definition limit
is 256 KiB. Service settings, credentials from settings, roots, runtime
values, dependencies and other classes are excluded. **Source literals
and comments are included.** Review them before sharing a file.

Import stores the original identifier and revision separately from local
numbering. Built-in names are reserved. Normal staging rules apply,
including additive slot changes and a fixed superclass. Stage ancestors
first where possible. Missing project superclasses and explicit imports
must be available at activation. An ordinary method reference can remain
unresolved until execution. Configure each service separately. For
example, after importing an MCP convenience class, add the named connection
in **AI → MCP** before invoking its methods. STAI installs no dependencies
and contacts no service during import.
