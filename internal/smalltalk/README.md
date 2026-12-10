# Smalltalk AI source dialect

This package interprets source over `internal/object`. Query revision text is
executable only when it decodes as the
versioned `smalltalk-ai/source-query/v1` envelope.

## Grammar

The grammar below describes the accepted structural forms. Lexical identifiers
are UTF-8 letters or underscore followed by letters, digits, or underscore.
Comments use double quotes; strings use single quotes with doubled apostrophes.
Signed integers are in the `int64` range.

```text
Method       := UnaryHeader Body
              | BinaryHeader Identifier Body
              | KeywordHeader Body
UnaryHeader  := Identifier
BinaryHeader := BinarySelector
KeywordHeader:= (IdentifierColon Identifier)+
Body         := Temporaries? (Return? Statement (Period | EndOfInput))*
Temporaries  := "|" Identifier* "|"
Return       := "^"
Statement    := Identifier ":=" Expression | Expression
Expression   := KeywordExpression
KeywordExpression := BinaryExpression (Keyword BinaryExpression)*
BinaryExpression  := UnaryExpression (BinarySelector UnaryExpression)*
UnaryExpression   := Primary Identifier*
Primary      := Integer | String | true | false | nil | self | Identifier
              | "(" Expression ")" | Block
Block        := "[" BlockArguments? Temporaries? (Statement (Period Statement)* Period?)? "]"
BlockArguments := ":" Identifier (":" Identifier)? "|"
Workspace    := Temporaries? (Statement (Period | EndOfInput))*
```

`Keyword` is an identifier immediately followed by a colon. A keyword
send consumes one binary-expression argument per keyword. Receiver and arguments
evaluate left to right. Unary sends bind before binary sends, binary sends bind
before keyword sends, and binary sends associate left to right. A workspace does
not accept `^`. Cascades, symbols, arrays, `super`, non-local returns,
loops, reflection, and unknown syntax are rejected.

## Semantics and limits

Arguments and declared temporaries are lexical names; temporaries start as the
runtime's nil object. Assignments update a declared temporary or a slot declared
by the method's defining class. They cannot write arguments, `self`, or literals.
There is no implicit variable creation. A method without an explicit return
returns `self`; a workspace returns its last expression or nil when empty.

Blocks can declare zero, one, or two arguments and are invoked with `value`,
`value:`, or `value:value:`. They return their last expression or nil when
empty. Argument counts must match. A block reads the nearest lexical declaration,
including captured method arguments, `self`, and the defining class's slots.
Assignments to captured temporaries update the shared binding. Inner arguments
and temporaries shadow enclosing declarations, arguments are read-only, and
temporaries start at nil for each invocation. For example,
`[:x | | copy | copy := x. copy] value: 42` evaluates to `42`. A returned
block can be called within the same source execution. Non-local returns
(`^` in a block body) produce a syntax diagnostic.

Boolean `ifTrue:`, `ifFalse:`, and `ifTrue:ifFalse:` take zero-argument
blocks. The selected body alone runs, and its value is returned. A skipped
one-branch conditional returns nil. The argument expressions themselves follow
ordinary eager message evaluation.

`OrderedCollection>>do:` takes a one-argument block and visits the initial
elements in order. `Set>>do:` takes a one-argument block and visits each
initial member once in unspecified order. `Dictionary>>keysAndValuesDo:` takes
a two-argument block and visits the initial pairs in unspecified order. Assigning, adding, or
replacing entries during iteration affects later iterations. The current
traversal retains its initial references, so changes inside referenced objects
are still visible. All three messages return their receiver. Block calls, including
empty callbacks, use the same execution budget and cancellation context as
source methods.

The Inspector can show a live closure's identity and class. Saving a root
graph that reaches a live closure fails without changing the last durable
save. Source text containing block literals can be saved and reopened.
See the [getting-started example](../../docs/getting-started.md) and
[J-07@1](../../development/jobs/J-07@1.md).

`ClassName new` constructs ordinary classes and supported built-in collections.
`Array new: 3` creates a fixed-size sequence of three nil elements. Array
uses one-based `at:` and `at:put:`, and supports `size` and `do:`. Array
length is capped at 100,000. `Array new` creates an empty array.

Integer `to:` and `to:by:` construct an immutable, lazy Interval with an
inclusive bound. For example, `5 to: 1 by: -2` represents 5, 3, 1. Its
messages are `at:`, `size`, and `do:`. The step must be nonzero. A step
pointing away from the bound produces an empty interval.

Collection provides `collect:` and `select:` through the receiver's `do:`.
Both return an OrderedCollection in traversal order. `select:` requires a
Boolean predicate. `Dictionary>>do:` passes values. Use
`keysAndValuesDo:` when both the key and value are needed.

Array, Interval, and OrderedCollection inherit from SequenceableCollection.
Set and Dictionary inherit directly from Collection. A project-defined
OrderedCollection subclass inherits its element storage and messages and can
declare its own slots. Version 1 object snapshots reopen with their original
identities unless a legacy project already uses a newly reserved built-in
class name. A subsequent Save writes version 2 in the same bbolt layout.

The source envelope fields are `schema`, `class`, `superclass`, `slots`, `methods`,
and `workspace`. Each ordered method contains `protocol`, `selector`, and exact
`source`. Protocol is navigation metadata; it does not participate in dispatch.
Every method binding identifies its exact query revision and envelope digest.
Opening reconstructs trusted method closures from detached revision values but
does not evaluate user source.

A trusted host can make `Model complete:` available for an explicit model run.
The send takes a nonblank String or Prompt and returns a String owned by the
executing runtime. The workspace, source methods, and blocks share a limit of
four foreground calls and the run context. The Workbench streams the current
foreground reply while Smalltalk waits for the complete String. See the [OpenAI ReviewNotes example](../../docs/demos.md#openai-reviewnotes).

Defaults: 256 KiB per source document, 10,000 AST nodes, 100,000 evaluated
expression/message nodes, 128 source-call depth, 5 seconds per local run or
45 seconds per model run,
1,000 trace events, and preview bounds of 200 nodes, depth 8, and 4,096 Unicode
code points per string. Browser preview/trace values are copies; live objects are
not exposed while J-04 owns a project.

The executable ArchitectureReview example and its acceptance path are specified
in [J-06@1](../../development/jobs/J-06@1.md). This subset is intentionally not
a claim of ANSI Smalltalk compatibility.

## Integer and String protocols

Integers support `+`, `-`, `*`, floor division `//`, and the corresponding
remainder `\\`. A literal or result outside the signed 64-bit range uses
`LargeInteger`. Results that fit return an `Integer`. Division by zero is an
error. The remainder is zero or has the divisor's sign.

Both integer representations support `=`, `<`, `<=`, `>`, `>=`, `abs`,
`negated`, `isZero`, `isPositive`, `isNegative`, and `asString`. String
ordering is lexicographic and case-sensitive. `asInteger` parses a signed
decimal String. Use `trimBoth` to remove surrounding whitespace.

### Exact decimals

```smalltalk
| price rate |
price := Decimal fromString: '19.95'.
rate := Decimal fromString: '0.19'.
^ ((price * rate) roundToScale: 2 rounding: #halfEven) asString
```

`Decimal fromInteger:` accepts either integer representation. Decimal
arithmetic supports exact `+`, `-`, and `*` with Decimals and integers.
Addition and subtraction keep the larger operand scale. Multiplication adds
the scales. Comparisons and Dictionary keys use numeric value, so
`1.20` and `1.2` constructed as Decimals compare equal. `asString` preserves
the stored scale, including after saving and reopening a project.

Use `divideBy:scale:rounding:` for division and `roundToScale:rounding:` to set
the number of fractional places. Both accept `#down`, `#up`, `#halfUp`,
`#halfDown`, `#halfEven`, `#ceiling`, and `#floor`. Down truncates toward
zero, up rounds away from zero, ceiling rounds toward positive infinity,
and floor rounds toward negative infinity. The three half modes round to
nearest, with ties away from zero, toward zero, or to even respectively.

Decimals also support `scale`, `precision` (digits in the coefficient),
`normalized` (remove trailing fractional zeros), `abs`, `negated`, the
three sign predicates, and `asIntegerExact` for integral values. The
interpreter bounds exact coefficients to 131,072 bits and Decimal scale
to 4,096 fractional places.

| String messages | Behavior |
| --- | --- |
| `,` | Concatenates two Strings |
| `size`, `at:`, `copyFrom:to:` | Count, index, or slice Unicode code points. Positions are one-based and slice endpoints inclusive. `at:` returns a String. |
| `includesSubstring:`, `findString:` | Search for a literal substring. `findString:` returns its first code-point position or zero. |
| `copyReplaceAll:with:` | Replaces nonoverlapping occurrences in a copy |
| `splitOn:` | Returns an OrderedCollection, retaining empty fields. An empty delimiter splits into code points. |
| `trimBoth`, `asUppercase`, `asLowercase` | Trim Unicode whitespace or change case |

Concatenation and expanding replacement limit new output to 1 MiB.

## JSON documents

`JSON decode: aString` reads one UTF-8 JSON document into a read-only
`JSONDocument`. Paths use slash-separated String segments. For example,
`document at: 'foo/7/bar'` looks up key `foo`, then index 7 in an array or key
`7` in an object, then key `bar`. A leading slash is optional. The empty
path selects the root, and `/` selects an empty key at the root. Escape
`~` as `~0` and `/` as `~1` inside a key.

| Message | Result |
| --- | --- |
| `at: path` | Detached Smalltalk value, or nil when absent |
| `includesPath: path` | Whether the path exists, including JSON null |
| `at: path keysAndValuesDo: aBlock` | Iterates object keys in sorted order or array indexes from 1, supplying detached values |
| `jsonDocumentAt: path` | Read-only view rooted at the selected value, or nil when absent |
| `jsonAt: path` | JSON text for the selected value, or nil when absent |
| `asObject` | Detached Smalltalk value for the entire document |
| `asJSONString` | JSON text for the entire document |

Paths on a view are relative to its root. A present JSON null can also be
selected as a view. Its `asJSONString` returns `'null'`.

Objects convert to Dictionaries with String keys, arrays to
OrderedCollections, and strings, booleans, and null to String, Boolean,
and nil values. Whole numbers in the signed 64-bit range become Integers,
including exact decimal and exponent forms such as `1.0` and `1e2`. Fractional
or out-of-range numbers, duplicate keys, and trailing data produce diagnostics.

Build a payload with ordinary Smalltalk objects and send `JSON encode: payload`
to get JSON text for a model prompt. Encoding supports Dictionaries with
String keys, OrderedCollections, Arrays, and the JSON scalar types above.
It rejects cycles and unsupported objects. Input and output have a 256 KiB
limit, with nesting and execution subject to additional bounds. Use
`asObject` or `asJSONString` to persist a decoded document as a project result.

## Transcript output

In Workbench runs, `Transcript show: aString` appends text and returns the
String. Send `Transcript cr` for a newline, `Transcript tab` for a horizontal
tab, `Transcript space` for a space, or `Transcript clear` to empty the output.
Output is bounded per run and displayed in **Transcript**.

## Run inputs and JSON object mapping

`Prompt documentJSON` returns the accepted JSON document selected for the run,
or nil. Use `Prompt new: instructions` to create a Prompt, `append:` to add
text, `addBrief:` to select the latest named revision, and
`addBrief:revision:` to pin a revision. Each Prompt owns its Brief
references.
`Model complete:` accepts a String or a Prompt. A Prompt with no attached
Briefs sends only its text. Append document text explicitly when it should
be sent to the model.

Select a model by connection ID and model ID when a query needs to choose
its own model.

```smalltalk
| model prompt |
model := Models choose: 'team' model: 'gpt-4.1-mini'.
prompt := Prompt new: 'Review the deployment notes.'.
prompt addBrief: 'EditorialPolicy'.
model complete: prompt
```

Use `Briefs add: 'EditorialPolicy' contents: 'Use plain language.'` to
create a Brief from source. Older source can still use `Contexts` and the
`addContext:` selectors. Use `Briefs update: 'EditorialPolicy'
content: [:text | text , ' Define abbreviations.']` to revise it. Edits are
visible to subsequent completions in the run and enter project staging when
you finish a verified run. Save the project to keep them.

Learn defaults to off. Enable it per Brief in **Briefs**.
`Prompt addBrief:improving:` supplies an optional learning instruction.
After a verified run is finished, the IDE can use one buffered improvement
call for the first eligible Brief from a successful completion. The
improvement uses the Brief and bounded UTF-8 excerpts from the prompt,
reply, and optional instruction. The Brief tab shows the learning status
and the originating run of a learned revision. Open an earlier revision and
choose **Restore this revision** to stage its text as a new revision.

A class can declare an instance method named `jsonFieldMap` that returns a
Dictionary. Keys are JSON field names. Each value is a String containing
four space-separated parts in this order.

| Part | Example |
| --- | --- |
| Slot declared by the mapping class | `sections` |
| Expected type | `String`, `Integer`, `Boolean`, a mapped class name, or `[]` followed by an element type |
| Presence rule | `required` or `optional` |
| Null rule | `nullable` or `nonNull` |

For example, the Markdown document uses `'sections []MarkdownSection required nonNull'`.
Declare maps independently of instance state. Each class contributes its own
fields, and a subclass declaration with the same JSON key overrides the
inherited entry. From Smalltalk source, use
`MarkdownDocument new fromJSON: (JSON decode: jsonText)` to hydrate an object
and `document toJSON asJSONString` to serialize it.

A missing optional key leaves its slot as it was. A nullable key accepts JSON
null as nil. Type and presence errors identify the JSON path before hydration
commits. Serialization emits shared references by value and rejects cycles.
Source definitions can name other staged classes in their optional `imports`
array. Runs load those definitions before evaluating source and identify
the loaded revisions in the execution trace.

## Run errors, project definitions, and roots

Send `self error: 'The result must contain a risks list'` to terminate a run
and show the diagnostic in Run Status. Returning `false` or `nil` still
returns a value to the verifier.

```smalltalk
| instance |
Object subclass: #Score instanceVariableNames: 'value'.
Score addProtocol: #testing method: 'double: aValue
    value := aValue.
    ^ value + value'.
instance := Score new.
instance assignRoot: #ExampleScore.
^ ExampleScore double: 21
```

Project-owned classes can receive new or replacement instance methods. The
method source is a String, so it can also come from `Model complete:`.
A root binding can be assigned once and its object remains mutable. A bare name
can refer to a project root. Lexical variables, instance variables, and registered
classes take precedence. Use `Object rootAt: #ExampleScore` for explicit lookup. Definitions
and rooted changes are available in the same run. Successful verification
makes them available for staging when the run finishes. Save Project persists
them. Failed and cancelled runs restore their prior state.

## FileSystem and FileStream

The configured project data directory is the starting point for path navigation.

```smalltalk
^ (FileSystem workingDirectory / 'reports' / 'notes.txt')
    readStreamDo: [:stream | stream upToEnd]
```

Path receivers support `/`, `parent`, `basename`, `exists`, `isDirectory`,
`isFile`, and `children`. Use `createDirectory` or `ensureCreateDirectory`
to propose a directory creation. Use `readStream` or `writeStream` to open a
file, or their block forms `readStreamDo:` and `writeStreamDo:` to close it
after the block.

Streams support `next`, `next:`, `upToEnd`, `contents`, `atEnd`,
`position`, `position:`, `reset`, `nextPut:`, `nextPutAll:`, and `close`.
Text is bounded to 256 KiB of UTF-8. Positions count Unicode code points from
zero. A write stream starts with an empty buffer and proposes its contents
when closed. The owner can approve one file or directory mutation after
successful verification. The file's parent directory must already exist.

Existing `FileSystem readText:` and `writeText:contents:` calls remain
available as deprecated compatibility messages.
