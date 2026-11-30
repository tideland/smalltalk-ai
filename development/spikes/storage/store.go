// Package main compares embedded storage engines using the project's real object snapshots.
// This isolated experiment is not a second production storage adapter.
package main

import (
	"bytes"
	"encoding/gob"
	"errors"
	"os"
	"sort"
)

// errInjected identifies the deliberate failure after the graph write begins.
var errInjected = errors.New("injected failure after graph write")

// revision identifies one immutable text revision in the comparison workload.
//
// Implements: J-03@1/AC-09.
type revision struct {
	Kind, Identifier string
	Version          int
	Text             string
}

// record contains the same graph blob and revision records for both engines.
//
// Implements: J-03@1/AC-09.
type record struct {
	Snapshot  []byte
	Revisions []revision
}

// storage is the small transactional boundary measured by this experiment.
//
// Implements: J-03@1/AC-09.
type storage interface {
	Save(record, bool) error
	Load() (record, error)
	Close() error
	Settings() string
}

// preparePath enforces explicit creation or opening for the single-owner experiment.
//
// Implements: J-03@1/AC-09.
func preparePath(path string, create bool) error {
	if !create {
		_, err := os.Stat(path)
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	return file.Close()
}

// encode losslessly serializes a data-only record or key.
//
// Implements: J-03@1/AC-09.
func encode(value any) []byte {
	var out bytes.Buffer
	must(gob.NewEncoder(&out).Encode(value))
	return out.Bytes()
}

// decode rejects invalid data and trailing bytes in experiment records.
//
// Implements: J-03@1/AC-09.
func decode(data []byte, value any) error {
	reader := bytes.NewReader(data)
	if err := gob.NewDecoder(reader).Decode(value); err != nil {
		return err
	}
	if reader.Len() != 0 {
		return errors.New("trailing encoded data")
	}
	return nil
}

// sortRevisions makes comparisons independent of each engine's iteration order.
//
// Implements: J-03@1/AC-09.
func sortRevisions(revisions []revision) {
	sort.Slice(revisions, func(i, j int) bool {
		left, right := revisions[i], revisions[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.Identifier != right.Identifier {
			return left.Identifier < right.Identifier
		}
		return left.Version < right.Version
	})
}

// must aborts an experiment on an unexpected failure.
//
// Implements: J-03@1/AC-09.
func must(err error) {
	if err != nil {
		panic(err)
	}
}

// check aborts an experiment when an observed invariant is false.
//
// Implements: J-03@1/AC-09.
func check(ok bool, message string) {
	if !ok {
		panic(message)
	}
}
