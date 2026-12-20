package webui

import (
	"testing"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestCalculatorTransport verifies independent entries, direct startup, selection replay and exit persistence.
//
// Verifies: J-18@1/AC-05, J-18@1/AC-07, J-18@1/AC-11, J-18@1/AC-15, J-18@1/AC-16.
func TestCalculatorTransport(t *testing.T) {
	dir := t.TempDir()
	app := startupServer(t, dir)
	for _, cmd := range []command{{Action: "create", Name: "two.db"}, {Action: "stage-bank"}, {Action: "stage-calculator"}, {Action: "save"}} {
		if res := request(t, app, cmd); res.Code != 200 {
			t.Fatal(res.Body.String())
		}
	}
	startupOK(t, app.Stop())
	start := Startup{Project: "two", Direct: true, Entry: "DemoTableCalculator"}
	app = startupServer(t, dir)
	startupOK(t, app.startup(t.Context(), start))
	view := app.Service.CurrentUI()
	run := func(index int, name string, values map[object.ID]string) command {
		t.Helper()
		cmd := command{Action: "ui-event", Panel: view.ID, Control: view.Children[index].ID, Version: view.Version, Name: name, Values: values}
		if res := request(t, app, cmd); res.Code != 200 {
			t.Fatal(res.Body.String())
		}
		view = app.Service.CurrentUI()
		return cmd
	}
	run(6, "", map[object.ID]string{view.Children[1].ID: "1/3", view.Children[4].ID: "1"})
	table := view.Children[14]
	stale := run(14, table.RowIDs[0], nil)
	if view.Children[1].Value != "$1" || view.Children[2].Value != "Fraction" || request(t, app, stale).Code != 409 {
		t.Fatal("selection or replay")
	}
	run(15, "", nil)
	run(6, "", map[object.ID]string{view.Children[4].ID: "2"})
	run(13, "", nil)
	startupOK(t, app.Stop())
	app = startupServer(t, dir)
	defer app.Stop()
	startupOK(t, app.startup(t.Context(), start))
	view = app.Service.CurrentUI()
	rows := view.Children[14].Table
	if len(rows) != 2 || rows[0][3] != "4/3" || rows[1][3] != "10/3" || view.Children[14].Value != "" {
		t.Fatal(rows)
	}
}
