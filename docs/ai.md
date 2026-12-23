# AI in Smalltalk AI

A Smalltalk method decides when to call a model, what material to send,
and how to handle the reply. Keep the application rules in Smalltalk
when they can be expressed deterministically. Use the model for work
such as summarizing notes, interpreting text, or proposing a structure.

## Models

Choose **Settings → Models** in a running [application](applications.md#application-settings)
or **Mode → AI → Models** in the Workbench. Either route configures all
projects in the same STAI data directory. The Workbench also lets you
configure models before opening a project.

1. Choose **Add provider**. Enter a connection name such as `team` and
   the API base URL. Keep `https://api.openai.com/v1` for OpenAI.
   Compatible providers must implement bearer authentication, `GET /models`
   and `POST /responses` including streaming. Use HTTPS. Local testing also
   accepts HTTP on loopback.
2. Check the destination, enter the session API key and choose **Retrieve
   models**. Only use endpoints you trust with your key and prompts.
3. Pick a model that supports the Responses API and choose **Use model**.
   Catalogs can include models that cannot complete text. Cancel this last
   step to keep the connection without changing the default.

**Refresh models** reloads the catalog. Browsing the list leaves the default
unchanged until you click **Use model**. New runs, panel callbacks and Brief
merges use the selected default. **Remove provider** forgets a named connection
and its key. Removing the default restores the startup configuration, if any.

STAI saves names, endpoints and defaults in `.providers.json` in the data
directory. Keys entered here live in server memory. After a restart, select
the connection and choose **Set API key**. Use this same action to replace a
key or retry failed discovery. A different endpoint requires a new connection.
You can still configure OpenAI at startup with `OPENAI_API_KEY` and
`OPENAI_MODEL`. To select a model explicitly in Smalltalk, use its exact ID.

```smalltalk
model := Models choose: 'team' model: 'your-model-id'.
reply := model complete: prompt.
```

With a configured default, send `Model complete: prompt`. Both messages
return the complete reply as a String. **Run Output** shows incoming
text while it streams. **Evaluations** shows the run phase and completion
provenance, including the model and Brief revisions.

## Review an interaction

Select a completed execution in **Evaluations** or open **Diagnostics →
Interactions** in an [application](applications.md#application-diagnostics).
Expand an interaction to see its call site when known, time, duration and
outcome. A successful response can precede a failed local operation.

| Interaction | What to check |
| --- | --- |
| Model | Provider, connection, model, Prompt fields, submitted text, ordered Brief revisions and content, reply and reported usage when supplied. |
| ACP Agent | Adapter, task, reported progress, questions, answers, response and diagnostics visible to STAI. Internal agent decisions are outside this view. |
| MCP | Connection, operation, tool, arguments and result. |
| Outbound HTTP | Method, sanitised destination and status when received. The HTTP event excludes raw headers and bodies. |

Review the captured Brief text when investigating an earlier answer.
Editing a Brief leaves that record unchanged. Reviewing the evidence
does not send another request. Known credentials are filtered, but
business data and source literals can still be sensitive. Keep secrets
out of Smalltalk source, prompts and explicit observations.

## ACP agents

Use `Agent complete:` when a local agent should manage the interaction.
`Model complete:` still calls your configured model directly. Both accept
the same Prompt. An agent turn can involve several model calls. The agent
controls its own context, costs, internal tools and storage.

### Authentication required

[ACP error -32000](https://agentclientprotocol.com/protocol/v1/schema)
means the adapter needs authentication. Registration and session creation
can succeed before the first prompt triggers this check. Authenticate the
agent separately on the STAI host using its supported sign-in method.
If using an environment key, make sure the STAI process inherited it and
the adapter registration lists the variable name. A model provider key
entered in STAI is never passed to an ACP process automatically.

### Register an adapter

Install a trusted [ACP v1](https://agentclientprotocol.com/protocol/v1/overview)
stdio adapter and authenticate it separately. Choose **Add agent** in
**Settings → Agents** inside an application or **AI → Agents** in the
Workbench. Give it a unique name such as `Claude` and the absolute path
to the installed executable on the STAI host. Click **Next**. Enter optional
arguments as a JSON list of strings and environment variable names separated
by spaces or commas. STAI saves these settings in plain text. Keep secrets
out of arguments. Check that you trust this executable to run with your
account permissions. Confirm with **Save agent** in Settings or **Add agent**
in the Workbench.

**Next** checks the name and executable without launching the adapter.
Use up to 100 ASCII letters, digits or underscores and start with a letter
or underscore. If an alias already exists, select it or use another name.
For example, use `Claude_2` instead of `Claude-2`. Enter the absolute
path alone, without shell quotes or arguments. Both launch fields can
stay empty. To pass an existing environment variable, enter only the
name, such as `ANTHROPIC_API_KEY`. Omit the dollar sign and any assignment.
Registration does not verify authentication.

In **Settings → Agents**, select the saved alias and confirm **Test agent**
to launch a temporary adapter process and check ACP initialization. The
test sends no prompt. A successful handshake can still be followed by an
authentication error on the first request. For a concrete setup, see
[Hermes with Ollama](demos.md#add-hermes-while-travel-is-open).

Use **Make default** to choose the adapter for `Agent complete:` and
`Agent newSession`. **Remove agent** asks for confirmation and removes the
registration for future runs and callbacks. Existing sessions retain their
process until closed. Removing a startup alias disables it locally. You can
register it again through **Add agent**.

Alternatively, set `STAI_ACP_AGENTS` in the
environment that starts STAI. For example, with this executable installed
on macOS, start the IDE from the same shell.

```sh
export STAI_ACP_AGENTS='[{"name":"Claude","command":"/opt/homebrew/bin/claude-agent-acp"}]'
stai --web --data-dir ./smalltalk-data
```

Each entry requires a unique name suitable for a Smalltalk Symbol and an
absolute executable path. Optional `args` is an array of literal arguments.
Optional `env` lists environment variable **names** to pass through, for
example `["ANTHROPIC_API_KEY"]` if required by the adapter. Keep credential
values out of source, arguments and project files. The process also inherits
PATH, HOME, TMPDIR, LANG and SystemRoot when set. Restart STAI after changing
the startup environment. Registering a new executable by absolute path in
Settings or the Workbench takes effect immediately.

**AI → Agents** lists aliases in order. The first is the
default. Listing or registering an adapter leaves it stopped. STAI launches
it when a session opens or you confirm a test. Invalid configuration disables ACP without affecting
direct model calls.

**Trust boundary.** Every project you run can use the configured adapters.
STAI launches them without a shell in fresh temporary directories. It offers
no file or terminal operations, cancels permission requests and passes no
project MCP connections. The directory provides a working location only.
Agents retain their operating system privileges and may access user files,
credentials and networks independently. Use trusted projects and adapters
with appropriate restrictions. Project rollback cannot undo external work.

### Use a session

Stage this `run` method on a project class, substituting your alias. Select
the class in Run Status. No STAI OpenAI connection is required.

```smalltalk
run
    | assistant session prompt answer |
    assistant := Agents choose: #Claude.
    session := assistant newSession.
    prompt := Prompt new task: 'Remember the following fictional bookings.'.
    prompt input: 'Bookings' text: 'Fuel $50, parking $8, groceries $30'.
    session complete: prompt.
    answer := session complete: (Prompt new task: 'Which were car expenses?').
    session close.
    ^ answer
```

For a single turn use `Agent complete: prompt` or `assistant complete: prompt`.
Each opens and closes a fresh session. `Agent newSession` selects the default.
Repeated `close` is safe. A closed session rejects further prompts.

Run Output streams assistant text. Accepted results record the ACP alias and
resolved Brief revisions. The alias identifies the agent, whose underlying
model can vary. Agent turns do not trigger automatic Brief learning. A
refusal, partial reply, timeout or protocol error fails the call. STAI
never silently retries through another provider.

An entry run owns its sessions until it returns, fails or is cancelled.
To converse across UI events, create a session **inside a callback**, store
it in a captured temporary and reuse it in later callbacks. Close it when
done. Closing or replacing the panel or shutting down the project releases
retained sessions. A failed Agent turn closes its session. Only ordinary
results such as reply Strings can be saved. Reopening a project starts
without conversations.

### Activity and questions

Inside an application or panel callback, send the same synchronous
`Agent complete:` message. Expand the activity area to inspect the Agent's
[plan](https://agentclientprotocol.com/protocol/v1/agent-plan) and
[tool status](https://agentclientprotocol.com/protocol/v1/tool-calls)
when the adapter supplies them. A replacement plan updates the displayed
tasks. Progress stays separate from the reply String. A text-only adapter
can still ask an ordinary question in its reply. The application decides
how to handle that text.

Interactive callbacks advertise ACP v1
[form elicitation](https://agentclientprotocol.com/protocol/v1/elicitation).
A form identifies the requesting Agent. Review and edit the fields before
submitting, or decline or cancel the question. Each decision goes back to
the same Agent turn. It grants no permissions. Never enter passwords, API
keys, payment details or other secrets. The Agent receives submitted values
and may include them in its output.

STAI accepts session-scoped, flat forms with up to 32 String fields. Each
can be required, constrained by length or limited to 128 fixed choices.
Each answer is limited to 4096 Unicode code points. Unsupported schemas
and URL requests fail the turn. No Smalltalk form handler is needed.

Cancel the whole action to interrupt the callback. Its 90-second limit
includes time spent reviewing questions. A late submission cannot answer
a different request. An unattended entry, including startup before the
first panel opens, advertises no form support. A request for missing input
then fails immediately. Put interactive Agent calls inside callbacks.

## Prompts

Use `Prompt new task:` for the job instruction. Append task-specific material,
such as the document to review. Write down what output the program needs
and keep the text being reviewed clearly marked.

```smalltalk
prompt := Prompt new task: 'Review the Markdown below for editorial terminology.'.
prompt input: 'Markdown' text: documentText.
prompt brief: #EditorialPolicy.
prompt rule: 'Preserve quoted passages.'.
prompt output: 'A Markdown table of proposed edits.'.
reply := Model complete: prompt.
```

A plain String is also accepted for a simple call. A Prompt gives a method
a place to assemble input and select its Briefs for each completion.

### Updating existing source

Copy any source you want to keep using the build that created the project.
In the current build, stage the updated methods in **Classes** and update
Workspace expressions. Test the changes before saving.

| Previous send | Current send |
| --- | --- |
| `Prompt new: taskText` | `Prompt new task: taskText` |
| `prompt append: notes` | `prompt input: 'Notes' text: notes` |
| `prompt addBrief: title` or `prompt addContext: title` | `prompt brief: title` |
| `prompt addBrief: title revision: 2` | `prompt brief: title revision: 2` |
| `prompt addBrief: title improving: guidance` | `prompt brief: title improving: guidance` |
| `JSON encode: payload` | `JSONEncoder encode: payload` |
| `JSON decode: reply` | `JSONDecoder decode: reply` |

The old Prompt composition selectors have been removed. Give each input
a unique name and omit manual section headings. Send `Model complete: prompt`
directly. `task:` returns the same builder, so no conversion is needed.
The top-level `JSON` receiver has been removed. `JSONDocument` navigation, `toJSON`,
`fromJSON:` and `Prompt documentJSON` keep their existing meanings.

## Briefs

A Brief is reusable, versioned guidance stored in the project. For
example, create `EditorialPolicy` in **Briefs** with the text
“Replace blacklist with blocklist. Preserve the direction of traffic.”
Stage the new revision. Then attach it with `brief: #EditorialPolicy`
as in the example above. Each run uses the latest staged revision at
resolution time. Use `brief: #EditorialPolicy revision: 1` when you
need to reproduce an earlier request.

Keep task-specific documents in the Prompt. Put rules that should apply
across documents in a Brief. Keep the rules specific so you can tell
whether a change to the Brief changed the model's behavior. The
[DemoBank walkthrough](demos.md) separates the statement layout rules
from the schema used for the structured reply.

## Learning Briefs

Enable **Learn** on a Brief when its rules can benefit from evidence
collected in successful runs. To focus the learning request, attach it
with a short instruction describing what to improve:

```smalltalk
prompt brief: #MarkdownStructure improving:
    'If a heading is missing or attached to the wrong parent, propose a reusable rule.'.
```

After a successful run, use **Finish run**. If learning proposes a change,
the IDE can stage a new revision. The execution still records the exact
revision used for the original completion. Check learning status in
**Run Status** or **Evaluations**, then inspect the Brief's history and
provenance in **Briefs**. Save the project when you want to keep the
staged revision. A response that leaves the Brief unchanged creates no
new revision.

## Structured replies with JSON

Ask for JSON when Smalltalk needs to use the reply as data. Give a small
schema in the prompt, keep the fields predictable, and specify what to
return when there are no findings. Then decode and check the response
before building the application result.

```smalltalk
| prompt reply document |
prompt := Prompt new task: 'Return only a JSON object with a risks array of objects.
Each risk has two String fields: finding and mitigation. Use an empty array
when there are no risks. Review this note: The restore test is still pending.'.
reply := Model complete: prompt.
document := JSONDecoder decode: reply.
(document includesPath: 'risks')
    ifFalse: [self error: 'The model reply is missing risks'].
^ document at: 'risks'
```

The example checks for a required field. Check the expected types too
when a consumer relies on them. For nested application objects, use
`fromJSON:` with a `jsonFieldMap` describing required fields and their
types. `JSONEncoder encode:` serializes a supported
Smalltalk payload into JSON text for a prompt. For exact fractional or
large numbers exchanged with a model, use decimal Strings and convert
them explicitly in Smalltalk. `JSONDecoder` supports large integer literals and binary64 fractions.
The class browser groups the three [formats](data-types.md) under Encoder, Decoder and Document within Encoding.

See the [Smalltalk source reference](../internal/smalltalk/README.md#json-documents)
for JSON paths, iteration, and conversion methods.


## MCP connections

Choose **Settings → MCP** inside an application or **AI → MCP** in the
Workbench with a project open. Use **Add Connection** or **Edit Connection**
and **Stage Connection** to set a named Streamable HTTP endpoint. Settings
preserves the name of an existing connection so Smalltalk can still find it.
Use the Workbench for renaming or removal. **Test Connection** initializes
the selected server and **Inspect Tools** retrieves its advertised tools.
Check the destination before either action. Selecting a connection for
inspection leaves the application's choice unchanged.

Remote endpoints use HTTPS. HTTP is available
for loopback endpoints. [DemoBank](demos.md) uses an embedded MCP service.

For an unauthenticated server, leave the bearer token field empty. For a server
that accepts an externally provisioned bearer token, supply its environment
variable name. If the name is `PLANNING_TOKEN`, set `PLANNING_TOKEN` to the
token in the environment that launches `stai`, and set
`PLANNING_TOKEN_ENDPOINT` to the exact endpoint URL. The endpoint binding
keeps a copied or edited project definition from redirecting the credential.
Saving or copying a project preserves the endpoint and variable name.
The daemon reads the token only from its environment.

### Discover a tool and its arguments

**Inspect Tools** lists names, descriptions and input schemas. Smalltalk
can read the same information. Each discovery message requests the current
list from the server without invoking a tool.

Try this in a source run or application callback with DemoBank staged.

```smalltalk
| bank schema |
bank := MCP connectionNamed: 'DemoBank'.
schema := JSONDecoder decode: (bank inputSchemaFor: 'statement').
schema at: 'required'
```

The required arguments are `currency` and `months`. Inspect
`schema at: 'properties'` for types and restrictions. The example server
accepts USD and 12 months. A schema describes input structure. Consult the
server documentation for side effects, authentication and result semantics.

To explore an unfamiliar service, use `toolNames` for an OrderedCollection
of Strings or `tools` for an OrderedCollection of Dictionaries in server
order. Each dictionary contains `name`, `description` and `inputSchema`.
The schema is already decoded. Use a single `tools` request for a menu.

```smalltalk
| bank |
bank := MCP connectionNamed: 'DemoBank'.
bank tools do: [:tool |
    Transcript show: (tool at: 'name'), ' - ', (tool at: 'description'). Transcript cr].
bank descriptionFor: 'statement'
```

`descriptionFor:` returns an empty String when the tool omits a description.
An unknown name or failed discovery signals an error.

For Kiwi, DemoTravel asks for `'search-flight'` with
`inputSchemaFor:ifUnavailable:`. Its block receives a diagnostic String
if discovery fails. The application supplies the schema text to its chosen
model or agent and explicitly invokes the tool with the prepared arguments.

For reusable access, write an Object subclass with domain methods and
resolve the named connection inside each operation. The MCP service supplies
transient handles. Keep these out of saved instance variables.

An explicit Smalltalk call sends the named capability the supplied Dictionary
and returns a JSONDocument representing the tool result. Use String keys for
arguments and inspect the server's input schema for the required fields.

```smalltalk
| connection arguments reply |
connection := MCP connectionNamed: 'Planning'.
arguments := Dictionary new.
arguments at: 'date' put: '2026-12-11'.
reply := connection callTool: 'calendar_list' arguments: arguments.
reply at: 'structuredContent/items'
```

Connection handles are transient. Tool calls use staged connection definitions
and the current source run's cancellation. Tool discovery reads the server's
advertised descriptions and schemas. Run only the tools your Smalltalk program
explicitly selects.
