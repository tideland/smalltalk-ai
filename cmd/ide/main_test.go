package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestRun verifies command output and exit codes for supported and invalid arguments.
//
// Verifies: J-01@1/AC-02.
func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "version", args: []string{"--version"}, wantStdout: "ide dev\n"},
		{name: "usage", wantStderr: "Usage of ide:"},
		{name: "help", args: []string{"--help"}, wantStderr: "Usage of ide:"},
		{name: "unknown flag", args: []string{"--unknown"}, wantCode: 2, wantStderr: "flag provided but not defined"},
		{name: "unexpected argument", args: []string{"extra"}, wantCode: 2, wantStderr: "unexpected argument: extra"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(tt.args, &stdout, &stderr); got != tt.wantCode {
				t.Errorf("exit code = %d, want %d", got, tt.wantCode)
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", got, tt.wantStdout)
			}
			if got := stderr.String(); (tt.wantStderr == "" && got != "") || !strings.Contains(got, tt.wantStderr) {
				t.Errorf("stderr = %q, want %q contained (empty means no output)", got, tt.wantStderr)
			}
		})
	}
}
