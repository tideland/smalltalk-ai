package workspace

import (
	"errors"
	"os"

	"github.com/tideland/smalltalk-ai/internal/project"
)

// DeleteProject removes a closed project after validating its database and filename identity.
//
// Implements: J-05@1, J-17@1/AC-09.
func (s *Service) DeleteProject(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	if s.state.Closed {
		return ErrClosed
	}
	before, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() {
		return errors.New("project must be a regular file")
	}
	if s.project != nil {
		active, err := os.Stat(s.state.Path)
		if path == s.state.Path || (err == nil && os.SameFile(active, before)) {
			return errors.New("close this project before deleting it")
		}
	}
	candidate, err := project.OpenWithBindingBuilder(path, s.bindings, s.builder)
	if err != nil {
		return err
	}
	if err := candidate.Close(); err != nil {
		return err
	}
	after, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(before, after) {
		return errors.New("project file changed before deletion")
	}
	return os.Remove(path)
}
