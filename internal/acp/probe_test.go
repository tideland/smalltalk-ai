package acp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestProbeChild records the handshake and simulates initialization failures.
//
// Verifies: INC-0002/AC-03.
func TestProbeChild(t *testing.T) {
	log := os.Getenv("STAI_TEST_PROBE_LOG")
	if log == "" {
		return
	}
	in := bufio.NewScanner(os.Stdin)
	if !in.Scan() || os.WriteFile(log, in.Bytes(), 0600) != nil {
		os.Exit(1)
	}
	switch os.Getenv("STAI_TEST_PROBE_MODE") {
	case "timeout":
		time.Sleep(time.Minute)
	case "auth":
		fmt.Println(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"private diagnostic"}}`)
	case "malformed":
		fmt.Println("private diagnostic")
	case "version":
		fmt.Println(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":2}}`)
	default:
		fmt.Println(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}`)
	}
	if in.Scan() {
		os.WriteFile(log, in.Bytes(), 0600)
	}
	os.Exit(0)
}

// TestProbe verifies handshake-only behavior, cleanup and safe diagnostics.
//
// Verifies: INC-0002/AC-03.
func TestProbe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	a := Adapter{Name: "Fixture", Command: exe, Args: []string{"-test.run=^TestProbeChild$"}, Env: []string{"STAI_TEST_PROBE_LOG", "STAI_TEST_PROBE_MODE"}}
	for _, test := range []struct{ mode, want string }{
		{"ok", ""},
		{"version", "protocol version 1"},
		{"auth", "requires authentication"},
		{"malformed", "invalid or oversized ACP message"},
		{"timeout", "deadline exceeded"},
	} {
		t.Run(test.mode, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "request")
			t.Setenv("STAI_TEST_PROBE_LOG", log)
			t.Setenv("STAI_TEST_PROBE_MODE", test.mode)
			ctx := t.Context()
			if test.mode == "timeout" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Second)
				defer cancel()
			}
			err := Probe(ctx, a)
			if (err == nil) != (test.want == "") || err != nil && (!strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "private")) {
				t.Fatalf("Probe returned %v, want %q", err, test.want)
			}
			request, err := os.ReadFile(log)
			if err != nil || !strings.Contains(string(request), `"method":"initialize"`) {
				t.Fatalf("expected only initialize, got %s (%v)", request, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Probe(ctx, a); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	a.Command = filepath.Join(dir, "private-missing")
	if err := Probe(t.Context(), a); err == nil || err.Error() != "cannot start ACP agent Fixture" {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}
