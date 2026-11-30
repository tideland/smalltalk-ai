// Package project stores complete local projects in versioned SQLite databases.
// It depends on the object snapshot boundary; the object core has no SQL dependency.
// Runtime use and all project operations require serialized access by one owner.
package project

import (
	"bytes"
	"database/sql"
	"encoding/gob"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
	_ "modernc.org/sqlite"
)

// Storage errors distinguish closed handles, unsupported schemas, malformed data, and conflicting updates.
var (
	ErrClosed   = errors.New("project is closed")
	ErrSchema   = errors.New("unsupported project schema")
	ErrData     = errors.New("invalid project data")
	ErrConflict = errors.New("project update conflicts with committed state")
)

const schemaVersion = 1

// Revision is an immutable query or agent text definition identified by kind, identifier, and version.
// Text is stored exactly, including empty content and arbitrary bytes, without execution.
type Revision struct {
	Kind       string
	Identifier string
	Version    int
	Text       string
}

// revisionKey scopes an immutable revision identity within one project.
type revisionKey struct {
	kind, identifier string
	version          int
}

// Project owns a database handle, runtime, named roots, and staged revisions.
// Close releases storage; Save is the only operation committing in-memory edits.
// Use one owner per database path; stale saves from additional handles are rejected.
type Project struct {
	db         *sql.DB
	runtime    *object.Runtime
	roots      map[string]*object.Object
	revisions  map[revisionKey]Revision
	bindings   object.Bindings
	generation int64
}

// Create exclusively creates a project at an explicit path and commits an empty runtime.
// Existing files are never replaced; failure removes only the newly created file.
func Create(path string, bindings object.Bindings) (*Project, error) {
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
	if err = file.Close(); err != nil {
		os.Remove(absolute)
		return nil, err
	}
	p, err := connect(absolute, bindings)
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
	p.runtime = object.NewRuntime()
	snapshot, err := p.runtime.Capture(nil)
	if err != nil {
		return nil, err
	}
	data, err := encode(snapshot)
	if err != nil {
		return nil, err
	}
	tx, err := p.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`CREATE TABLE project (singleton INTEGER PRIMARY KEY CHECK (singleton = 1), scope TEXT NOT NULL, generation INTEGER NOT NULL CHECK (generation > 0), snapshot BLOB NOT NULL)`,
		`CREATE TABLE revisions (kind TEXT NOT NULL CHECK (kind IN ('query', 'agent')), identifier TEXT NOT NULL, version INTEGER NOT NULL CHECK (version > 0), content BLOB NOT NULL, PRIMARY KEY (kind, identifier, version))`,
		`PRAGMA user_version = 1`,
	} {
		if _, err = tx.Exec(statement); err != nil {
			return nil, fmt.Errorf("create project schema: %w", err)
		}
	}
	if _, err = tx.Exec("INSERT INTO project VALUES (1, ?, 1, ?)", p.ID(), data); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	p.generation = 1
	success = true
	return p, nil
}

// connect opens an existing file without SQLite's implicit create behavior.
func connect(path string, bindings object.Bindings) (*Project, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath}
	q := u.Query()
	q.Set("mode", "rw")
	q.Set("_pragma", "busy_timeout(1000)")
	q.Add("_pragma", "synchronous(FULL)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("open project: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open project: %w", err)
	}
	registry := make(object.Bindings, len(bindings))
	for k, v := range bindings {
		registry[k] = v
	}
	return &Project{db: db, roots: make(map[string]*object.Object), revisions: make(map[revisionKey]Revision), bindings: registry}, nil
}

// Open loads an existing project and validates all data before exposing its runtime.
// It never creates a missing file or upgrades an unsupported schema.
func Open(path string, bindings object.Bindings) (*Project, error) {
	if path == "" {
		return nil, fmt.Errorf("open project: empty path")
	}
	p, err := connect(path, bindings)
	if err != nil {
		return nil, err
	}
	if err := p.load(); err != nil {
		p.Close()
		return nil, fmt.Errorf("open project: %w", err)
	}
	return p, nil
}

// load reads one consistent transaction and validates snapshots, metadata, and revisions.
func (p *Project) load() error {
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read schema: %w", err)
	}
	if version != schemaVersion {
		return fmt.Errorf("%w: found %d, supported %d", ErrSchema, version, schemaVersion)
	}
	var data []byte
	var scope string
	var count int
	if err := tx.QueryRow("SELECT count(*) FROM project").Scan(&count); err != nil {
		return fmt.Errorf("%w: metadata: %w", ErrData, err)
	}
	if count != 1 {
		return fmt.Errorf("%w: expected exactly one project record", ErrData)
	}
	if err := tx.QueryRow("SELECT scope, generation, snapshot FROM project WHERE singleton = 1").Scan(&scope, &p.generation, &data); err != nil {
		return fmt.Errorf("%w: metadata: %w", ErrData, err)
	}
	if p.generation <= 0 {
		return fmt.Errorf("%w: invalid generation", ErrData)
	}
	snapshot, err := decode(data)
	if err != nil {
		return err
	}
	if snapshot.Scope != scope {
		return fmt.Errorf("%w: project scope mismatch", ErrData)
	}
	runtime, roots, err := object.Restore(snapshot, p.bindings)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrData, err)
	}
	rows, err := tx.Query("SELECT kind, identifier, version, content FROM revisions")
	if err != nil {
		return fmt.Errorf("%w: revisions: %w", ErrData, err)
	}
	defer rows.Close()
	for rows.Next() {
		var revision Revision
		var content []byte
		if err := rows.Scan(&revision.Kind, &revision.Identifier, &revision.Version, &content); err != nil {
			return fmt.Errorf("%w: revision: %w", ErrData, err)
		}
		revision.Text = string(content)
		if _, exists := p.Revision(revision.Kind, revision.Identifier, revision.Version); exists {
			return fmt.Errorf("%w: duplicate revision %s %s@%d", ErrData, revision.Kind, revision.Identifier, revision.Version)
		}
		if err := p.PutRevision(revision); err != nil {
			return fmt.Errorf("%w: %w", ErrData, err)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.runtime, p.roots = runtime, roots
	return nil
}

// ID returns the durable project identifier that scopes object and class IDs.
func (p *Project) ID() string { return p.runtime.Scope() }

// Runtime returns the project's runtime for serialized host execution.
func (p *Project) Runtime() *object.Runtime { return p.runtime }

// Root returns the named object and whether it exists.
func (p *Project) Root(name string) (*object.Object, bool) { o, ok := p.roots[name]; return o, ok }

// SetRoot stages a named root after validating its name and runtime ownership.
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
func (p *Project) DeleteRoot(name string) error {
	if p.db == nil {
		return ErrClosed
	}
	delete(p.roots, name)
	return nil
}

// PutRevision stages an immutable revision; an identical repeat is idempotent.
func (p *Project) PutRevision(revision Revision) error {
	if p.db == nil {
		return ErrClosed
	}
	if (revision.Kind != "query" && revision.Kind != "agent") || revision.Identifier == "" || strings.TrimSpace(revision.Identifier) != revision.Identifier || revision.Version <= 0 {
		return fmt.Errorf("%w: revision requires query/agent kind, identifier, and positive version", ErrData)
	}
	key := revisionKey{revision.Kind, revision.Identifier, revision.Version}
	if existing, ok := p.revisions[key]; ok && existing.Text != revision.Text {
		return fmt.Errorf("%w: immutable %s %s@%d", ErrConflict, revision.Kind, revision.Identifier, revision.Version)
	}
	p.revisions[key] = revision
	return nil
}

// Revision retrieves a staged or committed definition by its immutable identity.
func (p *Project) Revision(kind, identifier string, version int) (Revision, bool) {
	revision, ok := p.revisions[revisionKey{kind, identifier, version}]
	return revision, ok
}

// Save atomically commits the graph, roots, high-water mark, and all revisions.
// Failures roll back database writes; unsaved in-memory edits remain available.
func (p *Project) Save() error {
	if p.db == nil {
		return ErrClosed
	}
	snapshot, err := p.runtime.Capture(p.roots)
	if err != nil {
		return fmt.Errorf("save project: %w", err)
	}
	if _, _, err := object.Restore(snapshot, p.bindings); err != nil {
		return fmt.Errorf("validate save: %w", err)
	}
	data, err := encode(snapshot)
	if err != nil {
		return err
	}
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE project SET snapshot = ?, generation = generation + 1 WHERE singleton = 1 AND scope = ? AND generation = ?", data, p.ID(), p.generation)
	if err != nil {
		return fmt.Errorf("save project state: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return fmt.Errorf("%w: reopen before saving stale project", ErrConflict)
	}
	for _, revision := range p.revisions {
		_, err := tx.Exec("INSERT INTO revisions (kind, identifier, version, content) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING", revision.Kind, revision.Identifier, revision.Version, []byte(revision.Text))
		if err != nil {
			return fmt.Errorf("save revision: %w", err)
		}
		var content []byte
		if err := tx.QueryRow("SELECT content FROM revisions WHERE kind = ? AND identifier = ? AND version = ?", revision.Kind, revision.Identifier, revision.Version).Scan(&content); err != nil {
			return err
		}
		if string(content) != revision.Text {
			return fmt.Errorf("%w: stored revision differs", ErrConflict)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit project: %w", err)
	}
	p.generation++
	return nil
}

// Close releases the project's storage resources; repeated calls are harmless.
// It does not save pending edits.
func (p *Project) Close() error {
	if p.db == nil {
		return nil
	}
	db := p.db
	p.db = nil
	return db.Close()
}

// encode preserves arbitrary Go string bytes in a versioned snapshot blob.
func encode(snapshot object.Snapshot) ([]byte, error) {
	var buffer bytes.Buffer
	if err := gob.NewEncoder(&buffer).Encode(snapshot); err != nil {
		return nil, fmt.Errorf("encode snapshot: %w", err)
	}
	return buffer.Bytes(), nil
}

// decode rejects malformed encodings and trailing records before graph restoration.
func decode(data []byte) (object.Snapshot, error) {
	var snapshot object.Snapshot
	reader := bytes.NewReader(data)
	decoder := gob.NewDecoder(reader)
	if err := decoder.Decode(&snapshot); err != nil {
		return snapshot, fmt.Errorf("%w: decode snapshot: %w", ErrData, err)
	}
	if reader.Len() != 0 {
		return snapshot, fmt.Errorf("%w: trailing snapshot data", ErrData)
	}
	return snapshot, nil
}
