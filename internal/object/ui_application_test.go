package object_test

import (
	"context"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestApplicationGrid exercises tab selection, nested routing and rollback of transient state.
//
// Verifies: J-17@1/AC-09, J-17@1/AC-12, J-17@1/AC-14, J-17@1/AC-15, J-17@1/AC-17.
func TestApplicationGrid(t *testing.T) {
	r := object.NewRuntime()
	create := func(name string) *object.Object { class, _ := r.Class(name); return newInstance(t, r, class) }
	panel, tabs, first, second, group := create("UIPanel"), create("UITabs"), create("UIPanel"), create("UIPanel"), create("UIPanel")
	send(t, r, panel, "application")
	send(t, r, first, "text:", r.String("Edit"))
	send(t, r, second, "text:", r.String("Review"))
	send(t, r, tabs, "addPage:", first)
	send(t, r, tabs, "addPage:", second)
	source, check := create("UISource"), create("UICheckbox")
	one := r.Integer(1)
	const place = "add:column:row:width:height:"
	add := func(parent, child *object.Object) { send(t, r, parent, place, child, one, one, one, one) }
	add(panel, tabs)
	add(first, group)
	add(group, source)
	add(second, check)
	block, err := r.NewBlock(1, func(_ context.Context, args []*object.Object) (*object.Object, error) { return args[0], nil })
	if err != nil {
		t.Fatal(err)
	}
	send(t, r, source, "onChange:", block)
	send(t, r, check, "onChange:", block)
	if _, err := r.Send(group, place, tabs, r.Integer(2), one, one, one); err == nil {
		t.Fatal("shared control accepted")
	}
	recursive := create("UIPanel")
	if _, err := r.Send(recursive, place, recursive, one, one, one, one); err == nil {
		t.Fatal("cycle accepted")
	}
	if _, ok := object.PanelView(group); ok {
		t.Fatal("group accepted as top-level panel")
	}
	if _, _, err := r.UIAction(panel, check.ID(), "", map[object.ID]string{check.ID(): "true"}); err == nil {
		t.Fatal("hidden page accepted input")
	}
	if _, _, err := r.UIAction(panel, tabs.ID(), "Review", map[object.ID]string{source.ID(): "a → b"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.UIAction(panel, check.ID(), "", map[object.ID]string{check.ID(): "invalid"}); err == nil {
		t.Fatal("invalid checkbox value accepted")
	}
	if _, _, err := r.UIAction(panel, check.ID(), "", map[object.ID]string{check.ID(): "true", source.ID(): "overwrite"}); err == nil {
		t.Fatal("hidden source edited")
	}
	rollback := object.UIRollback(panel)
	send(t, r, tabs, "value:", r.String("Edit"))
	send(t, r, source, "value:", r.String("unsaved"))
	rollback()
	view, ok := object.PanelView(panel)
	if !ok || !view.Application || !view.Children[0].Children[0].Hidden || view.Children[0].Children[1].Hidden {
		t.Fatal("tab state changed")
	}
	if got := view.Children[0].Children[0].Children[0].Children[0].Value; got != "a → b" {
		t.Fatal(got)
	}
}

// TestApplicationTable verifies row shape, detached cell data and header replacement.
//
// Verifies: J-17@1/AC-16.
func TestApplicationTable(t *testing.T) {
	r := object.NewRuntime()
	tableClass, _ := r.Class("UITable")
	table := newInstance(t, r, tableClass)
	panelClass, _ := r.Class("UIPanel")
	panel := newInstance(t, r, panelClass)
	one := r.Integer(1)
	send(t, r, panel, "add:column:row:width:height:", table, one, one, one, one)
	headers := r.OrderedCollection()
	send(t, r, headers, "add:", r.String("Date"))
	send(t, r, headers, "add:", r.String("USD"))
	send(t, r, table, "headers:", headers)
	row, err := r.Array(2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Send(table, "addRow:", row); err == nil {
		t.Fatal("unformatted cells accepted")
	}
	send(t, r, row, "at:put:", one, r.String("2024-02-29"))
	send(t, r, row, "at:put:", r.Integer(2), r.String("100.00"))
	send(t, r, table, "addRow:", row)
	send(t, r, row, "at:put:", one, r.String("changed"))
	view, _ := object.PanelView(panel)
	view.Children[0].Table[0][1] = "changed"
	view, _ = object.PanelView(panel)
	if got := view.Children[0].Table[0]; got[0] != "2024-02-29" || got[1] != "100.00" {
		t.Fatal(got)
	}
	send(t, r, table, "headers:", headers)
	view, _ = object.PanelView(panel)
	if len(view.Children[0].Table) != 0 {
		t.Fatal("stale rows retained")
	}
}

// TestAgentRequirement checks the button protocol independently of the host's current adapters.
//
// Verifies: INC-0002/AC-05.
func TestAgentRequirement(t *testing.T) {
	r := object.NewRuntime()
	buttonClass, _ := r.Class("UIButton")
	panelClass, _ := r.Class("UIPanel")
	button := newInstance(t, r, buttonClass)
	panel := newInstance(t, r, panelClass)
	for _, bad := range []*object.Object{r.String("Agent"), r.Symbol("Unknown"), r.Integer(1)} {
		if _, err := r.Send(button, "requires:", bad); err == nil {
			t.Fatal("expected a known capability symbol")
		}
	}
	if _, err := r.Send(panel, "requires:", r.Symbol("Agent")); err == nil {
		t.Fatal("requires: applies only to buttons")
	}
	send(t, r, button, "requires:", r.Symbol("Agent"))
	one := r.Integer(1)
	send(t, r, panel, "add:column:row:width:height:", button, one, one, one, one)
	for _, selector := range []string{"hide", "show"} {
		send(t, r, button, selector)
		view, ok := object.PanelView(panel)
		if !ok || !view.Children[0].RequiresAgent || view.Children[0].Hidden != (selector == "hide") {
			t.Fatal("capability replaced explicit visibility")
		}
	}
}
