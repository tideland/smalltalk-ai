# Smalltalk AI subset 1

This package interprets source over `internal/object`. It does not translate
Smalltalk to Go, and it has no database, HTTP, file, process, network, or provider
capabilities. Query revision text is executable only when it decodes as the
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
              | "(" Expression ")"
Workspace    := Temporaries? (Statement (Period | EndOfInput))*
```

`Keyword` is an identifier immediately followed by a colon. A keyword
send consumes one binary-expression argument per keyword. Receiver and arguments
evaluate left to right. Unary sends bind before binary sends, binary sends bind
before keyword sends, and binary sends associate left to right. A workspace does
not accept `^`. Blocks, cascades, symbols, arrays, `super`, non-local returns,
loops, reflection, and unknown syntax are rejected.

## Semantics and limits

Arguments and declared temporaries are lexical names; temporaries start as the
runtime's nil object. Assignments update a declared temporary or a slot declared
by the method's defining class. They cannot write arguments, `self`, or literals.
There is no implicit variable creation. A method without an explicit return
returns `self`; a workspace returns its last expression or nil when empty.

Only `ClassName new` is accepted as a named class receiver. `Dictionary new`,
`Set new`, and `OrderedCollection new` call the existing runtime constructors.
No first-class classes or general class-side methods are added. Normal runtime
dispatch determines selectors, arity, inheritance, and private-slot access.

The source envelope fields are `schema`, `class`, `superclass`, `slots`, `methods`,
and `workspace`. Each ordered method contains `protocol`, `selector`, and exact
`source`. Protocol is navigation metadata; it does not participate in dispatch.
Every method binding identifies its exact query revision and envelope digest.
Opening reconstructs trusted method closures from detached revision values but
does not evaluate user source.

Defaults: 256 KiB per source document, 10,000 AST nodes, 100,000 evaluated
expression/message nodes, 128 source-call depth, 5 seconds per browser run,
1,000 trace events, and preview bounds of 200 nodes, depth 8, and 4,096 Unicode
code points per string. Browser preview/trace values are copies; live objects are
not exposed while J-04 owns a project.

The executable ArchitectureReview example and its acceptance path are specified
in [J-06@1](../../development/jobs/J-06@1.md). This subset is intentionally not
a claim of ANSI Smalltalk compatibility.
