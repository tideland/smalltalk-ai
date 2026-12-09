package project

import (
	"maps"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// SourceRollback captures staged project state before a source run borrows it.
// The returned function restores the state after an unsuccessful run.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07.
func (p *Project) SourceRollback() func() {
	restore := p.runtime.Checkpoint(p.roots)
	roots, revisions := maps.Clone(p.roots), maps.Clone(p.revisions)
	return func() {
		restore()
		p.roots, p.revisions = roots, revisions
	}
}

// ValidateSourceState checks whether a source run's changes can be saved.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07.
func (p *Project) ValidateSourceState(rootPrefix string) error {
	roots := make(map[string]*object.Object)
	for name, value := range p.roots {
		if strings.HasPrefix(name, rootPrefix) {
			roots[name] = value
		}
	}
	snapshot, err := p.runtime.Capture(roots)
	if err != nil {
		return err
	}
	registry, err := p.bindingRegistry()
	if err != nil {
		return err
	}
	_, _, err = classlib.Restore(snapshot, registry)
	return err
}
