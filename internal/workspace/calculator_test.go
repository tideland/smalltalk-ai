package workspace

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestCalculator exercises SUnit and both launch modes across saves, failed callbacks and restarts.
//
// Verifies: J-18@1/AC-07, J-18@1/AC-08, J-18@1/AC-09, J-18@1/AC-10, J-18@1/AC-12, J-18@1/AC-13, J-18@1/AC-11, J-18@1/AC-15, J-18@1/AC-16, J-19@1/AC-15.
func TestCalculator(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	s.UseProjectFileDirectories()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	path := filepath.Join(dir, "calculator.db")
	check(t, s.Open(path, true))
	check(t, s.StageCalculator(s.Snapshot().ID))
	path = recreateDemo(t, s, path)
	tests, err := s.RunTechnicalTests(t.Context(), "DemoCalculatorTest", "")
	check(t, err)
	if len(tests) != 1 || tests[0].State != "passed" {
		t.Fatalf("%+v", tests)
	}
	ref := agent.Reference{Identifier: "DemoTableCalculator", Version: 1}
	run, err := s.StartEntry(ref)
	check(t, err)
	v, err := s.OpenRunUI(waitModelRun(t, s, run, agent.Succeeded).ID)
	check(t, err)
	if len(v.Children) != 16 {
		t.Fatal(len(v.Children))
	}
	event := func(i int, choice string, values map[object.ID]string) {
		t.Helper()
		v, err = s.DispatchUI(t.Context(), v.ID, v.Children[i].ID, choice, values)
		check(t, err)
	}
	calc := func(name, left, first, op, right, second, output, kind, result string) {
		t.Helper()
		event(3, op, nil)
		if op == "Convert" && (!v.Children[4].Disabled || !v.Children[5].Disabled) {
			t.Fatal("Convert must disable both right controls")
		}
		event(2, first, nil)
		if !v.Children[4].Disabled {
			event(5, second, nil)
		}
		event(7, output, nil)
		before := len(v.Children[14].Table)
		values := map[object.ID]string{v.Children[0].ID: name, v.Children[1].ID: left, v.Children[4].ID: right}
		if kind == "" {
			if _, err = s.DispatchUI(t.Context(), v.ID, v.Children[6].ID, "", values); err == nil {
				t.Fatal("expected failure", name, op)
			}
			v = s.CurrentUI()
			if len(v.Children[14].Table) != before || v.Children[0].Value != name || v.Children[1].Value != left || v.Children[2].Value != first || v.Children[3].Value != op || v.Children[7].Value != output || (!v.Children[4].Disabled && (v.Children[4].Value != right || v.Children[5].Value != second)) {
				t.Fatal("failed callback lost draft or changed history")
			}
			return
		}
		scale, rounding := v.Children[9].Value, v.Children[10].Value
		event(6, "", values)
		for index, want := range map[int]string{0: "", 1: "", 2: "String", 3: "Add", 4: "", 5: "String", 7: "Automatic", 9: scale, 10: rounding} {
			if c := v.Children[index]; c.Disabled || c.Value != want {
				t.Fatalf("after %s: %s disabled=%t value=%q, want %q", op, c.Text, c.Disabled, c.Value, want)
			}
		}
		rows := v.Children[14].Table
		if len(rows) != before+1 {
			t.Fatal(rows)
		}
		row := rows[before]
		if row[2] != kind || row[3] != result || name != "" && name != row[0] || !regexp.MustCompile(`^\d\d-\d\d-\d\d \d\d:\d\d:\d\d$`).MatchString(row[1]) {
			t.Fatal(row)
		}
	}
	calc("price", "12.5", "String", "Add", "150", "Decimal", "Float", "Float", "162.5")
	calc("total", "$price", "Decimal", "Multiply", "10", "Integer", "Decimal", "Decimal", "1625.00")
	calc("", "$total", "Decimal", "Divide", "3", "Integer", "Fraction", "Fraction", "1625/3")
	calc("", "$1", "Fraction", "Convert", "$missing", "String", "Decimal", "Decimal", "541.67")
	event(15, "", nil)
	if v.WritePath != "history.csv" {
		t.Fatal("missing export proposal")
	}
	access := SettingsAccess{ProjectID: s.Snapshot().ID, Panel: v.ID, Version: v.Version}
	check(t, s.ResolveApplicationWrite(access, v.WriteID, false, true))
	event(14, v.Children[14].RowIDs[2], nil)
	if v.Children[1].Value != "$1" || v.Children[2].Value != "Fraction" || v.Children[0].Value != "" {
		t.Fatal("selection")
	}
	calc("", "$1", "Fraction", "Multiply", "3", "Integer", "Automatic", "Integer", "1625")
	calc("", "9223372036854775807", "Integer", "Add", "1", "Integer", "Automatic", "LargeInteger", "9223372036854775808")
	calc("", "$3", "Integer", "Convert", "", "String", "String", "String", "1625")
	for _, bad := range []string{"price", "2bad", "a-b"} {
		calc(bad, "1", "Integer", "Add", "2", "Integer", "Automatic", "", "")
	}
	calc("", "$missing", "Decimal", "Add", "2", "Integer", "Automatic", "", "")
	calc("", "-1", "Float", "Square root", "", "String", "Automatic", "", "")
	calc("", "4", "Integer", "Divide", "0", "Integer", "Automatic", "", "")
	calc("", "4", "Integer", "Divide", "2", "Integer", "Automatic", "Integer", "2")
	if v.Children[14].Table[7][0] != "6" {
		t.Fatal("ID consumed on failure")
	}
	event(12, "", nil)
	event(0, "", nil)
	if len(v.Children[14].Table) != 8 {
		t.Fatal("cancel cleared history")
	}
	event(13, "", nil)
	if !s.Snapshot().Dirty {
		t.Fatal("not staged")
	}
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	s.SetDirect()
	launch := func() {
		v, err = s.LaunchUI(t.Context(), "DemoTableCalculator new run", ref)
		check(t, err)
	}
	launch()
	calc("again", "3", "Integer", "Multiply", "$1", "Fraction", "Automatic", "Integer", "1625")
	event(15, "", nil)
	if s.Snapshot().Dirty || v.ID == 0 {
		t.Fatal("intermediate save")
	}
	calc("later", "$again", "Integer", "Add", "1", "Integer", "Automatic", "Integer", "1626")
	event(13, "", nil)
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	launch()
	calc("Price", "$later", "Integer", "Subtract", "1", "Integer", "Automatic", "Integer", "1625")
	for _, example := range []struct{ op, left, right, kind, result string }{
		{"Add", "1/3", "2/3", "Integer", "1"}, {"Add", "1.5", "2e1", "Float", "21.5"},
		{"Integer divide", "-7", "3", "Integer", "-3"}, {"Remainder", "-7", "3", "Integer", "2"}, {"Power", "2", "10", "Integer", "1024"},
		{"Negate", "2", "", "Integer", "-2"}, {"Absolute", "-2", "", "Integer", "2"}, {"Reciprocal", "3", "", "Fraction", "1/3"},
		{"Square", "3", "", "Integer", "9"}, {"Square root", "4", "", "Float", "2.0"}, {"Round", "-1.5", "", "Integer", "-2"},
		{"Truncate", "-1.8", "", "Integer", "-1"}, {"Floor", "-1.2", "", "Integer", "-2"}, {"Ceiling", "-1.2", "", "Integer", "-1"},
	} {
		calc("", example.left, "String", example.op, example.right, "String", "Automatic", example.kind, example.result)
	}
	calc("", "1.12345", "Decimal", "Convert", "", "String", "Automatic", "Decimal", "1.12345")
	calc("", "1/3", "Fraction", "Convert", "", "String", "Decimal", "Decimal", "0.33")
	calc("", "bad", "Float", "Convert", "", "String", "Automatic", "", "")
	calc("limit", strings.Repeat("x", 513), "String", "Convert", "", "String", "String", "", "")
	calc("limit", "ok", "String", "Convert", "", "String", "String", "String", "ok")
	event(10, "floor", map[object.ID]string{v.Children[9].ID: "3"})
	calc("", "-1/3", "Fraction", "Convert", "", "String", "Decimal", "Decimal", "-0.334")
	calc("", "-1/3", "Fraction", "Convert", "", "String", "Automatic", "Fraction", "-1/3")
	event(12, "", nil)
	event(1, "", nil)
	if len(v.Children[14].Table) != 0 {
		t.Fatal("clear")
	}
	event(13, "", nil)
}

// recreateDemo stages only editable revisions and equivalent service definitions in an independent project.
//
// Implements: J-18@1/AC-15, J-18@1/AC-16.
func recreateDemo(t *testing.T, s *Service, path string) string {
	t.Helper()
	id := s.Snapshot().ID
	revisions := s.project.Revisions()
	connections, err := s.MCPConnections(id)
	check(t, err)
	check(t, s.Save())
	check(t, s.Close(false))
	fresh := filepath.Join(filepath.Dir(path), "fresh.db")
	check(t, s.Open(fresh, true))
	if s.Snapshot().ID == id {
		t.Fatal("shared project identity")
	}
	for _, rev := range revisions {
		check(t, s.Stage(rev))
	}
	for _, connection := range connections {
		check(t, s.EditMCP(s.Snapshot().ID, "", &connection))
	}
	return fresh
}
