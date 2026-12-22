package project

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/object"
	bolt "go.etcd.io/bbolt"
)

// testBindings builds adapters that capture only the destination runtime.
//
// Implements: J-03@1.
func testBindings() object.Bindings {
	return object.Bindings{
		{Name: "object.equal", Version: 1}: {Arity: 1, Bind: func(r *object.Runtime) object.NativeMethod {
			return func(a *object.Activation) (*object.Object, error) { return r.Boolean(true), nil }
		}},
		{Name: "query.source", Version: 1}: {Arity: 1, Bind: func(r *object.Runtime) object.NativeMethod {
			return func(a *object.Activation) (*object.Object, error) {
				value, err := a.Argument(0)
				if err != nil {
					return nil, err
				}
				return value, a.SetSlot("source", value)
			}
		}},
		{Name: "query.execute", Version: 1}: {Arity: 0, Bind: func(r *object.Runtime) object.NativeMethod {
			return func(a *object.Activation) (*object.Object, error) {
				value, err := a.Slot("source")
				if err != nil {
					return nil, err
				}
				result := r.Dictionary()
				_, err = r.Send(result, "at:put:", r.String("source"), value)
				return result, err
			}
		}},
		{Name: "query.intrude", Version: 1}: {Arity: 0, Bind: func(r *object.Runtime) object.NativeMethod {
			return func(a *object.Activation) (*object.Object, error) { return a.Slot("source") }
		}},
	}
}

// require fails the test immediately on an unexpected error.
//
// Implements: J-03@1.
func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// send dispatches a fixture message and fails on unexpected errors.
//
// Implements: J-03@1.
func send(t *testing.T, r *object.Runtime, receiver *object.Object, selector string, args ...*object.Object) *object.Object {
	t.Helper()
	value, err := r.Send(receiver, selector, args...)
	require(t, err)
	return value
}

// root retrieves a required named root.
//
// Implements: J-03@1.
func root(t *testing.T, p *Project, name string) *object.Object {
	t.Helper()
	value, ok := p.Root(name)
	if !ok {
		t.Fatalf("missing root %q", name)
	}
	return value
}

// fixture populates all persistent graph forms, native inheritance, revisions, and retired identities.
//
// Implements: J-03@1.
func fixture(t *testing.T, p *Project) {
	t.Helper()
	r := p.Runtime()
	base, _ := r.Class("Object")
	require(t, r.DefineBoundMethod(base, "=", object.Binding{Name: "object.equal", Version: 1}, testBindings()))
	_, err := r.NewClass("Uninstantiated", base, "unused")
	require(t, err)
	query, err := r.NewClass("Query", base, "source")
	require(t, err)
	child, err := r.NewClass("ConcreteQuery", query, "own")
	require(t, err)
	for selector, name := range map[string]string{"source:": "query.source", "execute": "query.execute"} {
		require(t, r.DefineBoundMethod(query, selector, object.Binding{Name: name, Version: 1}, testBindings()))
	}
	require(t, r.DefineBoundMethod(child, "intrude", object.Binding{Name: "query.intrude", Version: 1}, testBindings()))
	q, err := r.New(child)
	require(t, err)
	source := r.String("exact\x00query\xff\n")
	send(t, r, q, "source:", source)
	d, set, order := r.Dictionary(), r.Set(), r.OrderedCollection()
	equal1, equal2 := r.Integer(-42), r.Integer(-42)
	ordinary1, err := r.New(base)
	require(t, err)
	ordinary2, err := r.New(base)
	require(t, err)
	send(t, r, d, "at:put:", q, source)
	send(t, r, d, "at:put:", d, set)
	send(t, r, d, "at:put:", ordinary1, r.Boolean(true))
	send(t, r, d, "at:put:", ordinary2, r.Boolean(false))
	send(t, r, d, "at:put:", equal1, source)
	send(t, r, d, "at:put:", equal2, q)
	for _, value := range []*object.Object{set, d, q, r.Nil(), r.Boolean(true), r.Boolean(false), equal1, equal2} {
		send(t, r, set, "add:", value)
	}
	for _, value := range []*object.Object{q, source, q, order, d, set, equal1, equal2} {
		send(t, r, order, "add:", value)
	}
	for name, value := range map[string]*object.Object{"query": q, "source": source, "dictionary": d, "set": set, "order": order, "equal1": equal1, "equal2": equal2, "ordinary1": ordinary1, "ordinary2": ordinary2} {
		require(t, p.SetRoot(name, value))
	}
	for _, rev := range []Revision{{Kind: "query", Identifier: "Q-03", Version: 1, Text: "first\x00\xff\r\n"}, {Kind: "query", Identifier: "Q-03", Version: 2, Text: "second\n"}, {Kind: "agent", Identifier: "Q-03", Version: 1, Text: ""}} {
		require(t, p.PutRevision(rev))
	}
	retired := r.String("unreachable")
	evidence := fmt.Sprintf("%s/%d/%d/%d/%d", p.ID(), q.ID(), query.ID(), child.ID(), retired.ID())
	require(t, p.PutRevision(Revision{Kind: "agent", Identifier: "identity-evidence", Version: 1, Text: evidence}))
	require(t, p.Save())
}

// assertFixture checks graph identity, equality, private slots, singleton roles, and destination ownership.
//
// Implements: J-03@1.
func assertFixture(t *testing.T, p *Project) {
	t.Helper()
	r := p.Runtime()
	q, source := root(t, p, "query"), root(t, p, "source")
	d, set, order := root(t, p, "dictionary"), root(t, p, "set"), root(t, p, "order")
	if _, exists := r.Class("Uninstantiated"); !exists {
		t.Fatal("uninstantiated class lost")
	}
	if send(t, r, root(t, p, "ordinary1"), "=", root(t, p, "ordinary2")) != r.Boolean(true) {
		t.Fatal("custom equality binding lost")
	}
	if text, ok := source.Text(); !ok || text != "exact\x00query\xff\n" {
		t.Fatal("source bytes changed")
	}
	if send(t, r, d, "at:", q) != source || send(t, r, d, "at:", d) != set {
		t.Fatal("dictionary sharing/cycle lost")
	}
	if send(t, r, d, "at:", root(t, p, "ordinary1")) != r.Boolean(true) || send(t, r, d, "at:", root(t, p, "ordinary2")) != r.Boolean(false) {
		t.Fatal("identity keys or singleton roles lost")
	}
	if send(t, r, d, "at:", r.Integer(-42)) != q {
		t.Fatal("primitive equality changed")
	}
	for _, value := range []*object.Object{set, d, q, r.Nil(), r.Boolean(true), r.Boolean(false), r.Integer(-42)} {
		if send(t, r, set, "includes:", value) != r.Boolean(true) {
			t.Fatal("set element missing")
		}
	}
	if size, _ := send(t, r, set, "size").Integer(); size != 7 {
		t.Fatalf("set size = %d", size)
	}
	for index, expected := range []*object.Object{q, source, q, order, d, set, root(t, p, "equal1"), root(t, p, "equal2")} {
		if send(t, r, order, "at:", r.Integer(int64(index+1))) != expected {
			t.Fatal("sequence identity/order/duplicates changed")
		}
	}
	if root(t, p, "equal1") == root(t, p, "equal2") || root(t, p, "equal1").ID() == root(t, p, "equal2").ID() {
		t.Fatal("equal primitive objects merged")
	}
	result := send(t, r, q, "execute")
	if !r.Owns(result) || send(t, r, result, "at:", r.String("source")) != source {
		t.Fatal("native method rebound incorrectly")
	}
	if _, err := r.Send(q, "intrude"); !errors.Is(err, object.ErrSlot) {
		t.Fatalf("private slot intrusion: %v", err)
	}
	revision, ok := p.Revision("query", "Q-03", 1)
	if !ok || revision.Text != "first\x00\xff\r\n" {
		t.Fatal("revision text changed")
	}
	revision, ok = p.Revision("query", "Q-03", 2)
	if !ok || revision.Text != "second\n" {
		t.Fatal("revision v2 missing")
	}
	revision, ok = p.Revision("agent", "Q-03", 1)
	if !ok || revision.Text != "" {
		t.Fatal("agent revision missing")
	}
	evidence, _ := p.Revision("agent", "identity-evidence", 1)
	parts := strings.Split(evidence.Text, "/")
	if len(parts) != 5 || parts[0] != p.ID() {
		t.Fatal("project scope changed")
	}
	for i, id := range []object.ID{q.ID(), q.Class().Superclass().ID(), q.Class().ID()} {
		if parts[i+1] != strconv.FormatUint(uint64(id), 10) {
			t.Fatal("stable identity changed")
		}
	}
	high, err := strconv.ParseUint(parts[4], 10, 64)
	require(t, err)
	if uint64(r.String("fresh").ID()) <= high {
		t.Fatal("retired identity reused")
	}
	if _, err := r.Send(q, "source:", object.NewRuntime().Nil()); !errors.Is(err, object.ErrObject) {
		t.Fatal("foreign runtime argument accepted")
	}
	snapshot, err := r.Capture(p.roots)
	require(t, err)
	for _, state := range snapshot.Objects {
		if state.ID == d.ID() {
			found := false
			for _, entry := range state.Entries {
				if entry.Key == root(t, p, "equal2").ID() {
					t.Fatal("dictionary replaced the first equal key object")
				}
				if entry.Key == root(t, p, "equal1").ID() {
					found = true
				}
			}
			if !found {
				t.Fatal("dictionary lost its actual primitive key")
			}
		}
	}
	for _, c := range snapshot.Classes {
		if c.Name == "ConcreteQuery" && (len(c.Slots) != 1 || c.Slots[0] != "own") {
			t.Fatal("declared layout lost")
		}
	}
}

// TestRoundTrip verifies save/reopen, graph semantics, and ownership across distinct runtime instances.
//
// Verifies: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-05.
func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project ?#%.db")
	p, err := Create(path, testBindings())
	require(t, err)
	fixture(t, p)
	old := p.Runtime()
	oldQuery := root(t, p, "query")
	require(t, p.Close())
	require(t, p.Close())
	p, err = Open(path, testBindings())
	require(t, err)
	defer p.Close()
	assertFixture(t, p)
	if p.Runtime() == old || p.Runtime().Owns(oldQuery) {
		t.Fatal("old runtime retained")
	}
	if err := p.SetRoot("foreign", oldQuery); !errors.Is(err, object.ErrObject) {
		t.Fatal("foreign root accepted")
	}
	require(t, p.Save())
	require(t, p.Close())
	p, err = Open(path, testBindings())
	require(t, err)
	defer p.Close()
	assertFixture(t, p)
}

// TestProcessRestart runs creation and restoration in separate processes with no shared memory.
//
// Verifies: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-05.
func TestProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")
	for _, phase := range []string{"write", "read"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRestartChild$", "-test.v")
		cmd.Env = append(os.Environ(), "J03_RESTART_PATH="+path, "J03_RESTART_PHASE="+phase, "PATH=")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s process: %v\n%s", phase, err, output)
		}
		t.Logf("%s process: %s", phase, output)
	}
}

// TestRestartChild performs one restart phase only when explicitly invoked by its parent test.
//
// Verifies: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-05.
func TestRestartChild(t *testing.T) {
	path := os.Getenv("J03_RESTART_PATH")
	if path == "" {
		t.Skip("subprocess helper")
	}
	var p *Project
	var err error
	if os.Getenv("J03_RESTART_PHASE") == "write" {
		p, err = Create(path, testBindings())
		require(t, err)
		fixture(t, p)
	} else {
		p, err = Open(path, testBindings())
		require(t, err)
		assertFixture(t, p)
	}
	require(t, p.Close())
}

// committedState reads a copy of the committed graph and its save generation.
//
// Implements: J-03@1.
func committedState(t *testing.T, p *Project) ([]byte, uint64) {
	t.Helper()
	var data []byte
	var generation uint64
	require(t, p.db.View(func(tx *bolt.Tx) error {
		meta := tx.Bucket([]byte("project"))
		data = bytes.Clone(meta.Get([]byte("snapshot")))
		var err error
		generation, err = readNumber(meta, "generation")
		return err
	}))
	return data, generation
}

// storeRevision installs controlled committed data to force a conflict during a later save.
//
// Implements: J-03@1.
func storeRevision(t *testing.T, p *Project, revision Revision) {
	t.Helper()
	value, err := encodeValue(revision)
	require(t, err)
	require(t, p.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("revisions")).Put(revisionStorageKey(revision), value)
	}))
}

// TestAtomicFailure forces an immutable revision conflict after the transaction writes graph metadata.
//
// Verifies: J-03@1/AC-06, J-03@1/AC-07.
func TestAtomicFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atomic.db")
	p, err := Create(path, testBindings())
	require(t, err)
	defer p.Close()
	fixture(t, p)
	otherPath := filepath.Join(t.TempDir(), "unaffected.db")
	other, err := Create(otherPath, testBindings())
	require(t, err)
	fixture(t, other)
	require(t, other.Close())
	// This valid committed revision is absent from the staged map. Save encounters it only after writing the new graph and generation.
	storeRevision(t, p, Revision{Kind: "query", Identifier: "fail", Version: 1, Text: "committed definition"})
	oldBlob, generation := committedState(t, p)
	require(t, p.SetRoot("source", p.Runtime().String("new unsaved source")))
	require(t, p.DeleteRoot("query"))
	require(t, p.PutRevision(Revision{Kind: "query", Identifier: "fail", Version: 1, Text: "conflicting definition"}))
	require(t, p.PutRevision(Revision{Kind: "agent", Identifier: "new-during-failure", Version: 1, Text: "unsaved revision"}))
	if err := p.Save(); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected deterministic conflict after graph writes: %v", err)
	}
	newBlob, newGeneration := committedState(t, p)
	if !bytes.Equal(oldBlob, newBlob) || generation != newGeneration {
		t.Fatal("partial graph, allocation state, or generation committed")
	}
	if text, _ := root(t, p, "source").Text(); text != "new unsaved source" {
		t.Fatal("memory edit unexpectedly reverted")
	}
	require(t, p.Close())
	reopened, err := Open(path, testBindings())
	require(t, err)
	defer reopened.Close()
	assertFixture(t, reopened)
	revision, ok := reopened.Revision("query", "fail", 1)
	if !ok || revision.Text != "committed definition" {
		t.Fatal("conflicting revision replaced committed text")
	}
	if _, exists := reopened.Revision("agent", "new-during-failure", 1); exists {
		t.Fatal("failed transaction partially committed a new revision")
	}
	other, err = Open(otherPath, testBindings())
	require(t, err)
	defer other.Close()
	assertFixture(t, other)
	require(t, reopened.SetRoot("retry", reopened.Runtime().String("successful retry")))
	require(t, reopened.Save())
	require(t, reopened.Close())
	reopened, err = Open(path, testBindings())
	require(t, err)
	defer reopened.Close()
	if text, _ := root(t, reopened, "retry").Text(); text != "successful retry" {
		t.Fatal("retry failed to persist")
	}
}

// TestLifecycleAndRevisions covers explicit paths, empty projects, immutable versions, and closed handles.
//
// Verifies: J-03@1/AC-01, J-03@1/AC-05, J-03@1/AC-08.
func TestLifecycleAndRevisions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.db")
	if p, err := Open(path, nil); p != nil || err == nil {
		t.Fatal("open created missing database")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("missing path was created")
	}
	p, err := Create(path, nil)
	require(t, err)
	if duplicate, err := Create(path, nil); duplicate != nil || !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate create: %v", err)
	}
	id := p.ID()
	require(t, p.Close())
	p, err = Open(path, nil)
	require(t, err)
	defer p.Close()
	if id != p.ID() {
		t.Fatal("empty project scope changed")
	}
	revision := Revision{Kind: "query", Identifier: "Q", Version: 1, Text: "exact\x00\xff"}
	require(t, p.PutRevision(revision))
	require(t, p.PutRevision(revision))
	revision.Text = "conflict"
	if err := p.PutRevision(revision); !errors.Is(err, ErrConflict) {
		t.Fatal("revision replacement accepted")
	}
	for _, revision := range []Revision{{Kind: "other", Identifier: "Q", Version: 1, Text: ""}, {Kind: "query", Identifier: "", Version: 1, Text: ""}, {Kind: "query", Identifier: "Q", Version: 0, Text: ""}} {
		if err := p.PutRevision(revision); !errors.Is(err, ErrData) {
			t.Fatal("invalid revision accepted")
		}
	}
	for _, name := range []string{"", " blank"} {
		if err := p.SetRoot(name, p.Runtime().Nil()); !errors.Is(err, ErrData) {
			t.Fatal("invalid root accepted")
		}
	}
	require(t, p.Save())
	require(t, p.Close())
	for _, err := range []error{p.Save(), p.SetRoot("nil", p.Runtime().Nil()), p.DeleteRoot("nil"), p.PutRevision(revision)} {
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("closed operation: %v", err)
		}
	}
	p, err = Open(path, nil)
	require(t, err)
	defer p.Close()
	rev, _ := p.Revision("query", "Q", 1)
	if rev.Text != "exact\x00\xff" {
		t.Fatal("revision was overwritten")
	}
}

// TestIsolationAndExclusiveOpen verifies independent scopes and the database's single-owner lock.
//
// Verifies: J-03@1/AC-06, J-03@1/AC-08.
func TestIsolationAndExclusiveOpen(t *testing.T) {
	firstPath, secondPath := filepath.Join(t.TempDir(), "first.db"), filepath.Join(t.TempDir(), "second.db")
	first, err := Create(firstPath, testBindings())
	require(t, err)
	defer first.Close()
	fixture(t, first)
	second, err := Create(secondPath, testBindings())
	require(t, err)
	defer second.Close()
	fixture(t, second)
	if first.ID() == second.ID() || root(t, first, "query").ID() != root(t, second, "query").ID() {
		t.Fatal("invalid project scoping")
	}
	if duplicate, err := Open(firstPath, testBindings()); duplicate != nil || !errors.Is(err, ErrLocked) {
		t.Fatalf("second owner was not rejected: %v", err)
	}
	require(t, first.SetRoot("new", first.Runtime().String("first only")))
	require(t, first.Save())
	require(t, first.Close())
	first, err = Open(firstPath, testBindings())
	require(t, err)
	defer first.Close()
	if _, ok := first.Root("new"); !ok {
		t.Fatal("ownership transfer lost committed state")
	}
	require(t, second.Save())
	require(t, second.Close())
	second, err = Open(secondPath, testBindings())
	require(t, err)
	defer second.Close()
	assertFixture(t, second)
	if _, ok := second.Root("new"); ok {
		t.Fatal("project state leaked")
	}
}

// mutateMetadata applies a controlled metadata change inside a committed test transaction.
//
// Implements: J-03@1.
func mutateMetadata(t *testing.T, p *Project, key string, value []byte) {
	t.Helper()
	require(t, p.db.Update(func(tx *bolt.Tx) error { return tx.Bucket([]byte("project")).Put([]byte(key), value) }))
}

// TestInvalidStorage rejects corrupt files, incompatible schemas, malformed snapshots, and missing adapters without writes.
//
// Verifies: J-03@1/AC-04, J-03@1/AC-08.
func TestInvalidStorage(t *testing.T) {
	cases := map[string]func(*testing.T, *Project){
		"schema": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error { return putNumber(tx.Bucket([]byte("project")), "schema", 99) }))
		},
		"encoding": func(t *testing.T, p *Project) { mutateMetadata(t, p, "snapshot", []byte("broken")) },
		"scope":    func(t *testing.T, p *Project) { mutateMetadata(t, p, "scope", []byte("different")) },
		"reference": func(t *testing.T, p *Project) {
			snapshot, err := p.runtime.Capture(p.roots)
			require(t, err)
			snapshot.Roots["missing"] = 999999
			data, err := encode(snapshot)
			require(t, err)
			mutateMetadata(t, p, "snapshot", data)
		},
		"binding":             func(t *testing.T, p *Project) { fixture(t, p) },
		"format":              func(t *testing.T, p *Project) { mutateMetadata(t, p, "format", []byte("different")) },
		"schema-encoding":     func(t *testing.T, p *Project) { mutateMetadata(t, p, "schema", []byte{1}) },
		"generation-encoding": func(t *testing.T, p *Project) { mutateMetadata(t, p, "generation", []byte{1}) },
		"zero-generation": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error { return putNumber(tx.Bucket([]byte("project")), "generation", 0) }))
		},
		"missing-bucket": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error { return tx.DeleteBucket([]byte("revisions")) }))
		},
		"missing-metadata": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error { return tx.Bucket([]byte("project")).Delete([]byte("scope")) }))
		},
		"unknown-metadata": func(t *testing.T, p *Project) { mutateMetadata(t, p, "unknown", []byte("extra")) },
		"nested-metadata": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error {
				meta := tx.Bucket([]byte("project"))
				if err := meta.Delete([]byte("scope")); err != nil {
					return err
				}
				_, err := meta.CreateBucket([]byte("scope"))
				return err
			}))
		},
		"unknown-bucket": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error { _, err := tx.CreateBucket([]byte("unknown")); return err }))
		},
		"revision-encoding": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error { return tx.Bucket([]byte("revisions")).Put([]byte("bad"), []byte("broken")) }))
		},
		"revision-key": func(t *testing.T, p *Project) {
			value, err := encodeValue(Revision{Kind: "query", Identifier: "Q", Version: 1, Text: ""})
			require(t, err)
			require(t, p.db.Update(func(tx *bolt.Tx) error { return tx.Bucket([]byte("revisions")).Put([]byte("wrong identity"), value) }))
		},
		"revision-kind": func(t *testing.T, p *Project) {
			storeRevision(t, p, Revision{Kind: "other", Identifier: "Q", Version: 1, Text: ""})
		},
		"revision-version": func(t *testing.T, p *Project) {
			storeRevision(t, p, Revision{Kind: "query", Identifier: "Q", Version: 0, Text: ""})
		},
		"revision-identifier": func(t *testing.T, p *Project) {
			storeRevision(t, p, Revision{Kind: "query", Identifier: "", Version: 1, Text: ""})
		},
		"revision-bucket": func(t *testing.T, p *Project) {
			require(t, p.db.Update(func(tx *bolt.Tx) error {
				_, err := tx.Bucket([]byte("revisions")).CreateBucket([]byte("nested"))
				return err
			}))
		},
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "invalid.db")
			p, err := Create(path, testBindings())
			require(t, err)
			mutate(t, p)
			require(t, p.Close())
			before, err := os.ReadFile(path)
			require(t, err)
			opened, err := Open(path, nil)
			if err == nil || opened != nil {
				t.Fatal("invalid database exposed a project")
			}
			if name == "schema" && !errors.Is(err, ErrSchema) {
				t.Fatal(err)
			}
			t.Log(err)
			after, err := os.ReadFile(path)
			require(t, err)
			if !bytes.Equal(before, after) {
				t.Fatal("failed open modified database")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "corrupt.db")
	require(t, os.WriteFile(path, []byte("not bbolt"), 0600))
	if p, err := Open(path, nil); p != nil || err == nil {
		t.Fatal("corrupt database opened")
	}
}

// TestUnsupportedNativeSave rejects raw Go behavior rather than dropping it from storage.
//
// Verifies: J-03@1/AC-04.
func TestUnsupportedNativeSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "native.db")
	p, err := Create(path, nil)
	require(t, err)
	defer p.Close()
	c, _ := p.Runtime().Class("Object")
	require(t, p.Runtime().DefineMethod(c, "hostClosure", 0, func(a *object.Activation) (*object.Object, error) { return a.Self(), nil }))
	if err := p.Save(); err == nil || !strings.Contains(err.Error(), "no persistent native binding") {
		t.Fatalf("raw native method: %v", err)
	}
	require(t, p.Close())
	reopened, err := Open(path, nil)
	require(t, err)
	require(t, reopened.Close())
}

// TestDecodeTrailingData rejects extra records and malformed bytes following a valid snapshot.
//
// Verifies: J-03@1/AC-08.
func TestDecodeTrailingData(t *testing.T) {
	snapshot, err := object.NewRuntime().Capture(nil)
	require(t, err)
	data, err := encode(snapshot)
	require(t, err)
	for _, suffix := range [][]byte{[]byte("garbage"), data, {0}, {1}, {255}} {
		joined := append(append([]byte(nil), data...), suffix...)
		if _, err := decode(joined); !errors.Is(err, ErrData) {
			t.Fatalf("trailing %x accepted: %v", suffix[:1], err)
		}
	}
}

// TestRootValidationDoesNotDispatch prevents custom yourself methods from interfering with storage ownership checks.
//
// Verifies: J-03@1/AC-01.
func TestRootValidationDoesNotDispatch(t *testing.T) {
	p, err := Create(filepath.Join(t.TempDir(), "ownership.db"), nil)
	require(t, err)
	defer p.Close()
	r := p.Runtime()
	c, _ := r.Class("Object")
	o, err := r.New(c)
	require(t, err)
	require(t, r.DefineMethod(c, "yourself", 0, func(a *object.Activation) (*object.Object, error) {
		t.Fatal("root validation invoked user behavior")
		return nil, nil
	}))
	require(t, p.SetRoot("object", o))
}

// TestDiscardedSavedIdentity preserves the allocation mark after removing the last root to a previously saved object.
//
// Verifies: J-03@1/AC-03.
func TestDiscardedSavedIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "discarded.db")
	p, err := Create(path, nil)
	require(t, err)
	discarded := p.Runtime().String("initially reachable")
	require(t, p.SetRoot("discarded", discarded))
	require(t, p.Save())
	require(t, p.DeleteRoot("discarded"))
	require(t, p.Save())
	require(t, p.Close())
	p, err = Open(path, nil)
	require(t, err)
	defer p.Close()
	if _, exists := p.Root("discarded"); exists {
		t.Fatal("deleted root restored")
	}
	if p.Runtime().String("new").ID() <= discarded.ID() {
		t.Fatal("saved then discarded identity reused")
	}
}

// TestLongRevisionIdentity preserves large identifiers and empty text without bbolt key-length restrictions.
//
// Verifies: J-03@1/AC-05.
func TestLongRevisionIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long-revision.db")
	p, err := Create(path, nil)
	require(t, err)
	revision := Revision{Kind: "query", Identifier: strings.Repeat("identifier", 10000) + "\x00\xff", Version: 1, Text: ""}
	require(t, p.PutRevision(revision))
	require(t, p.Save())
	require(t, p.Close())
	p, err = Open(path, nil)
	require(t, err)
	defer p.Close()
	restored, ok := p.Revision(revision.Kind, revision.Identifier, revision.Version)
	if !ok || restored != revision {
		t.Fatal("long identity or empty text changed")
	}
	revision.Text = "replacement"
	if err := p.PutRevision(revision); !errors.Is(err, ErrConflict) {
		t.Fatal("empty revision text was replaceable")
	}
}

// TestSaveMetadataErrors rejects conflicting and exhausted save generations without committing graph edits.
//
// Verifies: J-03@1/AC-07, J-03@1/AC-08.
func TestSaveMetadataErrors(t *testing.T) {
	t.Run("conflict", func(t *testing.T) {
		p, err := Create(filepath.Join(t.TempDir(), "conflict.db"), nil)
		require(t, err)
		defer p.Close()
		require(t, p.db.Update(func(tx *bolt.Tx) error { return putNumber(tx.Bucket([]byte("project")), "generation", p.generation+1) }))
		before, generation := committedState(t, p)
		require(t, p.SetRoot("pending", p.Runtime().String("pending")))
		if err := p.Save(); !errors.Is(err, ErrConflict) {
			t.Fatalf("metadata conflict: %v", err)
		}
		after, current := committedState(t, p)
		if !bytes.Equal(before, after) || generation != current {
			t.Fatal("conflicting save changed committed data")
		}
	})
	t.Run("exhausted", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exhausted.db")
		p, err := Create(path, nil)
		require(t, err)
		require(t, p.db.Update(func(tx *bolt.Tx) error { return putNumber(tx.Bucket([]byte("project")), "generation", ^uint64(0)) }))
		require(t, p.Close())
		p, err = Open(path, nil)
		require(t, err)
		defer p.Close()
		before, generation := committedState(t, p)
		if err := p.Save(); !errors.Is(err, ErrData) {
			t.Fatalf("generation exhaustion: %v", err)
		}
		after, current := committedState(t, p)
		if !bytes.Equal(before, after) || generation != current {
			t.Fatal("exhausted generation was reused")
		}
	})
}

// TestRejectedFilesRemainUnchanged rejects empty, corrupt, and SQLite files without initialization or conversion.
//
// Verifies: J-03@1/AC-08.
func TestRejectedFilesRemainUnchanged(t *testing.T) {
	for name, data := range map[string][]byte{"empty": {}, "corrupt": []byte("invalid database"), "sqlite": append([]byte("SQLite format 3\x00"), make([]byte, 8192)...)} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "rejected.db")
			require(t, os.WriteFile(path, data, 0600))
			p, err := Open(path, nil)
			if p != nil || err == nil {
				t.Fatal("foreign or empty file opened")
			}
			after, err := os.ReadFile(path)
			require(t, err)
			if !bytes.Equal(data, after) {
				t.Fatal("rejected database was modified")
			}
		})
	}
}
