// Package smalltalk implements the bounded Smalltalk AI subset used by J-06.
// It interprets source over the existing object runtime and has no storage or HTTP dependency.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06.
package smalltalk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

const (
	Schema    = "smalltalk-ai/source-query/v1"
	MaxSource = 256 << 10
	MaxNodes  = 10000
	MaxSteps  = 100000
	MaxDepth  = 128
)

// Definition is the versioned JSON envelope stored in query revision text.
//
// Implements: J-06@1/AC-03, J-06@1/AC-04.
type Definition struct {
	Schema     string   `json:"schema"`
	Class      string   `json:"class"`
	Superclass string   `json:"superclass"`
	Slots      []string `json:"slots"`
	Methods    []Method `json:"methods"`
	Workspace  string   `json:"workspace"`
}

// Method records browsing protocol, dispatch selector, and exact source text.
//
// Implements: J-06@1/AC-03.
type Method struct {
	Protocol string `json:"protocol"`
	Selector string `json:"selector"`
	Source   string `json:"source"`
}

// Revision is a detached immutable source query identity passed across the host boundary.
//
// Implements: J-06@1/AC-03, J-06@1/AC-08.
type Revision struct {
	Kind       string
	Identifier string
	Version    int
	Text       string
}

// Diagnostic identifies a source failure by document, revision, and one-based source coordinates.
//
// Implements: J-06@1/AC-01.
type Diagnostic struct {
	Document     string
	Revision     string
	Line, Column int
	Message      string
	Stack        []string
	cause        error
}

// Error formats a source diagnostic without discarding its structured coordinates.
//
// Implements: J-06@1/AC-01.
func (d *Diagnostic) Error() string {
	location := fmt.Sprintf("%s %s:%d:%d: %s", d.Document, d.Revision, d.Line, d.Column, d.Message)
	if len(d.Stack) > 0 {
		location += "\nSource stack: " + strings.Join(d.Stack, " > ")
	}
	return location
}

// Unwrap returns the underlying execution failure for error matching.
//
// Implements: J-06@1/AC-10.
func (d *Diagnostic) Unwrap() error { return d.cause }

// Encode validates and serializes a definition into its immutable revision envelope.
//
// Implements: J-06@1/AC-03, J-06@1/AC-04.
func Encode(d Definition) (string, error) {
	if err := Validate(d); err != nil {
		return "", err
	}
	b, err := json.Marshal(d)
	if len(b) > MaxSource {
		return "", errors.New("source envelope exceeds byte limit")
	}
	return string(b), err
}

// Decode recognizes and validates only explicitly versioned source envelopes.
// Ordinary query text remains data and is reported as not being a source definition.
//
// Implements: J-06@1/AC-03, J-06@1/AC-08.
func Decode(text string) (Definition, bool, error) {
	var d Definition
	if !utf8.ValidString(text) {
		if strings.Contains(text, `"schema"`) {
			return d, true, errors.New("source envelope is not UTF-8")
		}
		return d, false, nil
	}
	if !strings.HasPrefix(strings.TrimSpace(text), "{") {
		return d, false, nil
	}
	if len(text) > MaxSource {
		if strings.Contains(text, `"schema"`) {
			return d, true, errors.New("source envelope exceeds byte limit")
		}
		return d, false, nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &probe); err != nil {
		if strings.Contains(text, `"schema"`) {
			return d, true, err
		}
		return d, false, nil
	}
	if _, ok := probe["schema"]; !ok {
		return d, false, nil
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&d); err != nil {
		return d, true, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return d, true, errors.New("source envelope has trailing JSON data")
	}
	if err := Validate(d); err != nil {
		return d, true, err
	}
	return d, true, nil
}

// Validate checks definition identity, source bounds, selector uniqueness, and method headers.
//
// Implements: J-06@1/AC-01, J-06@1/AC-03, J-06@1/AC-06.
func Validate(d Definition) error {
	if d.Schema != Schema || !identifier(d.Class) || !identifier(d.Superclass) || d.Class == d.Superclass || strings.Contains(" Object UndefinedObject Boolean Integer String Dictionary Set OrderedCollection ", " "+d.Class+" ") {
		return errors.New("invalid source schema or class definition")
	}
	if len(d.Slots) > 128 || len(d.Methods) > 1000 {
		return errors.New("source definition exceeds metadata limit")
	}
	seen := map[string]bool{}
	for _, slot := range d.Slots {
		if !identifier(slot) || seen[slot] {
			return fmt.Errorf("invalid or duplicate slot %q", slot)
		}
		seen[slot] = true
	}
	seen = map[string]bool{}
	for _, m := range d.Methods {
		if len(m.Source) > MaxSource || len(m.Protocol) > 128 {
			return errors.New("source definition exceeds byte limit")
		}
		ast, h, err := parseMethod(m.Source, "method", "")
		if err != nil {
			return err
		}
		if m.Selector != h.selector {
			return fmt.Errorf("method selector %q does not match header %q", m.Selector, h.selector)
		}
		if seen[m.Selector] {
			return fmt.Errorf("duplicate selector %q", m.Selector)
		}
		seen[m.Selector] = true
		names := map[string]bool{}
		for _, slot := range d.Slots {
			names[slot] = true
		}
		for _, arg := range h.args {
			if names[arg] {
				return fmt.Errorf("ambiguous method name %q", arg)
			}
			names[arg] = true
		}
		for _, temp := range ast.temps {
			if names[temp] {
				return fmt.Errorf("ambiguous method name %q", temp)
			}
			names[temp] = true
		}
	}
	if len(d.Workspace) > MaxSource {
		return errors.New("workspace exceeds byte limit")
	}
	return nil
}

// identifier reports whether text is one UTF-8 Smalltalk identifier.
//
// Implements: J-06@1/AC-01.
func identifier(s string) bool {
	if !utf8.ValidString(s) || s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

// BuildBindings compiles every explicit source revision into trusted factories before object restoration.
// The factories close over immutable ASTs and always use the destination runtime.
//
// Implements: J-06@1/AC-08.
func BuildBindings(revisions []Revision) (object.Bindings, error) {
	bindings := object.Bindings{}
	owners := map[string]Revision{}
	layouts := map[string]Definition{}
	for _, revision := range revisions {
		if revision.Kind != "query" {
			continue
		}
		d, ok, err := Decode(revision.Text)
		if err != nil {
			return nil, fmt.Errorf("query %s@%d: %w", revision.Identifier, revision.Version, err)
		}
		if !ok {
			continue
		}
		if old, exists := owners[d.Class]; exists && old.Identifier != revision.Identifier {
			return nil, fmt.Errorf("class %s has competing query owners", d.Class)
		}
		if old, exists := layouts[d.Class]; exists && (old.Superclass != d.Superclass || !sameSlotSet(old.Slots, d.Slots)) {
			return nil, fmt.Errorf("source class %s changes immutable layout", d.Class)
		}
		owners[d.Class] = revision
		layouts[d.Class] = d
		digest := sha256.Sum256([]byte(revision.Text))
		for _, method := range d.Methods {
			parsed, header, err := parseMethod(method.Source, method.Selector, fmt.Sprintf("%s@%d", revision.Identifier, revision.Version))
			if err != nil {
				return nil, err
			}
			name := bindingName(revision, d.Class, header.selector, digest)
			key := object.Binding{Name: name, Version: 1}
			if _, exists := bindings[key]; exists {
				return nil, fmt.Errorf("duplicate source binding %s", name)
			}
			source, document := method.Source, method.Selector
			revisionLabel := fmt.Sprintf("%s@%d", revision.Identifier, revision.Version)
			ast := parsed
			methodHeader := header
			slots := append([]string(nil), d.Slots...)
			bindings[key] = object.Adapter{
				Arity: len(methodHeader.args),
				Bind: func(rt *object.Runtime) object.NativeMethod {
					return func(a *object.Activation) (*object.Object, error) {
						ctx := a.Context()
						budget, _ := ctx.Value(budgetKey{}).(*executionBudget)
						if budget == nil {
							budget = &executionBudget{steps: MaxSteps}
							ctx = context.WithValue(ctx, budgetKey{}, budget)
						}
						if budget.depth >= MaxDepth {
							return nil, errors.New("source call depth exceeded")
						}
						budget.depth++
						budget.stack = append(budget.stack, d.Class+">>"+document+" "+revisionLabel)
						defer func() {
							budget.depth--
							budget.stack = budget.stack[:len(budget.stack)-1]
						}()
						if len(budget.trace) < 1000 {
							budget.trace = append(budget.trace, methodHeader.selector)
						}
						fr := frame{source: source, document: document, revision: revisionLabel, rt: rt, activation: a, ctx: ctx, budget: budget, locals: map[string]*object.Object{}, args: map[string]*object.Object{}, slots: map[string]bool{}}
						for _, slot := range slots {
							fr.slots[slot] = true
						}
						for _, temp := range ast.temps {
							fr.locals["__declared:"+temp] = rt.Nil()
						}
						for i, n := range methodHeader.args {
							value, err := a.Argument(i)
							if err != nil {
								return nil, err
							}
							fr.args[n] = value
						}
						return fr.run(ast.body, true)
					}
				},
			}
		}
	}
	return bindings, nil
}

// Activate installs the selected immutable source revision into a runtime, preserving its class layout.
//
// Implements: J-06@1/AC-03, J-06@1/AC-05.
func Activate(rt *object.Runtime, revision Revision) (Definition, error) {
	d, ok, err := Decode(revision.Text)
	if err != nil {
		return d, err
	}
	if !ok {
		return d, errors.New("revision is not a source definition")
	}
	class, exists := rt.Class(d.Class)
	if !exists {
		parent, ok := rt.Class(d.Superclass)
		if !ok {
			return d, fmt.Errorf("unknown superclass %s", d.Superclass)
		}
		class, err = rt.NewClass(d.Class, parent, d.Slots...)
		if err != nil {
			return d, err
		}
	} else if parent := class.Superclass(); parent == nil || parent.Name() != d.Superclass || !sameSlotSet(class.DeclaredSlots(), d.Slots) {
		return d, errors.New("source class layout is incompatible")
	}
	bindings, err := BuildBindings([]Revision{revision})
	if err != nil {
		return d, err
	}
	keep := make(map[string]bool, len(d.Methods))
	for _, m := range d.Methods {
		keep[m.Selector] = true
		digest := sha256.Sum256([]byte(revision.Text))
		binding := object.Binding{Name: bindingName(revision, d.Class, m.Selector, digest), Version: 1}
		if err := rt.DefineBoundMethod(class, m.Selector, binding, bindings); err != nil {
			return d, err
		}
	}
	rt.RemoveBoundMethodsExcept(class, sourceBindingPrefix, keep)
	return d, nil
}

const sourceBindingPrefix = "smalltalk/source/v1/"

// bindingName hashes the complete source method identity without delimiter parsing.
//
// Implements: J-06@1/AC-03, J-06@1/AC-08.
func bindingName(revision Revision, class, selector string, digest [32]byte) string {
	identity, _ := json.Marshal([]string{revision.Kind, revision.Identifier, strconv.Itoa(revision.Version), class, selector, hex.EncodeToString(digest[:])})
	sum := sha256.Sum256(identity)
	return sourceBindingPrefix + hex.EncodeToString(sum[:])
}

// sameSlotSet checks source-declared slots against the runtime's canonical slot list.
//
// Implements: J-06@1/AC-03.
func sameSlotSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	set := map[string]bool{}
	for _, name := range left {
		set[name] = true
	}
	for _, name := range right {
		if !set[name] {
			return false
		}
	}
	return true
}

// Execute evaluates a workspace in the supplied runtime with explicit node, step, and depth budgets.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06.
func Execute(ctx context.Context, rt *object.Runtime, source string, revision string) (*object.Object, error) {
	result, _, err := ExecuteDetailed(ctx, rt, source, revision)
	return result, err
}

// ExecuteDetailed evaluates a workspace and returns a bounded source-call trace.
//
// Implements: J-06@1/AC-05, J-06@1/AC-06, J-06@1/AC-10.
func ExecuteDetailed(ctx context.Context, rt *object.Runtime, source string, revision string) (*object.Object, []string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(source) > MaxSource {
		return nil, nil, &Diagnostic{Document: "workspace", Revision: revision, Line: 1, Column: 1, Message: "source byte limit exceeded"}
	}
	ast, err := parseWorkspace(source, "workspace", revision)
	if err != nil {
		return nil, nil, err
	}
	budget := &executionBudget{steps: MaxSteps, trace: []string{"workspace"}}
	ctx = context.WithValue(ctx, budgetKey{}, budget)
	f := frame{source: source, document: "workspace", revision: revision, rt: rt, ctx: ctx, locals: map[string]*object.Object{}, args: map[string]*object.Object{}, budget: budget}
	for _, temp := range ast.temps {
		f.locals["__declared:"+temp] = rt.Nil()
	}
	result, err := f.run(ast.body, false)
	return result, append([]string(nil), budget.trace...), err
}

// token stores a lexical category, decoded text, and source byte offset.
//
// Implements: J-06@1/AC-01.
type token struct {
	kind, text string
	pos        int
}

// expr represents one literal, variable reference, or message-send expression.
//
// Implements: J-06@1/AC-01.
type expr struct {
	kind, text string
	args       []expr
	pos        int
}

// statement represents an expression, local assignment, or method-local return.
//
// Implements: J-06@1/AC-01.
type statement struct {
	name      string
	value     expr
	hasAssign bool
	ret       bool
}

// methodAST stores a parsed method header, body, and declared temporaries.
//
// Implements: J-06@1/AC-01.
type methodAST struct {
	header header
	body   []statement
	temps  []string
}

// workspaceAST stores workspace statements and their declared temporaries.
//
// Implements: J-06@1/AC-01.
type workspaceAST struct {
	body  []statement
	temps []string
}

// header stores a normalized selector and its lexical argument names.
//
// Implements: J-06@1/AC-01.
type header struct {
	selector string
	args     []string
}

// lex scans bounded source text into tokens with original byte offsets.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06.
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
		if r == '\'' {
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
			out = append(out, token{"string", b.String(), start})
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
			out = append(out, token{"int", src[start:i], start})
			continue
		}
		if strings.ContainsRune("()|.^:", r) {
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

// diagnostic maps a byte offset to one-based line and column coordinates.
//
// Implements: J-06@1/AC-01.
func diagnostic(src, doc, revision string, pos int, message string) *Diagnostic {
	line, col := 1, 1
	for i, r := range src {
		if i >= pos {
			break
		}
		if r == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return &Diagnostic{Document: doc, Revision: revision, Line: line, Column: col, Message: message}
}

// parser owns one token stream and the bounded syntactic state for a document.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06.
type parser struct {
	src, doc, revision string
	toks               []token
	i, nodes           int
	temporaries        []string
}

// parseMethod parses one method header and its body without evaluating source.
//
// Implements: J-06@1/AC-01, J-06@1/AC-03.
func parseMethod(src, doc, revision string) (methodAST, header, error) {
	p, err := newParser(src, doc, revision)
	if err != nil {
		return methodAST{}, header{}, err
	}
	h := header{}
	t := p.peek()
	if t.kind == "id" && !strings.HasSuffix(t.text, ":") {
		p.i++
		h.selector = t.text
	} else if t.kind == "binary" {
		h.selector = t.text
		p.i++
		arg := p.peek()
		if arg.kind != "id" {
			return methodAST{}, h, diagnostic(src, doc, revision, arg.pos, "binary header requires one argument")
		}
		h.args = append(h.args, arg.text)
		p.i++
	} else if t.kind == "eof" {
		return methodAST{}, h, diagnostic(src, doc, revision, t.pos, "missing method header")
	}
	for p.peek().kind == "id" && strings.HasSuffix(p.peek().text, ":") {
		part := p.next().text
		arg := p.next()
		if arg.kind != "id" {
			return methodAST{}, h, diagnostic(src, doc, revision, arg.pos, "keyword header requires an argument")
		}
		h.selector += part
		h.args = append(h.args, arg.text)
	}
	if len(h.args) > 0 && strings.Contains(h.selector, ":") == false && h.selector != "+" {
		return methodAST{}, h, diagnostic(src, doc, revision, t.pos, "invalid method header")
	}
	body, err := p.body(true)
	if err != nil {
		return methodAST{}, h, err
	}
	if p.peek().kind != "eof" {
		return methodAST{}, h, diagnostic(src, doc, revision, p.peek().pos, "unexpected method input")
	}
	return methodAST{header: h, body: body, temps: append([]string(nil), p.temporaries...)}, h, nil
}

// newParser lexes one source document and initializes its node counter.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06.
func newParser(src, doc, revision string) (*parser, error) {
	t, err := lex(src, doc, revision)
	if err != nil {
		return nil, err
	}
	return &parser{src: src, doc: doc, revision: revision, toks: t}, nil
}

// parseWorkspace parses an expression sequence and rejects method-only returns.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06.
func parseWorkspace(src, doc, revision string) (workspaceAST, error) {
	p, err := newParser(src, doc, revision)
	if err != nil {
		return workspaceAST{}, err
	}
	body, err := p.body(false)
	if err != nil {
		return workspaceAST{}, err
	}
	if p.peek().kind != "eof" {
		return workspaceAST{}, diagnostic(src, doc, revision, p.peek().pos, "unsupported workspace syntax")
	}
	return workspaceAST{body: body, temps: append([]string(nil), p.temporaries...)}, nil
}

// peek returns the current token without advancing.
//
// Implements: J-06@1/AC-01.
func (p *parser) peek() token { return p.toks[p.i] }

// next advances to the next token.
//
// Implements: J-06@1/AC-01.
func (p *parser) next() token {
	t := p.peek()
	if p.i < len(p.toks)-1 {
		p.i++
	}
	return t
}

// body parses temporaries and period-separated statements.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06.
func (p *parser) body(method bool) ([]statement, error) {
	temps := map[string]bool{}
	if p.peek().text == "|" {
		p.next()
		for p.peek().text != "|" && p.peek().kind != "eof" {
			t := p.next()
			if t.kind != "id" || temps[t.text] {
				return nil, diagnostic(p.src, p.doc, p.revision, t.pos, "invalid temporary declaration")
			}
			temps[t.text] = true
			p.temporaries = append(p.temporaries, t.text)
		}
		if p.peek().text != "|" {
			return nil, diagnostic(p.src, p.doc, p.revision, p.peek().pos, "unterminated temporary declaration")
		}
		p.next()
	}
	out := []statement{}
	for p.peek().kind != "eof" {
		if p.peek().text == "." {
			p.next()
			continue
		}
		s := statement{}
		if p.peek().text == "^" {
			if !method {
				return nil, diagnostic(p.src, p.doc, p.revision, p.peek().pos, "workspace return is unsupported")
			}
			p.next()
			s.ret = true
		}
		if p.peek().kind == "id" && p.i+1 < len(p.toks) && p.toks[p.i+1].kind == "assign" {
			s.name = p.next().text
			p.next()
			s.hasAssign = true
		}
		e, err := p.expression()
		if err != nil {
			return nil, err
		}
		s.value = e
		if s.hasAssign && !temps[s.name] && s.name != "" { /* lexical validation occurs in evaluator */
		}
		out = append(out, s)
		if p.peek().text == "." {
			p.next()
		} else if p.peek().kind != "eof" {
			return nil, diagnostic(p.src, p.doc, p.revision, p.peek().pos, "expected period")
		}
		if len(out) > MaxNodes {
			return nil, diagnostic(p.src, p.doc, p.revision, p.peek().pos, "AST node limit exceeded")
		}
	}
	return out, nil
}

// expression parses Smalltalk unary, binary, and keyword precedence.
//
// Implements: J-06@1/AC-01.
func (p *parser) expression() (expr, error) {
	left, err := p.binaryExpression()
	if err != nil {
		return expr{}, err
	}
	if p.peek().kind == "id" && strings.HasSuffix(p.peek().text, ":") {
		selector := ""
		args := []expr{left}
		for p.peek().kind == "id" && strings.HasSuffix(p.peek().text, ":") {
			part := p.next()
			v, e := p.binaryExpression()
			if e != nil {
				return expr{}, e
			}
			selector += part.text
			args = append(args, v)
		}
		left = expr{kind: "send", text: selector, args: args, pos: left.pos}
	}
	return left, nil
}

// binaryExpression parses unary sends followed by left-associative binary sends.
//
// Implements: J-06@1/AC-01.
func (p *parser) binaryExpression() (expr, error) {
	left, err := p.unaryExpression()
	if err != nil {
		return expr{}, err
	}
	for p.peek().kind == "binary" {
		op := p.next()
		right, e := p.unaryExpression()
		if e != nil {
			return expr{}, e
		}
		left = expr{kind: "send", text: op.text, args: []expr{left, right}, pos: op.pos}
	}
	return left, nil
}

// unaryExpression parses one primary followed by all adjacent unary sends.
//
// Implements: J-06@1/AC-01.
func (p *parser) unaryExpression() (expr, error) {
	left, err := p.primary()
	if err != nil {
		return expr{}, err
	}
	for p.peek().kind == "id" && !strings.HasSuffix(p.peek().text, ":") {
		op := p.next()
		left = expr{kind: "send", text: op.text, args: []expr{left}, pos: op.pos}
	}
	return left, nil
}

// primary parses literals, variables, parenthesized expressions, and class receivers.
//
// Implements: J-06@1/AC-01.
func (p *parser) primary() (expr, error) {
	t := p.next()
	p.nodes++
	if p.nodes > MaxNodes {
		return expr{}, diagnostic(p.src, p.doc, p.revision, t.pos, "AST node limit exceeded")
	}
	switch t.kind {
	case "string", "int", "literal":
		return expr{kind: t.kind, text: t.text, pos: t.pos}, nil
	case "id":
		if p.peek().text == ":" {
			return expr{}, diagnostic(p.src, p.doc, p.revision, t.pos, "unsupported symbol or block syntax")
		}
		return expr{kind: "name", text: t.text, pos: t.pos}, nil
	case "punct":
		if t.text == "(" {
			e, err := p.expression()
			if err != nil {
				return expr{}, err
			}
			if p.peek().text != ")" {
				return expr{}, diagnostic(p.src, p.doc, p.revision, p.peek().pos, "expected closing parenthesis")
			}
			p.next()
			return e, nil
		}
		return expr{}, diagnostic(p.src, p.doc, p.revision, t.pos, "unsupported syntax")
	case "binary":
		if t.text == "-" && p.peek().kind == "int" {
			next := p.next()
			return expr{kind: "int", text: "-" + next.text, pos: t.pos}, nil
		}
		return expr{}, diagnostic(p.src, p.doc, p.revision, t.pos, "expected expression")
	}
	return expr{}, diagnostic(p.src, p.doc, p.revision, t.pos, "expected expression")
}

// frame evaluates source in one lexical activation over the existing object runtime.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06.
type frame struct {
	source, document, revision string
	rt                         *object.Runtime
	activation                 *object.Activation
	ctx                        context.Context
	locals, args               map[string]*object.Object
	slots                      map[string]bool
	budget                     *executionBudget
}

// budgetKey identifies the per-execution budget attached to context propagation.
//
// Implements: J-06@1/AC-05, J-06@1/AC-06.
type budgetKey struct{}

// executionBudget shares step, depth, and bounded trace state across source calls.
//
// Implements: J-06@1/AC-05, J-06@1/AC-06, J-06@1/AC-10.
type executionBudget struct {
	steps, depth int
	trace        []string
	stack        []string
}

// run evaluates one method or workspace statement list with shared context and budgets.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06.
func (f *frame) run(stmts []statement, method bool) (*object.Object, error) {
	if f.ctx == nil && f.activation != nil {
		f.ctx = f.activation.Context()
	}
	if f.ctx == nil {
		f.ctx = context.Background()
	}
	if f.budget == nil {
		f.budget = &executionBudget{steps: MaxSteps}
	}
	for _, s := range stmts {
		v, err := f.eval(s.value, 0)
		if err != nil {
			return nil, err
		}
		if s.hasAssign {
			if s.name == "self" || f.args[s.name] != nil {
				return nil, fmt.Errorf("cannot assign to %s", s.name)
			}
			if f.isTemp(s.name) {
				f.locals[s.name] = v
			} else if f.activation != nil && f.slots[s.name] {
				if err := f.activation.SetSlot(s.name, v); err != nil {
					return nil, err
				}
			} else {
				return nil, fmt.Errorf("cannot assign to %s", s.name)
			}
		}
		if s.ret {
			return v, nil
		}
		f.locals["__last"] = v
	}
	if method {
		return f.activation.Self(), nil
	}
	if v := f.locals["__last"]; v != nil {
		return v, nil
	}
	return f.rt.Nil(), nil
}

// isTemp reports whether a method-local temporary is declared in the parsed method body.
//
// Implements: J-06@1/AC-01.
func (f *frame) isTemp(name string) bool { return f.locals["__declared:"+name] != nil }

// eval evaluates an AST node and checks cancellation, depth, and step bounds first.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06.
func (f *frame) eval(e expr, depth int) (result *object.Object, failure error) {
	defer func() {
		var located *Diagnostic
		if failure == nil || errors.As(failure, &located) {
			return
		}
		located = diagnostic(f.source, f.document, f.revision, e.pos, failure.Error())
		located.cause = failure
		located.Stack = append([]string(nil), f.budget.stack...)
		failure = located
	}()
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	if depth+f.budget.depth >= MaxDepth {
		return nil, errors.New("source call depth exceeded")
	}
	f.budget.steps--
	if f.budget.steps < 0 {
		return nil, errors.New("source evaluation step budget exhausted")
	}
	switch e.kind {
	case "string":
		return f.rt.String(e.text), nil
	case "int":
		v, err := strconv.ParseInt(e.text, 10, 64)
		if err != nil {
			return nil, err
		}
		return f.rt.Integer(v), nil
	case "literal":
		switch e.text {
		case "true":
			return f.rt.Boolean(true), nil
		case "false":
			return f.rt.Boolean(false), nil
		case "self":
			if f.activation == nil {
				return nil, errors.New("self is unavailable in a workspace")
			}
			return f.activation.Self(), nil
		default:
			return f.rt.Nil(), nil
		}
	case "name":
		if e.text == "self" && f.activation != nil {
			return f.activation.Self(), nil
		}
		if v := f.locals[e.text]; v != nil {
			return v, nil
		}
		if f.isTemp(e.text) {
			return f.rt.Nil(), nil
		}
		if v := f.args[e.text]; v != nil {
			return v, nil
		}
		if f.activation != nil && f.slots[e.text] {
			return f.activation.Slot(e.text)
		}
		if _, exists := f.rt.Class(e.text); exists {
			return nil, fmt.Errorf("class receiver is only valid for %s new", e.text)
		}
		return nil, fmt.Errorf("unknown variable %s", e.text)
	case "send":
		if e.text == "new" && len(e.args) == 1 {
			if name, ok := f.className(e.args[0]); ok {
				switch name {
				case "Dictionary":
					return f.rt.Dictionary(), nil
				case "Set":
					return f.rt.Set(), nil
				case "OrderedCollection":
					return f.rt.OrderedCollection(), nil
				default:
					c, exists := f.rt.Class(name)
					if !exists {
						return nil, fmt.Errorf("unknown class %s", name)
					}
					return f.rt.New(c)
				}
			}
		}
		recv, err := f.eval(e.args[0], depth)
		if err != nil {
			return nil, err
		}
		args := make([]*object.Object, len(e.args)-1)
		for i := 1; i < len(e.args); i++ {
			args[i-1], err = f.eval(e.args[i], depth)
			if err != nil {
				return nil, err
			}
		}
		return f.rt.SendContext(f.ctx, recv, e.text, args...)
	}
	return nil, errors.New("invalid AST node")
}

// className recognizes the syntactic class receiver form permitted by the subset.
//
// Implements: J-06@1/AC-01.
func (f *frame) className(e expr) (string, bool) {
	if e.kind == "name" && f.locals[e.text] == nil && f.args[e.text] == nil {
		return e.text, true
	}
	return "", false
}
