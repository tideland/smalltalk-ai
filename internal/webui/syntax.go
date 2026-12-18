package webui

import (
	"errors"
	"unicode"
	"unicode/utf16"

	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// syntaxIssue identifies a half-open CodeMirror range in UTF-16 code units.
// A valid draft has an empty message.
//
// Implements: J-17@2/AC-24.
type syntaxIssue struct {
	From, To int
	Message  string
}

// checkSyntax translates one-based rune coordinates into absolute browser offsets.
// A missing token at EOF marks the last non-space rune so the underline remains visible.
//
// Implements: J-17@2/AC-24.
func checkSyntax(kind, src string) (syntaxIssue, error) {
	err := smalltalk.CheckSyntax(kind, src)
	var diagnostic *smalltalk.Diagnostic
	if !errors.As(err, &diagnostic) {
		return syntaxIssue{}, err
	}
	issue := syntaxIssue{Message: diagnostic.Message}
	line, column, offset := 1, 1, 0
	for _, r := range src {
		next := offset + utf16.RuneLen(r)
		if line == diagnostic.Line && column == diagnostic.Column {
			issue.From, issue.To = offset, next
			break
		}
		if !unicode.IsSpace(r) {
			issue.From, issue.To = offset, next
		}
		offset = next
		if r == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return issue, nil
}
