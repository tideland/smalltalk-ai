package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestFileSystemWorkflow verifies confined reads, verified writes, replacement
// approval, failed runs, and durable project configuration.
//
// Verifies: J-11@3/AC-13, J-11@3/AC-14, J-11@3/AC-15.
func TestFileSystemWorkflow(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "project.db")
	data := filepath.Join(base, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	if err := s.Open(path, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDataDirectory(base); err == nil {
		t.Fatal("configured a directory containing the project database")
	}
	if err := s.SetDataDirectory(data); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(false); err != nil {
		t.Fatal(err)
	}
	if err := s.Open(path, false); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().DataDirectory != data {
		t.Fatal("data directory did not survive reopen")
	}
	execution, ref := project.Revision{Kind: "agent", Identifier: "local", Version: 1, Text: localStrategy}, agent.Reference{Identifier: "local", Version: 1}
	if err := s.Stage(execution); err != nil {
		t.Fatal(err)
	}
	version := 0
	run := func(source string, expected agent.State) {
		t.Helper()
		version++
		text, err := smalltalk.Encode(smalltalk.Definition{Schema: smalltalk.Schema, Class: "FileExample", Superclass: "Object", Workspace: source})
		if err != nil {
			t.Fatal(err)
		}
		revision := project.Revision{Kind: "query", Identifier: "files", Version: version, Text: text}
		if err := s.Stage(revision); err != nil {
			t.Fatal(err)
		}
		instance, err := s.StartSource(ref, agent.Reference{Identifier: "files", Version: version})
		if err != nil {
			t.Fatal(err)
		}
		waitModelRun(t, s, instance, expected)
		if err := s.Release(); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(data, "notes.txt")
	run("FileSystem writeText: 'notes.txt' contents: 'Grüße'", agent.Succeeded)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("unapproved file exists: %v", err)
	}
	write := s.PendingFileWrite()
	if write == nil || write.Replace || write.Path != "notes.txt" {
		t.Fatalf("proposal: %+v", write)
	}
	if err := s.ApplyFileWrite(write.ID, false); err != nil {
		t.Fatal(err)
	}
	run("FileSystem readText: 'notes.txt'", agent.Succeeded)
	if preview := s.ExecutionPreview(); preview == nil || preview.Value != "Grüße" {
		t.Fatalf("read: %+v", preview)
	}
	run("FileSystem writeText: 'notes.txt' contents: 'updated'", agent.Succeeded)
	write = s.PendingFileWrite()
	if write == nil || !write.Replace {
		t.Fatalf("replacement: %+v", write)
	}
	if err := s.ApplyFileWrite(write.ID, false); err == nil {
		t.Fatal("replacement applied without approval")
	}
	if err := s.ApplyFileWrite(write.ID, true); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(file); err != nil || string(text) != "updated" {
		t.Fatalf("replacement: %q, %v", text, err)
	}
	run("FileSystem writeText: 'notes.txt' contents: 'stale'", agent.Succeeded)
	write = s.PendingFileWrite()
	if write == nil {
		t.Fatal("missing proposal")
	}
	if err := os.WriteFile(file, []byte("external edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyFileWrite(write.ID, true); err == nil {
		t.Fatal("overwrote a changed destination")
	}
	run("FileSystem readText: '../project.db'", agent.Failed)
	if err := os.Symlink("../project.db", filepath.Join(data, "outside")); err == nil {
		run("FileSystem readText: 'outside'", agent.Failed)
		run("FileSystem writeText: 'outside' contents: 'bad'", agent.Failed)
	}
	run("FileSystem writeText: 'lost.txt' contents: 'discard'. 1 / 0", agent.Failed)
	if s.PendingFileWrite() != nil {
		t.Fatal("failed run published a write")
	}
}
