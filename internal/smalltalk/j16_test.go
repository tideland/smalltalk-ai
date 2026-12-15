package smalltalk

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestLanguageValues checks numeric boundaries, multiplicity, UTC and API compatibility.
//
// Verifies: J-16@1/AC-02, J-16@1/AC-04, J-16@1/AC-05, J-16@1/AC-06, J-16@14/AC-49.
func TestLanguageValues(t *testing.T) {
	r := classlib.NewRuntime()
	for _, src := range []string{
		"1 + 2.5 = 3.5",
		"(1.0e2 / 4) sqrt = 5",
		"(10.5 printStringBase: 16) = 'A.8'",
		"(1.5 adaptToInteger: 2 andSend: '+') = 3.5",
		"Float negativeZero signBit = 1",
		"(Float readFrom: 'bad' ifFail: [ 123 ]) = 123",
		"((0.5 asApproximateFractionAtOrder: 0) denominator) = 2",
		"(Float zero at: 1 put: 1072693248) = 1.0",
		"Float nan isNaN",
		"Float infinity isInfinite",
		"(Float nan = Float nan) = false",
		"(Float fromIEEE64BitWord: Float pi asIEEE64BitWord) = Float pi",
		"Float halfPi sin = 1",
		"9007199254740993 > 9007199254740992.0",
		"-2.5 rounded = -3",
		"(0.125 asTrueFraction denominator) = 8",
		"| b n | b := Bag new. b add: 2. b add: 2. b add: 1. n := 0. b do: [:i | n := n + i]. (b occurrencesOf: 2) + n + b size = 10",
		"((Date fromString: '2024-02-28') + (Duration seconds: 86400)) day = 29",
		"(DateTime fromString: '2026-01-02T00:00:00+01:00') asString = '2026-01-01T23:00:00Z'",
		"((Time fromString: '23:59:59') + (Duration seconds: 2)) second = 1",
		"(JSONDecoder decode: (JSONEncoder encode: 1.25)) asObject = 1.25",
		"(JSONDecoder decode: (JSONEncoder encode: 42)) asObject = 42",
	} {
		v, err := Execute(t.Context(), r, src, "values")
		if err != nil || v != r.Boolean(true) {
			t.Errorf("%s: %v, %v", src, v, err)
		}
	}
	roots := map[string]*object.Object{}
	for k, src := range map[string]string{"zero": "Float negativeZero", "date": "Date today", "time": "Time now", "stamp": "DateTime now", "span": "Duration seconds: 2", "bag": "| b | b := Bag new. b add: 1. b add: 1. b"} {
		v, err := Execute(t.Context(), r, src, "values")
		if err != nil {
			t.Fatal(err)
		}
		roots[k] = v
	}
	snap, err := r.Capture(roots)
	if err != nil {
		t.Fatal(err)
	}
	restored, values, err := classlib.Restore(snap, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, original := range roots {
		sel := "asString"
		if k == "bag" {
			sel = "size"
		} else if k == "zero" {
			sel = "signBit"
		}
		a, err := r.Send(original, sel)
		if err != nil {
			t.Fatal(err)
		}
		b, err := restored.Send(values[k], sel)
		if err != nil {
			t.Fatal(err)
		}
		x, _ := a.Text()
		y, _ := b.Text()
		m, _ := a.Integer()
		n, _ := b.Integer()
		if x != y || m != n {
			t.Errorf("%s changed", k)
		}
	}
}

// TestPromptStructure checks canonical ordering, unmodified inputs and rejection before dispatch.
//
// Verifies: J-16@1/AC-01.
func TestPromptStructure(t *testing.T) {
	for index, src := range []string{"| p | p := Prompt new task: 'Review'. p output: 'JSON'. p rule: 'Short'. p input: 'Source' text: 'a  b'. Model complete: p", "Model complete: Prompt new", "| p | p := Prompt new task: 'A'. p task: 'B'. Model complete: p", "| p | p := Prompt new task: 'A'. p input: 'x' text: '1'. p input: 'x' text: '2'. Model complete: p"} {
		sent := ""
		_, _, err := ExecuteWithPromptBriefs(t.Context(), classlib.NewRuntime(), src, "prompt", func(_ context.Context, s string) (string, error) { sent = s; return "ok", nil }, TranscriptOutput{}, nil, nil, TextFiles{}, PromptBriefAccess{})
		if index == 0 {
			if err != nil || sent != "Task: Review\nInput Source: a  b\nRule: Short\nOutput: JSON" {
				t.Fatalf("%q %v", sent, err)
			}
		} else if err == nil || sent != "" {
			t.Fatalf("invalid prompt sent: %s", src)
		}
	}
}

// TestLocalHTTP verifies listener lifetime and actual client/server exchange across separate runtimes.
//
// Verifies: J-16@1/AC-07, J-16@1/AC-08.
func TestLocalHTTP(t *testing.T) {
	for _, mode := range []string{"success", "failure", "cancel"} {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			t.Skipf("loopback unavailable: %v", err)
		}
		if err != nil {
			t.Fatal(err)
		}
		address := ln.Addr().String()
		port := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		handler := "(req at: 'method') , (req at: 'path') , (req at: 'body')"
		if mode == "failure" {
			handler = "1 error: 'failed'"
		}
		done := make(chan error, 1)
		go func() {
			_, err := Execute(ctx, classlib.NewRuntime(), fmt.Sprintf("HTTPServer on: %d do: [:req | %s]", port, handler), "server")
			done <- err
		}()
		if mode == "cancel" {
			time.Sleep(50 * time.Millisecond)
			cancel()
		} else {
			r := classlib.NewRuntime()
			var v *object.Object
			for ctx.Err() == nil {
				v, err = Execute(ctx, r, fmt.Sprintf("HTTPClient request: 'POST' url: 'http://%s/example' body: 'hello'", address), "client")
				if err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err != nil {
				cancel()
				t.Fatal(err)
			}
			status, _ := r.DictionaryStringEntry(v, "status").Integer()
			body, _ := r.DictionaryStringEntry(v, "body").Text()
			if mode == "success" && (body != "POST/examplehello" || status != 200) || mode == "failure" && status != 500 {
				t.Errorf("HTTP %d %q", status, body)
			}
		}
		err = <-done
		cancel()
		if (mode == "success") != (err == nil) {
			t.Fatalf("%s: %v", mode, err)
		}
		ln, err = net.Listen("tcp4", address)
		if err != nil {
			t.Fatal(err)
		}
		ln.Close()
	}
}

// pipeListener hands off net.Pipe connections to a real HTTP server.
//
// Implements: J-16@1/AC-07.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

// Accept waits for a client or shutdown.
//
// Implements: J-16@1/AC-07.
func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

// Close unblocks pending accepts.
//
// Implements: J-16@1/AC-07.
func (l *pipeListener) Close() error { l.once.Do(func() { close(l.closed) }); return nil }

// Addr supplies an address for HTTP request metadata.
//
// Implements: J-16@1/AC-07.
func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080} }

// TestPipeHTTP runs both interpreter paths with real HTTP framing and checks shutdown.
//
// Verifies: J-16@1/AC-07, J-16@1/AC-08.
func TestPipeHTTP(t *testing.T) {
	for _, mode := range []string{"success", "failure", "cancel", "get"} {
		t.Run(mode, func(t *testing.T) {
			l := &pipeListener{conns: make(chan net.Conn), closed: make(chan struct{})}
			ready := make(chan struct{})
			tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				a, b := net.Pipe()
				select {
				case l.conns <- a:
					return b, nil
				case <-ctx.Done():
					a.Close()
					b.Close()
					return nil, ctx.Err()
				}
			}}
			defer tr.CloseIdleConnections()
			network := httpNetwork{transport: tr, listen: func(_ string, address string) (net.Listener, error) {
				if address != "127.0.0.1:8080" {
					return nil, fmt.Errorf("wrong endpoint %q", address)
				}
				close(ready)
				return l, nil
			}}
			ctx, cancel := context.WithTimeout(context.WithValue(t.Context(), networkKey{}, network), 3*time.Second)
			defer cancel()
			handler := "(req at: 'method') , (req at: 'path') , (req at: 'body')"
			if mode == "failure" {
				handler = "1 error: 'failed'"
			}
			done := make(chan error, 1)
			go func() {
				_, err := Execute(ctx, classlib.NewRuntime(), "HTTPServer on: 8080 do: [:req | "+handler+"]", "server")
				done <- err
			}()
			select {
			case <-ready:
			case err := <-done:
				t.Fatal(err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if mode == "cancel" {
				cancel()
			} else {
				r := classlib.NewRuntime()
				source := "HTTPClient request: 'POST' url: 'http://localhost:8080/example' body: 'hello'"
				if mode == "get" {
					source = "HTTPClient get: 'http://localhost:8080/example'"
				}
				v, err := Execute(ctx, r, source, "client")
				if err != nil {
					t.Fatal(err)
				}
				status, _ := r.DictionaryStringEntry(v, "status").Integer()
				body, _ := r.DictionaryStringEntry(v, "body").Text()
				if mode == "failure" {
					if status != 500 {
						t.Errorf("status %d", status)
					}
				} else if status != 200 || body != map[string]string{"success": "POST/examplehello", "get": "GET/example"}[mode] {
					t.Errorf("HTTP %d %q", status, body)
				}
			}
			err := <-done
			if (mode == "success" || mode == "get") != (err == nil) {
				t.Fatalf("%s: %v", mode, err)
			}
			select {
			case <-l.closed:
			default:
				t.Fatal("listener still open")
			}
		})
	}
}
