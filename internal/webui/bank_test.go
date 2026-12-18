package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/workspace"
)

// TestBankProgress checks ordered panel updates and rejection of an incomplete extraction.
//
// Verifies: J-16@2/AC-11, J-16@2/AC-12, J-17@1/AC-09, J-17@1/AC-12, J-17@1/AC-21.
func TestBankProgress(t *testing.T) {
	s := workspace.NewWithModelExecution(nil, "fixture", func(context.Context, string) (string, error) { return `{"bookings":[]}`, nil })
	app, err := New(t.TempDir(), "127.0.0.1:12345", s)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Stop()
	for _, c := range []command{{Action: "create", Name: "bank.db"}, {Action: "stage-bank"}} {
		if r := request(t, app, c); r.Code != 200 {
			t.Fatal(r.Body.String())
		}
	}
	v, err := s.LaunchUI(t.Context(), "DemoApplication new run", agent.Reference{Identifier: "DemoApplication", Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(command{Action: "ui-event", ProjectID: s.Snapshot().ID, Panel: v.ID, Version: v.Version, Control: v.Children[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://"+app.host+"/api", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/x-ndjson")
	req.Header.Set("X-Workspace-Token", app.token)
	response := httptest.NewRecorder()
	app.ServeHTTP(response, req)
	if !response.Flushed {
		t.Fatal(response.Body.String())
	}
	decoder := json.NewDecoder(response.Body)
	for _, want := range []string{"Fetching bank statement", "Bank statement loaded and will be processed", "Expected 120 bookings"} {
		var event struct {
			Progress object.UIView
			View     object.UIView
			Error    string
		}
		if err := decoder.Decode(&event); err != nil {
			t.Fatal(err)
		}
		if event.Error != "" {
			if event.View.ID != v.ID || event.View.Version <= v.Version || !event.View.Application || !event.View.Children[2].Hidden || !event.View.Children[4].Children[0].Children[0].Hidden {
				t.Fatal("failed fetch did not restore the idle application")
			}
			if !strings.Contains(event.Error, want) {
				t.Fatal(event.Error)
			}
		} else if event.Progress.Children[1].Text != want {
			t.Fatal(event)
		}
	}

	replay := request(t, app, command{Action: "ui-event", ProjectID: s.Snapshot().ID, Panel: v.ID, Version: v.Version, Control: v.Children[0].ID})
	if replay.Code != 409 {
		t.Fatalf("replayed Fetch was not rejected: %d", replay.Code)
	}
	if _, err = s.CloseUI(v.ID); err != nil {
		t.Fatal(err)
	}
}
