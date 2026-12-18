package webui

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
)

// TestSyntaxRanges verifies editor diagnostics across lines, surrogate pairs and missing tokens.
//
// Verifies: J-17@2/AC-24.
func TestSyntaxRanges(t *testing.T) {
	app := fixture(t)
	for _, test := range []struct {
		kind, src string
		want      syntaxIssue
	}{
		{"method", "value\n ^ 42", syntaxIssue{}},
		{"method", "", syntaxIssue{0, 0, "missing method header"}},
		{"workspace", "'🌍'.\n'é'. 💡", syntaxIssue{11, 13, "unsupported character"}},
		{"workspace", "(42  \n  ", syntaxIssue{2, 3, "expected closing parenthesis"}},
		{"workspace", "($🌍", syntaxIssue{2, 4, "expected closing parenthesis"}},
		{"workspace", "'unfinished", syntaxIssue{0, 1, "unterminated string"}},
	} {
		r := request(t, app, command{Action: "check-syntax", Name: test.kind, Source: test.src})
		var got syntaxIssue
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &got) != nil || got != test.want {
			t.Errorf("%q: got %d %s, want %+v", test.src, r.Code, r.Body, test.want)
		}
	}
	if r := request(t, app, command{Action: "check-syntax", Name: "brief"}); r.Code != 400 {
		t.Fatal(r.Code, r.Body)
	}
}

// TestSyntaxDuringApplication checks a draft while an application owns the project and command lock.
//
// Verifies: J-17@2/AC-24.
func TestSyntaxDuringApplication(t *testing.T) {
	for _, direct := range []bool{false, true} {
		app := fixture(t)
		s := app.Service
		startupOK(t, s.Open(filepath.Join(t.TempDir(), "example.db"), true))
		if direct {
			app.direct = true
			s.SetDirect()
		}
		view, err := s.LaunchUI(t.Context(), "UIPanel new application", agent.Reference{})
		startupOK(t, err)
		before := s.Snapshot()
		app.commands.Lock()
		done := make(chan int, 1)
		go func() {
			r := request(t, app, command{Action: "check-syntax", Name: "workspace", Source: "self error: 'Never run this'."})
			done <- r.Code
		}()
		select {
		case code := <-done:
			app.commands.Unlock()
			if code != 200 || !reflect.DeepEqual(before, s.Snapshot()) || !reflect.DeepEqual(view, s.CurrentUI()) {
				t.Fatal("syntax check rejected or changed application state", code)
			}
		case <-time.After(2 * time.Second):
			app.commands.Unlock()
			t.Fatal("syntax check waited for the project command lock")
		}
	}
}
