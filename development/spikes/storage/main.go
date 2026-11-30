package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"

	"reflect"
	"sort"
	"time"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// sqliteFullFsync enables the macOS full-flush comparison without changing production settings.
var sqliteFullFsync bool

// bindings constructs trusted methods using only the destination runtime.
//
// Implements: J-03@1/AC-09.
func bindings() object.Bindings {
	return object.Bindings{
		{Name: "spike.source", Version: 1}: {Arity: 1, Bind: func(r *object.Runtime) object.NativeMethod {
			return func(a *object.Activation) (*object.Object, error) {
				value, err := a.Argument(0)
				if err != nil {
					return nil, err
				}
				return value, a.SetSlot("source", value)
			}
		}},
		{Name: "spike.execute", Version: 1}: {Arity: 0, Bind: func(r *object.Runtime) object.NativeMethod {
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
	}
}

// send dispatches a fixture message and aborts on an unexpected error.
//
// Implements: J-03@1/AC-09.
func send(r *object.Runtime, receiver *object.Object, selector string, args ...*object.Object) *object.Object {
	value, err := r.Send(receiver, selector, args...)
	must(err)
	return value
}

// fixture creates two valid states of the same graph with stable IDs and different private slot values.
//
// Implements: J-03@1/AC-09.
func fixture(size int) (record, record) {
	r := object.NewRuntime()
	base, _ := r.Class("Object")
	query, err := r.NewClass("Query", base, "source")
	must(err)
	child, err := r.NewClass("ConcreteQuery", query, "own")
	must(err)
	must(r.DefineBoundMethod(query, "source:", object.Binding{Name: "spike.source", Version: 1}, bindings()))
	must(r.DefineBoundMethod(query, "execute", object.Binding{Name: "spike.execute", Version: 1}, bindings()))
	q, err := r.New(child)
	must(err)
	a, b := r.String("source-A\x00\xff"), r.String("source-B\x00\xff")
	d, set, order := r.Dictionary(), r.Set(), r.OrderedCollection()
	first, second := r.Integer(42), r.Integer(42)
	send(r, d, "at:put:", q, order)
	send(r, d, "at:put:", d, set)
	send(r, d, "at:put:", first, a)
	send(r, d, "at:put:", second, b)
	for _, value := range []*object.Object{set, d, q, r.Nil(), r.Boolean(true), r.Boolean(false), first, second} {
		send(r, set, "add:", value)
	}
	for _, value := range []*object.Object{q, q, order, d, set, first, second} {
		send(r, order, "add:", value)
	}
	for i := 0; i < size; i++ {
		send(r, order, "add:", r.String(fmt.Sprintf("payload-%08d-abcdefghijklmnopqrstuvwxyz", i)))
	}
	roots := map[string]*object.Object{"query": q, "dictionary": d, "set": set, "order": order, "sourceA": a, "sourceB": b, "first": first, "second": second}
	// Retired identities remain in the captured allocation mark although they are not reachable.
	r.String("retired")
	revisions := []revision{{"query", "Q-03", 1, "first\x00\xff\r\n"}, {"query", "Q-03", 2, "second"}, {"agent", "Q-03", 1, ""}}
	send(r, q, "source:", a)
	snapshotA, err := r.Capture(roots)
	must(err)
	send(r, q, "source:", b)
	snapshotB, err := r.Capture(roots)
	must(err)
	return record{encode(snapshotA), revisions}, record{encode(snapshotB), revisions}
}

// validate restores actual project objects and checks cycles, equality, identity, bindings, and exact text.
//
// Implements: J-03@1/AC-09.
func validate(value record) {
	var snapshot object.Snapshot
	must(decode(value.Snapshot, &snapshot))
	r, roots, err := object.Restore(snapshot, bindings())
	must(err)
	check(r.Scope() == snapshot.Scope, "scope changed")
	for name, id := range snapshot.Roots {
		check(roots[name].ID() == id, "root ID changed")
	}
	for _, c := range snapshot.Classes {
		restored, ok := r.Class(c.Name)
		check(ok && restored.ID() == c.ID, "class ID changed")
	}
	q, d, set, order := roots["query"], roots["dictionary"], roots["set"], roots["order"]
	check(send(r, d, "at:", q) == order && send(r, d, "at:", d) == set, "dictionary reference cycle changed")
	check(send(r, d, "at:", r.Integer(42)) == roots["sourceB"], "dictionary equality changed")
	for _, v := range []*object.Object{set, d, q, r.Nil(), r.Boolean(true), r.Boolean(false), r.Integer(42)} {
		check(send(r, set, "includes:", v) == r.Boolean(true), "set reference/equality changed")
	}
	count, _ := send(r, set, "size").Integer()
	check(count == 7, "set duplicate retained")
	for i, expected := range []*object.Object{q, q, order, d, set, roots["first"], roots["second"]} {
		check(send(r, order, "at:", r.Integer(int64(i+1))) == expected, "ordered graph changed")
	}
	check(roots["first"] != roots["second"], "equal primitive identities merged")
	result := send(r, q, "execute")
	check(r.Owns(result), "native result belongs to another runtime")
	var sourceID object.ID
	for _, state := range snapshot.Objects {
		if state.ID == q.ID() {
			sourceID = state.Slots["source"]
		}
	}
	check(send(r, result, "at:", r.String("source")).ID() == sourceID, "inherited private slot changed")
	text, _ := roots["sourceA"].Text()
	check(text == "source-A\x00\xff", "primitive bytes changed")
	check(r.String("fresh").ID() > snapshot.HighWater, "allocation high-water mark lost")
	expected := []revision{{"query", "Q-03", 1, "first\x00\xff\r\n"}, {"query", "Q-03", 2, "second"}, {"agent", "Q-03", 1, ""}}
	sortRevisions(expected)
	sortRevisions(value.Revisions)
	check(reflect.DeepEqual(value.Revisions, expected), "revision bytes/versions changed")
}

// verify tests rollback after writes begin and immutable revision conflicts after reopening.
//
// Implements: J-03@1/AC-09.
func verify(path string, size int) {
	a, b := fixture(size)
	s, err := openStorage(path, true)
	must(err)
	must(s.Save(a, false))
	must(s.Close())
	s, err = openStorage(path, false)
	must(err)
	loaded, err := s.Load()
	must(err)
	validate(loaded)
	check(bytes.Equal(loaded.Snapshot, a.Snapshot), "restart changed snapshot")
	check(errors.Is(s.Save(b, true), errInjected), "failure was not injected after graph write")
	must(s.Close())
	s, err = openStorage(path, false)
	must(err)
	loaded, err = s.Load()
	must(err)
	validate(loaded)
	check(bytes.Equal(loaded.Snapshot, a.Snapshot), "partial graph committed")
	for index := range b.Revisions {
		conflict := b
		conflict.Revisions = append([]revision(nil), b.Revisions...)
		conflict.Revisions[index].Text = "conflicting revision"
		check(s.Save(conflict, false) != nil, "immutable revision replaced")
	}
	loaded, err = s.Load()
	must(err)
	check(bytes.Equal(loaded.Snapshot, a.Snapshot), "conflicting revision committed graph")
	must(s.Save(b, false))
	must(s.Close())
	s, err = openStorage(path, false)
	must(err)
	loaded, err = s.Load()
	must(err)
	validate(loaded)
	check(bytes.Equal(loaded.Snapshot, b.Snapshot), "successful retry lost")
	must(s.Close())
	fmt.Printf("%s: graph, identity, bindings, revisions, rollback, retry PASS\n", engineName)
}

// percentile returns a nearest-rank duration from a nonempty sample.
//
// Implements: J-03@1/AC-09.
func percentile(values []time.Duration, fraction float64) time.Duration {
	ordered := append([]time.Duration(nil), values...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	index := int(math.Ceil(float64(len(ordered))*fraction)) - 1
	return ordered[index]
}

// measure compares committed writes and close/open/read/restore latency for alternating real snapshots.
//
// Implements: J-03@1/AC-09.
func measure(path string, size, iterations int) {
	a, b := fixture(size)
	s, err := openStorage(path, true)
	must(err)
	must(s.Save(a, false))
	info, err := os.Stat(path)
	must(err)
	initial := info.Size()
	for i := 0; i < 3; i++ {
		must(s.Save(b, false))
		must(s.Save(a, false))
	}
	var saves, opens []time.Duration
	for i := 0; i < iterations; i++ {
		value := a
		if i%2 == 0 {
			value = b
		}
		start := time.Now()
		must(s.Save(value, false))
		saves = append(saves, time.Since(start))
		must(s.Close())
		start = time.Now()
		s, err = openStorage(path, false)
		must(err)
		loaded, err := s.Load()
		must(err)
		var snapshot object.Snapshot
		must(decode(loaded.Snapshot, &snapshot))
		_, _, err = object.Restore(snapshot, bindings())
		must(err)
		opens = append(opens, time.Since(start))
		check(bytes.Equal(loaded.Snapshot, value.Snapshot), "measured read changed snapshot")
	}
	must(s.Close())
	info, err = os.Stat(path)
	must(err)
	var snapshot object.Snapshot
	must(decode(a.Snapshot, &snapshot))
	fmt.Printf("engine=%s objects=%d snapshot_bytes=%d iterations=%d initial_file=%d final_file=%d save_p50_us=%d save_p95_us=%d reopen_restore_p50_us=%d reopen_restore_p95_us=%d\n", engineName, len(snapshot.Objects), len(a.Snapshot), iterations, initial, info.Size(), percentile(saves, .5).Microseconds(), percentile(saves, .95).Microseconds(), percentile(opens, .5).Microseconds(), percentile(opens, .95).Microseconds())
}

// main runs the isolated engine experiment without invoking database executables.
//
// Implements: J-03@1/AC-09.
func main() {
	flag.BoolVar(&sqliteFullFsync, "sqlite-fullfsync", false, "enable SQLite fullfsync; bbolt retains its defaults")
	mode := flag.String("mode", "verify", "verify, write, read, or measure")
	path := flag.String("path", "", "explicit experiment database path")
	size := flag.Int("objects", 1000, "additional String objects in the graph")
	iterations := flag.Int("iterations", 30, "measured alternating saves and reopens")
	flag.Parse()
	check(*path != "" && *size >= 0 && *iterations > 0, "provide a path and positive workload bounds")
	switch *mode {
	case "settings":
		s, err := openStorage(*path, true)
		must(err)
		fmt.Println(s.Settings())
		must(s.Close())
	case "verify":
		verify(*path, *size)
	case "measure":
		measure(*path, *size, *iterations)
	case "write":
		value, _ := fixture(*size)
		s, err := openStorage(*path, true)
		must(err)
		must(s.Save(value, false))
		must(s.Close())
		fmt.Printf("snapshot=%x\n", sha256.Sum256(value.Snapshot))
	case "read":
		s, err := openStorage(*path, false)
		must(err)
		value, err := s.Load()
		must(err)
		validate(value)
		must(s.Close())
		fmt.Printf("snapshot=%x\n", sha256.Sum256(value.Snapshot))
	default:
		panic("unknown experiment mode")
	}
}
