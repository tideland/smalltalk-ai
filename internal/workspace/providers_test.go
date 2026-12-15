package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProviderRegistration verifies connection persistence and session-only credentials.
//
// Verifies: J-12@1/AC-03.
func TestProviderRegistration(t *testing.T) {
	root := t.TempDir()
	first := NewWithSourceExecution(nil)
	check(t, first.ConfigureProviders(root, "env-test-key"))
	check(t, first.RegisterProvider("team", "local-test-key"))
	connections := first.Providers()
	if len(connections) != 2 || connections[1].ID != "team" || !connections[1].Configured {
		t.Fatalf("unexpected registered connections: %+v", connections)
	}
	data, err := os.ReadFile(filepath.Join(root, ".providers.json"))
	check(t, err)
	if strings.Contains(string(data), "test-key") {
		t.Fatal("provider credentials were persisted")
	}
	second := NewWithSourceExecution(nil)
	check(t, second.ConfigureProviders(root, ""))
	connections = second.Providers()
	if len(connections) != 1 || connections[0].ID != "team" || connections[0].Configured {
		t.Fatalf("unexpected restored connection: %+v", connections)
	}
}

// TestProviderSettingsFormat rejects obsolete settings without rewriting them.
//
// Verifies: J-16@13/AC-47.
func TestProviderSettingsFormat(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".providers.json")
	const old = `["team"]`
	check(t, os.WriteFile(path, []byte(old), 0600))
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	if err := s.ConfigureProviders(root, ""); err == nil {
		t.Fatal("accepted obsolete settings")
	}
	data, err := os.ReadFile(path)
	check(t, err)
	if string(data) != old {
		t.Fatal("settings changed")
	}
}
