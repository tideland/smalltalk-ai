package workspace

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestDocumentedBlockWorkflow stages and runs the local ReviewNotes snippets across reopen.
//
// Verifies: J-07@1/AC-04, J-07@1/AC-06, J-07@1/AC-07, J-08@3/AC-06, J-08@3/AC-07.
func TestDocumentedBlockWorkflow(t *testing.T) {
	guide, err := os.ReadFile("../../docs/getting-started.md")
	check(t, err)
	localGuide, _, _ := strings.Cut(string(guide), "\n## 5. Summarize review notes with OpenAI\n")
	snippets := strings.Split(localGuide, "```smalltalk\n")
	if len(snippets) != 10 {
		t.Fatalf("expected nine Smalltalk snippets, got %d", len(snippets)-1)
	}
	for i := 1; i < len(snippets); i++ {
		snippets[i] = strings.TrimSpace(strings.SplitN(snippets[i], "```", 2)[0])
	}
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ReviewNotes", Superclass: "Object",
		Slots: []string{"title", "findings"},
		Methods: []smalltalk.Method{
			{Protocol: "initialization", Selector: "initialize", Source: snippets[1]},
			{Protocol: "accessing", Selector: "title", Source: snippets[2]},
			{Protocol: "accessing", Selector: "title:", Source: snippets[3]},
			{Protocol: "accessing", Selector: "addFinding:", Source: snippets[4]},
			{Protocol: "accessing", Selector: "findingAt:", Source: snippets[5]},
			{Protocol: "accessing", Selector: "findingCount", Source: snippets[6]},
			{Protocol: "accessing", Selector: "copyFindings", Source: snippets[8]},
		},
		Workspace: snippets[9],
	}

	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	path := filepath.Join(t.TempDir(), "review-notes.db")
	check(t, s.Open(path, true))
	example, localAgent, err := ExampleDefinition()
	check(t, err)
	actual, ok, err := smalltalk.Decode(example.Text)
	check(t, err)
	if !ok || !reflect.DeepEqual(actual, definition) {
		t.Fatal("bundled example differs from the getting-started guide")
	}
	check(t, s.Stage(localAgent))
	stage := func(version int, d smalltalk.Definition) {
		t.Helper()
		text, err := smalltalk.Encode(d)
		check(t, err)
		check(t, s.Stage(project.Revision{Kind: "query", Identifier: "review-notes", Version: version, Text: text}))
	}
	stage(1, definition)
	later := definition
	later.Methods = definition.Methods[:len(definition.Methods)-1]
	stage(2, later)
	start := func(version int) (agent.Record, error) {
		t.Helper()
		run, err := s.StartSource(
			agent.Reference{Identifier: localAgent.Identifier, Version: localAgent.Version},
			agent.Reference{Identifier: "review-notes", Version: version},
		)
		check(t, err)
		return run.Wait(context.Background())
	}
	checkReport := func(preview *object.PreviewNode) {
		t.Helper()
		if preview == nil || preview.Class != "Dictionary" || len(preview.Children) != 2 {
			t.Fatalf("unexpected report: %+v", preview)
		}
		values := map[string]string{}
		for _, pair := range preview.Children {
			values[pair.Key.Value] = pair.Value.Value
		}
		if values["release"] != "2" || values["firstFinding"] != "Check the backup procedure" {
			t.Fatalf("report values: %v", values)
		}
	}
	record, err := start(1)
	check(t, err)
	if record.State != agent.Succeeded || record.Query.Version != 1 {
		t.Fatalf("unexpected record: %+v", record)
	}
	checkReport(s.ExecutionPreview())
	check(t, s.Release())
	check(t, s.AcceptResult("releaseReview", false, record.ID))
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	preview, err := s.InspectRoot("releaseReview")
	check(t, err)
	checkReport(preview)

	// Dispatch before another activation proves Open restored the earlier method body.
	rt := s.project.Runtime()
	rebound, err := smalltalk.Execute(context.Background(), rt, definition.Workspace, "restored-review")
	check(t, err)
	preview, err = rt.Preview(rebound, 200, 8, 4096)
	check(t, err)
	checkReport(preview)

	// The other exact revision lacks the invoked method and returns ownership on failure.
	record, err = start(2)
	if record.State != agent.Failed || !errors.Is(err, object.ErrMessage) {
		t.Fatalf("unexpected revision-2 record: %+v", record)
	}
	deadline := time.Now().Add(2 * time.Second)
	for s.Snapshot().Borrowed {
		if time.Now().After(deadline) {
			t.Fatal("failed run retained project ownership")
		}
		time.Sleep(time.Millisecond)
	}
	if failure := s.RunSnapshot(); failure == nil || !errors.Is(failure.Err, object.ErrMessage) {
		t.Fatalf("missing retained diagnostic: %+v", failure)
	}
	stage(3, definition)
	record, err = start(3)
	check(t, err)
	if record.State != agent.Succeeded {
		t.Fatalf("repaired run state=%s", record.State)
	}
	checkReport(s.ExecutionPreview())
	check(t, s.Release())
}

// TestLiveClosureSave verifies preview, explicit acceptance and atomic save rejection.
//
// Verifies: J-07@1/AC-06.
func TestLiveClosureSave(t *testing.T) {
	for name, source := range map[string]string{
		"direct": "[true]",
		"nested": "| values | values := Dictionary new. values at: [nil] put: nil. values",
	} {
		t.Run(name, func(t *testing.T) {
			s := NewWithSourceExecution(nil)
			t.Cleanup(func() { _ = s.Shutdown() })
			path := filepath.Join(t.TempDir(), "closures.db")
			check(t, s.Open(path, true))
			_, localAgent, err := ExampleDefinition()
			check(t, err)
			check(t, s.Stage(localAgent))
			text, err := smalltalk.Encode(smalltalk.Definition{
				Schema: smalltalk.Schema, Class: "ClosureResult", Superclass: "Object", Workspace: source,
			})
			check(t, err)
			query := project.Revision{Kind: "query", Identifier: "closure-result", Version: 1, Text: text}
			check(t, s.Stage(query))
			run, err := s.StartSource(
				agent.Reference{Identifier: localAgent.Identifier, Version: localAgent.Version},
				agent.Reference{Identifier: query.Identifier, Version: query.Version},
			)
			check(t, err)
			record, err := run.Wait(context.Background())
			check(t, err)
			if record.State != agent.Succeeded {
				t.Fatalf("unexpected run: %+v", record)
			}
			preview := s.ExecutionPreview()
			if name == "nested" {
				preview = preview.Children[0].Key
			}
			if preview.Class != "BlockClosure" || len(preview.Children) != 0 {
				t.Fatalf("unexpected closure preview: %+v", preview)
			}
			check(t, s.Release())
			check(t, s.Save()) // The run result is still outside the root graph.
			before, err := os.ReadFile(path)
			check(t, err)
			check(t, s.AcceptResult("pending", false, record.ID))
			if err := s.Save(); err == nil || !strings.Contains(err.Error(), "cannot persist live block closure") {
				t.Fatalf("save error: %v", err)
			}
			if !s.Snapshot().Dirty {
				t.Fatal("failed save cleared dirty state")
			}
			after, err := os.ReadFile(path)
			check(t, err)
			if !bytes.Equal(before, after) {
				t.Fatal("failed save modified the database")
			}
			check(t, s.Close(true))
			check(t, s.Open(path, false))
			if _, exists := s.project.Root("pending"); exists {
				t.Fatal("failed save persisted a closure root")
			}
		})
	}
}
