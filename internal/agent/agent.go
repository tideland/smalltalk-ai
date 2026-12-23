// Package agent runs trusted native tasks with bounded scheduling and mandatory
// verification. New borrows projects exclusively until Shutdown returns. Callers
// must not access those projects or runtimes outside callbacks during that time.
// Callbacks must join their child work and relinquish all borrowed state before
// returning. They must not close projects or call their runner's Shutdown.
// Cancellation is cooperative and does not roll back native mutations.
//
// Implements: J-04@1.
// Decisions: ADR-04@2.
package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// Errors identify admission, execution, verification, and lifetime failures.
var (
	ErrRequest  = errors.New("invalid agent request")
	ErrFull     = errors.New("agent queue is full")
	ErrClosed   = errors.New("agent runner is closed")
	ErrBorrowed = errors.New("project or runtime is already borrowed")
	ErrRevision = errors.New("required revision does not exist")
	ErrInput    = errors.New("invalid input object")
	ErrResult   = errors.New("invalid result object")
	ErrAgent    = errors.New("agent callback failed")
	ErrVerifier = errors.New("verifier callback failed")
	ErrRejected = errors.New("verifier rejected result")
	ErrPanic    = errors.New("native callback panicked")
	ErrShutdown = errors.New("agent runner shut down")
)

// Config sets positive limits for simultaneous work and queued requests.
// All submissions enter the queue, even when a worker is about to become free.
//
// Implements: J-04@1/AC-01, J-04@1/AC-02.
type Config struct{ Workers, Queue int }

// Reference selects one exact immutable definition; its kind follows its field.
//
// Implements: J-04@1/AC-06.
type Reference struct {
	Identifier string
	Version    int
}

// Invocation supplies project-owned inputs and resolved definition values.
// Definitions are provenance only. Project operations are allowed inside the
// callback's exclusive ownership interval, including explicit saves if desired.
//
// Implements: J-04@1/AC-04, J-04@1/AC-05, J-04@1/AC-06, J-11@1/AC-03, J-11@6/AC-18.
type Invocation struct {
	Project      *project.Project
	Agent, Query project.Revision
	Brief        project.Revision
	Briefs       []project.Revision
	Inputs       []*object.Object
}

// Task produces a project-owned object and responds cooperatively to its context.
//
// Implements: J-04@1/AC-03, J-04@1/AC-04.
type Task func(context.Context, Invocation) (*object.Object, error)

// Verdict records explicit acceptance and any human-readable verification findings.
//
// Implements: J-04@1/AC-04, J-04@1/AC-06.
type Verdict struct {
	Passed   bool
	Findings []string
}

// Verifier checks a valid result under the same project ownership as its task.
// It must return before the run can become terminal, including on cancellation.
//
// Implements: J-04@1/AC-03, J-04@1/AC-04, J-04@1/AC-05.
type Verifier func(context.Context, Invocation, *object.Object) (Verdict, error)

// Request selects a borrowed project, exact revisions, inputs, and native adapters.
// Submit copies its slices and references; callers must not mutate them during
// Submit. Transient Workspace tasks omit both stored references. Missing definitions and foreign objects fail before either adapter runs.
//
// Implements: J-04@1/AC-01, J-04@1/AC-06, J-11@1/AC-02, J-11@6/AC-18, J-20@5/AC-25.
type Request struct {
	Workspace    bool // A transient Workspace task has no stored agent or query.
	Project      *project.Project
	Agent, Query Reference
	Brief        Reference
	Briefs       []Reference
	Inputs       []*object.Object
	Task         Task
	Verify       Verifier
}

// State describes the run lifecycle; the last three states are terminal.
//
// Implements: J-04@1/AC-07.
type State string

const (
	Queued    State = "queued"
	Running   State = "running"
	Verifying State = "verifying"
	Succeeded State = "succeeded"
	Failed    State = "failed"
	Cancelled State = "cancelled"
)

// Record is a metadata snapshot without mutable runtime objects or callbacks.
// Revisions contain resolved text once execution validation has succeeded. Input
// and result IDs are populated only for owned objects. Errors retain their causes;
// trusted adapters must treat returned error values as immutable.
// VerificationCompleted means a verifier returned a verdict, including rejection;
// only Succeeded means that verification passed without error or cancellation.
//
// Implements: J-04@1/AC-06, J-04@1/AC-07, J-11@1/AC-03, J-11@6/AC-18, J-20@5/AC-25.
type Record struct {
	Workspace                          bool
	ID                                 uint64
	Scope                              string
	Agent, Query, Brief                Reference
	Briefs                             []Reference
	AgentRevision, QueryRevision       project.Revision
	Inputs                             []object.ID
	Result                             object.ID
	State                              State
	SubmittedAt, StartedAt, FinishedAt time.Time
	Err                                error
	VerificationCompleted              bool
	Verdict                            Verdict
}

// domain identifies the actual borrowed project and runtime, independent of scope.
//
// Implements: J-04@1/AC-05.
type domain struct {
	project *project.Project
	runtime *object.Runtime
	scope   string
	busy    bool
}

// Runner owns a fixed worker pool and bounded queue. Use New rather than its zero
// value, do not copy it, and call Shutdown before closing any borrowed project.
//
// Implements: J-04@1/AC-02, J-04@1/AC-05, J-04@1/AC-07.
type Runner struct {
	mu      sync.Mutex
	changed *sync.Cond
	config  Config
	domains map[*project.Project]*domain
	queue   []*Run
	active  map[*Run]bool
	next    uint64
	closed  bool
	workers sync.WaitGroup
	release sync.Once
}

// Run identifies one accepted request and protects its metadata with its runner.
// Its context and notification are released on completion; completed handles may
// be retained by callers without retaining callback closures or request inputs.
//
// Implements: J-04@1/AC-02, J-04@1/AC-06, J-04@1/AC-07.
type Run struct {
	runner  *Runner
	domain  *domain
	request Request
	ctx     context.Context
	cancel  context.CancelCauseFunc
	stop    func() bool
	done    chan struct{}
	record  Record
}

// borrows prevents overlapping ownership even across separate runners or copied
// project handles sharing an actual runtime. Access is always serialized by mu.
var borrows = struct {
	sync.Mutex
	projects map[*project.Project]bool
	runtimes map[*object.Runtime]bool
}{projects: make(map[*project.Project]bool), runtimes: make(map[*object.Runtime]bool)}

// New validates limits and atomically borrows live, initialized projects before
// starting workers. Callers serialize this transfer with their own project use.
// Duplicate handles/runtimes and projects already owned by a runner are rejected.
//
// Implements: J-04@1/AC-01, J-04@1/AC-02, J-04@1/AC-05, J-04@1/AC-07.
func New(config Config, projects ...*project.Project) (*Runner, error) {
	if config.Workers <= 0 || config.Queue <= 0 || len(projects) == 0 {
		return nil, fmt.Errorf("%w: positive workers, queue, and projects required", ErrRequest)
	}
	borrows.Lock()
	defer borrows.Unlock()
	r := &Runner{config: config, domains: make(map[*project.Project]*domain), active: make(map[*Run]bool)}
	seen := make(map[*object.Runtime]bool)
	for _, p := range projects {
		if p == nil {
			return nil, fmt.Errorf("%w: nil project", ErrRequest)
		}
		if borrows.projects[p] {
			return nil, ErrBorrowed
		}
		rt := p.Runtime()
		if rt == nil || !p.IsOpen() {
			return nil, fmt.Errorf("%w: project must be open and initialized", ErrRequest)
		}
		if seen[rt] || borrows.runtimes[rt] {
			return nil, ErrBorrowed
		}
		seen[rt] = true
		r.domains[p] = &domain{project: p, runtime: rt, scope: p.ID()}
	}
	for p, d := range r.domains {
		borrows.projects[p] = true
		borrows.runtimes[d.runtime] = true
	}
	r.changed = sync.NewCond(&r.mu)
	r.workers.Add(config.Workers)
	for i := 0; i < config.Workers; i++ {
		go r.work()
	}
	return r, nil
}

// validReference checks the exact identity shape without reading project state.
//
// Implements: J-04@1/AC-01, J-04@1/AC-06.
func validReference(ref Reference) bool {
	return ref.Identifier != "" && strings.TrimSpace(ref.Identifier) == ref.Identifier && ref.Version > 0
}

// Submit performs nonblocking admission and returns a stable handle. Invalid
// callbacks/identities, unregistered projects, cancelled briefs, full queues,
// and closed runners return errors without accepting a run. Project-dependent
// validation happens in a worker under exclusive ownership; missing revisions
// and foreign/nil inputs produce failed records without invoking callbacks.
//
// Implements: J-04@1/AC-01, J-04@1/AC-02, J-04@1/AC-03, J-04@1/AC-06, J-11@1/AC-03, J-11@6/AC-18, J-20@5/AC-25.
func (r *Runner) Submit(ctx context.Context, request Request) (*Run, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, ErrClosed
	}
	validSource := validReference(request.Agent) && validReference(request.Query)
	if request.Workspace {
		validSource = request.Agent == (Reference{}) && request.Query == (Reference{})
	}
	if ctx == nil || request.Task == nil || request.Verify == nil || !validSource {
		return nil, ErrRequest
	}
	if err := cancellation(ctx); err != nil {
		return nil, err
	}
	d := r.domains[request.Project]
	if d == nil {
		return nil, fmt.Errorf("%w: project is not borrowed by this runner", ErrRequest)
	}
	if len(r.queue) >= r.config.Queue {
		return nil, ErrFull
	}
	if r.next == ^uint64(0) {
		return nil, fmt.Errorf("%w: run identities exhausted", ErrRequest)
	}
	r.next++
	request.Inputs = append([]*object.Object(nil), request.Inputs...)
	request.Briefs = append([]Reference(nil), request.Briefs...)
	if len(request.Briefs) == 0 && request.Brief != (Reference{}) {
		request.Briefs = []Reference{request.Brief}
	}
	if len(request.Briefs) > 0 {
		request.Brief = request.Briefs[0]
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	run := &Run{runner: r, domain: d, request: request, ctx: runCtx, cancel: cancel, done: make(chan struct{}),
		record: Record{Workspace: request.Workspace, ID: r.next, Scope: d.scope, Agent: request.Agent, Query: request.Query, Brief: request.Brief, Briefs: request.Briefs, State: Queued, SubmittedAt: time.Now()}}
	r.queue = append(r.queue, run)
	run.stop = context.AfterFunc(runCtx, func() { run.Cancel(context.Cause(runCtx)) })
	r.changed.Broadcast()
	return run, nil
}

// cancellation preserves both the standard context error and a custom cause.
//
// Implements: J-04@1/AC-03.
func cancellation(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	return errors.Join(ctx.Err(), context.Cause(ctx))
}

// Cancel requests cancellation, using context.Canceled when cause is nil. Queued
// work becomes terminal immediately; active work remains owned until it returns.
// Cancellation and terminal publication share one lock; late calls are harmless.
//
// Implements: J-04@1/AC-03, J-04@1/AC-07.
func (run *Run) Cancel(cause error) {
	r := run.runner
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-run.done:
		return
	default:
	}
	run.cancel(cause)
	if run.record.State == Queued {
		for i, pending := range r.queue {
			if pending == run {
				r.queue = append(r.queue[:i], r.queue[i+1:]...)
				break
			}
		}
		r.finish(run, nil)
		r.changed.Broadcast()
	}
}

// Snapshot returns detached slices and value metadata safe for concurrent readers.
//
// Implements: J-04@1/AC-06, J-11@6/AC-18.
func (run *Run) Snapshot() Record {
	run.runner.mu.Lock()
	defer run.runner.mu.Unlock()
	record := run.record
	record.Briefs = append([]Reference(nil), record.Briefs...)
	record.Inputs = append([]object.ID(nil), record.Inputs...)
	record.Verdict.Findings = append([]string(nil), record.Verdict.Findings...)
	return record
}

// Wait waits for actual completion or cancellation of this waiter only. A finished
// run returns its record and terminal error; a cancelled waiter leaves work intact.
//
// Implements: J-04@1/AC-03, J-04@1/AC-06, J-04@1/AC-07.
func (run *Run) Wait(ctx context.Context) (Record, error) {
	select {
	case <-run.done:
		record := run.Snapshot()
		return record, record.Err
	case <-ctx.Done():
		return run.Snapshot(), cancellation(ctx)
	}
}

// work selects the oldest runnable project without consuming workers for projects
// already executing. It holds project ownership through validation and verification.
//
// Implements: J-04@1/AC-02, J-04@1/AC-05, J-04@1/AC-07.
func (r *Runner) work() {
	defer r.workers.Done()
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		var run *Run
		for i, pending := range r.queue {
			if !pending.domain.busy {
				run = pending
				r.queue = append(r.queue[:i], r.queue[i+1:]...)
				break
			}
		}
		if run == nil {
			if r.closed {
				return
			}
			r.changed.Wait()
			continue
		}
		if cancellation(run.ctx) != nil {
			r.finish(run, nil)
			continue
		}
		run.domain.busy = true
		r.active[run] = true
		run.record.State, run.record.StartedAt = Running, time.Now()
		r.mu.Unlock()
		err := run.execute()
		r.mu.Lock()
		r.finish(run, err)
		run.domain.busy = false
		delete(r.active, run)
		r.changed.Broadcast()
	}
}

// execute validates borrowed state and invokes adapters, converting callback panics
// to failures. Trusted callbacks must not call Goexit or Shutdown on their runner.
//
// Implements: J-04@1/AC-01, J-04@1/AC-03, J-04@1/AC-04, J-04@1/AC-06, J-11@1/AC-03, J-11@6/AC-18, J-20@5/AC-25.
func (run *Run) execute() (err error) {
	stage := ErrAgent
	defer func() {
		if value := recover(); value != nil {
			if cause, ok := value.(error); ok {
				err = errors.Join(stage, ErrPanic, cause)
			} else {
				err = fmt.Errorf("%w: %w: %v", stage, ErrPanic, value)
			}
		}
	}()
	p, rt := run.domain.project, run.domain.runtime
	var agent, query project.Revision
	if !run.request.Workspace {
		var ok bool
		agent, ok = p.Revision("agent", run.request.Agent.Identifier, run.request.Agent.Version)
		if !ok {
			return fmt.Errorf("%w: agent %s@%d", ErrRevision, run.request.Agent.Identifier, run.request.Agent.Version)
		}
		run.runner.mu.Lock()
		run.record.AgentRevision = agent
		run.runner.mu.Unlock()
		query, ok = p.Revision("query", run.request.Query.Identifier, run.request.Query.Version)
		if !ok {
			return fmt.Errorf("%w: query %s@%d", ErrRevision, run.request.Query.Identifier, run.request.Query.Version)
		}
		run.runner.mu.Lock()
		run.record.QueryRevision = query
		run.runner.mu.Unlock()
	}
	var selected project.Revision
	briefs := make([]project.Revision, 0, len(run.request.Briefs))
	for _, ref := range run.request.Briefs {
		revision, ok := p.Revision("brief", ref.Identifier, ref.Version)
		if !ok {
			return fmt.Errorf("%w: Brief %s@%d", ErrRevision, ref.Identifier, ref.Version)
		}
		briefs = append(briefs, revision)
	}
	if len(briefs) > 0 {
		selected = briefs[0]
	}
	ids := make([]object.ID, len(run.request.Inputs))
	var inputErr error
	for i, input := range run.request.Inputs {
		if !rt.Owns(input) {
			inputErr = errors.Join(inputErr, fmt.Errorf("%w: argument %d: %w", ErrInput, i, object.ErrObject))
			continue
		}
		ids[i] = input.ID()
	}
	run.runner.mu.Lock()
	run.record.Inputs = ids
	run.runner.mu.Unlock()
	if inputErr != nil {
		return inputErr
	}
	if err := cancellation(run.ctx); err != nil {
		return err
	}
	invocation := Invocation{Project: p, Agent: agent, Query: query, Brief: selected, Briefs: append([]project.Revision(nil), briefs...), Inputs: append([]*object.Object(nil), run.request.Inputs...)}
	result, taskErr := run.request.Task(run.ctx, invocation)
	if rt.Owns(result) {
		run.runner.mu.Lock()
		run.record.Result = result.ID()
		run.runner.mu.Unlock()
	}
	if taskErr != nil {
		return errors.Join(ErrAgent, taskErr)
	}
	if !rt.Owns(result) {
		return errors.Join(ErrResult, object.ErrObject)
	}
	if err := cancellation(run.ctx); err != nil {
		return err
	}
	run.runner.mu.Lock()
	run.record.State = Verifying
	run.runner.mu.Unlock()
	stage = ErrVerifier
	invocation.Briefs = append([]project.Revision(nil), briefs...)
	invocation.Inputs = append([]*object.Object(nil), run.request.Inputs...)
	verdict, verifyErr := run.request.Verify(run.ctx, invocation, result)
	run.runner.mu.Lock()
	run.record.VerificationCompleted = true
	run.record.Verdict = Verdict{Passed: verdict.Passed, Findings: append([]string(nil), verdict.Findings...)}
	run.runner.mu.Unlock()
	if verifyErr != nil {
		return errors.Join(ErrVerifier, verifyErr)
	}
	if !verdict.Passed {
		return ErrRejected
	}
	return nil
}

// finish publishes exactly one terminal outcome while the runner lock is held.
// Observed cancellation takes precedence and retains any execution error. Callback
// ownership has ended before active runs reach this publication point.
// The final context check is the linearization point for parent cancellation;
// Cancel and Shutdown also serialize their cancellation requests with this lock.
//
// Implements: J-04@1/AC-03, J-04@1/AC-06, J-04@1/AC-07.
func (r *Runner) finish(run *Run, err error) {
	if cause := cancellation(run.ctx); cause != nil {
		run.record.State, err = Cancelled, errors.Join(cause, err)
	} else if err != nil {
		run.record.State = Failed
	} else {
		run.record.State = Succeeded
	}
	run.record.Err, run.record.FinishedAt = err, time.Now()
	run.stop()
	run.cancel(nil)
	run.request = Request{}
	run.ctx, run.cancel, run.stop = nil, nil, nil
	close(run.done)
}

// Shutdown stops admission, cancels queued/active runs, joins workers, and releases
// borrowed ownership without saving or closing projects. Repeated/concurrent calls
// are safe. Uncooperative native code can delay shutdown indefinitely.
//
// Implements: J-04@1/AC-03, J-04@1/AC-05, J-04@1/AC-07.
func (r *Runner) Shutdown() {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		for _, run := range r.queue {
			run.cancel(ErrShutdown)
			r.finish(run, nil)
		}
		r.queue = nil
		for run := range r.active {
			run.cancel(ErrShutdown)
		}
		r.changed.Broadcast()
	}
	r.mu.Unlock()
	r.workers.Wait()
	r.release.Do(func() {
		borrows.Lock()
		defer borrows.Unlock()
		for p, d := range r.domains {
			delete(borrows.projects, p)
			delete(borrows.runtimes, d.runtime)
		}
	})
}
