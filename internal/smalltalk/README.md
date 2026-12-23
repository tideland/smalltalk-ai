# Smalltalk AI source dialect

This package interprets source over `internal/object`. Query revision text is
executable only when it decodes as the
versioned `smalltalk-ai/source-query/v1` envelope.

## Grammar

The grammar below describes the accepted structural forms. Lexical identifiers
are UTF-8 letters or underscore followed by letters, digits, or underscore.
Comments use double quotes; strings use single quotes with doubled apostrophes.
Integers promote to LargeInteger. A decimal point followed by digits or a signed or unsigned exponent introduces a Float.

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
Primary      := Integer | Float | Symbol | String | true | false | nil | self | Identifier
              | "(" Expression ")" | Block | Character | DynamicArray
Character    := "$" CodePoint
DynamicArray := "{" (Expression (Period Expression)* Period?)? "}"
Block        := "[" BlockArguments? Temporaries? (Statement (Period Statement)* Period?)? "]"
BlockArguments := ":" Identifier (":" Identifier)? "|"
Workspace    := Temporaries? (Statement (Period | EndOfInput))*
```

`Keyword` is an identifier immediately followed by a colon. A keyword
send consumes one binary-expression argument per keyword. Receiver and arguments
evaluate left to right. Unary sends bind before binary sends, binary sends bind
before keyword sends, and binary sends associate left to right. A workspace does
not accept `^`. Cascades, literal arrays, `super`, non-local returns,
loops, reflection, and unknown syntax are rejected.

## Explicit inspection

`Diagnostics inspect: value` and `Diagnostics inspect: value named: aString`
return the evaluated value. Both evaluate their operands exactly once
and use the current execution's diagnostic recorder when enabled.
The [Workbench example](../../docs/workbench.md#capture-a-value) shows
two observations of a mutable collection.

## Semantics and limits

Arguments and declared temporaries are lexical names; temporaries start as the
runtime's nil object. Assignments update a declared temporary or a slot declared
by the method's defining class. They can also update a visible class variable. They cannot write arguments, `self`, or literals.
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
declare its own slots. Snapshot restore requires the current kernel classes,
identities and superclass relationships.

A later revision may add private instance variables. Activation extends
existing objects and subclass instances with nil defaults. Access remains
private to methods of the defining class. Activating an older revision
does not discard added storage or its values.

The source envelope fields are `schema`, `class`, `superclass`, `slots`, optional `classVariables`, `methods`,
and `workspace`. Each ordered method contains `protocol`, `selector`, and exact
`source`. Protocol is navigation metadata; it does not participate in dispatch.
Every method binding identifies its exact query revision and envelope digest.
Opening reconstructs trusted method closures from detached revision values but
does not evaluate user source.

The [Workbench settings](../../docs/ai.md#models) supply the default for
`Model complete:`. Use `Models choose: 'team' model: 'model-id'` for a named
connection. `Agent complete:` and `Agent newSession` use the selected ACP
adapter. `Agents choose: #Claude` selects a configured alias explicitly.
For one-shot recovery use `Agent complete: prompt ifUnavailable: [:reason | reason]`.
The one-argument block receives a safe diagnostic if the adapter is unavailable
or fails its turn. Cancellation and interpreter errors still propagate.
The strict `complete:` send takes a nonblank String or Prompt and returns a String owned by the
executing runtime. The workspace, source methods, and blocks share a limit of
four foreground calls and the run context. The Workbench streams the current
foreground reply while Smalltalk waits for the complete String. See the [DemoBank walkthrough](../../docs/demos.md).

Defaults: 256 KiB per source document, 10,000 AST nodes, 100,000 evaluated
expression/message nodes, 128 source-call depth, 5 seconds per local run or
45 seconds per model run,
1,000 trace events, and preview bounds of 200 nodes, depth 8, and 4,096 Unicode
code points per string. Browser preview/trace values are copies; live objects are
not exposed while J-04 owns a project.

The executable ArchitectureReview example and its acceptance path are specified
in [J-06@1](../../development/jobs/J-06@1.md). This subset is intentionally not
a claim of ANSI Smalltalk compatibility.

## Number

`Number` is the abstract, sealed parent of `Integer`, `Fraction`, `Float` and `Decimal`.
`LargeInteger` inherits from `Integer`. Send numeric messages directly to
values. In particular, converting a large integer to Float before squaring
can discard significant digits.

| Expression | Result | Class |
| --- | --- | --- |
| `42 squared` | `1764` | Integer |
| `2 raisedToInteger: 100` | `1267650600228229401496703205376` | LargeInteger |
| `(Decimal fromString: '1.20') squared` | `1.4400` | Decimal |
| `(Decimal fromString: '2.25') sqrt` | `1.50` | Decimal |
| `81 sqrt` | `9.0` | Float |
| `0 cos` | `1.0` | Float |

- `squared` sends `*` with the receiver itself. `raisedToInteger:` accepts
  an integer exponent. Integer, Fraction and Decimal use exact multiplication within
  the usual size and scale limits. Power zero returns one, including for
  zero. Only Float accepts negative exponents, e.g. `2.0 raisedToInteger: -3`.
- `sqrt` of an integer, Fraction or Float returns a Float, including NaN for negative
  inputs. Decimal roots use integer arithmetic. Exact roots retain the
  original scale. Other roots round half even to the larger of the input
  scale and 16 fractional places. Negative Decimal roots signal an error.
- `abs`, `negated`, `isZero`, `isPositive` and `isNegative` preserve exact
  comparisons. Neither sign predicate includes zero.
- `sin`, `cos`, `tan`, `arcSin`, `arcCos`, `arcTan`, `sinh`, `cosh`, `tanh`,
  `ln`, `log` (base 10), `log2`, `exp`, `degreesToRadians` and
  `radiansToDegrees` use binary64 and return Float. Trigonometry uses
  radians. `asFloat` explicitly requests binary64 conversion.

## Integer and String protocols

Integers support `+`, `-`, `*`, exact division `/`, floor division `//`, and the corresponding
remainder `\\`. A literal or result outside the signed 64-bit range uses
`LargeInteger`. Results that fit return an `Integer`. Division by zero is an
error. The remainder is zero or has the divisor's sign.

Both integer representations support `=`, `<`, `<=`, `>`, `>=`, `abs`,
`negated`, `isZero`, `isPositive`, `isNegative`, and `asString`. String
ordering is lexicographic and case-sensitive. `asInteger` parses a signed
decimal String. Use `trimBoth` to remove surrounding whitespace.

### Conversion matrix

Each column names a unary message. Cells show the returned values as text.
A whole Fraction reduces to the narrowest integer. Integer results promote
outside signed 64-bit range. In the table, L means 9223372036854775808.

| Source | asInteger | asFraction | asDecimal | asFloat | asString |
| --- | --- | --- | --- | --- | --- |
| String `'+2'` | 2 | 2 | 2 | 2.0 | +2 |
| Integer 2 | 2 | 2 | 2 | 2.0 | 2 |
| LargeInteger L | L | L | L | 9.223372036854776e+18 | L |
| Fraction −5/2 | −2 | −5/2 | −2.5 | −2.5 | −5/2 |
| Decimal −2.50 | −2 | −5/2 | −2.50 | −2.5 | −2.50 |
| Float −2.5 | −2 | −5/2 | −2.5 | −2.5 | −2.5 |
| String `'1/3'` | error | 1/3 | error | error | 1/3 |
| String `'1e2'` | error | error | error | 100.0 | 1e2 |
| Float infinity | error | error | error | +Inf | +Inf |

String conversion consumes the complete input as data. Use signed base-ten
digits for integers, fixed-point text for Decimal, and an optional signed
exponent for Float. Fraction and Decimal also accept signed ratios.
Empty input, junk, zero denominators and excessive sizes signal errors.
String arithmetic remains unchanged. Numeric `asInteger` truncates toward
zero. Use Decimal `asIntegerExact` to reject a fractional part. String
`printString` includes quotes while `asString` returns the raw value.

`'0.1' asDecimal` is exactly one tenth. `0.1 asDecimal` converts the
binary64 value to 0.1000000000000000055511151231257827021181583404541015625.
An unrepresentable exact Decimal signals an error. For a chosen scale use
`(1 / 3) asDecimal: 2 rounding: #halfEven` to obtain 0.33. All seven modes
below apply. Formatting with `printShowingDecimalPlaces:` changes only
presentation. Send `className` to inspect the actual class. A String can
answer `isIdentifier` or convert a short identifier with `asSymbol`.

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

Use `divideBy:scale:rounding:` for a rounded Decimal quotient and `roundToScale:rounding:` to set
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

## Float

`1.25`, `-2.0` and `1e-3` are binary64 values. Integer operands can mix
with Float. Use Decimal for exact fixed-point calculations. Snapshot
storage preserves all bits, including signed zero and NaN payloads.

```smalltalk
| radius area |
radius := 2.5.
area := Float pi * radius squared.
area printShowingDecimalPlaces: 3
```

| Purpose | Examples |
| --- | --- |
| Creation | `Float fromString: '0.5'`, `Float readFrom: text ifFail: [ 0.0 ]`, `3 asFloat` |
| Constants | `pi`, `halfPi`, `twoPi`, `threePi`, `e`, `machineEpsilon`, `precision`, `emin`, `emax`, `maxExactInteger` |
| Special values | `Float nan`, `Float infinity`, `Float negativeInfinity`, `Float negativeZero`, `isFinite`, `isInfinite`, `isNaN`, `signBit` |
| Arithmetic | `+`, `-`, `*`, `/`, `//`, `abs`, `sqrt`, `raisedTo:`, `timesTwoPower:`, `ln`, `exp`, `log:`, `sin`, `cos`, `tan`, `arcTan:` |
| Conversion | `floor`, `ceiling`, `rounded`, `truncated`, `integerPart`, `fractionPart`, `asScaledDecimal:`, `asTrueFraction`, `asApproximateFraction` |
| Representation | `exponent`, `significand`, `significandAsInteger`, `asIEEE64BitWord`, `Float fromIEEE64BitWord: bits`, `at: 1`, `printStringBase: 16` |

[Pharo 12 Float](https://github.com/pharo-project/pharo/blob/Pharo12/src/Kernel/Float.class.st)
inspired the initial selector list. Word indices 1 and 2 address high and
low words. Keep the new Float returned by `at:put:`. Stream printing uses
`nextPutAll:`. Radix printing uses bounded fixed-point expansion outside base ten.

## Fraction

Use `/` to divide integers, Decimals and Fractions exactly. The result has
a positive denominator and no common factors. A whole result becomes an
Integer or LargeInteger. Arithmetic with a Float returns a Float. Division
by zero, floor division by zero and reciprocals of zero signal an error,
including for `Float negativeZero`.

| Expression | Result |
| --- | --- |
| `6 / 8` | `3/4` |
| `(1 / 3) + (1 / 6)` | `1/2` |
| `(1 / 3) reciprocal` | `3` |
| `(Fraction fromString: '6/8') numerator` | `3` |
| `(6 / 8) denominator` | `4` |
| `0.1 asTrueFraction` | `3602879701896397/36028797018963968` |
| `0.1 asMinimalDecimalFraction` | `1/10` |
| `Float pi asApproximateFractionAtOrder: 3` | `355/113` |

For Float, `asFraction` and `asTrueFraction` preserve the binary value.
`asMinimalDecimalFraction` uses its shortest round-tripping decimal spelling.
`asApproximateFraction` uses continued fractions with a denominator limit
of 10 billion. `asApproximateFractionAtOrder:` accepts 1 through 1024 steps
after the integer part. Zero uses the automatic limit of 1024 steps.
Nonfinite values cannot be converted. Use `asString` for exact ratios
in JSON and parse those strings explicitly when decoding.

## Printing and text streams

`ReadStream`, `WriteStream` and `FileStream` share the abstract `Stream`
protocol. Positions count Unicode code points from zero. Use `position:`
to seek within the buffer and `reset` to return to its start. `contents`
returns the entire buffer without moving the cursor. Writes replace
existing characters at the cursor and extend the buffer as needed.
`close` is idempotent. Access after close fails. Streams live only within
the current run or callback. Save a String if the text must survive.

```smalltalk
| stream |
stream := WriteStream new.
stream nextPutAll: 'Booking '.
stream nextPut: $€.
stream space.
stream print: (Decimal fromString: '42.00').
stream lf.
stream contents
```

`nextPut:` takes a Character, including a literal such as `$0`, `$ä` or
`$😃`. The dollar sign consumes exactly the next Unicode code point, even
a closing bracket inside a block. Named forms include `Character space`,
`Character tab`, `Character cr` and `Character lf`. Output streams also
accept `space`, `tab`, `cr`, `lf` and `crlf` as direct messages.
`nextPutAll:` takes a String. For example, `$x asString` produces the
one-character String `'x'`. Characters can be saved in a project.

Send `print:` to a writable stream to invoke the object's `printOn:`
method. Define it once on a class such as Booking to control both stream
output and `printString` for that class and its subclasses.

```smalltalk
printOn: stream
    stream nextPutAll: 'Booking '.
    stream print: 42
```

With this method, `Booking new printString` returns `'Booking 42'`. The
following Workspace expression returns the same text without exposing
the temporary stream outside the block.

```smalltalk
String streamContents: [:stream | stream print: Booking new]
```

For raw data, use `asString` and `nextPutAll:`. For example, printing
`'I''m'` includes surrounding quotes and doubles the apostrophe, while
writing the String directly gives `I'm`. Printing a Character includes
its dollar prefix. User-defined `asString` can provide a separate raw
representation. Output streams hold at most 256 KiB of UTF-8. Recursive
printers share the usual call-depth and execution limits.

### Numeric and calendar output

`printPaddedWith:to:` left-pads an integer to a minimum width of 0 through
65,536 code points, counting the sign. Zero padding follows the minus
sign. Other padding precedes it. Width counts code points, so combining
marks and wide glyphs can occupy different numbers of display columns.
`printStringBase:` accepts integer bases 2 through 36 and uses uppercase
digits above nine.

| Expression | Resulting text |
| --- | --- |
| `42 printPaddedWith: $0 to: 4` | `0042` |
| `10000 printPaddedWith: $0 to: 4` | `10000` |
| `-42 printPaddedWith: $0 to: 5` | `-0042` |
| `255 printStringBase: 16` | `FF` |
| `(1 / 8) printString` | `1/8` |
| `(1 / 8) printShowingDecimalPlaces: 2` | `0.13` |
| `0.125 printShowingDecimalPlaces: 2` | `0.12` |
| `(Decimal fromString: '9.995') printShowingDecimalPlaces: 2` | `10.00` |

`printShowingDecimalPlaces:` accepts 0 through 1,000 places. Integer,
LargeInteger, Decimal and Fraction round exact values to nearest with
ties away from zero. Float rounds the stored binary64 value to nearest
with ties to even. Special Float values print as `NaN`, `+Inf` and
`-Inf`. For another Decimal rounding policy, use
`roundToScale:rounding:` before formatting. Printing leaves the original
number unchanged. Numeric output uses a decimal point without grouping.

Calendar `printString`, `asString` and stream output agree. Dates use
`YYYY-MM-DD` and times use `HH:MM:SS` with up to nine fractional digits
and no trailing fractional zeros. DateTime uses RFC 3339 in UTC, so
`2024-03-01T01:00:00+02:00` prints as `2024-02-29T23:00:00Z`. Duration
uses signed Go duration text such as `-1h30m0s` over the signed 64-bit
nanosecond range. These representations are independent of host locale.

### String interpolation

`format:` accepts one-based decimal fields in an Array or OrderedCollection
and named fields in a Dictionary with String keys. Dynamic arrays evaluate
the expressions between braces from left to right. Prepare numbers and
multiline fragments before interpolation.

```smalltalk
| fields |
fields := Dictionary new.
fields at: 'task' put: 'Summarize the bookings'.
fields at: 'input' put: ('Booking {1} = {2} USD' format:
    {42 printPaddedWith: $0 to: 4. (1 / 8) printShowingDecimalPlaces: 2}).
'Task: {task}
Input: {input}
Return {{summary}}.' format: fields
```

Double a brace to insert it literally. A field must be an identifier or a
positive index without leading zeros. Missing fields, zero, unmatched
braces and expressions inside fields signal errors. Inserted values use
`asString` and their text is never evaluated or expanded again. Both
template and output are bounded to 256 KiB of UTF-8.

## Typed text reads

Use `ReadStream on:` to process text returned by a model, agent or MCP tool.
The same reads work on an open FileStream.

```smalltalk
| stream date amount currency |
stream := ReadStream on: '2026-12-15;123.45;USD'.
date := Date readFrom: stream.
stream next.
amount := Decimal readFrom: stream.
stream next.
currency := stream upToEnd.
currency
```

Integer, Float, Decimal, Fraction, Date, DateTime, Time and Duration
understand `readFrom:` and `readFrom:ifFail:`. A stream read skips leading
whitespace and consumes one value, leaving the following separator.
A String argument must contain a complete value. A failed parse leaves
the cursor unchanged. For example, `Float readFrom: stream ifFail: [ nil ]`
returns nil on failure. In a loop, handle that case by stopping or advancing.

Positions count Unicode code points from zero. Use `peek` to look ahead,
`next` or `next:` to advance, and `upTo: $;` or `upTo: ';'` to return text before the
next semicolon and consume that separator. Use `position:`, `reset`,
`atEnd`, `contents`, `upToEnd` and `close` on either stream. A ReadStream
is read-only and lives for the current run.

## Shared class variables

```smalltalk
Object subclass: #Meter instanceVariableNames: 'label' classVariableNames: 'Count'.
Meter addProtocol: #accessing method: 'count
    ^ Count'.
Meter new count
```

A binding starts at nil. Instance methods on the declaring class and
descendants use the same value by name. Successful verified runs stage
changes. Failed runs restore the previous graph. Project Save persists
the graph, even without an application root. `new` still allocates without
automatically sending `initialize`.

## Bag and calendar values

```smalltalk
| visits |
visits := Bag new.
visits add: 'north'.
visits add: 'north'.
visits occurrencesOf: 'north'
```

`size` counts all occurrences. `includes:` checks membership. `do:` visits
each occurrence, with unspecified order between distinct keys.

`Date today`, `DateTime now` and `Time now` use UTC. `fromString:` accepts
`2026-12-14`, `2026-12-14T12:15:00+01:00` and `11:15:00` respectively.
Offsets normalize to UTC. Read `year`, `month`, `day` or `hour`, `minute`,
`second` where applicable. `asString` returns canonical text.

```smalltalk
(DateTime fromString: '2026-12-14T12:15:00+01:00') + (Duration fromString: '1h30m')
```

`Duration seconds: 90` accepts whole seconds. Durations use signed 64-bit
nanoseconds. Read `asSeconds` or `asNanoSeconds`. Addition wraps Time at
midnight. Date requires whole days. All four values support equality and Save.

## Net

Run this one-request listener, then send a request from a separate process
within ten seconds. The project remains busy during the wait.

```smalltalk
HTTPServer on: 8080 do: [:request |
    (request at: 'method') , ' ' , (request at: 'path')
]
```

```sh
curl http://127.0.0.1:8080/hello
```

The response is `GET /hello`. The block can also read `body`. The server
binds IPv4 loopback, runs the block on the interpreter thread, returns a
UTF-8 String and closes on success, error, timeout or cancellation.
A failed block produces HTTP 500. No server handle is saved.

From a separate STAI process, try `HTTPClient get: 'http://127.0.0.1:8080/hello'`
or `HTTPClient request: 'POST' url: url body: text`. Read `'status'` and
`'body'` from the response Dictionary. Redirects are returned to the caller.
Both endpoints limit UTF-8 bodies to one MiB. HTTP operations use a ten-second
timeout subject to the run deadline. Requests have external effects that
project rollback cannot undo.

## JSON documents

`JSONDecoder decode: aString` reads one UTF-8 JSON document into a read-only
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
including exact decimal and exponent forms such as `1.0` and `1e2`. Larger plain integer tokens become LargeIntegers. Other decimal or exponent
forms use Float when representable. Duplicate keys and trailing data produce
diagnostics. Under `Encoding`, the abstract `Encoder`, `Decoder` and
`Document` classes group JSON, CSV and Markdown by role. See
[Data types](../../docs/data-types.md) and [Streams](../../docs/streams.md)
for section lookup, row callbacks and the common read and write protocol.
Nonfinite Floats cannot be encoded.

Build a payload with ordinary Smalltalk objects and send `JSONEncoder encode: payload`
to get JSON text for a model prompt. Encoding supports Dictionaries with
String keys, OrderedCollections, Arrays, and the JSON scalar types above.
It rejects cycles and unsupported objects. Input and output have a 256 KiB
limit, with nesting and execution subject to additional bounds. Save Project retains reachable documents. Use
`asObject` for a detached copy or `asJSONString` for serialized text.

## Transcript output

In Workbench runs, `Transcript show: aString` appends text and returns the
String. Send `Transcript cr` for a newline, `Transcript tab` for a horizontal
tab, `Transcript space` for a space, or `Transcript clear` to empty the output.
Output is bounded per run and displayed in **Transcript**.

## Run inputs and JSON object mapping

`Prompt documentJSON` returns the accepted JSON document selected for the run,
or nil. Use `Prompt new task: instructions` to create a Prompt, `input:text:` to add
named data, `brief:` to select the latest named revision, and
`brief:revision:` to pin a revision. Each Prompt owns its Brief
references. Supply one `task:`, distinct input names, any number of `rule:`
messages and at most one `output:`. Fields require nonblank UTF-8 Strings.
Rendering orders task, inputs, rules and output, preserving order within
each group. The resolver appends explicitly requested Brief revisions.
Text remains verbatim, including newlines. The builder is transient.
See [updating existing source](../../docs/ai.md#updating-existing-source).

`Model complete:` accepts a String or a Prompt. A Prompt with no attached
Briefs sends only its text. Append document text explicitly when it should
be sent to the model.

Select a model by connection ID and model ID when a query needs to choose
its own model.

```smalltalk
| model prompt |
model := Models choose: 'team' model: 'gpt-4.1-mini'.
prompt := Prompt new task: 'Review the deployment notes.'.
prompt brief: 'EditorialPolicy'.
model complete: prompt
```

Use `Briefs add: 'EditorialPolicy' contents: 'Use plain language.'` to
create a Brief from source. Older source can still use `Contexts` for Brief editing. Use `Briefs update: 'EditorialPolicy'
content: [:text | text , ' Define abbreviations.']` to revise it. Edits are
visible to subsequent completions in the run and enter project staging when
you finish a verified run. Save the project to keep them.

Learn defaults to off. Enable it per Brief in **Briefs**.
`Prompt brief:improving:` supplies an optional learning instruction.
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
`EditorialDocument new fromJSON: (JSONDecoder decode: jsonText)` to hydrate an object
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
Whole text and write proposals are bounded to 256 KiB of UTF-8.
`CSVDecoder readFrom: stream do: block` accepts larger project files
with a 64 KiB logical record limit. Positions count Unicode code points from
zero. A write stream starts with an empty buffer and proposes its contents
when closed. The owner can approve one file or directory mutation after
successful verification. The file's parent directory must already exist.

Existing `FileSystem readText:` and `writeText:contents:` calls remain
available as deprecated compatibility messages.

## Progress in a Workbench dialog

Inside a UI callback, send `hide` or `show` to a control and `refresh`
to its panel to publish intermediate changes before a slow call. The
Workbench serializes input while the callback runs. The callback has a
90-second deadline. Services may time out earlier. A full-screen application retains verified changes after a failed callback.
Ordinary panels need a fresh launch after a callback error. See [DemoBank](../../docs/demos.md#demobank).

Use `button requires: #Agent` on a `UIButton` to make its visibility
depend on the current ACP configuration as well as `show` and `hide`.
The [application example](../../docs/internal-ui.md#adapt-a-button-to-agent-availability)
responds to changes in Settings without rebuilding the grid.

## Agent Client Protocol

[Host setup and example](../../docs/ai.md#acp-agents)

| Receiver | Message | Result |
| --- | --- | --- |
| `Agent` | `isConfigured` | True when this execution has a configured adapter. No process starts. |
| `Agents` | `choose: #Claude` | A configured Agent handle |
| `Agent` or a selected agent | `complete: aPrompt` | String from a fresh session |
| `Agent` or a selected agent | `newSession` | Transient AgentSession |
| Session | `complete: aPrompt` | String from the next turn |
| Session | `close` | Releases the adapter and returns nil |

Entry methods and panel callbacks share the existing Prompt renderer and
Brief resolver with Model. Each run or callback permits four completions
total across both paths. Each rendered request is limited to 16 KiB and
assistant text to 32 KiB. Up to four sessions may be open simultaneously
per owner. Entry runs have a 45-second deadline and callbacks 90 seconds.
Agent and session handles cannot be saved as roots or class variables.
Close sessions explicitly to release resources early.

### MCP tool schemas

Send `toolNames` for an OrderedCollection of names or `tools` for
Dictionaries in server order with name, description and decoded inputSchema.
Send `descriptionFor:` with a tool name String to read its description.
An unknown tool signals an error. Discovery never calls the tool.
See the [DemoBank examples](../../docs/ai.md#discover-a-tool-and-its-arguments).

Send `inputSchemaFor:` to an MCP connection with a tool name String to
obtain its advertised input schema as JSON text. A missing tool signals
an error. Use `connection inputSchemaFor: 'search-flight' ifUnavailable:
[:reason | ...]` to handle discovery failures. The one-argument block
receives a diagnostic String and its result becomes the return value.
Cancellation still interrupts execution. `callTool:arguments:` requires a Dictionary and returns a
JSONDocument, including support for fractional numbers. See
[DemoTravel](../../docs/demos.md#search-for-flights).
