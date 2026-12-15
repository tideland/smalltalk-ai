package workspace

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestBriefExchangeAndCopy verifies both provenance paths after overwrite, deletion and copying.
//
// Verifies: J-14@1/AC-02, J-14@1/AC-03, J-14@1/AC-05, J-16@1/AC-01.
func TestBriefExchangeAndCopy(t *testing.T) {
	s := NewWithModelExecution(nil, "fixture", func(_ context.Context, prompt string) (string, error) {
		if !strings.Contains(prompt, "Original policy") {
			t.Errorf("prompt lost original Brief: %s", prompt)
		}
		return "Reviewed.", nil
	})
	defer s.Shutdown()
	dir := t.TempDir()
	path := filepath.Join(dir, "source.db")
	copyPath := filepath.Join(dir, "copy.db")
	if err := s.Open(path, true); err != nil {
		t.Fatal(err)
	}
	scope := s.Snapshot().ID
	text, err := smalltalk.Encode(smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "BriefExample", Superclass: "Object",
		Workspace: "Model complete: ((Prompt new task: 'Review') brief: 'Policy')",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, revision := range []project.Revision{
		{Kind: "brief", Identifier: "Policy", Version: 1, Text: "Original policy"},
		{Kind: "query", Identifier: "brief-example", Version: 1, Text: text},
		{Kind: "agent", Identifier: "model", Version: 1, Text: modelStrategy},
	} {
		if err := s.Stage(revision); err != nil {
			t.Fatal(err)
		}
	}
	ref := agent.Reference{Identifier: "Policy", Version: 1}
	run, err := s.StartSourceWithBriefs(agent.Reference{Identifier: "model", Version: 1},
		agent.Reference{Identifier: "brief-example", Version: 1}, []agent.Reference{ref}, "")
	if err != nil {
		t.Fatal(err)
	}
	record := waitModelRun(t, s, run, agent.Succeeded)
	if err := s.Release(); err != nil {
		t.Fatal(err)
	}
	execution, err := s.AcceptExecution("Historical", record.ID)
	if err != nil {
		t.Fatal(err)
	}
	file := BriefFile{FormatVersion: 1, Title: "Policy", Learn: true, Revisions: []BriefFileText{{1, "Replacement ä"}, {2, "Replacement β"}}}
	if err := s.ImportBrief(file, "Policy", ref.Identifier); err != nil {
		t.Fatal(err)
	}
	export, err := s.ExportBrief("Policy")
	if err != nil || len(export.Revisions) != 2 || !export.Learn || export.Revisions[0].Text != file.Revisions[0].Text {
		t.Fatalf("export = %+v, %v", export, err)
	}
	id, version, err := s.BriefIdentity("Policy")
	if err != nil || id == "" || id == ref.Identifier || version != 2 {
		t.Fatalf("active history = %q@%d, %v", id, version, err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteBrief("Policy", id); err != nil {
		t.Fatal(err)
	}
	if err := s.CopySavedProject(path, copyPath); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(false); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []string{path, copyPath} {
		if err := s.Open(candidate, false); err != nil {
			t.Fatal(err)
		}
		identity, _, err := s.BriefIdentity("Policy")
		if err != nil || (candidate == path && identity != "") || (candidate == copyPath && identity != id) {
			t.Fatalf("%s active history = %q, %v", candidate, identity, err)
		}
		if candidate == copyPath && s.Snapshot().ID == scope {
			t.Fatal("copy retained source project scope")
		}
		saved, err := s.SavedExecution(execution)
		if err != nil || len(saved.Briefs) != 1 || len(saved.Completions) != 1 || len(saved.Completions[0].Briefs) != 1 {
			t.Fatalf("historical execution = %+v, %v", saved, err)
		}
		for _, historical := range []agent.Reference{saved.Briefs[0], saved.Completions[0].Briefs[0]} {
			if historical != ref {
				t.Fatalf("saved Brief reference = %+v", historical)
			}
			revision, err := s.HistoricalBrief(execution, historical)
			if err != nil || revision.Text != "Original policy" {
				t.Fatalf("saved Brief revision = %+v", revision)
			}
		}
		if err := s.Close(false); err != nil {
			t.Fatal(err)
		}
	}
}

// TestBriefMerge verifies a draft is reviewed and staged against the selected base.
//
// Verifies: J-14@1/AC-04.
func TestBriefMerge(t *testing.T) {
	s := NewWithModelExecution(nil, "fixture", func(_ context.Context, prompt string) (string, error) {
		if !strings.Contains(prompt, "Newer guidance") || !strings.Contains(prompt, "Older guidance") ||
			!strings.Contains(prompt, "UNRESOLVED ISSUES on its own line, then a blank line") {
			t.Errorf("merge input = %s", prompt)
		}
		return "Merged guidance\n\nUNRESOLVED ISSUES\n\nConfirm wording.", nil
	})
	defer s.Shutdown()
	if err := s.Open(filepath.Join(t.TempDir(), "project.db"), true); err != nil {
		t.Fatal(err)
	}
	for _, revision := range []project.Revision{
		{Kind: "brief", Identifier: "Newer", Version: 1, Text: "Newer guidance"},
		{Kind: "brief", Identifier: "Older", Version: 1, Text: "Older guidance"},
	} {
		if err := s.Stage(revision); err != nil {
			t.Fatal(err)
		}
	}
	draft, err := s.ProposeBriefMerge(context.Background(), "Newer", "Older", "", "")
	if err != nil || !strings.Contains(draft.Text, "UNRESOLVED ISSUES\n\n") || draft.Version != 1 {
		t.Fatalf("draft = %+v, %v", draft, err)
	}
	if version, err := s.StageBriefMerge("Newer", draft.ID, draft.Version, "Newer guidance"); err != nil || version != 1 {
		t.Fatalf("unchanged revision = %d, %v", version, err)
	}
	if version, err := s.StageBriefMerge("Newer", draft.ID, draft.Version, "Resolved guidance"); err != nil || version != 2 {
		t.Fatalf("staged revision = %d, %v", version, err)
	}
	if _, err := s.StageBriefMerge("Newer", draft.ID, draft.Version, draft.Text); err == nil {
		t.Fatal("stale draft was staged")
	}
}

// TestTrafficSignalGame verifies both launches and an event following the original execution.
//
// Verifies: J-14@1/AC-06, J-14@1/AC-07, J-14@1/AC-08.
func TestTrafficSignalGame(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	if err := s.Open(filepath.Join(t.TempDir(), "game.db"), true); err != nil {
		t.Fatal(err)
	}
	if err := s.StageUIGame(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ref := agent.Reference{Identifier: "traffic-signal-game", Version: 1}
	view, err := s.LaunchUI(ctx, "TrafficSignalGame new run", ref)
	if err != nil || view.Columns != 6 || view.Rows != 4 || len(view.Children) != 6 {
		t.Fatalf("workspace panel = %+v, %v", view, err)
	}
	previous := view.ID
	run, err := s.StartEntry(ref)
	if err != nil {
		t.Fatal(err)
	}
	record := waitModelRun(t, s, run, agent.Succeeded)
	view, err = s.OpenRunUI(record.ID)
	if err != nil || view.ID == previous || s.Snapshot().Borrowed {
		t.Fatalf("entry panel = %+v, %v", view, err)
	}
	for i, child := range []int{1, 3, 2} {
		view, err = s.DispatchUI(ctx, view.ID, view.Children[child].ID, "", nil)
		if err != nil || view.Children[5].Progress != i+1 {
			t.Fatalf("event %d panel = %+v, %v", i, view, err)
		}
	}
	if view.Children[4].Text != "You matched all three signals." {
		t.Fatalf("result = %s", view.Children[4].Text)
	}
	s.CloseUI(view.ID)
	if _, err := s.DispatchUI(ctx, view.ID, view.Children[1].ID, "", nil); err == nil {
		t.Fatal("closed interface accepted an event")
	}
}

// TestUIInputAndList verifies input values and selection are sent to lexical blocks.
//
// Verifies: J-14@1/AC-07.
func TestUIInputAndList(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	if err := s.Open(filepath.Join(t.TempDir(), "ui.db"), true); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	view, err := s.LaunchUI(ctx, `
| panel field list output |
panel := UIPanel new.
panel paddingX: 9 y: 7.
panel columns: 3 rows: 1.
field := UITextInput new.
list := UIList new.
list addItem: 'selected'.
output := UITextOutput new.
list onSelect: [:item | output text: (field value , item)].
panel add: field column: 1 row: 1 width: 1 height: 1.
panel add: list column: 2 row: 1 width: 1 height: 1.
panel add: output column: 3 row: 1 width: 1 height: 1.
panel
`, agent.Reference{})
	if err != nil || view.Horizontal != 9 || view.Vertical != 7 {
		t.Fatalf("panel = %+v, %v", view, err)
	}
	view, err = s.DispatchUI(ctx, view.ID, view.Children[1].ID, "selected", map[object.ID]string{view.Children[0].ID: "You "})
	if err != nil || view.Children[2].Text != "You selected" {
		t.Fatalf("callback panel = %+v, %v", view, err)
	}
}

// TestUIApprovedFileWrite verifies that a callback can propose a write for approval.
//
// Verifies: J-14@1/AC-07.
func TestUIApprovedFileWrite(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	s.UseProjectFileDirectories()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Open(filepath.Join(root, "ui.db"), true); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	view, err := s.LaunchUI(ctx, `
| panel button |
panel := UIPanel new.
button := UIButton new.
button onAction: [FileSystem writeText: 'state.txt' contents: 'Saved from UI'].
panel add: button column: 1 row: 1 width: 1 height: 1.
panel
`, agent.Reference{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DispatchUI(ctx, view.ID, view.Children[0].ID, "", nil); err != nil {
		t.Fatal(err)
	}
	pending := s.PendingFileWrite()
	if pending == nil || pending.Path != "state.txt" {
		t.Fatalf("verified UI write = %+v", pending)
	}
	if err := s.ApplyFileWrite(pending.ID, false); err != nil {
		t.Fatal(err)
	}
}
