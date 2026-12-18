package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestGeneratedProjectSource verifies dynamic code, durable roots and rollback.
//
// Verifies: J-13@1/AC-01, J-13@1/AC-05, J-13@1/AC-06, J-13@1/AC-07.
func TestGeneratedProjectSource(t *testing.T) {
	s := NewWithModelExecution(nil, "fixture", func(_ context.Context, prompt string) (string, error) {
		if prompt != "Generate a method that stores and doubles its argument." {
			t.Errorf("unexpected model prompt: %q", prompt)
		}
		return "double: anInteger\n storedValue := anInteger. ^ storedValue + storedValue", nil
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	filename := filepath.Join(t.TempDir(), "dynamic.db")
	check(t, s.Open(filename, true))
	run := func(version int, body string, want agent.State) agent.Record {
		t.Helper()
		text, err := smalltalk.Encode(smalltalk.Definition{
			Schema: smalltalk.Schema, Class: "Generator", Superclass: "Object", Workspace: "Generator new run",
			Methods: []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: "run\n" + body}},
		})
		check(t, err)
		check(t, s.Stage(project.Revision{Kind: "query", Identifier: "generator", Version: version, Text: text}))
		instance, err := s.StartEntry(agent.Reference{Identifier: "generator", Version: version})
		check(t, err)
		record, _ := instance.Wait(context.Background())
		if record.State != want {
			t.Fatalf("run state %s, expected %s: %v", record.State, want, record.Err)
		}
		check(t, s.Release())
		return record
	}
	run(1, `| source instance |
		Object subclass: #Generated instanceVariableNames: 'storedValue'.
		source := Model complete: 'Generate a method that stores and doubles its argument.'.
		Generated addProtocol: #testing method: source.
		instance := Generated new.
		instance assignRoot: #Example.
		^ instance double: 21`, agent.Succeeded)
	if preview := s.ExecutionPreview(); preview == nil || preview.Value != "42" {
		t.Fatalf("unexpected generated result: %+v", preview)
	}
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(filename, false))
	run(2, "^ Example double: 12", agent.Succeeded)
	if preview := s.ExecutionPreview(); preview == nil || preview.Value != "24" {
		t.Fatalf("unexpected reopened result: %+v", preview)
	}
	record := run(3, `Object subclass: #Discarded instanceVariableNames: ''.
		Discarded new assignRoot: #Lost.
		(Object rootAt: #Example) double: 1.
		Generated addProtocol: #testing method: 'double: aValue ^ 0'.
		self error: 'Discard these changes'`, agent.Failed)
	if record.Err == nil || !strings.Contains(record.Err.Error(), "Discard these changes") {
		t.Fatalf("expected developer diagnostic, got %v", record.Err)
	}
	if _, ok := s.project.Runtime().Class("Discarded"); ok {
		t.Fatal("failed run retained its class")
	}
	if _, ok := s.project.Root(applicationRootPrefix + "Lost"); ok {
		t.Fatal("failed run retained its root")
	}
	run(4, "Generated addProtocol: #testing method: 'stored ^ storedValue'. ^ (Object rootAt: #Example) stored", agent.Succeeded)
	if preview := s.ExecutionPreview(); preview == nil || preview.Value != "12" {
		t.Fatalf("root mutation was not rolled back: %+v", preview)
	}
	run(5, "(Object rootAt: #Example) assignRoot: #Example", agent.Failed)
	run(6, "^ false", agent.Succeeded)
	run(7, "^ nil", agent.Succeeded)
}

// TestFileStreams verifies confined navigation, UTF-8 positions and owner approval.
//
// Verifies: J-13@1/AC-08, J-13@1/AC-09, J-16@14/AC-50, J-17@1/AC-01, J-17@1/AC-03.
func TestFileStreams(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	data := filepath.Join(base, "data")
	check(t, os.Mkdir(data, 0700))
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	check(t, s.Open(filepath.Join(base, "streams.db"), true))
	check(t, s.SetDataDirectory(data))
	version := 0
	run := func(body string, want agent.State) {
		t.Helper()
		version++
		text, err := smalltalk.Encode(smalltalk.Definition{
			Schema: smalltalk.Schema, Class: "StreamDemo", Superclass: "Object", Workspace: "StreamDemo new run",
			Methods: []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: "run\n" + body}},
		})
		check(t, err)
		check(t, s.Stage(project.Revision{Kind: "query", Identifier: "stream-demo", Version: version, Text: text}))
		instance, err := s.StartEntry(agent.Reference{Identifier: "stream-demo", Version: version})
		check(t, err)
		waitModelRun(t, s, instance, want)
		check(t, s.Release())
	}
	run("(FileSystem workingDirectory / 'reports') createDirectory. ^ true", agent.Succeeded)
	proposal := s.PendingFileWrite()
	if proposal == nil || !proposal.Directory {
		t.Fatalf("expected proposed directory, got %+v", proposal)
	}
	if _, err := os.Stat(filepath.Join(data, "reports")); !os.IsNotExist(err) {
		t.Fatalf("directory must require approval: %v", err)
	}
	check(t, s.ApplyFileWrite(proposal.ID, false))
	run(`(FileSystem workingDirectory / 'reports' / 'a.txt') writeStreamDo: [:stream |
		stream nextPutAll: 'ä😃c'. stream position: 1. stream nextPut: $ß].
		^ true`, agent.Succeeded)
	proposal = s.PendingFileWrite()
	if proposal == nil || proposal.Directory {
		t.Fatalf("expected proposed file, got %+v", proposal)
	}
	check(t, s.ApplyFileWrite(proposal.ID, false))
	run(`| dir file |
		dir := FileSystem workingDirectory / 'reports'.
		file := dir children at: 1.
		^ file readStreamDo: [:stream | stream position: 1. stream upToEnd]`, agent.Succeeded)
	if preview := s.ExecutionPreview(); preview == nil || preview.Value != "ßc" {
		t.Fatalf("unexpected stream result: %+v", preview)
	}
	check(t, os.WriteFile(filepath.Join(data, "amounts.txt"), []byte("1.5 2.5;USD"), 0600))
	run(`^ (FileSystem workingDirectory / 'amounts.txt') readStreamDo: [:s |
 ((Float readFrom: s) + (Float readFrom: s) = 4) ifFalse: [self error: 'wrong sum']. s upToEnd]`, agent.Succeeded)
	if preview := s.ExecutionPreview(); preview == nil || preview.Value != ";USD" {
		t.Fatalf("missing delimiter: %+v", preview)
	}
	run("FileSystem workingDirectory / '../streams.db'", agent.Failed)
	run("(FileSystem workingDirectory / 'failed.txt') writeStreamDo: [:stream | stream nextPutAll: 'ignore']. self error: 'stop'", agent.Failed)
	if s.PendingFileWrite() != nil {
		t.Fatal("failed run exposed its write")
	}
}

// TestProjectSourceCancellation verifies that cancellation and verifier rejection
// discard runtime and revision changes after the editor regains project access.
//
// Verifies: J-13@1/AC-05, J-13@1/AC-07.
func TestProjectSourceCancellation(t *testing.T) {
	waiting := make(chan struct{})
	s := NewWithModelExecution(nil, "fixture", func(ctx context.Context, _ string) (string, error) {
		close(waiting)
		<-ctx.Done()
		return "", ctx.Err()
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	check(t, s.Open(filepath.Join(t.TempDir(), "rollback.db"), true))
	program := `Object subclass: #Temporary instanceVariableNames: ''.
		Temporary new assignRoot: #Temporary.
		`
	for i, finish := range []string{"^ Model complete: 'wait'", "^ nil"} {
		definition := smalltalk.Definition{
			Schema: smalltalk.Schema, Class: "ModelRunner", Superclass: "Object", Workspace: "ModelRunner new run",
			Methods: []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: "run\n" + program + finish}},
		}
		text, err := smalltalk.Encode(definition)
		check(t, err)
		revision := project.Revision{Kind: "query", Identifier: modelExample, Version: i + 1, Text: text}
		check(t, s.Stage(revision))
		run, err := s.StartEntry(agent.Reference{Identifier: revision.Identifier, Version: revision.Version})
		check(t, err)
		want := agent.Failed
		if i == 0 {
			select {
			case <-waiting:
			case <-time.After(5 * time.Second):
				t.Fatalf("run finished before calling the provider: %+v", run.Snapshot())
			}
			check(t, s.Cancel())
			want = agent.Cancelled
		}
		waitModelRun(t, s, run, want)
		check(t, s.Release())
		if _, ok := s.project.Runtime().Class("Temporary"); ok {
			t.Fatal("terminal run retained its class")
		}
		if _, ok := s.project.Root(applicationRootPrefix + "Temporary"); ok {
			t.Fatal("terminal run retained its root")
		}
		if _, ok := s.project.Revision("query", "dynamic-Temporary", 1); ok {
			t.Fatal("terminal run retained its revision")
		}
	}
}

// TestMarkdownParent verifies that an existing bundled class can gain the
// abstract parent while keeping its immutable historical revision runnable.
//
// Verifies: J-13@1/AC-04.
func TestMarkdownParent(t *testing.T) {
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	filename := filepath.Join(t.TempDir(), "markdown.db")
	check(t, s.Open(filename, true))
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "MarkdownReader", Superclass: "Object", Workspace: "MarkdownReader new asString",
		Methods: []smalltalk.Method{{Protocol: "reading", Selector: "asString", Source: "asString ^ 'legacy'"}},
	}
	text, err := smalltalk.Encode(definition)
	check(t, err)
	legacy := project.Revision{Kind: "query", Identifier: "markdown-reader", Version: 1, Text: text}
	check(t, s.Stage(legacy))
	_, err = smalltalk.Activate(s.project.Runtime(), sourceRevision(legacy))
	check(t, err)
	_, err = s.StageMarkdownExample()
	check(t, err)
	updated, ok := s.project.Revision("query", "markdown-reader", 2)
	if !ok {
		t.Fatal("missing updated reader")
	}
	_, err = smalltalk.Activate(s.project.Runtime(), sourceRevision(updated))
	check(t, err)
	_, err = smalltalk.Activate(s.project.Runtime(), sourceRevision(legacy))
	check(t, err)
	reader, ok := s.project.Runtime().Class("MarkdownReader")
	if !ok || reader.Superclass().Name() != "Markdown" {
		t.Fatal("legacy reader did not retain the upgraded hierarchy")
	}
	parent, _ := s.project.Runtime().Class("Markdown")
	if _, err := s.project.Runtime().New(parent); err == nil {
		t.Fatal("abstract Markdown was instantiated")
	}
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(filename, false))
}
