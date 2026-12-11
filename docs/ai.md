# AI in Smalltalk AI

A Smalltalk method decides when to call a model, what material to send,
and how to handle the reply. Keep the application rules in Smalltalk
when they can be expressed deterministically. Use the model for work
such as summarizing notes, interpreting text, or proposing a structure.

## Models

The IDE can use a default model configured at startup. In **Models**, you
can also register a named OpenAI connection, provide its session credential,
and choose **Refresh models** to discover model IDs. Use one of those IDs
in a method that needs to choose its own model explicitly.

```smalltalk
model := Models choose: 'team' model: 'your-model-id'.
reply := model complete: prompt.
```

With a configured default, send `Model complete: prompt`. Both messages
return the complete reply as a String. **Run Output** shows incoming
text while it streams. **Evaluations** shows the run phase and completion
provenance, including the model and Brief revisions.

## Prompts

Use `Prompt new:` for the job instruction. Append task-specific material,
such as the document to review. Write down what output the program needs
and keep the text being reviewed clearly marked.

```smalltalk
prompt := Prompt new: 'Review the Markdown below for editorial terminology.'.
prompt append: '
Markdown:
'.
prompt append: documentText.
prompt addBrief: #EditorialPolicy.
reply := Model complete: prompt.
```

A plain String is also accepted for a simple call. A Prompt gives a method
a place to assemble input and select its Briefs for each completion.

## Briefs

A Brief is reusable, versioned guidance stored in the project. For
example, create `EditorialPolicy` in **Briefs** with the text
“Replace blacklist with blocklist. Preserve the direction of traffic.”
Stage the new revision. Then attach it with `addBrief: #EditorialPolicy`
as in the example above. Each run uses the latest staged revision at
resolution time. Use `addBrief: #EditorialPolicy revision: 1` when you
need to reproduce an earlier request.

Keep task-specific documents in the Prompt. Put rules that should apply
across documents in a Brief. Keep the rules specific so you can tell
whether a change to the Brief changed the model's behavior. The
[Markdown review demo](demos.md#markdown-review) shows how to stage a
policy change and compare the two completion records.

## Learning Briefs

Enable **Learn** on a Brief when its rules can benefit from evidence
collected in successful runs. To focus the learning request, attach it
with a short instruction describing what to improve:

```smalltalk
prompt addBrief: #MarkdownStructure improving:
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
prompt := Prompt new: 'Return only a JSON object with a risks array of objects.
Each risk has two String fields: finding and mitigation. Use an empty array
when there are no risks. Review this note: The restore test is still pending.'.
reply := Model complete: prompt.
document := JSON decode: reply.
(document includesPath: 'risks')
    ifFalse: [self error: 'The model reply is missing risks'].
^ document at: 'risks'
```

The example checks for a required field. Check the expected types too
when a consumer relies on them. For nested application objects, use
`fromJSON:` with a `jsonFieldMap` describing required fields and their
types, as the Markdown demo does. `JSON encode:` serializes a supported
Smalltalk payload into JSON text for a prompt. For exact fractional or
large numbers exchanged with a model, use decimal Strings and convert
them explicitly in Smalltalk. The JSON decoder's numeric scalar support
is limited to whole numbers in the signed 64-bit range.

See the [Smalltalk source reference](../internal/smalltalk/README.md#json-documents)
for JSON paths, iteration, and conversion methods.


## MCP connections

Open a project, choose **AI** mode, and open **MCP**. Add a named connection
with a Streamable HTTP endpoint. Remote endpoints use HTTPS. HTTP is available
for loopback endpoints such as the [Daily Plan fixture](demos.md#daily-plan).
Test the connection and inspect its advertised tools before using it in source.

For an unauthenticated server, leave the bearer token field empty. For a server
that accepts an externally provisioned bearer token, supply its environment
variable name. If the name is `PLANNING_TOKEN`, set `PLANNING_TOKEN` to the
token in the environment that launches `stai`, and set
`PLANNING_TOKEN_ENDPOINT` to the exact endpoint URL. The endpoint binding
keeps a copied or edited project definition from redirecting the credential.
Saving or copying a project preserves the endpoint and variable name.
The daemon reads the token only from its environment.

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
