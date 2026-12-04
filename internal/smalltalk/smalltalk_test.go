package smalltalk

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestArchitectureReview verifies source execution and the deterministic example criteria.
//
// Verifies: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-04, J-06@1/AC-06.
func TestArchitectureReview(t *testing.T) {
	d := Definition{Schema: Schema, Class: "ArchitectureReview", Superclass: "Object", Methods: []Method{{Protocol: "evaluation", Selector: "review:", Source: "review: aSpecification\n | result |\n result := Dictionary new.\n result at: 'specification' put: aSpecification.\n result at: 'status' put: 'reviewed locally'.\n ^ result"}}, Workspace: "ArchitectureReview new review: 'Example specification'"}
	text, err := Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	rt := classlib.NewRuntime()
	rev := Revision{Kind: "query", Identifier: "architecture-review", Version: 1, Text: text}
	if _, err := Activate(rt, rev); err != nil {
		t.Fatal(err)
	}
	result, err := Execute(context.Background(), rt, d.Workspace, "architecture-review@1")
	if err != nil {
		t.Fatal(err)
	}
	key := rt.String("specification")
	got, err := rt.Send(result, "at:", key)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Text(); value != "Example specification" {
		t.Fatalf("specification=%q", value)
	}
	status, err := rt.Send(result, "at:", rt.String("status"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := status.Text(); value != "reviewed locally" {
		t.Fatalf("status=%q", value)
	}
}

// TestParserDiagnostics verifies source locations and malformed syntax rejection.
//
// Verifies: J-06@1/AC-01, J-07@1/AC-01.
func TestParserDiagnostics(t *testing.T) {
	if _, err := parseWorkspace("1 +\n [2", "workspace", "q@2"); err == nil {
		t.Fatal("unterminated block accepted")
	}
	_, err := parseWorkspace("'unterminated", "workspace", "q@2")
	d, ok := err.(*Diagnostic)
	if !ok || d.Document != "workspace" || d.Revision != "q@2" || d.Line != 1 || d.Column != 1 {
		t.Fatalf("diagnostic=%#v", err)
	}
}

// TestLanguageSemantics verifies signed literals, escaping, comments, method returns, and parser precedence.
//
// Verifies: J-06@1/AC-01.
func TestLanguageSemantics(t *testing.T) {
	rt := classlib.NewRuntime()
	value, err := Execute(context.Background(), rt, "-17", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Integer(); got != -17 {
		t.Fatalf("integer=%d", got)
	}
	value, err = Execute(context.Background(), rt, "\"comment\" 'it''s'. 'last'", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "last" {
		t.Fatalf("last=%q", got)
	}
	value, err = Execute(context.Background(), rt, "| total | total := 7. total", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Integer(); got != 7 {
		t.Fatalf("workspace temporary=%d", got)
	}
	booleanPair := Definition{Schema: Schema, Class: "BooleanPair", Superclass: "Object", Methods: []Method{
		{Protocol: "accessing", Selector: "left", Source: "left\n    ^ true"},
		{Protocol: "accessing", Selector: "right", Source: "right\n    ^ false"},
		{Protocol: "testing", Selector: "sameBooleanValues", Source: "sameBooleanValues\n    ^ self left = self right"},
	}}
	pairSource, err := Encode(booleanPair)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Activate(rt, Revision{Kind: "query", Identifier: "boolean-pair", Version: 1, Text: pairSource}); err != nil {
		t.Fatal(err)
	}
	for source, want := range map[string]bool{"true = true": true, "false = false": true, "BooleanPair new sameBooleanValues": false} {
		result, err := Execute(context.Background(), rt, source, "q@1")
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		if got, ok := result.Boolean(); !ok || got != want {
			t.Fatalf("%s: got (%t, %t), want %t", source, got, ok, want)
		}
	}

	p, err := newParser("1 + 2 * 3", "workspace", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := p.expression()
	if err != nil {
		t.Fatal(err)
	}
	if tree.kind != "send" || tree.text != "*" || tree.args[0].text != "+" {
		t.Fatalf("precedence tree=%+v", tree)
	}
	complex, err := parseWorkspace("receiver yourself + argument yourself at: 1 + 2 put: 'value'", "workspace", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	send := complex.body[0].value
	if send.kind != "send" || send.text != "at:put:" || send.args[1].text != "+" {
		t.Fatalf("keyword argument precedence=%+v", send)
	}
	_, binaryHeader, err := parseMethod("+ other\n ^ other", "method", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	if binaryHeader.selector != "+" || len(binaryHeader.args) != 1 || binaryHeader.args[0] != "other" {
		t.Fatalf("binary header=%+v", binaryHeader)
	}
	definition := Definition{Schema: Schema, Class: "ReturnExample", Superclass: "Object", Methods: []Method{{Protocol: "testing", Selector: "answer", Source: "answer\n | value |\n value.\n value := 'done'.\n ^ value"}}}
	text, err := Encode(definition)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Activate(rt, Revision{Kind: "query", Identifier: "return-example", Version: 1, Text: text}); err != nil {
		t.Fatal(err)
	}
	result, err := Execute(context.Background(), rt, "ReturnExample new answer", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := result.Text(); got != "done" {
		t.Fatalf("answer=%q", got)
	}
}

// TestSourceSlotsAndInheritance verifies defining-class slot access and inherited source dispatch.
//
// Verifies: J-06@1/AC-02, J-06@1/AC-10.
func TestSourceSlotsAndInheritance(t *testing.T) {
	rt := classlib.NewRuntime()
	base := Definition{Schema: Schema, Class: "BaseRecord", Superclass: "Object", Slots: []string{"secret"}, Methods: []Method{{Protocol: "accessing", Selector: "store:", Source: "store: value\n secret := value.\n ^ self"}, {Protocol: "accessing", Selector: "secret", Source: "secret\n ^ secret"}}}
	text, err := Encode(base)
	if err != nil {
		t.Fatal(err)
	}
	baseRev := Revision{Kind: "query", Identifier: "base-record", Version: 1, Text: text}
	if _, err := Activate(rt, baseRev); err != nil {
		t.Fatal(err)
	}
	child := Definition{Schema: Schema, Class: "ChildRecord", Superclass: "BaseRecord", Methods: []Method{{Protocol: "accessing", Selector: "readSecret", Source: "readSecret\n ^ secret"}, {Protocol: "accessing", Selector: "outer", Source: "outer\n ^ self readSecret"}}}
	childText, err := Encode(child)
	if err != nil {
		t.Fatal(err)
	}
	childRev := Revision{Kind: "query", Identifier: "child-record", Version: 1, Text: childText}
	if _, err := Activate(rt, childRev); err != nil {
		t.Fatal(err)
	}
	o, err := Execute(context.Background(), rt, "ChildRecord new", "q@1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Send(o, "store:", rt.String("private")); err != nil {
		t.Fatal(err)
	}
	got, err := rt.Send(o, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Text(); value != "private" {
		t.Fatalf("secret=%q", value)
	}
	if _, err := rt.Send(o, "readSecret"); err == nil || !strings.Contains(err.Error(), "unknown variable") {
		t.Fatalf("subclass private-slot access=%v", err)
	}
	_, err = Execute(context.Background(), rt, "ChildRecord new outer", "workspace-query@1")
	var d *Diagnostic
	if !errors.As(err, &d) || d.Document != "readSecret" || d.Revision != "child-record@1" || d.Line != 2 || d.Column != 4 {
		t.Fatalf("runtime diagnostic = %#v (%v)", d, err)
	}
	if len(d.Stack) != 2 || d.Stack[0] != "ChildRecord>>outer child-record@1" || d.Stack[1] != "ChildRecord>>readSecret child-record@1" {
		t.Fatalf("runtime stack = %v", d.Stack)
	}
}

// TestExecutionBudgets verifies recursive depth, evaluation-step, cancellation, and deadline enforcement.
//
// Verifies: J-06@1/AC-05, J-06@1/AC-06.
func TestExecutionBudgets(t *testing.T) {
	rt := classlib.NewRuntime()
	recursive := Definition{Schema: Schema, Class: "RecursiveSource", Superclass: "Object", Methods: []Method{{Protocol: "testing", Selector: "loop", Source: "loop\n ^ self loop"}}}
	text, err := Encode(recursive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Activate(rt, Revision{Kind: "query", Identifier: "recursive", Version: 1, Text: text}); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(context.Background(), rt, "RecursiveSource new loop", "recursive@1"); err == nil || !strings.Contains(err.Error(), "depth") {
		t.Fatalf("recursive execution error=%v", err)
	}
	statements := strings.Repeat("ignored.\n", 1000)
	costly := Definition{Schema: Schema, Class: "CostlySource", Superclass: "Object", Methods: []Method{{Protocol: "testing", Selector: "run", Source: "run\n | ignored |\n" + statements + "^ self run"}}}
	text, err = Encode(costly)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Activate(rt, Revision{Kind: "query", Identifier: "costly", Version: 1, Text: text}); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(context.Background(), rt, "CostlySource new run", "costly@1"); err == nil || !strings.Contains(err.Error(), "step budget") {
		t.Fatalf("step budget error=%v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Execute(cancelled, rt, "1", "cancelled@1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error=%v", err)
	}
	deadline, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	if _, err := Execute(deadline, rt, "1", "deadline@1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline error=%v", err)
	}
}

// TestSourceBindingFactory verifies exact revision bindings can be reconstructed for a destination runtime.
//
// Verifies: J-06@1/AC-03, J-06@1/AC-08.
func TestSourceBindingFactory(t *testing.T) {
	d := Definition{Schema: Schema, Class: "Example", Superclass: "Object", Methods: []Method{{Protocol: "testing", Selector: "answer", Source: "answer\n ^ 42"}}}
	text, err := Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	rev := Revision{Kind: "query", Identifier: "example", Version: 1, Text: text}
	bindings, err := BuildBindings([]Revision{rev})
	if err != nil {
		t.Fatal(err)
	}
	classRt := classlib.NewRuntime()
	class, err := classRt.NewClass("Example", mustClass(t, classRt, "Object"))
	if err != nil {
		t.Fatal(err)
	}
	keyName := ""
	for key := range bindings {
		keyName = key.Name
		if err := classRt.DefineBoundMethod(class, "answer", key, bindings); err != nil {
			t.Fatal(err)
		}
	}
	if keyName == "" {
		t.Fatal("no source binding")
	}
	value, err := classRt.Send(mustNew(t, classRt, class), "answer")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Integer(); got != 42 {
		t.Fatalf("answer=%d", got)
	}
}

// mustClass resolves a class needed by a focused interpreter test.
//
// Implements: J-06@1/AC-02.
func mustClass(t *testing.T, rt *object.Runtime, name string) *object.Class {
	t.Helper()
	c, ok := rt.Class(name)
	if !ok {
		t.Fatalf("missing class %s", name)
	}
	return c
}

// mustNew creates a test object and fails immediately when the runtime rejects the class.
//
// Implements: J-06@1/AC-02.
func mustNew(t *testing.T, rt *object.Runtime, c *object.Class) *object.Object {
	t.Helper()
	o, err := rt.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// TestScalarProtocols exercises scalar messages through source execution, including a block passed to a method.
//
// Verifies: J-10@3/AC-11, J-10@3/AC-12, J-10@3/AC-13.
func TestScalarProtocols(t *testing.T) {
	rt := classlib.NewRuntime()
	definition := Definition{Schema: Schema, Class: "ScalarExample", Superclass: "Object", Methods: []Method{
		{Protocol: "evaluating", Selector: "do:", Source: "do: aBlock\n ^ aBlock value"},
	}}
	text, err := Encode(definition)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Activate(rt, Revision{Kind: "query", Identifier: "scalars", Version: 1, Text: text}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source string
		want   any
	}{
		{"ScalarExample new do: [ 1 + 1 ]", int64(2)},
		{"10 - 3 * 2", int64(14)},
		{"-7 // 3", int64(-3)},
		{"7 // -3", int64(-3)},
		{`-7 \\ 3`, int64(2)},
		{`7 \\ -3`, int64(-2)},
		{`-9223372036854775808 \\ -1`, int64(0)},
		{"-3 < 2", true},
		{"-3 <= -3", true},
		{"3 > 2", true},
		{"3 >= 4", false},
		{"-32 asString", "-32"},
		{"'ab' , 'cd'", "abcd"},
		{"'ab' < 'ac'", true},
		{"'ä🙂z' size", int64(3)},
		{"'ä🙂z' at: 2", "🙂"},
		{"'ä🙂z' copyFrom: 2 to: 3", "🙂z"},
		{"'ä🙂z' copyFrom: 4 to: 3", ""},
		{"'ä🙂z' includesSubstring: '🙂z'", true},
		{"'ä🙂z' findString: 'z'", int64(3)},
		{"'ä🙂z' findString: 'x'", int64(0)},
		{"'aba' copyReplaceAll: 'a' with: 'ö'", "öbö"},
		{"('a,,b' splitOn: ',') at: 2", ""},
		{"('ä🙂' splitOn: '') at: 2", "🙂"},
		{"' äÖ ' trimBoth asLowercase asUppercase", "ÄÖ"},
		{"' -32 ' trimBoth asInteger", int64(-32)},
	} {
		result, err := Execute(context.Background(), rt, tc.source, "scalars@1")
		if err != nil {
			t.Fatalf("%s: %v", tc.source, err)
		}
		var got any
		switch tc.want.(type) {
		case int64:
			if value, ok := result.Integer(); ok {
				got = value
			}
		case string:
			if value, ok := result.Text(); ok {
				got = value
			}
		case bool:
			if value, ok := result.Boolean(); ok {
				got = value
			}
		}
		if got != tc.want {
			t.Fatalf("%s: got %s %v, want %v", tc.source, result.Class().Name(), got, tc.want)
		}
	}
	for className, selectors := range map[string][]string{
		"Integer": {"+", "-", "*", "//", `\\`, "<", "<=", ">", ">=", "asString"},
		"String": {",", "<", "<=", ">", ">=", "size", "at:", "copyFrom:to:", "includesSubstring:",
			"findString:", "copyReplaceAll:with:", "splitOn:", "trimBoth", "asUppercase", "asLowercase", "asInteger"},
	} {
		class, _ := rt.Class(className)
		references := make(map[string]object.MethodReference)
		for _, method := range class.BuiltinMethods() {
			references[method.Selector] = method
		}
		for _, selector := range selectors {
			ref := references[selector]
			if ref.Owner != className || ref.Header == "" || ref.Description == "" || ref.Protocol == "" {
				t.Errorf("missing complete browser reference for %s>>%s: %+v", className, selector, ref)
			}
		}
	}

	for source, message := range map[string]string{
		"1 // 0":                          "division by zero",
		"9223372036854775807 + 1":         "overflow",
		"-9223372036854775808 - 1":        "overflow",
		"9223372036854775807 * 2":         "overflow",
		"-9223372036854775808 // -1":      "overflow",
		"1 + '2'":                         "requires an Integer",
		"'abc' at: 0":                     "out of bounds",
		"'abc' copyFrom: 2 to: 4":         "out of bounds",
		"'9223372036854775808' asInteger": "64-bit range",
	} {
		if _, err := Execute(context.Background(), rt, source, "scalars@1"); err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("%s: got %v, want %q", source, err, message)
		}
	}
}
