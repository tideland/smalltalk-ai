package smalltalk

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
)

// TestDiagnosticFrames separates the active caller from an already returned lexical parent.
//
// Verifies: J-20@1/AC-04, J-20@1/AC-07, J-20@1/AC-18.
func TestDiagnosticFrames(t *testing.T) {
	rt := classlib.NewRuntime()
	source := "make: outer\n | hidden | count := 9. Shared := 'visible'. hidden := outer.\n ^ [:outer | | blank | hidden / outer]"
	encoded, err := Encode(Definition{Schema: Schema, Class: "Sample", Superclass: "Object", Slots: []string{"count"}, ClassVariables: []string{"Shared"}, Methods: []Method{
		{Protocol: "testing", Selector: "make:", Source: source},
		{Protocol: "testing", Selector: "run", Source: "run\n ^ (self make: 17) value: 0"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Activate(rt, Revision{Kind: "query", Identifier: "example", Version: 4, Text: encoded}); err != nil {
		t.Fatal(err)
	}
	ctx, rec := diagnostics.New(t.Context(), "Workspace")
	_, err = Execute(ctx, rt, "Sample new run", "ws@2")
	record := rec.Finish(err)
	if err == nil || len(record.Frames) != 3 {
		t.Fatalf("%v: %+v", err, record)
	}
	inner, caller, workspace := record.Frames[0], record.Frames[1], record.Frames[2]
	if !inner.Block || inner.Class != "Sample" || inner.Document != "make:" || inner.Revision != "example@4" || inner.Source != source || inner.Line != 3 || inner.Column != 31 || inner.Selector != "/" || caller.Document != "run" || caller.Selector != "value:" || workspace.Document != "workspace" || workspace.Selector != "run" {
		t.Fatalf("%+v", record.Frames)
	}
	data, _ := json.Marshal(inner.Bindings)
	for _, fragment := range []string{"self", "argument outer", "temporary blank", "capture 1 argument outer", "capture 1 temporary hidden", "instance count", "class Shared", "visible", "nil", "17"} {
		if !strings.Contains(string(data), fragment) {
			t.Fatalf("missing %q in %s", fragment, data)
		}
	}
}

// TestDiagnosticObservations checks point-in-time state, cycles, capture bounds and disabled execution.
//
// Verifies: J-20@1/AC-08, J-20@1/AC-09, J-20@1/AC-10, J-20@1/AC-16.
func TestDiagnosticObservations(t *testing.T) {
	src := `| values |
values := OrderedCollection new.
values add: values.
Diagnostics inspect: values named: 'before'.
values add: 'after'.
values add: [values].
Diagnostics inspect: values.
values size`
	ctx, r := diagnostics.New(t.Context(), "Workspace")
	rt := classlib.NewRuntime()
	result, err := Execute(ctx, rt, src, "ws@3")
	if err != nil {
		t.Fatal(err)
	}
	record := r.Finish(err)
	if len(record.Interactions) != 2 || record.Interactions[0].Site.Line != 4 || record.Interactions[0].Site.Column != 13 || record.Interactions[0].Details["label"] != "before" {
		t.Fatal(record)
	}
	before, _ := json.Marshal(record.Interactions[0].Details)
	after, _ := json.Marshal(record.Interactions[1].Details)
	if !strings.Contains(string(before), "cycle") || strings.Contains(string(before), "after") || !strings.Contains(string(after), "after") || !strings.Contains(string(after), "temporary values") {
		t.Fatal(string(before), string(after))
	}
	disabled, err := Execute(t.Context(), rt, src, "ws@3")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := result.Integer()
	b, _ := disabled.Integer()
	if a != 3 || a != b {
		t.Fatal(a, b)
	}
	if _, err := Execute(t.Context(), rt, "Diagnostics inspect: 1 named: 2", "ws"); err == nil {
		t.Fatal("accepted non-String label")
	}
}

// TestDiagnosticValues checks bounded inspection of native payloads without invoking blocks.
//
// Verifies: J-20@1/AC-08, J-20@1/AC-09.
func TestDiagnosticValues(t *testing.T) {
	for expr, fragment := range map[string]string{
		"JSONDecoder decode: '{\"test\": 35}'":       "test",
		"(Prompt new task: 'hello') brief: 'Manual'": "Manual",
		"1 / 3":                               "1/3",
		"Date fromString: '2026-04-04'":       "2026-04-04",
		"Array new: 100":                      "truncated",
		"'" + strings.Repeat("ü", 4100) + "'": "truncated",
		"[missingVariable]":                   "BlockClosure",
		"[:foo | {foo. foo}] value: OrderedCollection new":                      "shared",
		"[:t | t headers: {'Amount'}. t addRow: {1 / 3}. t] value: UITable new": "row 1, Amount",
	} {
		src := "Diagnostics inspect: (" + expr + ")"
		ctx, r := diagnostics.New(t.Context(), "Workspace")
		_, err := Execute(ctx, classlib.NewRuntime(), src, "v")
		if err != nil {
			t.Error(err)
			continue
		}
		data, _ := json.Marshal(r.Finish(err).Interactions)
		if !strings.Contains(string(data), fragment) {
			t.Errorf("missing %q in %s", fragment, data)
		}
	}
}

// TestDiagnosticCallback checks that retained lexical state belongs to a fresh callback record.
//
// Verifies: J-20@1/AC-01, J-20@1/AC-04, J-20@1/AC-07, J-20@1/AC-09, J-20@1/AC-17.
func TestDiagnosticCallback(t *testing.T) {
	rt := classlib.NewRuntime()
	entry, initial := diagnostics.New(t.Context(), "Entry")
	block, err := Execute(entry, rt, "| retained | retained := 'remembered'. [Diagnostics inspect: retained. 4 / 0]", "entry@9")
	if err != nil {
		t.Fatal(err)
	}
	previous := initial.Finish(nil)
	callback, recorder := diagnostics.New(t.Context(), "Callback")
	_, err = InvokeUIBlock(callback, rt, block, nil, TextFiles{}, nil, PromptBriefAccess{}, TranscriptOutput{})
	record := recorder.Finish(err)
	if err == nil || len(previous.Interactions) != 0 || len(previous.Frames) != 0 || len(record.Frames) != 1 || len(record.Interactions) != 1 {
		t.Fatalf("entry %+v, callback %+v", previous, record)
	}
	frame := record.Frames[0]
	if !frame.Block || frame.Revision != "entry@9" || frame.Selector != "/" || record.Interactions[0].Site.Selector != "inspect:" {
		t.Fatalf("%+v", record)
	}
	bindings, _ := json.Marshal(frame.Bindings)
	if !strings.Contains(string(bindings), "capture 1 temporary retained") || !strings.Contains(string(bindings), "remembered") {
		t.Fatalf("lost lexical state: %s", bindings)
	}
}

// TestDiagnosticLimits checks a pre-execution parse error and a deep failing invocation chain.
//
// Verifies: J-20@1/AC-02, J-20@1/AC-04.
func TestDiagnosticLimits(t *testing.T) {
	for _, src := range []string{"\n'bad", "| recurse | recurse := [recurse value]. recurse value"} {
		ctx, recorder := diagnostics.New(t.Context(), "Workspace")
		_, err := Execute(ctx, classlib.NewRuntime(), src, "draft@11")
		record := recorder.Finish(err)
		if err == nil || record.Outcome != "failure" {
			t.Fatal(record)
		}
		if strings.HasPrefix(src, "\n") {
			if len(record.Frames) != 0 || !strings.Contains(record.Error, "draft@11:2:1") {
				t.Fatal(record)
			}
		} else if !record.Truncated || len(record.Frames) != 24 || !strings.Contains(record.Error, "depth") {
			t.Fatal(record)
		}
	}
}
