# Data types and exchange

Run each example separately in Workspace. Use `className` to check the
result before converting it for display.

| Value | Representation and use |
| --- | --- |
| String, Character, Symbol | UTF-8 text, one code point, or an identifier such as `#Report` |
| Integer, LargeInteger | Signed 64-bit whole numbers promote automatically for larger values |
| Decimal | Exact base-ten digits with a scale. Specify rounding for nonterminating results |
| Fraction | Reduced ratio of integers, suitable for exact intermediate results |
| Float | Binary64 approximation. Nonfinite values cannot be written as JSON |
| Boolean, nil | Truth values and absence. JSON null decodes to nil |
| Array, OrderedCollection | One-based ordered elements |
| Dictionary, Set, Bag | Keyed values, unique members or members with counts |
| Date, Time, DateTime, Duration | Calendar dates, clocks, instants and elapsed time |

Keep identifiers as Strings. In this example the first column retains its
leading zeros. Only the amount participates in arithmetic.

```smalltalk
| data row |
data := CSVDecoder decode: 'id,amount
007,12.50'.
row := data rows at: 1.
(row at: 'id') , ' = ' , (((row at: 'amount') asDecimal + 1) asString)
```

The result is `007 = 13.50`. An invalid amount fails conversion. CSV decoding
does no type inference. Use an explicit scale when converting a ratio.

```smalltalk
('1/3' asFraction asDecimal: 2 rounding: #halfEven) asString
```

JSON keeps large plain integer tokens. For fractional money, exchange decimal
Strings to avoid converting through Float. JSON paths use slash-separated
keys and one-based indexes. `asObject` returns a detached copy.

```smalltalk
| document |
document := JSONDecoder decode: '{"orders":[{"price":"12.50"}]}'.
(document at: 'orders/1/price') asDecimal asString
```

## Documents

Under `Encoding`, the abstract classes `Decoder`, `Encoder` and `Document`
group the JSON, CSV and Markdown classes by responsibility. Use the concrete
decoder to create a document. The name `Markdown` is available for project classes. Save Project retains documents reachable from
project roots or class variables. Recreate older pre-beta projects if the
built-in class layout differs. Rename any project-defined MarkdownDocument
before transferring its source.

| Document | When `isEmpty` answers true |
| --- | --- |
| JSONDocument | Empty array or object. All scalars, including null and an empty String, answer false |
| CSVDocument | No data rows, including header-only input |
| MarkdownDocument | Zero source characters. Whitespace counts as content |

`headings` and `tableOfContents` return ordered Dictionaries with `text` and
integer `level`. `section:` returns the first matching body, excluding the
heading and including subordinate sections up to the next equal or shallower
heading. Missing names answer nil. Replacement returns a new document.

```smalltalk
| document revised |
document := MarkdownDecoder decode: '# Summary
Before
## Detail
Nested
# Appendix
Kept'.
revised := document replaceSection: 'Summary' with: 'After'.
revised section: 'Appendix'
```

The result is `Kept`. Unedited Markdown round-trips exactly. Inspect `blocks`
for kind, source, heading text and code language. The subset includes ATX
headings, paragraphs, ordered and unordered lists, simple pipe tables and
backtick or tilde fences. `links` lists inline text and URL pairs outside
fenced code. Unknown syntax stays in the source. Decoding performs no
network access, HTML execution or diagram rendering. To display extracted
text, send it to `UIMarkdown` in an application.

See [Streams](streams.md) for positional input, output and larger CSV files.
