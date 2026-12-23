package smalltalk

import (
	"context"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
)

// TestFormatProtocols checks class identity, stream ownership, scalar emptiness and CSV conversion.
//
// Verifies: J-19@1/AC-01, J-19@1/AC-02, J-19@1/AC-03, J-19@1/AC-04, J-19@1/AC-06, J-19@1/AC-07, J-19@1/AC-08.
func TestFormatProtocols(t *testing.T) {
	rt := classlib.NewRuntime()
	for _, role := range []string{"Encoder", "Decoder", "Document"} {
		for _, format := range []string{"JSON", "CSV", "Markdown"} {
			c, ok := rt.Class(format + role)
			if !ok || c.Superclass().Name() != role || c.Superclass().Superclass().Name() != "Encoding" {
				t.Fatal(format, role)
			}
			if Validate(Definition{Schema: Schema, Class: format + role, Superclass: "Object"}) == nil {
				t.Fatal("unreserved", format, role)
			}
		}
	}
	checkPrinting(t, rt, map[string]string{
		`| decoder encoder doc | decoder := CSVDecoder new separator: '|'. doc := decoder decode: 'z|a
007|ä'. encoder := CSVEncoder new separator: ','. encoder encode: doc`: "z,a\n007,ä\n",
		`| input output | input := ReadStream on: 'z,a
007,ä
009,ok'. output := WriteStream new. CSVDecoder readFrom: input do: [:row | CSVEncoder write: row on: output]. output contents`: "007,ä\n009,ok\n",

		`| d | d := CSVDecoder new. d hasHeaders: false. ((d decode: '007,"a
b",') rows at: 1) at: 2`: "a\nb",
		`| d | d := CSVDecoder decode: 'z,x
"ß","x""y"'. (CSVDecoder decode: d asString) headers at: 1`: "z",
		`| d | d := CSVDecoder decode: 'z,x
"ß","x""y"'. ((CSVDecoder decode: d asString) rows at: 1) at: 'x'`: "x\"y",
		`| d w | d := CSVDecoder decode: 'z,x
007,ä'. w := WriteStream new. CSVEncoder write: d on: w. w contents`: "z,x\n007,ä\n",

		`| r w d | r := ReadStream on: 'ä{"n":1}'. r next. d := JSONDecoder readFrom: r. w := WriteStream new. d writeOn: w. w space. w contents`:        "{\"n\":1} ",
		`| r w | r := ReadStream on: 'ø# Heading'. r next. w := WriteStream new. MarkdownEncoder write: (MarkdownDecoder readFrom: r) on: w. w contents`: "# Heading",
		`| d | d := CSVDecoder decode: 'ref,n
007,12.50'. ((d rows at: 1) at: 'ref')`: "007",
		`| d | d := CSVDecoder decode: 'ref,n
007,12.50'. (((d rows at: 1) at: 'n') asDecimal + 1) asString`: "13.50",
		`| d | d := CSVDecoder new. d separator: '|'. d hasHeaders: false. d quote: '~'. (d decode: '~a|ä~|~b~~c~| ') asString`: "~a|ä~|~b~~c~| \n",
		`| s result | s := ReadStream on: 'a,b
x,ä
y,z'. result := ''. CSVDecoder readFrom: s do: [:row | result := result , (row at: 'b')]. s atEnd ifTrue: [result]`: "äz",
		`CSVEncoder encode: {'ä'. 'a,b'. 'a"b'. ''}`: "ä,\"a,b\",\"a\"\"b\",\n",
		`| r | r := ReadStream on: 'øa,b
1,2'. r next. (CSVDecoder readFrom: r) asString`: "a,b\n1,2\n",
	}, "Encoding new", "Document new", "Decoder new", "Encoder new", `CSVDecoder new quote: ','`, `CSVDecoder decode: 'a,a'`, `CSVDecoder decode: 'a,'`, `(((CSVDecoder decode: 'x
bad') rows at: 1) at: 'x') asInteger`, `| r | r := ReadStream on: 'x'. r close. CSVDecoder readFrom: r`)
	for src, want := range map[string]bool{`JSONDecoder decode: 'null'`: false, `JSONDecoder decode: '""'`: false, `JSONDecoder decode: '[]'`: true, `JSONDecoder decode: '{}'`: true, `CSVDecoder decode: 'x'`: true, `MarkdownDecoder decode: ''`: true} {
		got, err := Execute(t.Context(), rt, "("+src+") isEmpty", "formats")
		if err != nil || got != rt.Boolean(want) {
			t.Errorf("%s %v", src, err)
		}
	}
}

// TestMarkdownStructure verifies inert blocks and replacement boundaries.
//
// Verifies: J-19@1/AC-09, J-19@1/AC-10, J-19@1/AC-11.
func TestMarkdownStructure(t *testing.T) {
	text := "Intro\r\n# A\r\n### Sub\n~~~mermaid\n# fake [x](bad)\n~~~\n- a\n1. b\na|b\n---|---\n1|2\n# A\n[ok](url)\n<other>"
	pre := "| d | d := MarkdownDecoder decode: '" + text + "'. "
	checkPrinting(t, classlib.NewRuntime(), map[string]string{
		pre + "d asString":     text,
		pre + "d section: 'A'": text[len("Intro\r\n# A\r\n"):strings.LastIndex(text, "# A")],
		pre + "(d replaceSection: 'A' with: 'new') asString":       "Intro\r\n# A\r\nnew\r\n# A\n[ok](url)\n<other>",
		pre + "((d headings at: 2) at: 'level') asString":          "3",
		pre + "(d tableOfContents at: 3) at: 'text'":               "A",
		pre + "(d blocks at: 4) at: 'language'":                    "mermaid",
		pre + "(d blocks at: 7) at: 'kind'":                        "table",
		pre + "(d links at: 1) at: 'url'":                          "url",
		pre + "((d section: 'missing') = nil) ifTrue: ['missing']": "missing",
	})
}

// observedInput counts bytes and closes across block exits.
//
// Implements: J-19@1/AC-04, J-19@1/AC-05.
type observedInput struct {
	*strings.Reader
	bytes, closes int
	cancel        context.CancelFunc
}

// Read reports actual read-ahead and optionally cancels at the first fill.
//
// Implements: J-19@1/AC-05.
func (in *observedInput) Read(dst []byte) (int, error) {
	n, err := in.Reader.Read(dst)
	in.bytes += n
	if in.cancel != nil {
		in.cancel()
	}
	return n, err
}

// Close counts releases independently of the source execution result.
//
// Implements: J-19@1/AC-04.
func (in *observedInput) Close() error { in.closes++; return nil }

// TestStreamLifetime measures bounded input and cleanup on success, error and cancellation.
//
// Verifies: J-19@1/AC-04, J-19@1/AC-05, J-20@1/AC-04, J-20@1/AC-17, J-20@1/AC-18.
func TestStreamLifetime(t *testing.T) {
	for _, mode := range []string{"normal", "error", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			input := &observedInput{Reader: strings.NewReader("äx\r\n1\r\n" + strings.Repeat("x", 300000))}
			if mode == "cancel" {
				input.cancel = cancel
			}
			files := TextFiles{Info: func(context.Context, string) (fs.FileInfo, error) { return nil, nil }, Open: func(context.Context, string) (io.ReadSeekCloser, error) { return input, nil }}
			src := `(FileSystem workingDirectory / 'file') readStreamDo: [:s | s peek. s next. s position]`
			if mode != "normal" {
				src = `(FileSystem workingDirectory / 'file') readStreamDo: [:s | s next. CSVDecoder readFrom: s do: [:row | 'stop' error: 'first row']]`
			}
			ctx, recorder := diagnostics.New(ctx, "Workspace")
			result, _, err := ExecuteWithFiles(ctx, classlib.NewRuntime(), src, "lifetime", nil, nil, "", false, nil, files)
			if mode == "normal" {
				if err != nil {
					t.Fatal(err)
				}
				if n, _ := result.Integer(); n != 1 {
					t.Fatal(n)
				}
			} else if err == nil || mode == "cancel" && !strings.Contains(err.Error(), "canceled") || mode == "error" && !strings.Contains(err.Error(), "first row") {
				t.Fatal(err)
			}
			record := recorder.Finish(err)
			if mode == "error" && (len(record.Frames) != 3 || !record.Frames[0].Block || record.Frames[0].Selector != "error:" || record.Frames[1].Selector != "readFrom:do:") {
				t.Fatal(record)
			}
			if mode == "cancel" && record.Outcome != "cancelled" {
				t.Fatal(record)
			}
			if input.bytes != 4096 || input.closes != 1 {
				t.Fatal(input.bytes, input.closes)
			}
		})
	}
}
