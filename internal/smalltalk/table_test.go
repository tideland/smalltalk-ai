package smalltalk

import (
	"context"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestTypedRows checks stable identities, cell overrides, detached typed selection and atomic bounds.
//
// Verifies: J-18@1/AC-04, J-18@1/AC-05, J-18@1/AC-06.
func TestTypedRows(t *testing.T) {
	r := classlib.NewRuntime()
	panel, err := Execute(t.Context(), r, `| p table |
 p := UIPanel new.
 table := UITable new.
 table headers: {'Amount'}.
 table column: 1 align: #right format: [:n | n printShowingDecimalPlaces: 2].
 table addRow: {1 / 3}.
 table addRow: {1 / 3} formats: {[:n | n printShowingDecimalPlaces: 3]} alignments: {#center}.
 table onSelect: [:index :fields | fields at: 1].
 p add: table column: 1 row: 1 width: 1 height: 1.
 {p. table}`, "table")
	if err != nil {
		t.Fatal(err)
	}
	send := func(receiver *object.Object, sel string, args ...*object.Object) *object.Object {
		t.Helper()
		ctx := context.WithValue(t.Context(), budgetKey{}, &executionBudget{steps: MaxSteps, uiEvent: true})
		v, err := r.SendContext(ctx, receiver, sel, args...)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	table := send(panel, "at:", r.Integer(2))
	panel = send(panel, "at:", r.Integer(1))
	view := func() object.UIView { v, _ := object.PanelView(panel); return v.Children[0] }
	initial := view()
	if initial.Table[0][0] != "0.33" || initial.Table[1][0] != "0.333" || initial.CellAlignments[1][0] != "center" || initial.CellAlignments[0][0] != "right" {
		t.Fatal(initial)
	}
	key := initial.RowIDs[1]
	block, args, err := r.UIAction(panel, table.ID(), key, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := InvokeUIBlock(t.Context(), r, block, args, TextFiles{}, nil, PromptBriefAccess{}, TranscriptOutput{})
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := send(result, "asString").Text(); text != "1/3" {
		t.Fatal(text)
	}
	row := args[1]
	send(row, "at:put:", r.Integer(1), r.Integer(7))
	send(table, "replaceRow:with:", r.Integer(1), row)
	if view().Value != key {
		t.Fatal("unrelated replacement changed selection")
	}
	_, args, err = r.UIAction(panel, table.ID(), key, nil)
	if err != nil || send(args[1], "at:", r.Integer(1)).Class().Name() != "Fraction" {
		t.Fatal("shared row array")
	}
	restore := object.UIRollback(panel)
	send(table, "replaceRow:with:", r.Integer(2), row)
	if view().Value != "" {
		t.Fatal("selection survived replacement")
	}
	if _, _, err = r.UIAction(panel, table.ID(), key, nil); err == nil {
		t.Fatal("accepted obsolete identity")
	}
	restore()
	if view().Value != key {
		t.Fatal("rollback lost selection")
	}
	send(table, "headers:", rowOfText(t, r, "Header"))
	send(row, "at:put:", r.Integer(1), r.String(strings.Repeat("ü", 256)))
	for i := 0; i < 1024; i++ {
		send(table, "addRow:", row)
	}
	wide, _ := r.Array(33)
	for _, bad := range []struct {
		sel  string
		args []*object.Object
	}{
		{"addRow:", []*object.Object{row}}, {"headers:", []*object.Object{wide}}, {"replaceRow:with:", []*object.Object{r.Integer(1), rowOfText(t, r, strings.Repeat("ü", 257))}},
	} {
		if _, err = r.Send(table, bad.sel, bad.args...); err == nil {
			t.Fatal(bad.sel)
		}
	}
	if v := view(); len(v.Table) != 1024 || len(v.Table[0][0]) != 512 {
		t.Fatal("limits changed data")
	}
	send(table, "clearRows")
	if v := view(); len(v.Table) != 0 || v.Value != "" || len(v.Items) != 1 {
		t.Fatal(v)
	}
	if _, _, err = r.UIAction(panel, table.ID(), key, nil); err == nil {
		t.Fatal("selected empty row")
	}
}

// rowOfText creates a one-column text row.
//
// Implements: J-18@1/AC-06.
func rowOfText(t *testing.T, r *object.Runtime, text string) *object.Object {
	t.Helper()
	row := r.OrderedCollection()
	if _, err := r.Send(row, "add:", r.String(text)); err != nil {
		t.Fatal(err)
	}
	return row
}
