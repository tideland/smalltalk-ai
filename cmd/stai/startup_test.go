package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/workspace"
)

// TestInitialProject checks the distribution path without starting a browser
// and verifies that a duplicate export leaves the initial project intact.
//
// Verifies: J-17@1/AC-11, J-17@1/AC-13.
func TestInitialProject(t *testing.T) {
	var out, diagnostic bytes.Buffer
	for _, args := range [][]string{
		{"--run"},
		{"--entry", "Batch"},
		{"--copy-from", "source.db"},
		{"--project", "Untitled", "--entry", "Batch"},
		{"--project", "Untitled", "--copy-from", "", "--run"},
		{"--project", "Untitled", "--entry", "", "--run"},
		{"--export-demobank", "invalid.txt"},
	} {
		if code := run(args, &out, &diagnostic); code != 2 {
			t.Fatalf("%v returned %d", args, code)
		}
	}
	t.Setenv("OPENAI_API_KEY", "test-distribution-key")
	t.Setenv("STAI_ACP_AGENTS", `[{"name":"PrivateAdapter","command":"/private/adapter"}]`)
	path := filepath.Join(t.TempDir(), "DemoBank.db")
	args := []string{"--export-demobank", path}
	if code := run(args, &out, &diagnostic); code != 0 {
		t.Fatal(diagnostic.String())
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(original, []byte("test-distribution-key")) || bytes.Contains(original, []byte("PrivateAdapter")) {
		t.Fatal("host settings in distribution")
	}
	if code := run(args, &out, &diagnostic); code != 1 {
		t.Fatal("duplicate export accepted")
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, current) {
		t.Fatal("initial file changed on duplicate export", err)
	}
	s := workspace.NewWithSourceExecution(nil)
	defer s.Shutdown()
	if err := s.Open(path, false); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Revision("query", "DemoApplication", 1); err != nil || !ok {
		t.Fatal("missing entry", err)
	}
}
