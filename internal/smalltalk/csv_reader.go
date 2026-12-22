package smalltalk

import (
	"context"
	"fmt"
	"io"
	"unicode/utf8"
)

// csvOptions describes a single CSV dialect.
//
// Implements: J-19@1/AC-06.
type csvOptions struct {
	Separator, Quote rune
	Headers          bool
}

const maxCSVRecord = 64 << 10

var standardCSV = csvOptions{',', '"', true}

// scanCSV consumes one logical record at a time, retaining only the current fields.
//
// Implements: J-19@1/AC-05, J-19@1/AC-06, J-19@1/AC-08.
func scanCSV(ctx context.Context, in io.RuneReader, opt csvOptions, emit func([]string) error) error {
	var fields []string
	var field []byte
	var quoted, after, cr bool
	record, width, size := 1, 0, 0
	fail := func(reason string) error {
		return fmt.Errorf("CSV record %d field %d: %s", record, len(fields)+1, reason)
	}
	finish := func() error {
		if width != 0 && len(fields)+1 != width {
			return fail(fmt.Sprintf("expected %d fields", width))
		}
		fields = append(fields, string(field))
		width = len(fields)
		if err := emit(fields); err != nil {
			return err
		}
		record++
		size = 0
		fields = nil
		field = nil
		after = false
		return nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		ch, n, err := in.ReadRune()
		if err == io.EOF {
			if quoted {
				return fail("unterminated quote")
			}
			if cr {
				return fail("expected LF after CR")
			}
			if size > 0 {
				return finish()
			}
			return nil
		}
		if err != nil {
			return err
		}
		if ch == utf8.RuneError && n == 1 {
			return fail("invalid UTF-8")
		}
		size += n
		if size > maxCSVRecord {
			return fail("record exceeds 64 KiB")
		}
		if quoted {
			if ch == opt.Quote {
				quoted = false
				after = true
			} else {
				field = utf8.AppendRune(field, ch)
			}
			continue
		}
		if cr && ch != '\n' {
			return fail("expected LF after CR")
		}
		switch ch {
		case '\r':
			cr = true
		case '\n':
			cr = false
			if err := finish(); err != nil {
				return err
			}
		case opt.Separator:
			fields = append(fields, string(field))
			field = nil
			after = false
		case opt.Quote:
			if after {
				field = utf8.AppendRune(field, ch)
			} else if len(field) > 0 {
				return fail("unexpected quote")
			}
			quoted = true
			after = false
		default:
			if after {
				return fail("text after closing quote")
			}
			field = utf8.AppendRune(field, ch)
		}
	}
}
