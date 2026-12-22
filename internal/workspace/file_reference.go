package workspace

import (
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// fileReferences describes the path and stream protocols in the Class Browser.
//
// Implements: J-13@1/AC-08, J-13@1/AC-09.
func fileReferences(class string, protocols ...[]string) []object.MethodReference {
	var methods []object.MethodReference
	for _, protocol := range protocols {
		for _, header := range protocol[1:] {
			parts := strings.Fields(header)
			selector := parts[0]
			for i := 2; i < len(parts); i += 2 {
				selector += parts[i]
			}
			methods = append(methods, object.MethodReference{
				Protocol: protocol[0], Selector: selector, Header: header, Owner: class,
			})
		}
	}
	return methods
}

// formatHelp documents interpreter sends beside native document navigation.
//
// Implements: J-19@1/AC-01, J-19@1/AC-16.
func formatHelp(name string) []object.MethodReference {
	var refs []object.MethodReference
	add := func(owner, header, description string) {
		m := fileReferences(owner, []string{"data exchange", header})[0]
		m.Description = description
		refs = append(refs, m)
	}
	class := name + " class"
	switch name {
	case "CSVDecoder", "CSVEncoder":
		add(class, "new", "Create a configurable CSV codec with comma, double quote and headers.")
		add(name, "separator: character", "Choose one field separator distinct from the quote.")
		add(name, "quote: character", "Choose the quote character doubled inside escaped fields.")
		add(name, "hasHeaders: boolean", "Enable named rows or disable headers for positional rows.")
	case "MarkdownDocument":
		add(name, "blocks", "Return source blocks with kind, source and code language.")
		add(name, "links", "Return inline link text and URL pairs without fetching them.")
		add(name, "headings", "Return heading dictionaries with text and integer level.")
		add(name, "tableOfContents", "List headings in document order, retaining skipped levels.")
		add(name, "section: title", "Return the first matching body including subsections, or nil.")
		add(name, "replaceSection: title with: body", "Return a new document with the first matching body replaced, or nil.")
	case "CSVDocument":
		add(name, "headers", "Return ordered column names or an empty collection.")
		add(name, "rows", "Return detached Dictionaries or one-based ordered rows.")
	}
	switch name {
	case "CSVEncoder", "MarkdownEncoder", "JSONEncoder":
		add(class, "encode: value", "Return encoded text. CSV also accepts a sequence of String fields.")
		add(class, "write: value on: stream", "Encode at the current position and leave the destination open.")
	case "CSVDecoder", "MarkdownDecoder", "JSONDecoder":
		add(class, "decode: text", "Parse a UTF-8 String and return a document.")
		add(class, "readFrom: stream", "Decode the unread suffix without closing the stream.")
		if name == "CSVDecoder" {
			add(class, "readFrom: stream do: block", "Deliver one row at a time without building a document.")
		}
	case "CSVDocument", "MarkdownDocument", "JSONDocument":
		add(name, "isEmpty", "Test for no rows, no source text or an empty JSON container.")
		add(name, "asString", "Return the complete encoded document.")
		add(name, "writeOn: stream", "Write this document without closing the stream.")
	}
	return refs
}
