package smalltalk

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// recordCursor keeps the caller's character position independent of byte buffering.
//
// Implements: J-19@1/AC-05.
type recordCursor struct {
	reader io.RuneReader
	stream *fileStream
}

// ReadRune advances the position for each consumed code point.
//
// Implements: J-19@1/AC-05.
func (c *recordCursor) ReadRune() (rune, int, error) {
	if c.stream.closed {
		return 0, 0, fmt.Errorf("closed CSV input")
	}
	ch, n, err := c.reader.ReadRune()
	if err == nil {
		c.stream.pos++
	}
	return ch, n, err
}

// csvData retains column order separately from named lookup.
//
// Implements: J-19@1/AC-07.
type csvData struct {
	Options csvOptions
	Headers []string
	Rows    [][]string
}

// csvRead builds a document only when no callback was supplied.
//
// Implements: J-19@1/AC-06, J-19@1/AC-07, J-19@1/AC-08.
func (f *frame) csvRead(in io.RuneReader, opt csvOptions, block *object.Object) (*object.Object, error) {
	d := csvData{Options: opt}
	err := scanCSV(f.ctx, in, opt, func(row []string) error {
		if opt.Headers && d.Headers == nil {
			seen := map[string]bool{}
			for i, k := range row {
				if k == "" || seen[k] {
					return fmt.Errorf("CSV record 1 field %d: empty or duplicate header", i+1)
				}
				seen[k] = true
			}
			d.Headers = row
			return nil
		}
		if block == nil {
			d.Rows = append(d.Rows, row)
			return nil
		}
		v, err := f.record(d.Headers, row)
		if err != nil {
			return err
		}
		// Retain the column order only for the lifetime of this callback.
		if d.Headers != nil {
			if f.budget.csvColumns == nil {
				f.budget.csvColumns = make(map[*object.Object][]string)
			}
			f.budget.csvColumns[v] = d.Headers
			defer delete(f.budget.csvColumns, v)
		}
		_, err = f.rt.SendContext(f.ctx, block, "value:", v)
		return err
	})
	if err != nil || block != nil {
		return nil, err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	return f.rt.NewTextDocument("CSVDocument", string(data)), nil
}

// record constructs detached ordered or named String fields.
//
// Implements: J-19@1/AC-07.
func (f *frame) record(keys, fields []string) (*object.Object, error) {
	var row *object.Object
	if keys == nil {
		row = f.rt.OrderedCollection()
	} else {
		row = f.rt.Dictionary()
	}
	for i, s := range fields {
		var err error
		if keys == nil {
			_, err = f.rt.SendContext(f.ctx, row, "add:", f.rt.String(s))
		} else {
			if i >= len(keys) {
				return nil, fmt.Errorf("invalid CSV width")
			}
			_, err = f.rt.SendContext(f.ctx, row, "at:put:", f.rt.String(keys[i]), f.rt.String(s))
		}
		if err != nil {
			return nil, err
		}
	}
	return row, nil
}

// csvAccess returns a fresh view so edits cannot alter the decoded source.
//
// Implements: J-19@1/AC-07.
func (f *frame) csvAccess(v *object.Object, sel string) (*object.Object, error) {
	var d csvData
	if err := json.Unmarshal([]byte(v.DocumentText()), &d); err != nil {
		return nil, err
	}
	switch sel {
	case "isEmpty":
		return f.rt.Boolean(len(d.Rows) == 0), nil
	case "headers":
		return f.record(nil, d.Headers)
	case "rows":
		rows := f.rt.OrderedCollection()
		for _, fields := range d.Rows {
			row, err := f.record(d.Headers, fields)
			if err != nil {
				return nil, err
			}
			if _, err = f.rt.SendContext(f.ctx, rows, "add:", row); err != nil {
				return nil, err
			}
		}
		return rows, nil
	}
	return nil, fmt.Errorf("unknown CSV selector %s", sel)
}

// csvEncode quotes fields containing line endings, delimiters or quote characters.
//
// Implements: J-19@1/AC-08.
func (f *frame) csvEncode(v *object.Object, settings *csvOptions) (*object.Object, error) {
	var d csvData
	opt := standardCSV
	if settings != nil {
		opt = *settings
	}
	switch v.Class().Name() {
	case "CSVDocument":
		if err := json.Unmarshal([]byte(v.DocumentText()), &d); err != nil {
			return nil, err
		}
		if settings == nil {
			opt = d.Options
		}
		if opt.Headers && len(d.Headers) > 0 {
			d.Rows = append([][]string{d.Headers}, d.Rows...)
		}
	case "Dictionary", "OrderedCollection", "Array":
		headers := f.budget.csvColumns[v]
		count := len(headers)
		if v.Class().Name() == "Dictionary" {
			if headers == nil {
				return nil, fmt.Errorf("supply Dictionary fields as an Array in column order")
			}
		} else {
			size, err := f.rt.SendContext(f.ctx, v, "size")
			if err != nil {
				return nil, err
			}
			n, _ := size.Integer()
			count = int(n)
		}
		if count > maxCSVRecord {
			return nil, fmt.Errorf("CSV record exceeds 64 KiB")
		}
		row := make([]string, count)
		total := 0
		for i := range row {
			var field *object.Object
			if headers != nil {
				field = f.rt.DictionaryStringEntry(v, headers[i])
			} else {
				var err error
				field, err = f.rt.SendContext(f.ctx, v, "at:", f.rt.Integer(int64(i+1)))
				if err != nil {
					return nil, err
				}
			}
			if field == nil || field.Class().Name() != "String" {
				return nil, fmt.Errorf("CSV field %d requires String", i+1)
			}
			row[i], _ = field.Text()
			total += len(row[i]) + 1
			if total > maxCSVRecord {
				return nil, fmt.Errorf("CSV record exceeds 64 KiB")
			}
		}
		d.Rows = [][]string{row}
	default:
		return nil, fmt.Errorf("expected CSVDocument or sequence of Strings")
	}
	var b strings.Builder
	q := string(opt.Quote)
	for _, row := range d.Rows {
		start := b.Len()
		for i, s := range row {
			if i > 0 {
				b.WriteRune(opt.Separator)
			}
			if strings.ContainsAny(s, q+string(opt.Separator)+"\r\n") {
				s = q + strings.ReplaceAll(s, q, q+q) + q
			}
			b.WriteString(s)
		}
		b.WriteByte('\n')
		if b.Len()-start > maxCSVRecord || b.Len() > MaxSource {
			return nil, fmt.Errorf("CSV record or document exceeds limit")
		}
	}
	return f.rt.String(b.String()), nil
}
