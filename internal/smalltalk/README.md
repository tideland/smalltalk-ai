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
The send takes a nonblank String prompt and returns a String owned by the
executing runtime. The workspace, source methods, and blocks share one call
allowance and the run context. The host supplies the completion adapter at run
time. See the [OpenAI ReviewNotes example](../../docs/getting-started.md#5-summarize-review-notes-with-openai).

Defaults: 256 KiB per source document, 10,000 AST nodes, 100,000 evaluated
expression/message nodes, 128 source-call depth, 5 seconds per local run or
45 seconds per model run,
1,000 trace events, and preview bounds of 200 nodes, depth 8, and 4,096 Unicode
code points per string. Browser preview/trace values are copies; live objects are
not exposed while J-04 owns a project.

The executable ArchitectureReview example and its acceptance path are specified
in [J-06@1](../../development/jobs/J-06@1.md). This subset is intentionally not
a claim of ANSI Smalltalk compatibility.
