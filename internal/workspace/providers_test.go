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
