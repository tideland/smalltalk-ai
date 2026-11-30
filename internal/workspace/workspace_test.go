package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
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
