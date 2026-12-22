# Streams and bounded text

Run each example separately in Workspace. A stream position counts Unicode
code points from zero. `peek` leaves the position alone, `next` advances it
and answers nil at end, and `reset` returns to zero. Use `position:` for a
specific offset in bounded text. `contents` returns the whole buffer and
`upToEnd` consumes the remaining text.

```smalltalk
| input output document |
input := ReadStream on: 'ø{"n":42}'.
input next.
document := JSONDecoder readFrom: input.
output := WriteStream new.
document writeOn: output.
output space.
output contents
```

The result is `{"n":42}` followed by a space. For JSON, CSV and Markdown,
`decode:` accepts a String and `readFrom:` reads from the current position
to the end. Use `encode:` or `asString` for text and `write:on:` or
`writeOn:` for an open destination. These sends leave both streams open.
Close handles you open yourself. Closed handles reject further I/O.
Use block forms for cleanup on return, failure or cancellation. Streams
and callbacks cannot be saved as project state.

## CSV

Defaults are comma, double quote and one header record. Header names must
be nonempty and unique. `headers` preserves their order. `rows` returns
ordered rows with String keys, or positional rows without headers.
Spaces, empty fields and embedded line endings are significant. Input accepts
LF, CRLF and an unterminated final line. Double a quote inside a quoted field.
Output uses LF between records and after the last row.

```smalltalk
| reader writer output data |
reader := CSVDecoder new.
reader separator: '|'.
reader quote: '~'.
reader hasHeaders: false.
data := reader decode: '007|~a|b~'.
writer := CSVEncoder new.
writer separator: '|'.
writer quote: '~'.
writer hasHeaders: false.
output := WriteStream new.
writer write: (data rows at: 1) on: output.
output contents
```

This writes `007|~a|b~` followed by LF. A CSV document uses its original
dialect for `asString` and `writeOn:`. Explicit encoders use their own settings.
In a `readFrom:do:` callback, send `CSVEncoder write: row on: output` to
write one data row in input column order. For an independent Dictionary,
supply an Array of String values in the desired order.

To process rows without collecting
them, keep only the running result in the callback. This example returns 5.

```smalltalk
| total input |
total := 0.
input := ReadStream on: 'quantity
2
3'.
CSVDecoder readFrom: input do: [:row |
    total := total + (row at: 'quantity') asInteger
].
total asString
```

## Project files

This example proposes a file in the project's FileSystem directory. The
daemon defaults to a private directory beside the project, named after
the database with a `.files` suffix. The parent must exist.

```smalltalk
(FileSystem workingDirectory / 'counts.csv') writeStreamDo: [:output |
    CSVEncoder write: {'quantity'} on: output.
    CSVEncoder write: {'5'} on: output.
    'Proposed'
]
```

After a successful run, use **Apply proposed filesystem change…** in Run
Status and approve creation or replacement. Applications ask in a dialog.
Cancelling leaves the file unchanged. Only one proposal can be pending.
Once approved, read it back with the following expression.

```smalltalk
| total |
total := 0.
(FileSystem workingDirectory / 'counts.csv') readStreamDo: [:input |
    CSVDecoder readFrom: input do: [:row |
        total := total + (row at: 'quantity') asInteger
    ]
].
total asString
```

| Operation | Limit |
| --- | --- |
| Whole text or complete document input and encoded output | 256 KiB UTF-8 per value |
| Sequential CSV file input | 4 KiB input buffer and 64 KiB per logical record including quotes and terminator |
| Pending file write | 256 KiB buffered until approved |

Sequential input may exceed 256 KiB in total. The reader retains headers
and the current record. Application code can still retain rows, and normal
execution budgets apply. Use a fresh file stream for large input. Whole-file
access, token parsing and random positioning require bounded text. Writing
rows one by one still buffers the complete proposal. No bytes are published
until approval. See [Data types](data-types.md) for conversion examples.
