package smalltalk

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// mdBlock records source byte boundaries without altering whitespace or line endings.
//
// Implements: J-19@1/AC-09.
type mdBlock struct {
	kind, text, language string
	start, end, level    int
}

var atx = regexp.MustCompile("^ {0,3}(#{1,6})(?:[ \\t]+(.*)|$)")
var closingHashes = regexp.MustCompile("[ \\t]+#+[ \\t]*$")
var listMarker = regexp.MustCompile("^ *([-+*]|[0-9]+[.)])[ \\t]+")
var inlineLink = regexp.MustCompile("\\[([^]\\n]*)\\]\\(([^)\\n]*)\\)")
var pipeRule = regexp.MustCompile("^\\|? *:?-{3,}:? *(?:\\| *:?-{3,}:? *)+\\|?$")

// markdownBlocks recognizes a small inert block grammar, treating fences as opaque.
//
// Implements: J-19@1/AC-09, J-19@1/AC-10.
func markdownBlocks(src string) []mdBlock {
	lines := strings.SplitAfter(src, "\n")
	var blocks []mdBlock
	offset := 0
	for i := 0; i < len(lines); i++ {
		raw := strings.TrimRight(lines[i], "\r\n")
		b := mdBlock{kind: "paragraph", start: offset}
		offset += len(lines[i])
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		marker := trimmed[0]
		n := 0
		for n < len(trimmed) && trimmed[n] == marker {
			n++
		}
		switch {
		case (marker == 96 || marker == '~') && n >= 3:
			b.kind = "code"
			b.language = strings.TrimSpace(trimmed[n:])
			for i+1 < len(lines) {
				i++
				offset += len(lines[i])
				line := strings.TrimSpace(lines[i])
				if len(line) >= n && strings.Trim(line, string(marker)) == "" {
					break
				}
			}
		case atx.MatchString(raw):
			m := atx.FindStringSubmatch(raw)
			b.kind = "heading"
			b.level = len(m[1])
			b.text = strings.TrimSpace(closingHashes.ReplaceAllString(m[2], ""))
		case listMarker.MatchString(raw):
			b.kind = "unorderedList"
			if trimmed[0] >= '0' && trimmed[0] <= '9' {
				b.kind = "orderedList"
			}
		case strings.Contains(raw, "|") && i+1 < len(lines) && pipeRule.MatchString(strings.TrimSpace(lines[i+1])):
			b.kind = "table"
			for i+1 < len(lines) && strings.Contains(lines[i+1], "|") && !atx.MatchString(lines[i+1]) {
				i++
				offset += len(lines[i])
			}
		}
		b.end = offset
		if len(blocks) > 0 {
			last := &blocks[len(blocks)-1]
			if last.end == b.start && last.kind == b.kind && (b.kind == "paragraph" || strings.HasSuffix(b.kind, "List")) {
				last.end = b.end
				continue
			}
		}
		blocks = append(blocks, b)
	}
	return blocks
}

// markdownAccess extracts the first matching subtree or returns a new document with its body replaced.
//
// Implements: J-19@1/AC-09, J-19@1/AC-10, J-19@1/AC-11.
func (f *frame) markdownAccess(src, sel string, args []*object.Object) (*object.Object, error) {
	if sel == "isEmpty" {
		return f.rt.Boolean(src == ""), nil
	}
	blocks := markdownBlocks(src)
	if sel == "section:" || sel == "replaceSection:with:" {
		for _, v := range args {
			if v.Class().Name() != "String" {
				return nil, fmt.Errorf("expected Markdown String")
			}
		}
		title, _ := args[0].Text()
		for i, h := range blocks {
			if h.level == 0 || h.text != title {
				continue
			}
			end := len(src)
			for _, next := range blocks[i+1:] {
				if next.level > 0 && next.level <= h.level {
					end = next.start
					break
				}
			}
			if sel == "section:" {
				return f.rt.String(src[h.end:end]), nil
			}
			body, _ := args[1].Text()
			newline := "\n"
			if strings.HasSuffix(src[:h.end], "\r\n") {
				newline = "\r\n"
			}
			if body != "" && !strings.HasSuffix(src[:h.end], "\n") {
				body = newline + body
			}
			if end < len(src) && body != "" && !strings.HasSuffix(body, "\n") {
				body += newline
			}
			result := src[:h.end] + body + src[end:]
			if len(result) > MaxSource {
				return nil, fmt.Errorf("Markdown exceeds 256 KiB")
			}
			return f.rt.NewTextDocument("MarkdownDocument", result), nil
		}
		return f.rt.Nil(), nil
	}
	out := f.rt.OrderedCollection()
	add := func(keys, values []string, level int) error {
		item, err := f.record(keys, values)
		if err != nil {
			return err
		}
		if level > 0 {
			if _, err = f.rt.SendContext(f.ctx, item, "at:put:", f.rt.String("level"), f.rt.Integer(int64(level))); err != nil {
				return err
			}
		}
		_, err = f.rt.SendContext(f.ctx, out, "add:", item)
		return err
	}
	for _, b := range blocks {
		raw := src[b.start:b.end]
		switch sel {
		case "headings", "tableOfContents":
			if b.level > 0 {
				if err := add([]string{"text"}, []string{b.text}, b.level); err != nil {
					return nil, err
				}
			}
		case "blocks":
			if err := add([]string{"kind", "source", "language", "text"}, []string{b.kind, raw, b.language, b.text}, b.level); err != nil {
				return nil, err
			}
		case "links":
			if b.kind != "code" {
				for _, m := range inlineLink.FindAllStringSubmatch(raw, -1) {
					if err := add([]string{"text", "url"}, m[1:], 0); err != nil {
						return nil, err
					}
				}
			}
		default:
			return nil, fmt.Errorf("unsupported Markdown selector %s", sel)
		}
	}
	return out, nil
}
