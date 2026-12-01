package workspace

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// check fails immediately on an unexpected error.
//
// Implements: J-05@1.
func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestLifecycle verifies durable immutable revisions, explicit discard, failures,
// and shutdown without an implicit save.
//
// Verifies: J-05@1/AC-02, J-05@1/AC-04.
func TestLifecycle(t *testing.T) {
	s := New(nil)
	t.Cleanup(func() { s.Shutdown() })
	path := filepath.Join(t.TempDir(), "project.db")
	if !errors.Is(s.Save(), ErrNoProject) {
		t.Fatal("missing project accepted")
	}
	if s.Open(path, false) == nil {
		t.Fatal("missing file opened")
	}
	check(t, s.Open(path, true))
	initial := s.Snapshot()
	if s.Open(path, true) != ErrOpen || s.Snapshot() != initial {
		t.Fatal("open project replaced")
	}
	revision := project.Revision{Kind: "query", Identifier: "example", Version: 1, Text: "original"}
	check(t, s.Stage(revision))
	if !s.Snapshot().Dirty || s.Close(false) != ErrDirty {
		t.Fatal("dirty close accepted")
	}
	changed := revision
	changed.Text = "conflict"
	if !errors.Is(s.Stage(changed), project.ErrConflict) {
		t.Fatal("immutable revision replaced")
	}
	check(t, s.Save())
	check(t, s.Stage(revision))
	if s.Snapshot().Dirty {
		t.Fatal("idempotent restage marked dirty")
	}
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	got, ok, err := s.Revision("query", "example", 1)
	check(t, err)
	if !ok || got != revision {
		t.Fatal("saved revision lost")
	}
	changed.Version = 2
	check(t, s.Stage(changed))
	check(t, s.Close(true))
	check(t, s.Open(path, false))
	_, ok, err = s.Revision("query", "example", 2)
	check(t, err)
	if ok {
		t.Fatal("discarded revision persisted")
	}
	check(t, s.Stage(changed))
	check(t, s.Shutdown())
	check(t, s.Shutdown())
	if s.Open(path, false) != ErrClosed || s.Save() != ErrClosed || s.Release() != ErrClosed {
		t.Fatal("closed service accepted operation")
	}
	replacement := New(nil)
	defer replacement.Shutdown()
	check(t, replacement.Open(path, false))
	_, ok, err = replacement.Revision("query", "example", 2)
	check(t, err)
	if ok {
		t.Fatal("shutdown implicitly saved")
	}
}

// TestBorrowing verifies busy responses even after terminal work, safe snapshots,
// explicit release, and cleanup of a runner before project closure.
//
// Verifies: J-05@1/AC-07, J-05@1/AC-09.
func TestBorrowing(t *testing.T) {
	s := New(nil)
	t.Cleanup(func() { s.Shutdown() })
	path := filepath.Join(t.TempDir(), "project.db")
	check(t, s.Open(path, true))
	for _, kind := range []string{"agent", "query"} {
		check(t, s.Stage(project.Revision{Kind: kind, Identifier: "example", Version: 1}))
	}
	check(t, s.Save())
	reference := agent.Reference{Identifier: "example", Version: 1}
	task := func(ctx context.Context, in agent.Invocation) (*object.Object, error) {
		return in.Project.Runtime().String("result"), nil
	}
	verify := func(ctx context.Context, in agent.Invocation, result *object.Object) (agent.Verdict, error) {
		return agent.Verdict{Passed: true}, nil
	}
	run, err := s.Start(context.Background(), reference, reference, task, verify)
	check(t, err)
	record, err := run.Wait(context.Background())
	check(t, err)
	if record.State != agent.Succeeded {
		t.Fatal(record)
	}
	if !s.Snapshot().Borrowed {
		t.Fatal("terminal work returned ownership prematurely")
	}
	for _, operation := range []func() error{
		s.Save, func() error { return s.Close(true) }, func() error { return s.Open(path, false) },
		func() error { return s.Stage(project.Revision{}) },
		func() error { _, _, err := s.Revision("query", "example", 1); return err },
	} {
		if operation() != ErrBusy {
			t.Fatal("borrowed project accessed")
		}
	}
	check(t, s.Release())
	if s.Snapshot().Borrowed || !s.Snapshot().Dirty {
		t.Fatal("release state incorrect")
	}
	check(t, s.Save())
	entered := make(chan struct{})
	exited := make(chan struct{})
	task = func(ctx context.Context, in agent.Invocation) (*object.Object, error) {
		close(entered)
		<-ctx.Done()
		defer close(exited)
		return nil, context.Cause(ctx)
	}
	run, err = s.Start(context.Background(), reference, reference, task, verify)
	check(t, err)
	<-entered
	check(t, s.Shutdown())
	select {
	case <-exited:
	default:
		t.Fatal("shutdown returned before callback")
	}
	if run.Snapshot().State != agent.Cancelled {
		t.Fatal("shutdown did not cancel")
	}
	replacement := New(nil)
	defer replacement.Shutdown()
	check(t, replacement.Open(path, false))
}

// TestSourceAcceptanceAndRestore verifies source execution, owned verification, explicit acceptance, and durable reopen.
//
// Verifies: J-06@1/AC-03, J-06@1/AC-04, J-06@1/AC-05, J-06@1/AC-07, J-06@1/AC-08, J-06@1/AC-10.
func TestSourceAcceptanceAndRestore(t *testing.T) {
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	path := filepath.Join(t.TempDir(), "source.db")
	check(t, s.Open(path, true))
	query, localAgent, err := ExampleDefinition()
	check(t, err)
	check(t, s.Stage(query))
	check(t, s.Stage(localAgent))
	check(t, s.Save())
	run, err := s.StartSource(agent.Reference{Identifier: localAgent.Identifier, Version: localAgent.Version}, agent.Reference{Identifier: query.Identifier, Version: query.Version})
	check(t, err)
	record, err := run.Wait(context.Background())
	check(t, err)
	if record.State != agent.Succeeded {
		t.Fatalf("state=%s err=%v", record.State, record.Err)
	}
	if s.ExecutionPreview() == nil {
		t.Fatal("missing bounded preview")
	}
	if _, _, err := s.Revision("query", query.Identifier, query.Version); err != ErrBusy {
		t.Fatalf("borrowed revision read: %v", err)
	}
	check(t, s.Release())
	if err := s.AcceptResult("reviewResult", false, record.ID); err != nil {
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
	preview, err := s.InspectRoot("reviewResult")
	check(t, err)
	if preview.Class != "Dictionary" || len(preview.Children) != 2 {
		t.Fatalf("preview=%+v", preview)
	}
	root, ok, err := s.Revision("query", query.Identifier, query.Version)
	check(t, err)
	if !ok {
		t.Fatal("source revision missing after reopen")
	}
	definition, ok, err := smalltalk.Decode(root.Text)
	if err != nil || !ok {
		t.Fatalf("source definition missing after reopen: %v", err)
	}
	reopened, err := smalltalk.Execute(context.Background(), s.project.Runtime(), definition.Workspace, query.Identifier+"@1")
	if err != nil {
		t.Fatalf("restored source method did not execute: %v", err)
	}
	preview, err = s.project.Runtime().Preview(reopened, 200, 8, 4096)
	check(t, err)
	if len(preview.Children) != 2 {
		t.Fatalf("reopened method result=%+v", preview)
	}
}

// TestSourceProcessRestore verifies persistent source descriptors and inherited block dispatch in a fresh Go process.
//
// Verifies: J-06@1/AC-07, J-06@1/AC-08, J-07@1/AC-02, J-07@1/AC-06.
func TestSourceProcessRestore(t *testing.T) {
	path := os.Getenv("SMALLTALK_SOURCE_RESTORE_PATH")
	if path != "" {
		s := NewWithSourceExecution(nil)
		if err := s.Open(path, false); err != nil {
			t.Fatal(err)
		}
		defer s.Shutdown()
		revision, ok, err := s.Revision("query", "review-notes", 1)
		check(t, err)
		if !ok {
			t.Fatal("query revision missing")
		}
		definition, ok, err := smalltalk.Decode(revision.Text)
		if err != nil || !ok {
			t.Fatalf("definition: %v", err)
		}
		result, err := smalltalk.Execute(context.Background(), s.project.Runtime(), definition.Workspace, "review-notes@1")
		if err != nil {
			t.Fatalf("restored method execution: %v", err)
		}
		value, err := s.project.Runtime().Send(result, "at:", s.project.Runtime().String("firstFinding"))
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := value.Text(); text != "Check the backup procedure" {
			t.Fatalf("firstFinding=%q", text)
		}
		rt := s.project.Runtime()
		child, err := smalltalk.Execute(context.Background(), rt, "RestoreChild new", "restore-child")
		check(t, err)
		if _, err := rt.Send(child, "store:", rt.String("private")); err != nil {
			t.Fatal(err)
		}
		inherited, err := rt.Send(child, "secret")
		check(t, err)
		if text, ok := inherited.Text(); !ok || text != "private" {
			t.Fatalf("inherited private-slot dispatch: got %q", text)
		}
		return
	}
	path = filepath.Join(t.TempDir(), "fresh-process.db")
	s := NewWithSourceExecution(nil)
	if err := s.Open(path, true); err != nil {
		t.Fatal(err)
	}
	query, localAgent, err := ExampleDefinition()
	check(t, err)
	check(t, s.Stage(query))
	check(t, s.Stage(localAgent))
	check(t, s.Save())
	run, err := s.StartSource(agent.Reference{Identifier: localAgent.Identifier, Version: 1}, agent.Reference{Identifier: query.Identifier, Version: 1})
	check(t, err)
	record, err := run.Wait(context.Background())
	check(t, err)
	check(t, s.Release())
	check(t, s.AcceptResult("reviewResult", false, record.ID))
	check(t, s.Save())
	for _, definition := range []smalltalk.Definition{
		{Schema: smalltalk.Schema, Class: "RestoreParent", Superclass: "Object", Slots: []string{"secret"},
			Methods: []smalltalk.Method{
				{Protocol: "accessing", Selector: "store:", Source: "store: value\n    [secret := value] value. ^ self"},
				{Protocol: "accessing", Selector: "secret", Source: "secret\n    ^ [secret] value"},
			}},
		{Schema: smalltalk.Schema, Class: "RestoreChild", Superclass: "RestoreParent"},
	} {
		text, err := smalltalk.Encode(definition)
		check(t, err)
		revision := project.Revision{Kind: "query", Identifier: definition.Class, Version: 1, Text: text}
		check(t, s.Stage(revision))
		_, err = smalltalk.Activate(s.project.Runtime(), sourceRevision(revision))
		check(t, err)
	}
	check(t, s.Save())
	check(t, s.Shutdown())
	command := exec.Command(os.Args[0], "-test.run=^TestSourceProcessRestore$")
	command.Env = append(os.Environ(), "SMALLTALK_SOURCE_RESTORE_PATH="+path)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("fresh process failed: %v\n%s", err, output)
	}
}

// TestCorruptSourceDescriptor verifies that refusing a damaged binding leaves the file untouched.
//
// Verifies: J-06@1/AC-08.
func TestCorruptSourceDescriptor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "damaged-source.db")
	s := NewWithSourceExecution(nil)
	check(t, s.Open(path, true))
	query, _, err := ExampleDefinition()
	check(t, err)
	check(t, s.Stage(query))
	_, err = smalltalk.Activate(s.project.Runtime(), sourceRevision(query))
	check(t, err)
	check(t, s.Save())
	check(t, s.Shutdown())

	db, err := bolt.Open(path, 0600, nil)
	check(t, err)
	updateErr := db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("project"))
		var snapshot object.Snapshot
		if err := gob.NewDecoder(bytes.NewReader(bucket.Get([]byte("snapshot")))).Decode(&snapshot); err != nil {
			return err
		}
		for _, class := range snapshot.Classes {
			if class.Name != "ReviewNotes" {
				continue
			}
			class.Methods[0].Binding.Version++
			var damaged bytes.Buffer
			if err := gob.NewEncoder(&damaged).Encode(snapshot); err != nil {
				return err
			}
			return bucket.Put([]byte("snapshot"), damaged.Bytes())
		}
		return errors.New("source class missing from snapshot")
	})
	check(t, db.Close())
	check(t, updateErr)
	before, err := os.ReadFile(path)
	check(t, err)
	s = NewWithSourceExecution(nil)
	defer s.Shutdown()
	if err := s.Open(path, false); !errors.Is(err, project.ErrData) || !strings.Contains(err.Error(), "binding") {
		t.Fatalf("Open = %v, want invalid source binding", err)
	}
	after, err := os.ReadFile(path)
	check(t, err)
	if !bytes.Equal(before, after) || s.Snapshot().ID != "" {
		t.Fatal("failed Open changed the database or published a project")
	}
}

// TestFailedAdmission verifies ownership returns after synchronous request failure.
//
// Verifies: J-05@1/AC-07.
func TestFailedAdmission(t *testing.T) {
	s := New(nil)
	defer s.Shutdown()
	check(t, s.Open(filepath.Join(t.TempDir(), "project.db"), true))
	if _, err := s.Start(context.Background(), agent.Reference{}, agent.Reference{}, nil, nil); err == nil {
		t.Fatal("invalid request accepted")
	}
	if s.Snapshot().Borrowed {
		t.Fatal("failed admission leaked ownership")
	}
	check(t, s.Save())
}
