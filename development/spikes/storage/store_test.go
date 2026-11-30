package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestTransactionalRoundTrip runs the same graph and rollback assertions for each selected engine.
//
// Verifies: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-05, J-03@1/AC-07.
func TestTransactionalRoundTrip(t *testing.T) { verify(temporaryPath(t.TempDir()), 1000) }

// TestExplicitLifecycle checks missing paths and exclusive creation in the bounded prototype.
//
// Verifies: J-03@1/AC-01.
func TestExplicitLifecycle(t *testing.T) {
	path := temporaryPath(t.TempDir())
	if s, err := openStorage(path, false); s != nil || err == nil {
		t.Fatal("missing database created")
	}
	s, err := openStorage(path, true)
	must(err)
	must(s.Close())
	if s, err := openStorage(path, true); s != nil || err == nil {
		t.Fatal("existing database overwritten")
	}
}

// TestProcessRestart uses separate writer/reader processes with an empty executable search path.
//
// Verifies: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-05.
func TestProcessRestart(t *testing.T) {
	path := temporaryPath(t.TempDir())
	var digest string
	for _, phase := range []string{"write", "read"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRestartChild$", "-test.v")
		cmd.Env = append(os.Environ(), "PATH=", "STORAGE_SPIKE_PATH="+path, "STORAGE_SPIKE_PHASE="+phase)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s process failed: %v\n%s", phase, err, output)
		}
		var found string
		for _, line := range strings.Split(string(output), "\n") {
			if strings.HasPrefix(line, "snapshot=") {
				found = line
			}
		}
		if found == "" {
			t.Fatal("child omitted snapshot digest")
		}
		if phase == "write" {
			digest = found
		} else if found != digest {
			t.Fatal("snapshot changed across process restart")
		}
		t.Logf("%s subprocess with empty PATH: PASS", phase)
	}
}

// TestRestartChild runs a single persistence phase only when requested by its parent.
//
// Verifies: J-03@1/AC-01, J-03@1/AC-02, J-03@1/AC-03, J-03@1/AC-04, J-03@1/AC-05.
func TestRestartChild(t *testing.T) {
	path := os.Getenv("STORAGE_SPIKE_PATH")
	if path == "" {
		t.Skip("subprocess helper")
	}
	var value record
	if os.Getenv("STORAGE_SPIKE_PHASE") == "write" {
		value, _ = fixture(1000)
		s, err := openStorage(path, true)
		must(err)
		must(s.Save(value, false))
		must(s.Close())
	} else {
		s, err := openStorage(path, false)
		must(err)
		value, err = s.Load()
		must(err)
		validate(value)
		must(s.Close())
	}
	fmt.Printf("snapshot=%x\n", sha256.Sum256(value.Snapshot))
}

// temporaryPath builds a database path used by a child-process test.
//
// Implements: J-03@1/AC-09.
func temporaryPath(directory string) string { return filepath.Join(directory, engineName+".db") }
