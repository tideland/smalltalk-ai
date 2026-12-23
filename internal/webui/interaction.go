package webui

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
)

// pendingForm pairs a private reply channel with a single event and schema.
//
// Implements: J-17@1/AC-19, J-17@1/AC-20.
type pendingForm struct {
	project string
	ctx     context.Context
	form    acp.Form
	answer  chan acp.Answer
}

// answerForm accepts one validated response without acquiring the callback lock.
//
// Implements: J-17@1/AC-19, J-17@1/AC-20.
func (s *Server) answerForm(w http.ResponseWriter, c command) {
	raw, ok := s.forms.Load(c.Name)
	if ok {
		p := raw.(*pendingForm)
		if p.ctx.Err() == nil && p.project == c.ProjectID && p.form.Valid(c.Answer) && s.forms.CompareAndDelete(c.Name, p) {
			p.answer <- c.Answer
			_, _ = w.Write([]byte("true"))
			return
		}
	}
	http.Error(w, "invalid or expired form", 409)
}

// interactive streams bounded updates and waits for a correlated answer or cancellation.
//
// Implements: J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20.
func (s *Server) interactive(ctx context.Context, w http.ResponseWriter, project string) context.Context {
	emit := func(v any) error {
		if err := json.NewEncoder(w).Encode(v); err != nil {
			return err
		}
		return http.NewResponseController(w).Flush()
	}
	return acp.WithInteraction(ctx, s.interaction(project, emit))
}

// interaction gives each form a fresh single-use capability scoped to the current
// project, turn and request. The adapter checks the session before calling Ask.
//
// Implements: J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20, J-20@1/AC-14.
func (s *Server) interaction(project string, emit func(any) error) acp.Interaction {
	return acp.Interaction{
		Activity: func(name string, v any) error { return emit(map[string]any{"agent": name, "activity": v}) },
		Ask: func(ctx context.Context, name, message string, form acp.Form) (acp.Answer, error) {
			key := rand.Text()
			diagnostics.Secret(ctx, key)
			p := &pendingForm{project, ctx, form, make(chan acp.Answer, 1)}
			s.forms.Store(key, p)
			defer s.forms.Delete(key)
			if err := emit(map[string]any{"agent": name, "question": message, "form": form, "key": key}); err != nil {
				return acp.Answer{}, err
			}
			select {
			case <-s.done:
				return acp.Answer{}, context.Canceled
			case <-ctx.Done():
				return acp.Answer{}, ctx.Err()
			case a := <-p.answer:
				return a, ctx.Err()
			}
		},
	}
}
