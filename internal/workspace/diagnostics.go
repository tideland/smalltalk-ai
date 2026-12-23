package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// SetDiagnosticAccess supplies the browser capability for redaction and opts direct launches into capture.
//
// Implements: J-20@1/AC-14, J-20@1/AC-16.
func (s *Service) SetDiagnosticAccess(token string, directDetails bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.capability = token
	s.directDetails = directDetails
}

// beginDiagnostics registers credentials before executing any source under workspace ownership.
//
// Implements: J-20@1/AC-01, J-20@1/AC-14, J-20@1/AC-16.
func (s *Service) beginDiagnostics(ctx context.Context, origin string) (context.Context, *diagnostics.Recorder) {
	if s.direct && !s.directDetails {
		return ctx, nil
	}
	s.diagnosticEnv = nil
	for _, d := range s.project.MCPConnections() {
		if d.TokenEnv != "" {
			s.diagnosticEnv = append(s.diagnosticEnv, d.TokenEnv)
		}
	}
	ctx, r := diagnostics.New(ctx, origin)
	diagnostics.Secret(ctx, s.diagnosticSecrets()...)
	return ctx, r
}

// publishRun finalises a terminal run once, even when Release wins the race with its waiter.
//
// Implements: J-20@1/AC-01, J-20@1/AC-17.
func (s *Service) publishRun() {
	if s.recording == nil {
		return
	}
	run := s.run.Snapshot()
	err := run.Err
	switch run.State {
	case agent.Cancelled:
		err = errors.Join(context.Canceled, err)
	case agent.Failed:
		if err == nil {
			err = errors.New("verification failed")
		}
	case agent.Succeeded:
	default:
		return
	}
	r := s.recording.Finish(err)
	if run.State == agent.Cancelled {
		r.Outcome = "cancelled"
	}
	if strings.HasPrefix(r.Origin, "Entry ") && run.State == agent.Succeeded {
		kind := "Batch "
		if s.preview != nil && s.preview.Class == "UIPanel" {
			kind = "Application "
		}
		r.Origin = kind + strings.TrimPrefix(r.Origin, "Entry ")
	}
	s.history.Add(r)
	s.recording = nil
}

// Diagnostics exposes only detached data for the current project, including while an application owns it.
//
// Implements: J-20@1/AC-03, J-20@1/AC-15, J-20@1/AC-16.
func (s *Service) Diagnostics(id string, clear bool) (diagnostics.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || id != s.state.ID {
		return diagnostics.View{}, project.ErrConflict
	}
	if s.direct && !s.directDetails {
		return diagnostics.View{}, ErrBusy
	}
	s.publishRun()
	if clear {
		s.history.Clear()
	}
	return s.history.View(), nil
}

// DiagnosticsVersion allows event consumers to invalidate stale details without polling payloads.
//
// Implements: J-20@1/AC-03.
func (s *Service) DiagnosticsVersion() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publishRun()
	return s.history.Version
}

// SafeDiagnosticText filters ordinary error messages independently of detailed capture.
//
// Implements: J-20@1/AC-14.
func (s *Service) SafeDiagnosticText(text string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return diagnostics.Redact(text, s.diagnosticSecrets()...)
}

// diagnosticSecrets collects configured secrets while the workspace holds the project.
//
// Implements: J-20@1/AC-14.
func (s *Service) diagnosticSecrets() []string {
	secrets := []string{s.capability, os.Getenv("OPENAI_API_KEY")}
	s.providers.mu.Lock()
	for _, key := range s.providers.keys {
		secrets = append(secrets, key)
	}
	s.providers.mu.Unlock()
	for _, a := range s.activeAgents() {
		for _, name := range a.Env {
			secrets = append(secrets, os.Getenv(name))
		}
	}
	for _, name := range s.diagnosticEnv {
		secrets = append(secrets, strings.TrimSpace(os.Getenv(name)))
	}
	return secrets
}

// FilterObservation removes echoed credentials from ordinary SSE output without
// touching the runtime, changing numeric IDs or retaining a second event history.
//
// Implements: J-20@1/AC-14.
func (s *Service) FilterObservation(data []byte) []byte {
	s.mu.Lock()
	secrets := s.diagnosticSecrets()
	s.mu.Unlock()
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		encoded, _ := json.Marshal(secret)
		if !bytes.Contains(data, encoded[1:len(encoded)-1]) {
			continue
		}
		var value any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if decoder.Decode(&value) != nil {
			return nil
		}
		var filter func(any) any
		filter = func(v any) any {
			switch item := v.(type) {
			case string:
				return diagnostics.Redact(item, secrets...)
			case []any:
				for i, a := range item {
					item[i] = filter(a)
				}
			case map[string]any:
				for k, a := range item {
					item[k] = filter(a)
				}
			}
			return v
		}
		result, _ := json.Marshal(filter(value))
		return result
	}
	return data
}
