package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const applicationExample = `| panel edit fail child done save |
 panel := UIPanel new application.
 panel columns: 5 rows: 1.
 edit := UIButton new.
 edit onAction: [Ledger add: 'verified'. panel text: 'Complete'].
 fail := UIButton new.
 fail onAction: [Ledger add: 'partial'. panel text: 'Incomplete'. panel refresh. 1 / 0].
 child := UIButton new.
 child onAction: [UIPanel new text: 'Confirm'].
 done := UIButton new.
 done onAction: [panel close].
 save := UIButton new.
 save onAction: [panel save].
 panel add: edit column: 1 row: 1 width: 1 height: 1.
 panel add: fail column: 2 row: 1 width: 1 height: 1.
 panel add: child column: 3 row: 1 width: 1 height: 1.
 panel add: done column: 4 row: 1 width: 1 height: 1.
 panel add: save column: 5 row: 1 width: 1 height: 1.
 panel`

// testApplication creates a ledger with a durable empty baseline.
//
// Implements: J-17@1/AC-09, J-17@1/AC-10, J-17@1/AC-12.
func testApplication(t *testing.T) (*Service, string) {
	t.Helper()
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { check(t, s.Shutdown()) })
	path := filepath.Join(t.TempDir(), "example.db")
	check(t, s.Open(path, true))
	check(t, s.project.SetRoot(applicationRootPrefix+"Ledger", s.project.Runtime().OrderedCollection()))
	check(t, s.Save())
	return s, path
}

// checkLedger asserts the number of completed writes to a staged or reopened ledger.
//
// Implements: J-17@1/AC-10, J-17@1/AC-12.
func checkLedger(t *testing.T, s *Service, want int64) {
	t.Helper()
	ledger, ok := s.project.Root(applicationRootPrefix + "Ledger")
	if !ok {
		t.Fatal("missing ledger")
	}
	size, err := s.project.Runtime().Send(ledger, "size")
	check(t, err)
	if n, _ := size.Integer(); n != want {
		t.Fatalf("ledger size %d, want %d", n, want)
	}
}

// TestApplicationOwnership exercises both normal return and explicit discard after a failed and cancelled edit.
//
// Verifies: J-17@1/AC-08, J-17@1/AC-09, J-17@1/AC-10, J-17@1/AC-12, J-17@1/AC-15, INC-0002/AC-01.
func TestApplicationOwnership(t *testing.T) {
	for _, discard := range []bool{false, true} {
		s, path := testApplication(t)
		check(t, s.Stage(project.Revision{Kind: "brief", Identifier: "Policy", Version: 1, Text: "Keep me."}))
		v, err := s.LaunchUI(t.Context(), applicationExample, agent.Reference{})
		check(t, err)
		if !v.Application || !s.Snapshot().Application || v.Version == 0 {
			t.Fatal(v)
		}
		_, launchErr := s.LaunchUI(t.Context(), "UIPanel new", agent.Reference{})
		_, runErr := s.StartEntry(agent.Reference{})
		for _, e := range []error{s.Close(true), s.Save(), s.Release(), s.Cancel(), s.CopySavedProject(path, path+"copy"), s.DeleteProject(path), s.SetDefaultModel("a", "b"), s.Stage(project.Revision{}), launchErr, runErr} {
			if !errors.Is(e, ErrBusy) {
				t.Fatalf("expected exclusive ownership, got %v", e)
			}
		}
		click := func(index int) (object.UIView, error) {
			return s.DispatchUI(t.Context(), v.ID, v.Children[index].ID, "", nil)
		}
		edited, err := click(0)
		check(t, err)
		if edited.Text != "Complete" || edited.Version <= v.Version {
			t.Fatal(edited)
		}
		if _, err = click(1); err == nil {
			t.Fatal("failed edit accepted")
		}
		ctx, cancel := context.WithCancel(t.Context())
		_, err = s.DispatchUIProgress(ctx, v.ID, v.Children[1].ID, "", nil, func(object.UIView) error { cancel(); return ctx.Err() })
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation: %v", err)
		}
		if s.CurrentUI().Text != "Complete" {
			t.Fatal("did not restore presentation")
		}
		checkLedger(t, s, 1)
		child, err := click(2)
		check(t, err)
		if !child.Nested || child.Text != "Confirm" || child.ID == v.ID {
			t.Fatal(child)
		}
		if _, err = click(0); err == nil {
			t.Fatal("parent received input")
		}
		if _, err = s.CloseUI(v.ID); err == nil {
			t.Fatal("parent closed before child")
		}
		parent, err := s.CloseUI(child.ID)
		check(t, err)
		if parent.Nested || parent.ID != v.ID || parent.Text != "Complete" {
			t.Fatal(parent)
		}
		exit, err := click(3)
		check(t, err)
		if exit.ID != 0 || s.Snapshot().Application || !s.Snapshot().Dirty {
			t.Fatal(s.Snapshot())
		}
		if _, err = s.CloseUI(v.ID); err == nil {
			t.Fatal("duplicate exit")
		}
		if _, ok, err := s.Revision("brief", "Policy", 1); err != nil || !ok {
			t.Fatal("lost prior stage", err)
		}
		if !errors.Is(s.Close(false), ErrDirty) {
			t.Fatal("implicit discard")
		}
		if !discard {
			check(t, s.Save())
		}
		check(t, s.Close(discard))
		check(t, s.Open(path, false))
		if discard {
			checkLedger(t, s, 0)
		} else {
			checkLedger(t, s, 1)
		}
	}
}

// TestApplicationRetry injects an unsavable host root and verifies direct save, retry and subsequent edits.
//
// Verifies: J-17@1/AC-11, J-17@1/AC-12.
func TestApplicationRetry(t *testing.T) {
	s, path := testApplication(t)
	s.SetDirect()
	v, err := s.LaunchUI(t.Context(), applicationExample, agent.Reference{})
	check(t, err)
	click := func(i int) {
		t.Helper()
		_, err := s.DispatchUI(t.Context(), v.ID, v.Children[i].ID, "", nil)
		check(t, err)
	}
	click(0)
	click(4)
	if s.Snapshot().Dirty || s.CurrentUI().ID != v.ID {
		t.Fatal("save ended application or retained dirty state")
	}
	click(0)
	check(t, s.project.SetRoot("host-invalid", s.panel))
	if _, err = s.CloseUI(v.ID); err == nil || s.CurrentUI().ID != v.ID || !s.Snapshot().Dirty {
		t.Fatal("failed save lost application", err)
	}
	check(t, s.project.DeleteRoot("host-invalid"))
	_, err = s.CloseUI(v.ID)
	check(t, err)
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	checkLedger(t, s, 2)
}

// TestTransientApplicationRoots checks that failed staging never captures transient values.
//
// Verifies: J-17@1/AC-01, J-17@1/AC-12.
func TestTransientApplicationRoots(t *testing.T) {
	s, _ := testApplication(t)
	for _, src := range []string{"UIPanel new", "[42]", "WriteStream new", "ReadStream on: 'text'"} {
		_, err := s.LaunchUI(t.Context(), "("+src+") assignRoot: #Invalid. UIPanel new application", agent.Reference{})
		if _, ok := s.project.Root(applicationRootPrefix + "Invalid"); ok || err == nil {
			t.Fatal("persisted", src)
		}
	}
	check(t, s.Save())
}

// TestApplicationStageBoundary verifies a clean Workbench receives the application edits only on exit.
//
// Verifies: J-17@1/AC-09, J-17@1/AC-10.
func TestApplicationStageBoundary(t *testing.T) {
	s, _ := testApplication(t)
	v, err := s.LaunchUI(t.Context(), applicationExample, agent.Reference{})
	check(t, err)
	_, err = s.DispatchUI(t.Context(), v.ID, v.Children[0].ID, "", nil)
	check(t, err)
	if s.Snapshot().Dirty {
		t.Fatal("application leaked its pending stage")
	}
	_, err = s.CloseUI(v.ID)
	check(t, err)
	if !s.Snapshot().Dirty {
		t.Fatal("exit omitted the stage")
	}
	checkLedger(t, s, 1)
}

// TestApplicationMetadata verifies the deployed protocols in the Class Browser.
//
// Verifies: J-17@1/AC-01, J-17@1/AC-02, J-17@1/AC-03, J-17@1/AC-04, J-17@1/AC-05, J-17@1/AC-07, J-17@1/AC-14, J-17@1/AC-16, J-17@1/AC-22, INC-0002/AC-05.
func TestApplicationMetadata(t *testing.T) {
	s, _ := testApplication(t)
	classes, err := s.Classes()
	check(t, err)
	expected := map[string]string{
		"Object": "printOn:", "Number": "printShowingDecimalPlaces:", "Integer": "printPaddedWith:to:", "String": "format:", "Character": "space", "WriteStream": "print:", "FileStream": "print:", "Stream": "position", "UIPanel": "application", "UITabs": "addPage:", "UITable": "addRow:",
		"UIButton": "requires:",
	}
	for _, c := range classes {
		if !c.Builtin {
			continue
		}
		if (c.Class == "FileStream" || c.Class == "ReadStream" || c.Class == "WriteStream") && c.Superclass != "Stream" {
			t.Fatal(c.Class, c.Superclass)
		}
		for _, m := range c.Methods {
			if target, ok := expected[c.Class]; ok && target == m.Selector && m.Header != "" && m.Owner != "" {
				delete(expected, c.Class)
			}
		}
	}
	if len(expected) != 0 {
		t.Fatal(expected)
	}
}

// TestApplicationExamples runs the published Workspace examples and switches the documented Notes tabs.
//
// Verifies: J-17@1/AC-07, J-17@1/AC-08, J-17@1/AC-14, J-17@1/AC-15, J-17@1/AC-16, J-17@1/AC-17, J-17@1/AC-22, INC-0002/AC-05, J-18@1/AC-04, J-18@1/AC-17.
func TestApplicationExamples(t *testing.T) {
	t.Setenv("STAI_ACP_AGENTS", "")
	examples := func(name string) []string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("../..", name))
		check(t, err)
		var programs []string
		for _, block := range strings.Split(string(data), "```smalltalk\n")[1:] {
			source, _, ok := strings.Cut(block, "\n```")
			if !ok {
				t.Fatal("unclosed example", name)
			}
			programs = append(programs, source)
		}
		if len(programs) == 0 {
			t.Fatal("no examples found", name)
		}
		return programs
	}
	s, _ := testApplication(t)
	result, err := smalltalk.Execute(t.Context(), s.project.Runtime(), examples("README.md")[0], "README")
	check(t, err)
	if text, _ := result.Text(); text != "Booking 0042 · USD 12.50" {
		t.Fatal(text)
	}
	for _, src := range examples("docs/internal-ui.md") {
		view, err := s.LaunchUI(t.Context(), src, agent.Reference{})
		check(t, err)
		if view.Text == "Agent availability" && !view.Children[1].Hidden {
			t.Fatal("example showed an unavailable action")
		}
		if view.Text == "Notes" {
			tabs := view.Children[0]
			input := tabs.Children[0].Children[0]
			v, err := s.DispatchUI(t.Context(), view.ID, tabs.ID, "Preview", map[object.ID]string{input.ID: "# Report"})
			check(t, err)
			if v.Children[0].Children[1].Children[0].Text != "# Report" {
				t.Fatal("preview not updated")
			}
			child, err := s.DispatchUI(t.Context(), view.ID, view.Children[1].ID, "", nil)
			check(t, err)
			if child.Text != "Review notes" || child.Children[0].Text != "# Report" {
				t.Fatal("missing review")
			}
			_, err = s.CloseUI(child.ID)
			check(t, err)
		}
		_, err = s.CloseUI(view.ID)
		check(t, err)
	}
}
