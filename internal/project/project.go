// Package project stores complete local projects in versioned bbolt databases.
// It depends on the object snapshot boundary; the object core has no database dependency.
// Runtime use and all project operations require serialized access by one owner.
//
// Implements: J-03@1.
// Decisions: ADR-02@3, ADR-03@2.
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/object"
	bolt "go.etcd.io/bbolt"
	bolterrors "go.etcd.io/bbolt/errors"
)

// Storage errors distinguish closed handles, ownership conflicts, schemas, malformed data, and conflicting updates.
var (
	ErrClosed   = errors.New("project is closed")
	ErrLocked   = errors.New("project is already open; close its current owner before reopening")
	ErrSchema   = errors.New("unsupported project schema")
	ErrData     = errors.New("invalid project data")
	ErrConflict = errors.New("project update conflicts with committed state")
)

const (
	schemaVersion = 1
	storageFormat = "smalltalk-ai/project/bbolt"
)

// Revision is an immutable query, agent, or Brief text definition identified by kind, identifier, and version.
// OriginID and OriginVersion record the exporting identity for an imported class.
// Text is stored exactly, including empty content and arbitrary bytes, without execution.
//
// Implements: J-03@1/AC-05, J-11@1/AC-01, J-19@1/AC-13.
type Revision struct {
	OriginID      string `json:",omitempty"`
	OriginVersion int    `json:",omitempty"`
	Kind          string
	Identifier    string
	Version       int
	Text          string
}

// BindingBuilder constructs trusted runtime bindings from detached immutable revisions.
// It must parse definitions without evaluating source and must not retain mutable project data.
//
// Implements: J-06@1/AC-08.
type BindingBuilder func([]Revision) (object.Bindings, error)

// revisionKey scopes an immutable revision identity within one project.
//
// Implements: J-03@1/AC-05.
type revisionKey struct {
	kind, identifier string
	version          int
}

// Project owns an exclusively locked database, runtime, named roots, and staged revisions.
// Close releases storage; Save is the only operation committing in-memory edits.
// All project and runtime operations require serialized use by one owner.
//
// Implements: J-03@1, J-15@1/AC-03.
type Project struct {
	db             *bolt.DB
	runtime        *object.Runtime
	roots          map[string]*object.Object
	revisions      map[revisionKey]Revision
	bindings       object.Bindings
	builder        BindingBuilder
	generation     uint64
	mcpConnections []mcp.Definition
}

// Create exclusively creates a project at an explicit path and commits an empty runtime.
// Existing files are never replaced; failure removes only the newly created file.
//
// Implements: J-03@1/AC-01, J-03@1/AC-07.
func Create(path string, bindings object.Bindings) (*Project, error) {
	return CreateWithBindingBuilder(path, bindings, nil)
}

// CreateWithBindingBuilder creates a project whose future restores can reconstruct trusted source methods.
// The original Create API remains native-only and unchanged in behavior.
//
// Implements: J-06@1/AC-08, J-11@5/AC-17.
func CreateWithBindingBuilder(path string, bindings object.Bindings, builder BindingBuilder) (*Project, error) {
	if path == "" {
		return nil, fmt.Errorf("create project: empty path")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(absolute, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(absolute)
		return nil, err
	}
	p, err := connect(absolute, bindings, false)
	if err != nil {
		os.Remove(absolute)
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			p.Close()
			os.Remove(absolute)
		}
	}()
	p.builder = builder
	p.runtime = classlib.NewRuntime()
	snapshot, err := p.runtime.Capture(nil)
	if err != nil {
		return nil, err
	}
	data, err := encode(snapshot)
	if err != nil {
		return nil, err
	}
	err = p.db.Update(func(tx *bolt.Tx) error {
		meta, err := tx.CreateBucket([]byte("project"))
		if err != nil {
			return err
		}
		if _, err := tx.CreateBucket([]byte("revisions")); err != nil {
			return err
		}
		if err := meta.Put([]byte("format"), []byte(storageFormat)); err != nil {
			return err
		}
		if err := putNumber(meta, "schema", schemaVersion); err != nil {
			return err
		}
		return writeState(meta, p.ID(), 1, data)
	})
	if err != nil {
		return nil, fmt.Errorf("create project state: %w", err)
	}
	p.generation = 1
	success = true
	return p, nil
}

// openExisting prevents bbolt from implicitly creating a missing database.
//
// Implements: J-03@1/AC-01, J-03@1/AC-08.
func openExisting(path string, flag int, permission os.FileMode) (*os.File, error) {
	return os.OpenFile(path, flag&^os.O_CREATE, permission)
}

// connect opens a database with a bounded file-lock wait and synchronous commits.
//
// Implements: J-03@1/AC-01, J-03@1/AC-08.
func connect(path string, bindings object.Bindings, readOnly bool) (*Project, error) {
	db, err := bolt.Open(path, 0600, &bolt.Options{ReadOnly: readOnly, Timeout: time.Second, OpenFile: openExisting})
	if err != nil {
		if errors.Is(err, bolterrors.ErrTimeout) {
			return nil, fmt.Errorf("open project: %w: %w", ErrLocked, err)
		}
		return nil, fmt.Errorf("open bbolt project: %w", err)
	}
	registry := make(object.Bindings, len(bindings))
	for k, v := range bindings {
		registry[k] = v
	}
	return &Project{db: db, roots: make(map[string]*object.Object), revisions: make(map[revisionKey]Revision), bindings: registry}, nil
}

// Open validates an existing database read-only before acquiring its writable handle.
// It never creates a missing file, migrates a schema, or exposes a partially restored runtime.
// Another owner's open handle causes ErrLocked after a bounded wait.
//
// Implements: J-03@1/AC-01, J-03@1/AC-08.
func Open(path string, bindings object.Bindings) (*Project, error) {
	return OpenWithBindingBuilder(path, bindings, nil)
}

// OpenWithBindingBuilder validates and opens a project using trusted bindings rebuilt from stored revisions.
// Source is compiled before Restore but never evaluated during Open.
//
// Implements: J-06@1/AC-08.
func OpenWithBindingBuilder(path string, bindings object.Bindings, builder BindingBuilder) (*Project, error) {
	if path == "" {
		return nil, fmt.Errorf("open project: empty path")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("open project: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("%w: project must be a nonempty regular file", ErrData)
	}
	candidate, err := connect(absolute, bindings, true)
	if err != nil {
		return nil, err
	}
	candidate.builder = builder
	validationErr := candidate.load()
	closeErr := candidate.Close()
	if err := errors.Join(validationErr, closeErr); err != nil {
		return nil, fmt.Errorf("validate project: %w", err)
	}
	p, err := connect(absolute, bindings, false)
	if err != nil {
		return nil, err
	}
	p.builder = builder
	// Revalidate after the lock transition so changes between the two opens are not trusted.
	if err := p.load(); err != nil {
		p.Close()
		return nil, fmt.Errorf("open project: %w", err)
	}
	return p, nil
}

// load reads one consistent transaction and validates metadata, graph state, and revisions.
//
// Implements: J-03@1/AC-01, J-03@1/AC-08, J-11@5/AC-17, J-15@1/AC-03.
func (p *Project) load() error {
	return p.db.View(func(tx *bolt.Tx) error {
		meta, revisions, err := layout(tx)
		if err != nil {
			return err
		}
		generation, err := readNumber(meta, "generation")
		if err != nil {
			return err
		}
		if generation == 0 {
			return fmt.Errorf("%w: zero save generation", ErrData)
		}
		snapshot, err := decode(meta.Get([]byte("snapshot")))
		if err != nil {
			return err
		}
		if snapshot.Scope != string(meta.Get([]byte("scope"))) {
			return fmt.Errorf("%w: project scope mismatch", ErrData)
		}
		loaded := make([]Revision, 0)
		if err := revisions.ForEach(func(key, value []byte) error {
			revision, err := readRevision(key, value)
			if err != nil {
				return err
			}
			loaded = append(loaded, revision)
			return nil
		}); err != nil {
			return err
		}
		for _, revision := range loaded {
			if err := p.PutRevision(revision); err != nil {
				return fmt.Errorf("%w: %w", ErrData, err)
			}
		}
		registry, err := p.bindingRegistry()
		if err != nil {
			return fmt.Errorf("%w: source bindings: %w", ErrData, err)
		}
		r, roots, err := classlib.Restore(snapshot, registry)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrData, err)
		}
		if err := p.loadMCP(meta); err != nil {
			return err
		}
		p.runtime, p.roots, p.generation = r, roots, generation
		return nil
	})
}

// ID returns the durable project identifier that scopes object and class IDs.
//
// Implements: J-03@1/AC-03.
func (p *Project) ID() string { return p.runtime.Scope() }

// Runtime returns the project's runtime for serialized host execution.
//
// Implements: J-03@1/AC-01, J-03@1/AC-03.
func (p *Project) Runtime() *object.Runtime { return p.runtime }

// IsOpen reports whether the handle still owns its storage resources.
// It requires serialized access, like all other project operations.
//
// Implements: J-04@1/AC-01, J-04@1/AC-07.
func (p *Project) IsOpen() bool { return p.db != nil }

// Root returns the named object and whether it exists.
//
// Implements: J-03@1/AC-01, J-03@1/AC-03.
func (p *Project) Root(name string) (*object.Object, bool) { o, ok := p.roots[name]; return o, ok }

// RootNames returns the staged root names in deterministic order.
//
// Implements: J-10@1/AC-04.
func (p *Project) RootNames() []string {
	names := make([]string, 0, len(p.roots))
	for name := range p.roots {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// SetRoot stages a named root after validating its name and runtime ownership.
//
// Implements: J-03@1/AC-01, J-03@1/AC-03.
func (p *Project) SetRoot(name string, value *object.Object) error {
	if p.db == nil {
		return ErrClosed
	}
	if name == "" || strings.TrimSpace(name) != name {
		return fmt.Errorf("%w: invalid root name", ErrData)
	}
	if !p.runtime.Owns(value) {
		return object.ErrObject
	}
	p.roots[name] = value
	return nil
}

// DeleteRoot removes a staged root without recycling identities or deleting revisions.
//
// Implements: J-03@1/AC-01, J-03@1/AC-03.
func (p *Project) DeleteRoot(name string) error {
	if p.db == nil {
		return ErrClosed
	}
	delete(p.roots, name)
	return nil
}

// PutRevision stages an immutable revision; an identical repeat is idempotent.
//
// Implements: J-03@1/AC-05, J-11@1/AC-01, J-19@1/AC-13.
func (p *Project) PutRevision(revision Revision) error {
	if p.db == nil {
		return ErrClosed
	}
	if revision.Kind == "context" {
		revision.Kind = "brief"
	}
	if err := validateRevision(revision); err != nil {
		return err
	}
	key := revisionKey{revision.Kind, revision.Identifier, revision.Version}
	if existing, ok := p.revisions[key]; ok && existing != revision {
		return fmt.Errorf("%w: immutable %s %s@%d", ErrConflict, revision.Kind, revision.Identifier, revision.Version)
	}
	p.revisions[key] = revision
	return nil
}

// Revision retrieves a staged or committed definition by its immutable identity.
//
// Implements: J-03@1/AC-05.
func (p *Project) Revision(kind, identifier string, version int) (Revision, bool) {
	if kind == "context" {
		kind = "brief"
	}
	revision, ok := p.revisions[revisionKey{kind, identifier, version}]
	return revision, ok
}

// Revisions returns detached immutable revisions in deterministic identity order.
//
// Implements: J-06@1/AC-03, J-06@1/AC-08.
func (p *Project) Revisions() []Revision {
	out := make([]Revision, 0, len(p.revisions))
	for _, revision := range p.revisions {
		out = append(out, revision)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].Identifier != out[j].Identifier {
			return out[i].Identifier < out[j].Identifier
		}
		return out[i].Version < out[j].Version
	})
	return out
}

// Save atomically commits the graph, roots, high-water mark, and all revisions.
// Failures roll back database writes; unsaved in-memory edits remain available.
//
// Implements: J-03@1/AC-05, J-03@1/AC-07, J-11@5/AC-17, J-15@1/AC-03.
func (p *Project) Save() error {
	if p.db == nil {
		return ErrClosed
	}
	snapshot, err := p.runtime.Capture(p.roots)
	if err != nil {
		return fmt.Errorf("save project: %w", err)
	}
	registry, err := p.bindingRegistry()
	if err != nil {
		return fmt.Errorf("validate source bindings: %w", err)
	}
	if _, _, err := classlib.Restore(snapshot, registry); err != nil {
		return fmt.Errorf("validate save: %w", err)
	}
	data, err := encode(snapshot)
	if err != nil {
		return err
	}
	if p.generation == ^uint64(0) {
		return fmt.Errorf("%w: save generation exhausted", ErrData)
	}
	err = p.db.Update(func(tx *bolt.Tx) error {
		meta, revisions, err := layout(tx)
		if err != nil {
			return err
		}
		generation, err := readNumber(meta, "generation")
		if err != nil {
			return err
		}
		if generation != p.generation || string(meta.Get([]byte("scope"))) != p.ID() {
			return fmt.Errorf("%w: project metadata differs from its owner", ErrConflict)
		}
		if err := writeState(meta, p.ID(), generation+1, data); err != nil {
			return err
		}
		if err := p.saveMCP(meta); err != nil {
			return err
		}
		for _, revision := range p.revisions {
			key := revisionStorageKey(revision)
			if stored := revisions.Get(key); stored != nil {
				existing, err := readRevision(key, stored)
				if err != nil {
					return err
				}
				if existing != revision {
					return fmt.Errorf("%w: immutable %s %s@%d differs", ErrConflict, revision.Kind, revision.Identifier, revision.Version)
				}
				continue
			}
			if revision.Kind == "brief" {
				revision.Kind = "context"
			}
			value, err := encodeValue(revision)
			if err != nil {
				return err
			}
			if err := revisions.Put(key, value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save project: %w", err)
	}
	p.generation++
	return nil
}

// bindingRegistry combines immutable native registrations with source bindings rebuilt from staged revisions.
//
// Implements: J-06@1/AC-08.
func (p *Project) bindingRegistry() (object.Bindings, error) {
	registry := make(object.Bindings, len(p.bindings))
	for key, adapter := range p.bindings {
		registry[key] = adapter
	}
	if p.builder == nil {
		return registry, nil
	}
	revisions := make([]Revision, 0, len(p.revisions))
	for _, revision := range p.revisions {
		revisions = append(revisions, revision)
	}
	built, err := p.builder(revisions)
	if err != nil {
		return nil, err
	}
	for key, adapter := range built {
		if _, exists := registry[key]; exists {
			return nil, fmt.Errorf("%w: source binding collides with native binding %q@%d", ErrData, key.Name, key.Version)
		}
		registry[key] = adapter
	}
	return registry, nil
}

// Close releases the project's storage resources and file lock; repeated calls are harmless.
// It does not save pending edits.
//
// Implements: J-03@1/AC-01, J-03@1/AC-08.
func (p *Project) Close() error {
	if p.db == nil {
		return nil
	}
	db := p.db
	p.db = nil
	return db.Close()
}

// validateRevision checks the supported definition kinds and immutable identity fields.
//
// Implements: J-03@1/AC-05, J-11@1/AC-01.
func validateRevision(revision Revision) error {
	if (revision.Kind != "query" && revision.Kind != "agent" && revision.Kind != "brief") || revision.Identifier == "" || strings.TrimSpace(revision.Identifier) != revision.Identifier || revision.Version <= 0 {
		return fmt.Errorf("%w: revision requires query, agent, or brief kind, identifier, and positive version", ErrData)
	}
	return nil
}
