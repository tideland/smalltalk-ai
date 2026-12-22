package smalltalk

import (
	"bufio"
	"context"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

// TestRecordDelivery forces every UTF-8 and delimiter boundary across reads.
//
// Verifies: J-19@1/AC-05, J-19@1/AC-06.
func TestRecordDelivery(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	src := strings.NewReader("\"ä\"\"\r\n\",\r\n" + strings.Repeat("x,y\n", 100000))
	err := scanCSV(ctx, bufio.NewReader(iotest.OneByteReader(src)), standardCSV, func(row []string) error {
		if len(row) != 2 || row[0] != "ä\"\r\n" || row[1] != "" || src.Len() != 400000 {
			t.Fatal(row, src.Len())
		}
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, bad := range []string{"a,b\nx", "a\"", "\"x", "\"x\"y", strings.Repeat("a", 65537)} {
		if err := scanCSV(t.Context(), strings.NewReader(bad), standardCSV, func([]string) error { return nil }); err == nil || !strings.Contains(err.Error(), "field") {
			t.Fatal(bad[:1], err)
		}
	}
}
