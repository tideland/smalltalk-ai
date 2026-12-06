package openai

import (
	"context"
	"strings"
	"testing"
	"testing/iotest"
)

// TestStreamOutput verifies split UTF-8 bytes and the completed-response requirement.
//
// Verifies: J-12@1/AC-08, J-12@1/AC-09.
func TestStreamOutput(t *testing.T) {
	const delta = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Grüße\"}\r\n\r\n"
	const final = "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\"Grüße\"}]}]}}\r\n\r\n"
	for _, tc := range []struct {
		name, stream, want, output string
	}{
		{"complete", delta + final, "Grüße", "Grüße"},
		{"interrupted", delta, "", "Grüße"},
		{"malformed", strings.Replace(delta, "ü", "\xff", 1) + final, "", ""},
		{"limit", strings.Replace(delta, "Grüße", strings.Repeat("x", 1+32<<10), 1) + final, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output strings.Builder
			text, err := streamOutput(context.Background(), iotest.OneByteReader(strings.NewReader(tc.stream)), func(delta string) {
				output.WriteString(delta)
			})
			if text != tc.want || output.String() != tc.output || (err == nil) != (tc.want != "") {
				t.Fatalf("reply %q, streamed length %d, error %v", text, output.Len(), err)
			}
		})
	}
}
