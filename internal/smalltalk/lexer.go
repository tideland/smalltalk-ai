package smalltalk

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// token stores a lexical category, decoded text, and source byte offset.
//
// Implements: J-06@1/AC-01.
type token struct {
	kind, text string
	pos        int
}

// lex scans bounded source text into tokens with original byte offsets.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06, J-07@1/AC-01, J-13@1/AC-05, J-16@1/AC-02, J-17@1/AC-03, J-17@1/AC-07.
func lex(src, doc, revision string) ([]token, error) {
	if !utf8.ValidString(src) {
		return nil, &Diagnostic{Document: doc, Revision: revision, Line: 1, Column: 1, Message: "source is not UTF-8"}
	}
	if len(src) > MaxSource {
		return nil, &Diagnostic{Document: doc, Revision: revision, Line: 1, Column: 1, Message: "source byte limit exceeded"}
	}
	out := []token{}
	for i := 0; i < len(src); {
		r, n := utf8.DecodeRuneInString(src[i:])
		if unicode.IsSpace(r) {
			i += n
			continue
		}
		start := i
		if r == '$' {
			i += n
			if i == len(src) {
				return nil, diagnostic(src, doc, revision, start, "missing Character")
			}
			_, size := utf8.DecodeRuneInString(src[i:])
			out = append(out, token{"character", src[i : i+size], start})
			i += size
			continue
		}
		if r == '"' {
			i += n
			closed := false
			for i < len(src) {
				rr, nn := utf8.DecodeRuneInString(src[i:])
				i += nn
				if rr == '"' {
					closed = true
					break
				}
			}
			if !closed {
				return nil, diagnostic(src, doc, revision, start, "unterminated comment")
			}
			continue
		}
		if r == '\'' || (r == '#' && i+n < len(src) && src[i+n] == '\'') {
			kind := "string"
			if r == '#' {
				kind = "symbol"
				i += n
			}
			i += n
			var b strings.Builder
			closed := false
			for i < len(src) {
				rr, nn := utf8.DecodeRuneInString(src[i:])
				i += nn
				if rr == '\'' {
					if i < len(src) && src[i] == '\'' {
						b.WriteRune('\'')
						i++
						continue
					}
					closed = true
					break
				}
				b.WriteRune(rr)
			}
			if !closed {
				return nil, diagnostic(src, doc, revision, start, "unterminated string")
			}
			out = append(out, token{kind, b.String(), start})
			continue
		}
		if r == '#' {
			i += n
			name := i
			for i < len(src) {
				rr, nn := utf8.DecodeRuneInString(src[i:])
				if !unicode.IsLetter(rr) && !unicode.IsDigit(rr) && rr != '_' {
					break
				}
				i += nn
			}
			if !identifier(src[name:i]) {
				return nil, diagnostic(src, doc, revision, start, "expected identifier after #")
			}
			out = append(out, token{"symbol", src[name:i], start})
			continue
		}
		if unicode.IsLetter(r) || r == '_' {
			i += n
			for i < len(src) {
				rr, nn := utf8.DecodeRuneInString(src[i:])
				if !unicode.IsLetter(rr) && !unicode.IsDigit(rr) && rr != '_' {
					break
				}
				i += nn
			}
			text := src[start:i]
			if i < len(src) && src[i] == ':' && !(i+1 < len(src) && src[i+1] == '=') {
				text += ":"
				i++
			}
			kind := "id"
			if strings.Contains(" true false nil self ", " "+text+" ") {
				kind = "literal"
			}
			out = append(out, token{kind, text, start})
			continue
		}
		if unicode.IsDigit(r) {
			i += n
			for i < len(src) {
				rr, nn := utf8.DecodeRuneInString(src[i:])
				if !unicode.IsDigit(rr) {
					break
				}
				i += nn
			}
			digit := func(i int) bool { return i < len(src) && src[i] >= '0' && src[i] <= '9' }
			if i < len(src) && src[i] == '.' && digit(i+1) {
				i++
				for digit(i) {
					i++
				}
			}
			if i < len(src) && (src[i] == 'e' || src[i] == 'E') {
				j := i + 1
				if j < len(src) && (src[j] == '+' || src[j] == '-') {
					j++
				}
				if digit(j) {
					i = j
					for digit(i) {
						i++
					}
				}
			}
			out = append(out, token{"int", src[start:i], start})
			continue
		}
		if strings.ContainsRune("()[]{}|.^:", r) {
			i += n
			if r == ':' && i < len(src) && src[i] == '=' {
				i++
				out = append(out, token{"assign", ":=", start})
			} else {
				out = append(out, token{"punct", string(r), start})
			}
			continue
		}
		if strings.ContainsRune("+-*/\\~<>=,@%&?!", r) {
			i += n
			for i < len(src) && strings.ContainsRune("+-*/\\~<>=,@%&?!", rune(src[i])) {
				i++
			}
			out = append(out, token{"binary", src[start:i], start})
			continue
		}
		return nil, diagnostic(src, doc, revision, start, "unsupported character")
	}
	out = append(out, token{"eof", "", len(src)})
	return out, nil
}
