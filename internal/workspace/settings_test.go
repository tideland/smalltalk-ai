package workspace

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
)

// TestSettingsHost verifies defaults, in-memory credentials and lease invalidation.
//
// Verifies: INC-0002/AC-01, INC-0002/AC-02, INC-0002/AC-03.
func TestSettingsHost(t *testing.T) {
	fixture := configureACP(t)
	t.Setenv("STAI_ACP_AGENTS", "")
	s, _ := testApplication(t)
	dir := t.TempDir()
	check(t, s.ConfigureProviders(dir, ""))
	v, err := s.LaunchUI(t.Context(), applicationExample, agent.Reference{})
	check(t, err)
	a := SettingsAccess{Owner: "tab", ProjectID: s.Snapshot().ID, Panel: v.ID, Version: v.Version}
	r, err := s.OpenSettings(a)
	check(t, err)
	a.Dialog, a.Sequence = r.Dialog, r.Sequence
	do := func(op SettingsOperation) any {
		t.Helper()
		r, err := s.Settings(t.Context(), a, op)
		check(t, err)
		a.Sequence = r.Sequence
		return r.Result
	}
	prev := http.DefaultTransport
	defer func() { http.DefaultTransport = prev }()
	const secret = "session-only-value"
	http.DefaultTransport = fixtureTransport{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("unexpected discovery request")
		}
		fmt.Fprint(w, `{"data":[{"id":"local"}]}`)
	})}
	p := SettingsOperation{Operation: "register-provider", Name: "Example", Base: "https://example.test/v1", Credential: secret}
	do(p)
	p.Base = "https://elsewhere.test/v1"
	if _, err = s.Settings(t.Context(), a, p); err == nil {
		t.Fatal("credential transferred")
	}
	do(SettingsOperation{Operation: "refresh-models", Name: p.Name})
	do(SettingsOperation{Operation: "default-model", Name: p.Name, Model: "local"})
	do(SettingsOperation{Operation: "check-agent", Adapter: fixture})
	do(SettingsOperation{Operation: "add-agent", Adapter: fixture})
	do(SettingsOperation{Operation: "test-agent", Name: fixture.Name})
	other := fixture
	other.Name = "Another"
	do(SettingsOperation{Operation: "add-agent", Adapter: other})
	do(SettingsOperation{Operation: "default-agent", Name: other.Name})
	config := do(SettingsOperation{Operation: "model-configuration"}).(ModelConfiguration)
	if config.Model != "local" || config.Agents[0] != other.Name || s.Snapshot().Dirty {
		t.Fatal(config)
	}
	stored, err := os.ReadFile(s.providers.path)
	check(t, err)
	if strings.Contains(string(stored), secret) {
		t.Fatal("session key persisted")
	}
	restored := NewWithSourceExecution(nil)
	defer restored.Shutdown()
	check(t, restored.ConfigureProviders(dir, ""))
	if restored.Providers()[0].Configured || restored.ModelConfiguration().Agents[0] != other.Name {
		t.Fatal("incorrect host persistence")
	}
	do(SettingsOperation{Operation: "remove-agent", Name: other.Name})
	do(SettingsOperation{Operation: "remove-agent", Name: fixture.Name})
	do(SettingsOperation{Operation: "remove-provider", Name: p.Name})
	if len(s.activeAgents()) != 0 || len(s.Providers()) != 0 {
		t.Fatal("preferences survived removal")
	}
	next := s.ResumeUI(a.Owner)
	if _, err = s.CloseSettings(a); !errors.Is(err, errSettingsStale) {
		t.Fatal(err)
	}
	child, err := s.DispatchUI(t.Context(), next.ID, next.Children[2].ID, "", nil)
	check(t, err)
	if _, err = s.OpenSettings(SettingsAccess{Owner: "tab", ProjectID: a.ProjectID, Panel: child.ID, Version: child.Version}); err == nil {
		t.Fatal("nested settings opened")
	}
}

// TestSettingsProbeRecovery checks cancellation without waiting on the service lock.
//
// Verifies: INC-0002/AC-01, INC-0002/AC-02.
func TestSettingsProbeRecovery(t *testing.T) {
	s, _ := testApplication(t)
	check(t, s.ConfigureProviders(t.TempDir(), ""))
	check(t, s.RegisterEndpoint("Test", "https://example.test/v1", "key"))
	v, err := s.LaunchUI(t.Context(), applicationExample, agent.Reference{})
	check(t, err)
	a := SettingsAccess{Owner: "tab", ProjectID: s.Snapshot().ID, Panel: v.ID, Version: v.Version}
	r, err := s.OpenSettings(a)
	check(t, err)
	a.Dialog, a.Sequence = r.Dialog, r.Sequence
	prev := http.DefaultTransport
	defer func() { http.DefaultTransport = prev }()
	started := make(chan struct{})
	http.DefaultTransport = fixtureTransport{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		fmt.Fprint(w, `{"data":[{"id":"late"}]}`)
	})}
	done := make(chan error, 1)
	go func() {
		_, err := s.Settings(t.Context(), a, SettingsOperation{Operation: "refresh-models", Name: "Test"})
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("probe did not start")
	}
	s.ResumeUI(a.Owner)
	if err := <-done; !errors.Is(err, errSettingsStale) || len(s.Providers()[0].Models) != 0 {
		t.Fatal(err)
	}
}

// TestSettingsLease verifies that an abandoned dialog cannot modify a resumed application.
//
// Verifies: INC-0002/AC-01.
func TestSettingsLease(t *testing.T) {
	s, _ := testApplication(t)
	v, err := s.LaunchUI(t.Context(), applicationExample, agent.Reference{})
	check(t, err)
	a := SettingsAccess{Owner: "tab", ProjectID: s.Snapshot().ID, Panel: v.ID, Version: v.Version}
	r, err := s.OpenSettings(a)
	check(t, err)
	a.Dialog, a.Sequence = r.Dialog, r.Sequence
	_, err = s.Settings(t.Context(), a, SettingsOperation{Operation: "keep-alive"})
	check(t, err)
	s.settings.until = time.Now().Add(-time.Second)
	next := s.CurrentUI()
	if next.Version <= v.Version || next.ID != v.ID {
		t.Fatal(next)
	}
	if _, err = s.Settings(t.Context(), a, SettingsOperation{Operation: "keep-alive"}); !errors.Is(err, errSettingsStale) {
		t.Fatal(err)
	}
	_, err = s.CloseUI(v.ID)
	check(t, err)
}
