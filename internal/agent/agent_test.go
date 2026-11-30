package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// fixture owns a project and a stable request prepared before ownership transfer.
//
// Implements: J-04@1.
type fixture struct {
	project *project.Project
	request Request
}

// check fails immediately on an unexpected setup or verification error.
//
// Implements: J-04@1.
func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// newFixture prepares overlapping class/revision names with project-specific text.
//
// Implements: J-04@1.
func newFixture(t *testing.T, text string) fixture {
	t.Helper()
	p, err := project.Create(filepath.Join(t.TempDir(), "project.db"), nil)
	check(t, err)
	t.Cleanup(func() { check(t, p.Close()) })
	rt := p.Runtime()
	base, _ := rt.Class("Object")
	c, err := rt.NewClass("Query", base)
	check(t, err)
	input, err := rt.New(c)
	check(t, err)
	check(t, p.SetRoot("input", input))
	check(t, p.PutRevision(project.Revision{Kind: "agent", Identifier: "A", Version: 1, Text: text}))
	check(t, p.PutRevision(project.Revision{Kind: "query", Identifier: "Q", Version: 1, Text: text}))
	return fixture{p, Request{Project: p, Agent: Reference{"A", 1}, Query: Reference{"Q", 1}, Inputs: []*object.Object{input}, Task: echo, Verify: accept}}
}

// echo returns the first input without allocating or changing borrowed state.
//
// Implements: J-04@1.
func echo(ctx context.Context, in Invocation) (*object.Object, error) { return in.Inputs[0], nil }

// accept supplies the explicit successful verdict required by fixture requests.
//
// Implements: J-04@1.
func accept(ctx context.Context, in Invocation, result *object.Object) (Verdict, error) {
	return Verdict{Passed: true, Findings: []string{"checked"}}, nil
}

// newRunner transfers fixture ownership and registers joined cleanup before close.
//
// Implements: J-04@1.
func newRunner(t *testing.T, workers, queue int, fixtures ...fixture) *Runner {
	t.Helper()
	projects := make([]*project.Project, len(fixtures))
	for i, f := range fixtures {
		projects[i] = f.project
	}
	r, err := New(Config{workers, queue}, projects...)
	check(t, err)
	t.Cleanup(r.Shutdown)
	return r
}

// submit requires successful admission of one request.
//
// Implements: J-04@1.
func submit(t *testing.T, r *Runner, ctx context.Context, request Request) *Run {
	t.Helper()
	run, err := r.Submit(ctx, request)
	check(t, err)
	return run
}

// wait requires completion within a watchdog and checks the actual terminal cause.
//
// Implements: J-04@1.
func wait(t *testing.T, run *Run, state State, cause error) Record {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	record, err := run.Wait(ctx)
	if record.State != state || (cause == nil && err != nil) || (cause != nil && !errors.Is(err, cause)) {
		t.Fatalf("run %d: state=%s error=%v; want %s / %v", record.ID, record.State, err, state, cause)
	}
	if record.FinishedAt.IsZero() || record.FinishedAt.Before(record.SubmittedAt) {
		t.Fatal("invalid completion timing")
	}
	return record
}

// TestAdmission checks synchronous errors, exclusive handle/runtime borrowing,
// atomic failed construction, and ownership release after repeated shutdown.
//
// Verifies: J-04@1/AC-01, J-04@1/AC-02, J-04@1/AC-03, J-04@1/AC-05, J-04@1/AC-07, J-04@1/AC-08.
func TestAdmission(t *testing.T) {
	f := newFixture(t, "one")
	for _, cfg := range []Config{{0, 1}, {1, 0}, {-1, 1}, {1, -1}} {
		if r, err := New(cfg, f.project); r != nil || !errors.Is(err, ErrRequest) {
			t.Fatal("accepted invalid config", cfg, err)
		}
	}
	if _, err := New(Config{1, 1}); !errors.Is(err, ErrRequest) {
		t.Fatal(err)
	}
	if _, err := New(Config{1, 1}, nil); !errors.Is(err, ErrRequest) {
		t.Fatal(err)
	}
	if _, err := New(Config{1, 1}, &project.Project{}); !errors.Is(err, ErrRequest) {
		t.Fatal(err)
	}
	if _, err := New(Config{1, 1}, f.project, f.project); !errors.Is(err, ErrBorrowed) {
		t.Fatal(err)
	}
	r := newRunner(t, 1, 1, f)
	if _, err := New(Config{1, 1}, f.project); !errors.Is(err, ErrBorrowed) {
		t.Fatal(err)
	}
	copyProject := *f.project
	if _, err := New(Config{1, 1}, &copyProject); !errors.Is(err, ErrBorrowed) {
		t.Fatal("runtime alias accepted", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name  string
		ctx   context.Context
		alter func(*Request)
		cause error
	}{
		{"nil context", nil, func(*Request) {}, ErrRequest},
		{"nil task", context.Background(), func(q *Request) { q.Task = nil }, ErrRequest},
		{"nil verifier", context.Background(), func(q *Request) { q.Verify = nil }, ErrRequest},
		{"empty agent", context.Background(), func(q *Request) { q.Agent.Identifier = "" }, ErrRequest},
		{"spaced query", context.Background(), func(q *Request) { q.Query.Identifier = " Q" }, ErrRequest},
		{"zero revision", context.Background(), func(q *Request) { q.Query.Version = 0 }, ErrRequest},
		{"foreign project", context.Background(), func(q *Request) { q.Project = &project.Project{} }, ErrRequest},
		{"cancelled", cancelled, func(*Request) {}, context.Canceled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := f.request
			tc.alter(&q)
			if run, err := r.Submit(tc.ctx, q); run != nil || !errors.Is(err, tc.cause) {
				t.Fatalf("run=%v error=%v", run, err)
			}
		})
	}
	r.Shutdown()
	r.Shutdown()
	if _, err := r.Submit(context.Background(), f.request); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if !f.project.IsOpen() {
		t.Fatal("shutdown closed borrowed project")
	}
	next, err := New(Config{1, 1}, f.project)
	check(t, err)
	next.Shutdown()
	check(t, f.project.Close())
	if _, err := New(Config{1, 1}, f.project); !errors.Is(err, ErrRequest) {
		t.Fatal("closed project accepted", err)
	}
}

// TestValidationAndFailures checks pre-callback project validation, distinct task,
// result, verifier, rejection, and panic failures, and preserved findings/causes.
//
// Verifies: J-04@1/AC-01, J-04@1/AC-04, J-04@1/AC-06, J-04@1/AC-08.
func TestValidationAndFailures(t *testing.T) {
	f := newFixture(t, "one")
	foreign := object.NewRuntime().String("foreign")
	cause := errors.New("adapter evidence")
	cases := []struct {
		name                   string
		alter                  func(*Request)
		category, errorCause   error
		taskCalls, verifyCalls int
	}{
		{"missing agent", func(q *Request) { q.Agent.Version = 2 }, ErrRevision, nil, 0, 0},
		{"missing query", func(q *Request) { q.Query.Version = 2 }, ErrRevision, nil, 0, 0},
		{"foreign input", func(q *Request) { q.Inputs = []*object.Object{foreign} }, ErrInput, object.ErrObject, 0, 0},
		{"nil input", func(q *Request) { q.Inputs = []*object.Object{nil} }, ErrInput, object.ErrObject, 0, 0},
		{"task error", func(q *Request) {
			q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) { return in.Inputs[0], cause }
		}, ErrAgent, cause, 1, 0},
		{"nil result", func(q *Request) {
			q.Task = func(context.Context, Invocation) (*object.Object, error) { return nil, nil }
		}, ErrResult, object.ErrObject, 1, 0},
		{"foreign result", func(q *Request) {
			q.Task = func(context.Context, Invocation) (*object.Object, error) { return foreign, nil }
		}, ErrResult, object.ErrObject, 1, 0},
		{"verifier error", func(q *Request) {
			q.Verify = func(context.Context, Invocation, *object.Object) (Verdict, error) {
				return Verdict{Passed: true, Findings: []string{"evidence"}}, cause
			}
		}, ErrVerifier, cause, 1, 1},
		{"rejection", func(q *Request) {
			q.Verify = func(context.Context, Invocation, *object.Object) (Verdict, error) {
				return Verdict{Findings: []string{"evidence"}}, nil
			}
		}, ErrRejected, nil, 1, 1},
		{"task panic", func(q *Request) { q.Task = func(context.Context, Invocation) (*object.Object, error) { panic(cause) } }, ErrAgent, ErrPanic, 1, 0},
		{"verifier panic", func(q *Request) {
			q.Verify = func(context.Context, Invocation, *object.Object) (Verdict, error) { panic("panic evidence") }
		}, ErrVerifier, ErrPanic, 1, 1},
	}
	r := newRunner(t, 1, 1, f)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := f.request
			tc.alter(&q)
			var taskCalls, verifyCalls atomic.Int32
			task, verify := q.Task, q.Verify
			q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
				taskCalls.Add(1)
				return task(ctx, in)
			}
			q.Verify = func(ctx context.Context, in Invocation, result *object.Object) (Verdict, error) {
				verifyCalls.Add(1)
				return verify(ctx, in, result)
			}
			record := wait(t, submit(t, r, context.Background(), q), Failed, tc.category)
			if tc.errorCause != nil && !errors.Is(record.Err, tc.errorCause) {
				t.Fatal("lost cause", record.Err)
			}
			if int(taskCalls.Load()) != tc.taskCalls || int(verifyCalls.Load()) != tc.verifyCalls {
				t.Fatal("unexpected callback invocation")
			}
			if tc.name == "rejection" || tc.name == "verifier error" {
				if !record.VerificationCompleted || !reflect.DeepEqual(record.Verdict.Findings, []string{"evidence"}) {
					t.Fatal(record)
				}
			}
			if tc.name == "task error" && record.Result == 0 {
				t.Fatal("lost available result identity")
			}
		})
	}
	wait(t, submit(t, r, context.Background(), f.request), Succeeded, nil)
}

// TestScheduling checks active/queue bounds, queued cancellation and immediate
// capacity recovery, independent-project progress, and serialized project work.
//
// Verifies: J-04@1/AC-02, J-04@1/AC-03, J-04@1/AC-05, J-04@1/AC-07, J-04@1/AC-08.
func TestScheduling(t *testing.T) {
	a, b, c := newFixture(t, "a"), newFixture(t, "b"), newFixture(t, "c")
	r := newRunner(t, 2, 2, a, b, c)
	startedA, releaseA := make(chan struct{}), make(chan struct{})
	startedB, releaseB := make(chan struct{}), make(chan struct{})
	var active, maxActive atomic.Int32
	block := func(started, release chan struct{}) Task {
		return func(ctx context.Context, in Invocation) (*object.Object, error) {
			n := active.Add(1)
			for old := maxActive.Load(); n > old && !maxActive.CompareAndSwap(old, n); old = maxActive.Load() {
			}
			defer active.Add(-1)
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
			}
			return in.Inputs[0], nil
		}
	}
	qa := a.request
	qa.Task = block(startedA, releaseA)
	first := submit(t, r, context.Background(), qa)
	<-startedA
	var forbidden atomic.Bool
	queuedRequest := a.request
	queuedRequest.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
		forbidden.Store(true)
		return echo(ctx, in)
	}
	queued := submit(t, r, context.Background(), queuedRequest)
	qb := b.request
	qb.Task = block(startedB, releaseB)
	parallel := submit(t, r, context.Background(), qb)
	<-startedB
	pending := submit(t, r, context.Background(), c.request)
	if _, err := r.Submit(context.Background(), c.request); !errors.Is(err, ErrFull) {
		t.Fatal("queue limit missing", err)
	}
	queued.Cancel(nil)
	queued.Cancel(nil)
	if record := wait(t, queued, Cancelled, context.Canceled); !record.StartedAt.IsZero() {
		t.Fatal("queued run started")
	}
	replacement := submit(t, r, context.Background(), a.request)
	if replacement.Snapshot().State != Queued || forbidden.Load() {
		t.Fatal("project overlapped")
	}
	close(releaseA)
	wait(t, first, Succeeded, nil)
	wait(t, pending, Succeeded, nil)
	wait(t, replacement, Succeeded, nil)
	close(releaseB)
	wait(t, parallel, Succeeded, nil)
	if maxActive.Load() != 2 {
		t.Fatal("independent project concurrency missing")
	}
	ids := map[uint64]bool{}
	for _, run := range []*Run{first, parallel, queued, pending, replacement} {
		id := run.Snapshot().ID
		if id == 0 || ids[id] {
			t.Fatal("invalid run identity")
		}
		ids[id] = true
	}
	r.Shutdown()
	if len(r.queue) != 0 || len(r.active) != 0 {
		t.Fatal("scheduler retained pending work")
	}
}

// TestCancellationJoins checks task/verifier cancellation, joined ownership,
// waiter independence, custom causes, findings, and stable late cancellation.
//
// Verifies: J-04@1/AC-03, J-04@1/AC-04, J-04@1/AC-05, J-04@1/AC-07, J-04@1/AC-08.
func TestCancellationJoins(t *testing.T) {
	for _, phase := range []string{"task", "verifier"} {
		t.Run(phase, func(t *testing.T) {
			f := newFixture(t, "one")
			synctest.Test(t, func(t *testing.T) {
				r, err := New(Config{2, 2}, f.project)
				check(t, err)
				defer r.Shutdown()
				started, observed, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
				cause := errors.New("stop requested")
				q := f.request
				if phase == "task" {
					q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
						close(started)
						<-ctx.Done()
						close(observed)
						<-release
						return in.Inputs[0], cause
					}
				} else {
					q.Verify = func(ctx context.Context, in Invocation, o *object.Object) (Verdict, error) {
						close(started)
						<-ctx.Done()
						close(observed)
						<-release
						return Verdict{Findings: []string{"interrupted"}}, cause
					}
				}
				run := submit(t, r, context.Background(), q)
				<-started
				waitCtx, cancelWait := context.WithCancel(context.Background())
				cancelWait()
				if _, err := run.Wait(waitCtx); !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
				if run.ctx.Err() != nil {
					t.Fatal("waiter cancelled run")
				}
				run.Cancel(cause)
				run.Cancel(errors.New("later cause"))
				<-observed
				next := submit(t, r, context.Background(), f.request)
				synctest.Wait()
				select {
				case <-run.done:
					t.Fatal("published before callback joined")
				default:
				}
				if next.Snapshot().State != Queued {
					t.Fatal("released runtime too early")
				}
				close(release)
				record := wait(t, run, Cancelled, context.Canceled)
				if !errors.Is(record.Err, cause) {
					t.Fatal("lost custom cause")
				}
				if phase == "verifier" && (!record.VerificationCompleted || len(record.Verdict.Findings) != 1) {
					t.Fatal("lost cancelled findings")
				}
				wait(t, next, Succeeded, nil)
				run.Cancel(nil)
				if !reflect.DeepEqual(record, run.Snapshot()) {
					t.Fatal("late cancellation changed terminal record")
				}
			})
		})
	}
}

// TestContextCancellation checks parent cancellation while queued and real
// context deadlines during both adapter phases using deterministic virtual time.
//
// Verifies: J-04@1/AC-02, J-04@1/AC-03, J-04@1/AC-07, J-04@1/AC-08.
func TestContextCancellation(t *testing.T) {
	f := newFixture(t, "one")
	for _, phase := range []string{"queued", "task", "verifier"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r, err := New(Config{1, 1}, f.project)
				check(t, err)
				defer r.Shutdown()
				q := f.request
				if phase == "queued" {
					started, release := make(chan struct{}), make(chan struct{})
					q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
						close(started)
						<-release
						return echo(ctx, in)
					}
					active := submit(t, r, context.Background(), q)
					<-started
					ctx, cancel := context.WithCancelCause(context.Background())
					pending := submit(t, r, ctx, f.request)
					cause := errors.New("parent stop")
					cancel(cause)
					record := wait(t, pending, Cancelled, cause)
					if !record.StartedAt.IsZero() || !errors.Is(record.Err, context.Canceled) {
						t.Fatal(record)
					}
					close(release)
					wait(t, active, Succeeded, nil)
					return
				}
				started := make(chan struct{})
				if phase == "task" {
					q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
						close(started)
						<-ctx.Done()
						return nil, ctx.Err()
					}
				} else {
					q.Verify = func(ctx context.Context, in Invocation, o *object.Object) (Verdict, error) {
						close(started)
						<-ctx.Done()
						return Verdict{}, ctx.Err()
					}
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				run := submit(t, r, ctx, q)
				<-started
				<-ctx.Done()
				wait(t, run, Cancelled, context.DeadlineExceeded)
			})
		})
	}
}

// TestShutdown checks cancellation and joining of queued/active work, concurrent
// repeated shutdown, closed admission, and caller-owned project lifetime.
//
// Verifies: J-04@1/AC-02, J-04@1/AC-03, J-04@1/AC-07, J-04@1/AC-08.
func TestShutdown(t *testing.T) {
	f := newFixture(t, "one")
	synctest.Test(t, func(t *testing.T) {
		r, err := New(Config{1, 1}, f.project)
		check(t, err)
		started, observed, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
		q := f.request
		q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
			close(started)
			<-ctx.Done()
			close(observed)
			<-release
			return nil, ctx.Err()
		}
		active := submit(t, r, context.Background(), q)
		<-started
		pending := submit(t, r, context.Background(), f.request)
		finished := make(chan struct{})
		var shutdowns sync.WaitGroup
		shutdowns.Add(2)
		for i := 0; i < 2; i++ {
			go func() { defer shutdowns.Done(); r.Shutdown() }()
		}
		go func() { shutdowns.Wait(); close(finished) }()
		<-observed
		synctest.Wait()
		select {
		case <-finished:
			t.Fatal("shutdown did not join callback")
		default:
		}
		if _, err := r.Submit(context.Background(), f.request); !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
		wait(t, pending, Cancelled, ErrShutdown)
		close(release)
		<-finished
		wait(t, active, Cancelled, ErrShutdown)
		if !f.project.IsOpen() {
			t.Fatal("project closed")
		}
	})
	check(t, f.project.PutRevision(project.Revision{Kind: "query", Identifier: "Q", Version: 2, Text: "after shutdown"}))
}

// TestWaiterCleanup checks cancellation of blocked waiters without stopping work,
// and completion notifications that release every remaining waiter and worker.
//
// Verifies: J-04@1/AC-03, J-04@1/AC-07, J-04@1/AC-08.
func TestWaiterCleanup(t *testing.T) {
	f := newFixture(t, "waiters")
	synctest.Test(t, func(t *testing.T) {
		r, err := New(Config{1, 1}, f.project)
		check(t, err)
		defer r.Shutdown()
		started, release := make(chan struct{}), make(chan struct{})
		q := f.request
		q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
			close(started)
			<-release
			return echo(ctx, in)
		}
		run := submit(t, r, context.Background(), q)
		<-started
		ctx, cancel := context.WithCancel(context.Background())
		cancelledWaiters := make(chan error, 8)
		completedWaiters := make(chan Record, 8)
		for i := 0; i < 8; i++ {
			go func() { _, err := run.Wait(ctx); cancelledWaiters <- err }()
			go func() { record, _ := run.Wait(context.Background()); completedWaiters <- record }()
		}
		synctest.Wait()
		cancel()
		for i := 0; i < 8; i++ {
			if err := <-cancelledWaiters; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		}
		if record := run.Snapshot(); record.State != Running {
			t.Fatal("waiter cancelled active work")
		}
		close(release)
		for i := 0; i < 8; i++ {
			if record := <-completedWaiters; record.State != Succeeded {
				t.Fatal(record)
			}
		}
		r.Shutdown()
		synctest.Wait()
	})
}

// TestProvenanceAndObservation checks fixed revisions/inputs, safe snapshots during
// concurrent reads, verifier ownership, isolated overlapping names/IDs, and copies.
//
// Verifies: J-04@1/AC-04, J-04@1/AC-05, J-04@1/AC-06, J-04@1/AC-08.
func TestProvenanceAndObservation(t *testing.T) {
	a, b := newFixture(t, "a"), newFixture(t, "b")
	wantID := a.request.Inputs[0].ID()
	wantScope := a.project.ID()
	r := newRunner(t, 2, 4, a, b)
	started, release := make(chan struct{}), make(chan struct{})
	q := a.request
	q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
		if in.Agent.Text != "a" || in.Query.Text != "a" || in.Inputs[0].ID() != wantID {
			return nil, errors.New("wrong resolved inputs")
		}
		checkErr := in.Project.PutRevision(project.Revision{Kind: "query", Identifier: "Q", Version: 2, Text: "new query"})
		if checkErr != nil {
			return nil, checkErr
		}
		result := in.Inputs[0]
		in.Inputs[0] = nil
		in.Query.Text = "changed copy"
		close(started)
		<-release
		return result, nil
	}
	q.Verify = func(ctx context.Context, in Invocation, result *object.Object) (Verdict, error) {
		return Verdict{Passed: in.Query.Text == "a" && in.Inputs[0] == result, Findings: []string{"fixed"}}, nil
	}
	run := submit(t, r, context.Background(), q)
	<-started
	q.Agent = Reference{"changed", 99}
	q.Inputs[0] = nil
	if record := run.Snapshot(); record.Scope != wantScope || record.Query.Version != 1 || record.QueryRevision.Text != "a" {
		t.Fatal(record)
	}
	other := b.request
	other.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
		if in.Agent.Text != "b" || in.Query.Text != "b" || in.Project == a.project {
			return nil, errors.New("project contamination")
		}
		if in.Inputs[0].ID() != wantID {
			return nil, errors.New("fixture IDs do not overlap")
		}
		return echo(ctx, in)
	}
	wait(t, submit(t, r, context.Background(), other), Succeeded, nil)
	var observers sync.WaitGroup
	for i := 0; i < 8; i++ {
		observers.Add(1)
		go func() {
			defer observers.Done()
			for j := 0; j < 100; j++ {
				copy := run.Snapshot()
				if len(copy.Inputs) > 0 {
					copy.Inputs[0] = 0
				}
				copy.QueryRevision.Text = "bad"
				copy.Agent.Identifier = "bad"
			}
		}()
	}
	observers.Wait()
	close(release)
	record := wait(t, run, Succeeded, nil)
	if !record.VerificationCompleted || !record.Verdict.Passed || record.Result != wantID || record.Inputs[0] != wantID || record.QueryRevision.Text != "a" {
		t.Fatal(record)
	}
	record.Verdict.Findings[0] = "bad"
	record.Inputs[0] = 0
	if latest := run.Snapshot(); latest.Verdict.Findings[0] != "fixed" || latest.Inputs[0] != wantID {
		t.Fatal("snapshot aliases live metadata")
	}
	next := a.request
	next.Inputs = []*object.Object{b.request.Inputs[0]}
	wait(t, submit(t, r, context.Background(), next), Failed, ErrInput)
}

// TestTerminalOrdering checks cancellation before publication, cancellation after
// success, and simultaneous completion/cancellation without rewriting outcomes.
//
// Verifies: J-04@1/AC-03, J-04@1/AC-06, J-04@1/AC-07, J-04@1/AC-08.
func TestTerminalOrdering(t *testing.T) {
	f := newFixture(t, "one")
	r := newRunner(t, 1, 1, f)
	for i := 0; i < 40; i++ {
		started, release := make(chan struct{}), make(chan struct{})
		q := f.request
		q.Verify = func(context.Context, Invocation, *object.Object) (Verdict, error) {
			close(started)
			<-release
			return Verdict{Passed: true}, nil
		}
		run := submit(t, r, context.Background(), q)
		<-started
		var cancellationDone chan struct{}
		switch i % 3 {
		case 0:
			run.Cancel(nil)
			close(release)
		case 1:
			close(release)
			wait(t, run, Succeeded, nil)
			run.Cancel(nil)
		case 2:
			cancellationDone = make(chan struct{})
			go func() { run.Cancel(nil); close(cancellationDone) }()
			close(release)
		}
		<-run.done
		if cancellationDone != nil {
			<-cancellationDone
		}
		record := run.Snapshot()
		if record.State != Succeeded && record.State != Cancelled {
			t.Fatal(record)
		}
		if i%3 == 0 && record.State != Cancelled {
			t.Fatal("success beat prior cancellation")
		}
		run.Cancel(nil)
		if !reflect.DeepEqual(record, run.Snapshot()) {
			t.Fatal("terminal outcome changed")
		}
	}
}

// TestQueuedProvenanceAndMutation checks admission copies before resolution,
// exact revision selection after newer definitions appear, and serialized mutable
// project/runtime operations in tasks and verifiers with several workers.
//
// Verifies: J-04@1/AC-05, J-04@1/AC-06, J-04@1/AC-08.
func TestQueuedProvenanceAndMutation(t *testing.T) {
	f := newFixture(t, "original")
	wantInput := f.request.Inputs[0]
	r := newRunner(t, 4, 40, f)
	started, release := make(chan struct{}), make(chan struct{})
	blocker := f.request
	blocker.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
		close(started)
		<-release
		for _, kind := range []string{"agent", "query"} {
			if err := in.Project.PutRevision(project.Revision{Kind: kind, Identifier: map[string]string{"agent": "A", "query": "Q"}[kind], Version: 2, Text: "new definition"}); err != nil {
				return nil, err
			}
		}
		return in.Inputs[0], nil
	}
	first := submit(t, r, context.Background(), blocker)
	<-started
	var inFlight atomic.Int32
	q := f.request
	q.Inputs = append([]*object.Object(nil), q.Inputs...)
	q.Task = func(ctx context.Context, in Invocation) (*object.Object, error) {
		if inFlight.Add(1) != 1 {
			return nil, errors.New("concurrent project execution")
		}
		defer inFlight.Add(-1)
		if in.Agent.Version != 1 || in.Query.Version != 1 || in.Agent.Text != "original" || in.Query.Text != "original" || in.Inputs[0] != wantInput {
			return nil, errors.New("queued provenance changed")
		}
		result := in.Project.Runtime().String("task mutation")
		return result, in.Project.SetRoot("result", result)
	}
	q.Verify = func(ctx context.Context, in Invocation, result *object.Object) (Verdict, error) {
		if inFlight.Add(1) != 1 {
			return Verdict{}, errors.New("concurrent project verification")
		}
		defer inFlight.Add(-1)
		root, ok := in.Project.Root("result")
		err := in.Project.SetRoot("verified", in.Project.Runtime().String("verifier mutation"))
		return Verdict{Passed: ok && root == result}, err
	}
	var runs []*Run
	for i := 0; i < 30; i++ {
		runs = append(runs, submit(t, r, context.Background(), q))
	}
	q.Agent, q.Query = Reference{"A", 2}, Reference{"Q", 2}
	q.Inputs[0] = nil
	close(release)
	wait(t, first, Succeeded, nil)
	for _, run := range runs {
		wait(t, run, Succeeded, nil)
	}
}

// TestCopiedScopeIsolation checks that independent project files retaining the
// same durable scope, classes, local IDs, and definitions can still run in parallel.
//
// Verifies: J-04@1/AC-05, J-04@1/AC-08.
func TestCopiedScopeIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "original.db")
	p, err := project.Create(path, nil)
	check(t, err)
	check(t, p.PutRevision(project.Revision{Kind: "agent", Identifier: "A", Version: 1, Text: "copy"}))
	check(t, p.PutRevision(project.Revision{Kind: "query", Identifier: "Q", Version: 1, Text: "copy"}))
	check(t, p.SetRoot("input", p.Runtime().String("same input")))
	check(t, p.Save())
	check(t, p.Close())
	data, err := os.ReadFile(path)
	check(t, err)
	copyPath := filepath.Join(t.TempDir(), "copy.db")
	check(t, os.WriteFile(copyPath, data, 0600))
	a, err := project.Open(path, nil)
	check(t, err)
	defer a.Close()
	b, err := project.Open(copyPath, nil)
	check(t, err)
	defer b.Close()
	if a.ID() != b.ID() || a.Runtime() == b.Runtime() {
		t.Fatal("invalid copied-scope fixture")
	}
	aInput, _ := a.Root("input")
	bInput, _ := b.Root("input")
	r, err := New(Config{2, 2}, a, b)
	check(t, err)
	defer r.Shutdown()
	started, release := make(chan struct{}, 2), make(chan struct{})
	task := func(ctx context.Context, in Invocation) (*object.Object, error) {
		started <- struct{}{}
		<-release
		return echo(ctx, in)
	}
	request := Request{Project: a, Agent: Reference{"A", 1}, Query: Reference{"Q", 1}, Inputs: []*object.Object{aInput}, Task: task, Verify: accept}
	first := submit(t, r, context.Background(), request)
	<-started
	request.Project = b
	request.Inputs = []*object.Object{bInput}
	second := submit(t, r, context.Background(), request)
	<-started
	close(release)
	wait(t, first, Succeeded, nil)
	wait(t, second, Succeeded, nil)
	request.Inputs = []*object.Object{aInput}
	wait(t, submit(t, r, context.Background(), request), Failed, ErrInput)
}

// nativeBindings creates a destination-bound inherited native adapter with an argument.
//
// Implements: J-04@1/AC-04.
func nativeBindings() object.Bindings {
	return object.Bindings{{Name: "query.execute", Version: 1}: {Arity: 1, Bind: func(rt *object.Runtime) object.NativeMethod {
		return func(a *object.Activation) (*object.Object, error) {
			arg, err := a.Argument(0)
			if err != nil {
				return nil, err
			}
			text, ok := arg.Text()
			if !ok {
				return nil, object.ErrType
			}
			return rt.String("native:" + text), nil
		}
	}}}
}

// TestReopenedNativeIntegration invokes an inherited persisted binding on a real
// reopened bbolt project, verifies its owned result, and checks no automatic save.
//
// Verifies: J-04@1/AC-01, J-04@1/AC-04, J-04@1/AC-05, J-04@1/AC-06, J-04@1/AC-07, J-04@1/AC-08.
func TestReopenedNativeIntegration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "native.db")
	p, err := project.Create(path, nativeBindings())
	check(t, err)
	rt := p.Runtime()
	base, _ := rt.Class("Object")
	query, err := rt.NewClass("Query", base)
	check(t, err)
	child, err := rt.NewClass("ConcreteQuery", query)
	check(t, err)
	check(t, rt.DefineBoundMethod(query, "execute:", object.Binding{Name: "query.execute", Version: 1}, nativeBindings()))
	receiver, err := rt.New(child)
	check(t, err)
	check(t, p.SetRoot("query", receiver))
	check(t, p.SetRoot("argument", rt.String("payload")))
	for _, kind := range []string{"agent", "query"} {
		check(t, p.PutRevision(project.Revision{Kind: kind, Identifier: "native", Version: 1, Text: "provenance only"}))
	}
	check(t, p.Save())
	check(t, p.Close())
	before, err := os.ReadFile(path)
	check(t, err)
	p, err = project.Open(path, nativeBindings())
	check(t, err)
	defer p.Close()
	receiver, _ = p.Root("query")
	argument, _ := p.Root("argument")
	request := Request{Project: p, Agent: Reference{"native", 1}, Query: Reference{"native", 1}, Inputs: []*object.Object{receiver, argument}, Task: func(ctx context.Context, in Invocation) (*object.Object, error) {
		return in.Project.Runtime().Send(in.Inputs[0], "execute:", in.Inputs[1])
	}, Verify: func(ctx context.Context, in Invocation, result *object.Object) (Verdict, error) {
		text, ok := result.Text()
		passed := ok && text == "native:payload" && in.Project.Runtime().Owns(result)
		return Verdict{Passed: passed, Findings: []string{fmt.Sprintf("native text %q", text)}}, nil
	}}
	r, err := New(Config{1, 1}, p)
	check(t, err)
	defer r.Shutdown()
	record := wait(t, submit(t, r, context.Background(), request), Succeeded, nil)
	if record.Result == 0 || record.Scope == "" || !record.VerificationCompleted || record.AgentRevision.Text != "provenance only" {
		t.Fatal(record)
	}
	r.Shutdown()
	if !p.IsOpen() {
		t.Fatal("borrowed project was closed")
	}
	check(t, p.Close())
	after, err := os.ReadFile(path)
	check(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("run changed durable project without Save")
	}
}
