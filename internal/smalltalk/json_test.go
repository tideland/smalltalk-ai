package smalltalk

import (
	"context"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestJSONDecode verifies nested values, exact numbers and diagnostics through source execution.
//
// Verifies: J-10@5/AC-16, J-16@13/AC-46.
func TestJSONDecode(t *testing.T) {
	rt := classlib.NewRuntime()
	result, err := Execute(context.Background(), rt, `| report items |
report := JSONDecoder decode: '{"risks":[{"score":9.223372036854775807e18,"open":true,"note":null,"label":"restore"}]}'.
items := report at: 'risks'.
items at: 1`, "json@1")
	if err != nil {
		t.Fatal(err)
	}
	for key, expected := range map[string]*object.Object{
		"score": rt.Integer(9223372036854775807),
		"open":  rt.Boolean(true),
		"note":  rt.Nil(),
		"label": rt.String("restore"),
	} {
		got, err := rt.Send(result, "at:", rt.String(key))
		if err != nil {
			t.Fatal(err)
		}
		equal, err := rt.Send(got, "=", expected)
		if err != nil || equal != rt.Boolean(true) {
			t.Fatalf("unexpected %s: %v (%v)", key, got, err)
		}
	}
	for text, want := range map[string]string{
		`{"risks":[{},{"score":1e9999}]}`: `$["risks"][2]["score"]`,
		`{"a":1,"a":2}`:                   `duplicate object key at $["a"]`,
		`[1e999999999]`:                   "numeric range",
		`[] {}`:                           "exactly one JSON document",
		`[1,]`:                            "invalid value",
		`{"a":[1`:                         `$["a"][2]`,
	} {
		_, err := Execute(context.Background(), rt, "JSONDecoder decode: '"+text+"'", "json@1")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", text, err, want)
		}
	}
}

// TestJSONDocument verifies paths, detached values, iteration, and encoding through source.
//
// Verifies: J-10@8/AC-21, J-10@8/AC-22, J-16@13/AC-46.
func TestJSONDocument(t *testing.T) {
	rt := classlib.NewRuntime()
	for _, tc := range []struct{ source, want string }{
		{`((JSONDecoder decode: '{"risks":[{"description":"first"},{"mitigation":"restore"}]}')
		  jsonDocumentAt: 'risks/2') at: 'mitigation'`, "restore"},
		{`((JSONDecoder decode: '{"risks":[{"mitigation":"restore"}]}')
		  jsonDocumentAt: 'risks/1') asJSONString`, `{"mitigation":"restore"}`},
		{`((JSONDecoder decode: '{"n":null}') jsonDocumentAt: 'n') asJSONString`, "null"},
		{`(JSONDecoder decode: '{"foo":[{"bar":2}]}') jsonAt: 'foo/1/bar'`, "2"},
		{`(JSONDecoder decode: '{"foo":{"7":{"bar":null}}}') jsonAt: 'foo/7/bar'`, "null"},
		{`(JSONDecoder decode: '{"a/b":{"~":true},"":0}') jsonAt: '/a~1b/~0'`, "true"},
		{`(JSONDecoder decode: '{"":0}') jsonAt: '/'`, "0"},
		{`(JSONDecoder decode: '{"n":null}') asJSONString`, `{"n":null}`},
		{`| doc total | doc := JSONDecoder decode: '{"items":[3,7]}'. total := 0.
		  doc at: 'items' keysAndValuesDo: [:i :v | total := total + i + v]. total asString`, "13"},
		{`| doc copy | doc := JSONDecoder decode: '{"a":{"b":1}}'. copy := doc asObject.
		  (copy at: 'a') at: 'b' put: 2. doc jsonAt: 'a/b'`, "1"},
		{`JSONEncoder encode: ((JSONDecoder decode: '{"items":[true,null,"str"]}') at: 'items')`, `[true,null,"str"]`},
	} {
		got, err := Execute(context.Background(), rt, tc.source, "json@2")
		if err != nil {
			t.Fatalf("%s: %v", tc.source, err)
		}
		if text, ok := got.Text(); !ok || text != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.source, text, tc.want)
		}
	}
	for source, want := range map[string]*object.Object{
		`(JSONDecoder decode: '{"n":null}') jsonDocumentAt: 'missing'`: rt.Nil(),
		`(JSONDecoder decode: '{"n":null}') includesPath: 'n'`:         rt.Boolean(true),
		`(JSONDecoder decode: '{"n":null}') includesPath: 'n/x'`:       rt.Boolean(false),
		`(JSONDecoder decode: '[1]') at: '7'`:                          rt.Nil(),
	} {
		got, err := Execute(context.Background(), rt, source, "json@2")
		if err != nil || got != want {
			t.Fatalf("%s: %v (%v)", source, got, err)
		}
	}
	for source, message := range map[string]string{
		`| value | value := OrderedCollection new. value add: value. JSONEncoder encode: value`: "cycle",
		`JSONEncoder encode: Set new`:                 "does not support Set",
		`(JSONDecoder decode: '{}') at: 'missing/~2'`: "invalid JSON path escape",
	} {
		_, err := Execute(context.Background(), rt, source, "json@2")
		if err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("%s: got %v, want %q", source, err, message)
		}
	}
}

// TestRemovedJSONReceiver checks that the retired service has no hidden aliases.
//
// Verifies: J-16@13/AC-46.
func TestRemovedJSONReceiver(t *testing.T) {
	for _, src := range []string{"JSON decode: '42'", "JSON encode: 42"} {
		if _, err := Execute(t.Context(), classlib.NewRuntime(), src, "removed"); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}
