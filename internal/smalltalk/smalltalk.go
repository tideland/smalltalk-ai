// Package smalltalk implements the bounded Smalltalk AI subset used by J-06.
// It interprets source over the existing object runtime and has no storage or HTTP dependency.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06.
package smalltalk

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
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
// Implements: J-06@1/AC-03, J-06@1/AC-04, J-11@1/AC-08, J-16@1/AC-03.
type Definition struct {
	Schema         string   `json:"schema"`
	Class          string   `json:"class"`
	Superclass     string   `json:"superclass"`
	ClassVariables []string `json:"classVariables,omitempty"`
	Slots          []string `json:"slots"`
	Imports        []string `json:"imports,omitempty"`
	Methods        []Method `json:"methods"`
	Workspace      string   `json:"workspace"`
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
// Implements: J-06@1/AC-01, J-06@1/AC-03, J-06@1/AC-06, J-08@1/AC-02, J-11@1/AC-08, J-13@1/AC-05, J-16@1/AC-03, J-19@1/AC-01.
func Validate(d Definition) error {
	if d.Schema != Schema || !identifier(d.Class) || !identifier(d.Superclass) || d.Class == d.Superclass {
		return errors.New("invalid source schema or class definition")
	}
	for _, name := range d.Imports {
		if !identifier(name) || name == d.Class {
			return fmt.Errorf("invalid source import %q", name)
		}
	}
	if strings.Contains(" Object UndefinedObject Boolean Integer String Dictionary Set OrderedCollection Collection SequenceableCollection Array Interval Markdown Symbol Encoding Encoder Decoder Document JSONDocument JSONEncoder JSONDecoder CSVDocument CSVEncoder CSVDecoder MarkdownDocument MarkdownEncoder MarkdownDecoder ", " "+d.Class+" ") {
		return fmt.Errorf("source class %s uses a reserved built-in name", d.Class)
	}
	if len(d.Slots)+len(d.ClassVariables) > 128 || len(d.Methods) > 1000 {
		return errors.New("source definition exceeds metadata limit")
	}
	seen := map[string]bool{}
	for _, slot := range append(append([]string{}, d.Slots...), d.ClassVariables...) {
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
		for _, slot := range append(append([]string{}, d.Slots...), d.ClassVariables...) {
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
// Implements: J-06@1/AC-08, J-07@1/AC-02, J-13@1/AC-04, J-13@1/AC-05, J-19@2/AC-18.
func BuildBindings(revisions []Revision) (object.Bindings, error) {
	bindings := object.Bindings{}
	owners := map[string]Revision{}
	layouts := map[string]Definition{}
	revisions = slices.Clone(revisions)
	slices.SortStableFunc(revisions, func(a, b Revision) int { return cmp.Compare(a.Version, b.Version) })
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
		if old, exists := layouts[d.Class]; exists && (old.Superclass != d.Superclass || !RetainsSlots(old.Slots, d.Slots)) &&
			!MarkdownLayoutUpgrade(revision.Identifier, old, d) && !MarkdownLayoutUpgrade(revision.Identifier, d, old) {
			return nil, fmt.Errorf("source class %s changes superclass or removes instance variables", d.Class)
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
							fr.locals[temp] = rt.Nil()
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

// Activate installs the selected immutable source revision into a runtime, preserving existing instance storage.
//
// Implements: J-06@1/AC-03, J-06@1/AC-05, J-11@3/AC-15, J-13@1/AC-04, J-13@1/AC-05, J-16@1/AC-03, J-19@2/AC-19.
func Activate(rt *object.Runtime, revision Revision) (Definition, error) {
	d, ok, err := Decode(revision.Text)
	if err != nil {
		return d, err
	}
	if !ok {
		return d, errors.New("revision is not a source definition")
	}
	bindings, err := BuildBindings([]Revision{revision})
	if err != nil {
		return d, err
	}
	class, exists := rt.Class(d.Class)
	if !exists || class.IsDataSourceService() {
		parent, ok := rt.Class(d.Superclass)
		if !ok {
			return d, fmt.Errorf("unknown superclass %s", d.Superclass)
		}
		class, err = rt.NewClass(d.Class, parent, d.Slots...)
		if err != nil {
			return d, err
		}
	} else {
		layout := Definition{Class: class.Name(), Superclass: class.Superclass().Name(), Slots: class.DeclaredSlots()}
		switch {
		case layout.Superclass == d.Superclass:
			if !RetainsSlots(layout.Slots, d.Slots) && !RetainsSlots(d.Slots, layout.Slots) {
				return d, errors.New("incompatible instance variables")
			}
			if err := class.ExtendSlots(d.Slots); err != nil {
				return d, err
			}
		case MarkdownLayoutUpgrade(revision.Identifier, layout, d):
			if err := rt.GroupMarkdownClass(class); err != nil {
				return d, err
			}
		case MarkdownLayoutUpgrade(revision.Identifier, d, layout):
			// Historical methods still run on the compatible upgraded layout.
		default:
			return d, errors.New("source class layout is incompatible")
		}
	}
	if err := class.DeclareShared(d.ClassVariables); err != nil {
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

// ValidateWorkspace checks imported Workspace syntax without evaluating it.
//
// Implements: J-19@1/AC-13.
func ValidateWorkspace(source string) error {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	_, err := parseWorkspace(source, "workspace", "import")
	return err
}

// RetainsSlots checks that a later revision preserves every earlier slot by name.
//
// Implements: J-19@2/AC-18.
func RetainsSlots(before, after []string) bool {
	for _, name := range before {
		if !slices.Contains(after, name) {
			return false
		}
	}
	return true
}
