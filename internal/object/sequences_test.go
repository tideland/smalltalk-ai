package object

import "testing"

// TestSnapshotVersion rejects obsolete kernel layouts.
//
// Verifies: J-16@13/AC-47.
func TestSnapshotVersion(t *testing.T) {
	s := snapshotFixture(t)
	s.Version = 1
	if _, _, err := Restore(s, nil); err == nil {
		t.Fatal("accepted obsolete snapshot")
	}
}
