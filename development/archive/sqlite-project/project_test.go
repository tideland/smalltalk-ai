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
)

// testBindings builds adapters that capture only the destination runtime.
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
func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// send dispatches a fixture message and fails on unexpected errors.
func send(t *testing.T, r *object.Runtime, receiver *object.Object, selector string, args ...*object.Object) *object.Object {
	t.Helper()
	value, err := r.Send(receiver, selector, args...)
	require(t, err)
	return value
}

// root retrieves a required named root.
func root(t *testing.T, p *Project, name string) *object.Object {
	t.Helper()
	value, ok := p.Root(name)
	if !ok {
		t.Fatalf("missing root %q", name)
	}
	return value
}

// fixture populates all persistent graph forms, native inheritance, revisions, and retired identities.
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
	for _, rev := range []Revision{{"query", "Q-03", 1, "first\x00\xff\r\n"}, {"query", "Q-03", 2, "second\n"}, {"agent", "Q-03", 1, ""}} {
		require(t, p.PutRevision(rev))
	}
	retired := r.String("unreachable")
	evidence := fmt.Sprintf("%s/%d/%d/%d/%d", p.ID(), q.ID(), query.ID(), child.ID(), retired.ID())
	require(t, p.PutRevision(Revision{"agent", "identity-evidence", 1, evidence}))
	require(t, p.Save())
}

// assertFixture checks graph identity, equality, private slots, singleton roles, and destination ownership.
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
func TestProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")
	for _, phase := range []string{"write", "read"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRestartChild$", "-test.v")
		cmd.Env = append(os.Environ(), "J03_RESTART_PATH="+path, "J03_RESTART_PHASE="+phase)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s process: %v\n%s", phase, err, output)
		}
		t.Logf("%s process: %s", phase, output)
	}
}

// TestRestartChild performs one restart phase only when explicitly invoked by its parent test.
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

// TestAtomicFailure forces a SQL failure after the snapshot UPDATE has executed.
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
	var oldBlob []byte
	var generation int64
	require(t, p.db.QueryRow("SELECT snapshot, generation FROM project").Scan(&oldBlob, &generation))
	// The trigger aborts only a new revision insert; Save always updates the graph first.
	_, err = p.db.Exec(`CREATE TRIGGER fail_revision BEFORE INSERT ON revisions WHEN NEW.identifier = 'fail' BEGIN SELECT RAISE(ABORT, 'injected failure after graph update'); END`)
	require(t, err)
	require(t, p.SetRoot("source", p.Runtime().String("new unsaved source")))
	require(t, p.DeleteRoot("query"))
	require(t, p.PutRevision(Revision{"query", "fail", 1, "new definition"}))
	if err := p.Save(); err == nil || !strings.Contains(err.Error(), "injected failure") {
		t.Fatalf("expected deterministic SQL failure: %v", err)
	}
	var newBlob []byte
	var newGeneration int64
	require(t, p.db.QueryRow("SELECT snapshot, generation FROM project").Scan(&newBlob, &newGeneration))
	if !bytes.Equal(oldBlob, newBlob) || generation != newGeneration {
		t.Fatal("partial state or high-water committed")
	}
	reopened, err := Open(path, testBindings())
	require(t, err)
	defer reopened.Close()
	assertFixture(t, reopened)
	other, err = Open(otherPath, testBindings())
	require(t, err)
	defer other.Close()
	assertFixture(t, other)
	if _, ok := reopened.Revision("query", "fail", 1); ok {
		t.Fatal("failed revision persisted")
	}
	if text, _ := root(t, p, "source").Text(); text != "new unsaved source" {
		t.Fatal("in-memory mutation unexpectedly reverted")
	}
	_, err = p.db.Exec("DROP TRIGGER fail_revision")
	require(t, err)
	require(t, p.Save())
}

// TestLifecycleAndRevisions covers explicit paths, empty projects, immutable versions, and closed handles.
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
	revision := Revision{"query", "Q", 1, "exact\x00\xff"}
	require(t, p.PutRevision(revision))
	require(t, p.PutRevision(revision))
	revision.Text = "conflict"
	if err := p.PutRevision(revision); !errors.Is(err, ErrConflict) {
		t.Fatal("revision replacement accepted")
	}
	for _, revision := range []Revision{{"other", "Q", 1, ""}, {"query", "", 1, ""}, {"query", "Q", 0, ""}} {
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

// TestIsolationAndStaleSave verifies independent project scopes and rejection of outdated writers.
func TestIsolationAndStaleSave(t *testing.T) {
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
		t.Fatal("invalid project scoping fixture")
	}
	stale, err := Open(firstPath, testBindings())
	require(t, err)
	defer stale.Close()
	require(t, first.SetRoot("new", first.Runtime().String("first only")))
	require(t, first.Save())
	if err := stale.Save(); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale save: %v", err)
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

// TestInvalidStorage rejects corrupt files, incompatible schemas, malformed snapshots, and missing adapters without writes.
func TestInvalidStorage(t *testing.T) {
	cases := map[string]func(*testing.T, *Project){
		"schema": func(t *testing.T, p *Project) { _, err := p.db.Exec("PRAGMA user_version = 99"); require(t, err) },
		"encoding": func(t *testing.T, p *Project) {
			_, err := p.db.Exec("UPDATE project SET snapshot = ?", []byte("broken"))
			require(t, err)
		},
		"scope": func(t *testing.T, p *Project) {
			_, err := p.db.Exec("UPDATE project SET scope = 'different'")
			require(t, err)
		},
		"reference": func(t *testing.T, p *Project) {
			s, err := p.runtime.Capture(p.roots)
			require(t, err)
			s.Roots["missing"] = 999999
			data, err := encode(s)
			require(t, err)
			_, err = p.db.Exec("UPDATE project SET snapshot = ?", data)
			require(t, err)
		},
		"binding": func(t *testing.T, p *Project) { fixture(t, p) },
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
	require(t, os.WriteFile(path, []byte("not SQLite"), 0600))
	if p, err := Open(path, nil); p != nil || err == nil {
		t.Fatal("corrupt database opened")
	}
}

// TestUnsupportedNativeSave rejects raw Go behavior rather than dropping it from storage.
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
	reopened, err := Open(path, nil)
	require(t, err)
	require(t, reopened.Close())
}

// TestDecodeTrailingData rejects extra records and malformed bytes following a valid snapshot.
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
