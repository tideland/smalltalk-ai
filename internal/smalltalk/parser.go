package smalltalk

import (
	"errors"
	"strings"
)

// expr represents a literal, variable reference, dynamic array, block or message send.
//
// Implements: J-06@1/AC-01, J-07@1/AC-01, J-17@1/AC-03, J-17@1/AC-07.
type expr struct {
	kind, text string
	args       []expr
	block      *blockAST
	pos        int
}

// blockAST stores a block's independent declarations and statement sequence.
//
// Implements: J-07@1/AC-01.
type blockAST struct {
	args, temps []string
	body        []statement
}

// statement represents an expression, local assignment, or method-local return.
//
// Implements: J-06@1/AC-01, J-07@1/AC-05.
type statement struct {
	name      string
	assignPos int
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

// parser owns one token stream and the bounded syntactic state for a document.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06, J-07@1/AC-01.
type parser struct {
	src, doc, revision string
	toks               []token
	i, nodes           int
}

// CheckSyntax parses an editor draft without resolving names or executing statements.
//
// Implements: J-17@2/AC-24.
func CheckSyntax(kind, src string) error {
	switch kind {
	case "method":
		_, h, err := parseMethod(src, kind, "")
		if err == nil && h.selector == "" {
			return diagnostic(src, kind, "", 0, "missing method header")
		}
		return err
	case "workspace":
		_, err := parseWorkspace(src, kind, "")
		return err
	default:
		return errors.New("expected method or workspace syntax")
	}
}

// parseMethod parses one method header and its body without evaluating source.
//
// Implements: J-06@1/AC-01, J-06@1/AC-03, J-07@1/AC-01.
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
	body, temps, err := p.body(true, "")
	if err != nil {
		return methodAST{}, h, err
	}
	if p.peek().kind != "eof" {
		return methodAST{}, h, diagnostic(src, doc, revision, p.peek().pos, "unexpected method input")
	}
	return methodAST{header: h, body: body, temps: temps}, h, nil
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
// Implements: J-06@1/AC-01, J-06@1/AC-06, J-07@1/AC-01.
func parseWorkspace(src, doc, revision string) (workspaceAST, error) {
	p, err := newParser(src, doc, revision)
	if err != nil {
		return workspaceAST{}, err
	}
	body, temps, err := p.body(false, "")
	if err != nil {
		return workspaceAST{}, err
	}
	if p.peek().kind != "eof" {
		return workspaceAST{}, diagnostic(src, doc, revision, p.peek().pos, "unsupported workspace syntax")
	}
	return workspaceAST{body: body, temps: temps}, nil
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

// at reports whether the next token is the given punctuation.
//
// Implements: J-07@1/AC-01.
func (p *parser) at(mark string) bool {
	t := p.peek()
	return t.kind == "punct" && t.text == mark
}

// fail locates a parser error at the current token.
//
// Implements: J-07@1/AC-01.
func (p *parser) fail(message string) error {
	return diagnostic(p.src, p.doc, p.revision, p.peek().pos, message)
}

// body parses a lexical scope's temporaries and period-separated statements.
//
// Implements: J-06@1/AC-01, J-06@1/AC-06, J-07@1/AC-01.
func (p *parser) body(method bool, end string) ([]statement, []string, error) {
	var temps []string
	declared := map[string]bool{}
	if p.at("|") {
		p.next()
		for !p.at("|") {
			t := p.next()
			if t.kind != "id" || strings.HasSuffix(t.text, ":") || declared[t.text] {
				return nil, nil, diagnostic(p.src, p.doc, p.revision, t.pos, "invalid temporary declaration")
			}
			declared[t.text] = true
			temps = append(temps, t.text)
		}
		p.next()
	}
	var out []statement
	for p.peek().kind != "eof" && !p.at(end) {
		if p.at(".") {
			p.next()
			continue
		}
		s := statement{}
		if p.at("^") {
			switch {
			case end == "]":
				return nil, nil, p.fail("non-local returns in blocks are unsupported")
			case !method:
				return nil, nil, p.fail("workspace return is unsupported")
			}
			p.next()
			s.ret = true
		}
		if p.peek().kind == "id" && p.i+1 < len(p.toks) && p.toks[p.i+1].kind == "assign" {
			target := p.next()
			s.name, s.assignPos = target.text, target.pos
			p.next()
			s.hasAssign = true
		}
		e, err := p.expression()
		if err != nil {
			return nil, nil, err
		}
		s.value = e
		out = append(out, s)
		if p.at(".") {
			p.next()
		} else if p.peek().kind != "eof" && !p.at(end) {
			return nil, nil, p.fail("expected period")
		}
	}
	return out, temps, nil
}

// block parses a block header and a body delimited by a closing bracket.
//
// Implements: J-07@1/AC-01.
func (p *parser) block(pos int) (expr, error) {
	ast := &blockAST{}
	names := make(map[string]bool)
	for p.at(":") {
		p.next()
		arg := p.next()
		if arg.kind != "id" || strings.HasSuffix(arg.text, ":") || names[arg.text] || len(ast.args) == 2 {
			return expr{}, diagnostic(p.src, p.doc, p.revision, arg.pos, "invalid block argument declaration")
		}
		names[arg.text] = true
		ast.args = append(ast.args, arg.text)
	}
	if len(ast.args) > 0 {
		if !p.at("|") {
			return expr{}, p.fail("expected | after block arguments")
		}
		p.next()
	}
	tempsPos := p.peek().pos
	body, temps, err := p.body(false, "]")
	if err != nil {
		return expr{}, err
	}
	for _, name := range temps {
		if names[name] {
			return expr{}, diagnostic(p.src, p.doc, p.revision, tempsPos, "duplicate block declaration "+name)
		}
	}
	if !p.at("]") {
		return expr{}, diagnostic(p.src, p.doc, p.revision, pos, "expected closing bracket")
	}
	p.next()
	ast.body, ast.temps = body, temps
	return expr{kind: "block", pos: pos, block: ast}, nil
}

// expression parses Smalltalk unary, binary, and keyword precedence.
//
// Implements: J-06@1/AC-01, J-20@1/AC-04, J-20@1/AC-10.
func (p *parser) expression() (expr, error) {
	left, err := p.binaryExpression()
	if err != nil {
		return expr{}, err
	}
	if p.peek().kind == "id" && strings.HasSuffix(p.peek().text, ":") {
		pos := p.peek().pos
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
		left = expr{kind: "send", text: selector, args: args, pos: pos}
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
// Implements: J-06@1/AC-01, J-07@1/AC-01, J-13@1/AC-05, J-17@1/AC-03, J-17@1/AC-07.
func (p *parser) primary() (expr, error) {
	t := p.next()
	p.nodes++
	if p.nodes > MaxNodes {
		return expr{}, diagnostic(p.src, p.doc, p.revision, t.pos, "AST node limit exceeded")
	}
	switch t.kind {
	case "character", "string", "symbol", "int", "literal":
		return expr{kind: t.kind, text: t.text, pos: t.pos}, nil
	case "id":
		if p.at(":") {
			return expr{}, diagnostic(p.src, p.doc, p.revision, t.pos, "unsupported symbol syntax")
		}
		return expr{kind: "name", text: t.text, pos: t.pos}, nil
	case "punct":
		if t.text == "{" {
			e := expr{kind: "array", pos: t.pos}
			for !p.at("}") {
				item, err := p.expression()
				if err != nil {
					return expr{}, err
				}
				e.args = append(e.args, item)
				if p.at("}") {
					break
				}
				if !p.at(".") {
					return expr{}, p.fail("expected period or closing brace")
				}
				p.next()
			}
			p.next()
			return e, nil
		}
		if t.text == "[" {
			return p.block(t.pos)
		}
		if t.text == "(" {
			e, err := p.expression()
			if err != nil {
				return expr{}, err
			}
			if !p.at(")") {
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
