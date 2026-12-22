package smalltalk

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// codec identifies concrete encoder and decoder class receivers.
//
// Implements: J-19@1/AC-01.
func codec(name string) bool {
	switch name {
	case "JSONDecoder", "JSONEncoder", "CSVDecoder", "CSVEncoder", "MarkdownDecoder", "MarkdownEncoder":
		return true
	}
	return false
}

// documentSelector leaves ordinary Object and JSON navigation sends to native dispatch.
//
// Implements: J-19@1/AC-02.
func documentSelector(sel string) bool {
	switch sel {
	case "isEmpty", "asString", "writeOn:", "headers", "rows", "headings", "tableOfContents", "section:", "replaceSection:with:", "blocks", "links":
		return true
	}
	return false
}

// formatMessage handles default codecs, configured CSV receivers and document output.
//
// Implements: J-19@1/AC-02, J-19@1/AC-03, J-19@1/AC-08.
func (f *frame) formatMessage(name string, recv *object.Object, sel string, args []*object.Object) (*object.Object, error) {
	opt := standardCSV
	if strings.HasPrefix(name, "CSV") && codec(name) {
		if recv == nil && sel == "new" {
			if f.budget.codecs == nil {
				f.budget.codecs = make(map[*object.Object]csvOptions)
			}
			v := f.rt.NewCSVCodec(name)
			f.budget.codecs[v] = opt
			return v, nil
		}
		if recv != nil {
			var ok bool
			opt, ok = f.budget.codecs[recv]
			if !ok {
				return nil, errors.New("expired CSV codec")
			}
			switch sel {
			case "separator:", "quote:":
				s, _ := args[0].Text()
				ch, n := utf8.DecodeRuneInString(s)
				if (args[0].Class().Name() != "String" && args[0].Class().Name() != "Character") || n == 0 || n != len(s) || ch == '\r' || ch == '\n' || ch == 0 {
					return nil, errors.New("expected one CSV delimiter")
				}
				if sel == "quote:" {
					opt.Quote = ch
				} else {
					opt.Separator = ch
				}
				if opt.Quote == opt.Separator {
					return nil, errors.New("CSV quote and separator must differ")
				}
			case "hasHeaders:":
				opt.Headers, ok = args[0].Boolean()
				if !ok {
					return nil, errors.New("hasHeaders: requires Boolean")
				}
			default:
				return f.codecSend(name, opt, sel, args)
			}
			f.budget.codecs[recv] = opt
			return recv, nil
		}
	}
	if codec(name) {
		return f.codecSend(name, opt, sel, args)
	}
	if sel == "writeOn:" || sel == "asString" {
		var text *object.Object
		var err error
		if name == "CSVDocument" {
			text, err = f.csvEncode(recv, nil)
		} else {
			text, err = f.codecSend(strings.TrimSuffix(name, "Document")+"Encoder", standardCSV, "encode:", []*object.Object{recv})
		}
		if err != nil || sel == "asString" {
			return text, err
		}
		return f.writeFormat(text, args[0])
	}
	switch name {
	case "JSONDocument":
		if sel == "isEmpty" {
			return f.rt.Boolean(recv.EmptyJSON()), nil
		}
	case "CSVDocument":
		return f.csvAccess(recv, sel)
	case "MarkdownDocument":
		return f.markdownAccess(recv.DocumentText(), sel, args)
	}
	return nil, fmt.Errorf("%s does not understand %s", name, sel)
}

// writeFormat appends a complete encoded value without closing its destination.
//
// Implements: J-19@1/AC-02.
func (f *frame) writeFormat(text, dest *object.Object) (*object.Object, error) {
	out := f.budget.streams[dest]
	if out == nil {
		return nil, errors.New("expected output stream")
	}
	_, err := f.streamMessage(dest, out, "nextPutAll:", []*object.Object{text})
	return dest, err
}

// codecSend reads at the current position and separates record iteration from bounded documents.
//
// Implements: J-19@1/AC-02, J-19@1/AC-05, J-19@1/AC-08.
func (f *frame) codecSend(name string, opt csvOptions, sel string, args []*object.Object) (*object.Object, error) {
	if name == "CSVDecoder" && sel == "readFrom:do:" {
		s := f.budget.streams[args[0]]
		if s == nil || s.closed || s.write {
			return nil, errors.New("expected open input stream")
		}
		if s.iterating {
			return nil, errors.New("already iterating CSV input")
		}
		s.iterating = true
		defer func() { s.iterating = false }()
		if s.file != nil {
			_, err := f.csvRead(&recordCursor{s.reader, s}, opt, args[1])
			return args[0], err
		}
		cursor := tokenCursor(s.text[s.pos:])
		_, err := f.csvRead(&recordCursor{&cursor, s}, opt, args[1])
		return args[0], err
	}
	if strings.HasSuffix(name, "Decoder") && (sel == "decode:" || sel == "readFrom:") {
		input := args[0]
		if sel == "readFrom:" {
			s := f.budget.streams[input]
			if s == nil || s.closed || s.write {
				return nil, errors.New("expected open input stream")
			}
			var err error
			input, err = f.streamMessage(input, s, "upToEnd", nil)
			if err != nil {
				return nil, err
			}
		}
		if name == "JSONDecoder" {
			return f.decodeJSON(input)
		}
		text, _ := input.Text()
		if input.Class().Name() != "String" || len(text) > MaxSource || !utf8.ValidString(text) {
			return nil, errors.New("expected UTF-8 String up to 256 KiB")
		}
		if name == "MarkdownDecoder" {
			return f.rt.NewTextDocument("MarkdownDocument", text), nil
		}
		return f.csvRead(strings.NewReader(text), opt, nil)
	}
	if strings.HasSuffix(name, "Encoder") && (sel == "encode:" || sel == "write:on:") {
		v := args[0]
		var out *object.Object
		var err error
		switch name {
		case "JSONEncoder":
			out, err = f.rt.EncodeJSON(v)
		case "CSVEncoder":
			out, err = f.csvEncode(v, &opt)
		case "MarkdownEncoder":
			if v.Class().Name() != "MarkdownDocument" {
				return nil, errors.New("expected MarkdownDocument")
			}
			out = f.rt.String(v.DocumentText())
		}
		if err != nil || sel == "encode:" {
			return out, err
		}
		return f.writeFormat(out, args[1])
	}
	return nil, fmt.Errorf("%s does not understand %s", name, sel)
}
