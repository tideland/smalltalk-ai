package webui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/acp"
)

// TestFormReplies verifies correlation and single delivery while the ordinary
// command route is busy, including a late answer from an earlier cancelled turn.
//
// Verifies: J-17@1/AC-19, J-17@1/AC-20.
func TestFormReplies(t *testing.T) {
	app := fixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	keys := make(chan string, 1)
	host := app.interaction("project", func(data any) error {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		var event struct{ Agent, Key, Question string }
		if err = json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Agent != "Fixture" || event.Question != "Which report?" || event.Key == "" {
			return errors.New("invalid question")
		}
		keys <- event.Key
		return nil
	})
	form := acp.Form{Type: "object", Properties: map[string]acp.Field{"style": {Type: "string", Enum: []string{"short", "long"}}}, Required: []string{"style"}}
	finished := make(chan error, 1)
	ask := func(ctx context.Context) string {
		t.Helper()
		go func() {
			app.commands.Lock()
			defer app.commands.Unlock()
			a, err := host.Ask(ctx, "Fixture", "Which report?", form)
			if err == nil && (a.Action != "accept" || a.Content["style"] != "short") {
				err = errors.New("wrong response")
			}
			finished <- err
		}()
		select {
		case key := <-keys:
			return key
		case err := <-finished:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return ""
	}
	expired, stop := context.WithCancel(ctx)
	stale := ask(expired)
	stop()
	if !errors.Is(<-finished, context.Canceled) {
		t.Fatal("cancelled form stayed open")
	}
	key := ask(ctx)
	if stale == key {
		t.Fatal("form capability reused")
	}
	submit := func(key, project, value string) int {
		r := request(t, app, command{Action: "answer-form", ProjectID: project, Name: key, Answer: acp.Answer{Action: "accept", Content: map[string]string{"style": value}}})
		if strings.Contains(r.Body.String(), value) {
			t.Error("form data in response")
		}
		return r.Code
	}
	if submit(stale, "project", "short") != 409 || submit(key, "other", "short") != 409 || submit(key, "project", "sensitive") != 409 {
		t.Fatal("stale, invalid or cross-project form accepted")
	}
	statuses := make(chan int, 2)
	for range 2 {
		go func() { statuses <- submit(key, "project", "short") }()
	}
	if a, b := <-statuses, <-statuses; !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("concurrent replies: %d %d", a, b)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if submit(key, "project", "short") != 409 {
		t.Fatal("late answer accepted")
	}
}
