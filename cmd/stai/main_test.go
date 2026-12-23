package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestRun verifies command output and exit codes for supported and invalid arguments.
//
// Verifies: J-01@1/AC-02, J-15@1/AC-01, J-20@1/AC-16.
func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "diagnostics without direct launch", args: []string{"--diagnostics"}, wantCode: 2, wantStderr: "--diagnostics needs --run"},
		{name: "version", args: []string{"--version"}, wantStdout: "stai dev\n"},
		{name: "usage", wantStderr: "Usage of stai:"},
		{name: "help", args: []string{"--help"}, wantStderr: "Usage of stai:"},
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

// TestWebStartupError verifies server startup errors produce an actionable failure.
//
// Verifies: J-05@1/AC-01.
func TestWebStartupError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--web", "--port", "-1"}, &stdout, &stderr); code != 1 || stderr.Len() == 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}
