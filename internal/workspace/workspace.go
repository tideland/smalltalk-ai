// Package workspace coordinates exclusive project access independently of HTTP.
//
// Implements: J-05@1.
package workspace

import (
	"context"
	"errors"
	"sync"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
)

var (
	ErrClosed    = errors.New("workspace is shut down")
	ErrNoProject = errors.New("no project is open")
	ErrOpen      = errors.New("close the current project first")
	ErrDirty     = errors.New("project has staged changes; save or explicitly discard them")
	ErrBusy      = errors.New("project is borrowed; release execution before project access")
)

// State describes service-owned metadata without accessing a borrowed project.
// Dirty describes staged project state, not browser editing buffers.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04, J-05@1/AC-07.
type State struct {
	Path     string
	ID       string
	Dirty    bool
	Borrowed bool
	Closed   bool
}

// Service serializes project operations and runner ownership transitions.
// Trusted task callbacks must not call service methods or close the project.
// Bindings and callback implementations must obey the native host contracts.
//
// Implements: J-05@1/AC-02, J-05@1/AC-07.
type Service struct {
	mu       sync.Mutex
	bindings object.Bindings
	project  *project.Project
	runner   *agent.Runner
	run      *agent.Run
	state    State
}

// New creates a workspace with a copied trusted native binding registry.
//
// Implements: J-05@1/AC-02.
func New(bindings object.Bindings) *Service {
	copy := make(object.Bindings, len(bindings))
	for key, value := range bindings {
		copy[key] = value
	}
	return &Service{bindings: copy}
}

// Snapshot returns copied workspace metadata and never reads the project.
//
// Implements: J-05@1/AC-07.
func (s *Service) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// access rejects operations when project access is unavailable under the lock.
//
// Implements: J-05@1/AC-02, J-05@1/AC-07.
func (s *Service) access() error {
	if s.state.Closed {
		return ErrClosed
	}
	if s.runner != nil {
		return ErrBusy
	}
	if s.project == nil {
		return ErrNoProject
	}
	return nil
}

// Open opens or exclusively creates one project without replacing an existing one.
// Failure leaves the current workspace state unchanged.
//
// Implements: J-05@1/AC-02.
func (s *Service) Open(path string, create bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Closed {
		return ErrClosed
	}
	if s.runner != nil {
		return ErrBusy
	}
	if s.project != nil {
		return ErrOpen
	}
	var p *project.Project
	var err error
	if create {
		p, err = project.Create(path, s.bindings)
	} else {
		p, err = project.Open(path, s.bindings)
	}
	if err != nil {
		return err
	}
	s.project = p
	s.run = nil
	s.state = State{Path: path, ID: p.ID()}
	return nil
}

// Stage adds an immutable definition revision without committing storage.
// An identical existing revision is a no-op, including its dirty-state effect.
//
// Implements: J-05@1/AC-04, J-05@1/AC-07.
func (s *Service) Stage(revision project.Revision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	previous, exists := s.project.Revision(revision.Kind, revision.Identifier, revision.Version)
	if err := s.project.PutRevision(revision); err != nil {
		return err
	}
	if !exists || previous != revision {
		s.state.Dirty = true
	}
	return nil
}

// Revision returns an immutable definition value only while service ownership holds.
//
// Implements: J-05@1/AC-04, J-05@1/AC-07.
func (s *Service) Revision(kind, identifier string, version int) (project.Revision, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return project.Revision{}, false, err
	}
	revision, exists := s.project.Revision(kind, identifier, version)
	return revision, exists, nil
}

// Save durably commits project changes and clears dirty state only on success.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04, J-05@1/AC-07.
func (s *Service) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if err := s.project.Save(); err != nil {
		return err
	}
	s.state.Dirty = false
	return nil
}

// Close releases the project without saving and requires explicit staged discard.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04, J-05@1/AC-07.
func (s *Service) Close(discard bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if s.state.Dirty && !discard {
		return ErrDirty
	}
	err := s.project.Close()
	s.project = nil
	s.run = nil
	s.state = State{}
	return err
}

// Start borrows the project for native execution with fixed bounded capacity.
// The service supplies the project handle; callers supply only exact definitions
// and trusted callbacks. No source text is interpreted.
//
// Implements: J-05@1/AC-07.
func (s *Service) Start(ctx context.Context, agentRef, queryRef agent.Reference, task agent.Task, verify agent.Verifier) (*agent.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	runner, err := agent.New(agent.Config{Workers: 1, Queue: 1}, s.project)
	if err != nil {
		return nil, err
	}
	run, err := runner.Submit(ctx, agent.Request{Project: s.project, Agent: agentRef, Query: queryRef, Task: task, Verify: verify})
	if err != nil {
		runner.Shutdown()
		return nil, err
	}
	s.run = run
	s.runner = runner
	s.state.Borrowed = true
	return run, nil
}

// release joins native work before restoring project ownership under the lock.
// It conservatively marks staged state because callbacks may have mutated it.
//
// Implements: J-05@1/AC-07.
func (s *Service) release() {
	if s.runner == nil {
		return
	}
	s.runner.Shutdown()
	s.runner = nil
	s.state.Borrowed = false
	s.state.Dirty = true
}

// Release cancels and joins the runner, including terminal runs still borrowing.
// It does not save or close the project; repeated release is harmless.
//
// Implements: J-05@1/AC-07.
func (s *Service) Release() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Closed {
		return ErrClosed
	}
	s.release()
	return nil
}

// Shutdown joins the runner and closes storage without implicitly saving.
// Concurrent callers serialize; uncooperative native callbacks can delay return.
//
// Implements: J-05@1/AC-01, J-05@1/AC-07.
func (s *Service) Shutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Closed {
		return nil
	}
	s.release()
	var err error
	if s.project != nil {
		err = s.project.Close()
		s.project = nil
	}
	s.state = State{Closed: true}
	return err
}

// RunSnapshot returns copied execution metadata without reading a borrowed project.
//
// Implements: J-05@1/AC-07.
func (s *Service) RunSnapshot() *agent.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return nil
	}
	record := s.run.Snapshot()
	return &record
}

// Cancel explicitly signals the latest run without returning project ownership.
//
// Implements: J-05@1/AC-07.
func (s *Service) Cancel() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Closed {
		return ErrClosed
	}
	if s.run != nil {
		s.run.Cancel(context.Canceled)
	}
	return nil
}
