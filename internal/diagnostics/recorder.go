// Package diagnostics collects detached observations for a single execution (ADR-12).
package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxBytes   = 16 << 20
	maxRecords = 20
	maxEvents  = 512
	maxDetail  = 256 << 10
)

// Site identifies an executing expression independently of the current draft.
//
// Implements: J-20@1/AC-04, J-20@1/AC-10.
type Site struct {
	Class    string `json:"class"`
	Document string `json:"document"`
	Revision string `json:"revision"`
	Selector string `json:"selector"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Block    bool   `json:"block"`
}

// Frame stores source and detached bindings for one dynamic invocation.
//
// Implements: J-20@1/AC-04, J-20@1/AC-07.
type Frame struct {
	Site
	Source   string `json:"source"`
	Bindings any    `json:"bindings"`
}

// Interaction describes an operation in invocation order, including its eventual outcome.
//
// Implements: J-20@1/AC-09, J-20@1/AC-10.
type Interaction struct {
	Kind       string         `json:"kind"`
	Started    time.Time      `json:"started"`
	DurationMs float64        `json:"durationMs"`
	Outcome    string         `json:"outcome"`
	Error      string         `json:"error,omitempty"`
	Site       Site           `json:"site"`
	Details    map[string]any `json:"details"`
}

// Record contains no pointers into an interpreter or project.
//
// Implements: J-20@1/AC-01, J-20@1/AC-02.
type Record struct {
	ID           uint64        `json:"id"`
	Origin       string        `json:"origin"`
	Started      time.Time     `json:"started"`
	DurationMs   float64       `json:"durationMs"`
	Outcome      string        `json:"outcome"`
	Error        string        `json:"error,omitempty"`
	Truncated    bool          `json:"truncated,omitempty"`
	FailedAt     *time.Time    `json:"failedAt,omitempty"`
	Frames       []Frame       `json:"frames"`
	Interactions []Interaction `json:"interactions"`
}

// Recorder belongs to one run. Callers may report concurrent progress.
//
// Implements: J-20@1/AC-01, J-20@1/AC-14.
type Recorder struct {
	mu             sync.Mutex
	record         Record
	site           func() Site
	secrets        []string
	remaining      int
	done, withheld bool
	lateSecrets    bool
}

// key isolates the recorder from other context values.
//
// Implements: J-20@1.
type key struct{}

// New starts a recorder scoped to ctx without changing its deadline.
//
// Implements: J-20@1/AC-01.
func New(ctx context.Context, origin string) (context.Context, *Recorder) {
	r := &Recorder{record: Record{Origin: origin, Started: time.Now(), Frames: []Frame{}, Interactions: []Interaction{}}, remaining: 10 << 20}
	return context.WithValue(ctx, key{}, r), r
}

// current returns nil for executions without detailed observation.
//
// Implements: J-20@1/AC-16.
func current(ctx context.Context) *Recorder {
	r, _ := ctx.Value(key{}).(*Recorder)
	return r
}

// Enabled reports whether this execution participates in diagnostics.
//
// Implements: J-20@1/AC-16.
func Enabled(ctx context.Context) bool { return current(ctx) != nil }

// CanInspect avoids constructing a graph after exhausting the event budget.
//
// Implements: J-20@1/AC-02, J-20@1/AC-09.
func CanInspect(ctx context.Context) bool {
	r := current(ctx)
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.available()
}

// available reserves independent space for a later failure.
//
// Implements: J-20@1/AC-02.
func (r *Recorder) available() bool {
	if r.done {
		return false
	}
	if r.remaining <= 0 || len(r.record.Interactions) >= maxEvents {
		r.record.Truncated = true
		return false
	}
	return true
}

// SetSite installs a lazy location on the interpreter thread until restored.
//
// Implements: J-20@1/AC-10.
func SetSite(ctx context.Context, site func() Site) func() {
	r := current(ctx)
	if r == nil {
		return func() {}
	}
	r.mu.Lock()
	old := r.site
	r.site = site
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		if !r.done {
			r.site = old
		}
		r.mu.Unlock()
	}
}

// Secret supplies host credentials to exclude from arbitrary nested content.
//
// Implements: J-20@1/AC-14.
func Secret(ctx context.Context, secrets ...string) {
	r := current(ctx)
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return
	}
	for _, s := range secrets {
		if s != "" && !slices.Contains(r.secrets, s) {
			if len(r.secrets) >= 128 || len(s) > 16384 {
				r.withheld = true
				return
			}
			// Prefer a complete credential to a shorter prefix shared by another key.
			i := 0
			for i < len(r.secrets) && len(r.secrets[i]) >= len(s) {
				i++
			}
			r.lateSecrets = r.lateSecrets || len(r.record.Interactions) > 0
			r.secrets = slices.Insert(r.secrets, i, strings.Clone(s))
		}
	}
}

var credential = regexp.MustCompile(`(?i)(?:bearer|basic)\s+[^\s",;]+|(?:authorization|cookie|token|x-api-key|api[_-]?key|password|access[_-]?token|session[_-]?(?:id|token)|secret)["']?\s*[:=]\s*["']?[^\r\n"']+`)

// Redact removes configured values and authentication material from text.
//
// Implements: J-20@1/AC-14.
func Redact(s string, secrets ...string) string {
	for _, secret := range secrets {
		if secret != "" && strings.Contains(s, secret) {
			// Keep replacement text from becoming input to a second substitution.
			var pairs []string
			for _, key := range secrets {
				if key != "" {
					pairs = append(pairs, key, "[redacted]")
				}
			}
			s = strings.NewReplacer(pairs...).Replace(s)
			break
		}
	}
	return credential.ReplaceAllString(s, "[redacted]")
}

// clean bounds text before retaining it, including slices of larger strings.
//
// Implements: J-20@1/AC-02, J-20@1/AC-14.
func (r *Recorder) clean(s string, n int) string {
	if len(s) > n {
		r.record.Truncated = true
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n] + "…"
	}
	return strings.Clone(Redact(s, r.secrets...))
}

// location detaches identifiers and removes secrets from metadata.
//
// Implements: J-20@1/AC-04, J-20@1/AC-14.
func (r *Recorder) location(s Site) Site {
	s.Class = r.clean(s.Class, 256)
	s.Document = r.clean(s.Document, 512)
	s.Selector = r.clean(s.Selector, 256)
	s.Revision = r.clean(s.Revision, 256)
	return s
}

// detached copies bounded adapter data and interpreter previews through their JSON shape.
//
// Implements: J-20@1/AC-02, J-20@1/AC-14.
func (r *Recorder) detached(v any, limit int) any {
	if s, ok := v.(string); ok {
		return r.clean(s, limit)
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) > limit {
		r.record.Truncated = true
		return "[omitted: size or encoding]"
	}
	var data any
	if json.Unmarshal(b, &data) != nil {
		return nil
	}
	return r.scrub(data)
}

// scrub also handles secret values in object keys and structured authentication fields.
//
// Implements: J-20@1/AC-14.
func (r *Recorder) scrub(v any) any {
	switch t := v.(type) {
	case string:
		return Redact(t, r.secrets...)
	case []any:
		for i, a := range t {
			t[i] = r.scrub(a)
		}
	case map[string]any:
		name, _ := t["name"].(string)
		if key, ok := t["key"].(map[string]any); ok {
			name, _ = key["value"].(string)
		}
		out := make(map[string]any, len(t))
		for k, a := range t {
			if k == "value" && credential.MatchString(name+"=value") {
				a = map[string]any{"value": "[redacted]"}
			} else if credential.MatchString(k + "=value") {
				a = "[redacted]"
			}
			out[Redact(k, r.secrets...)] = r.scrub(a)
		}
		return out
	}
	return v
}

// Failure preserves only the innermost error and its pre-unwind frames.
//
// Implements: J-20@1/AC-04.
func Failure(ctx context.Context, err error, frames []Frame) {
	r := current(ctx)
	if r == nil || err == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.record.Error != "" {
		return
	}
	now := time.Now()
	r.record.FailedAt = &now
	r.record.Error = r.clean(err.Error(), 4096)
	budget := 4 << 20
	for i, f := range frames {
		if i >= 64 || budget <= 0 {
			r.record.Truncated = true
			break
		}
		f.Site = r.location(f.Site)
		f.Source = r.clean(f.Source, min(maxDetail, budget))
		f.Bindings = r.detached(f.Bindings, maxDetail)
		b, _ := json.Marshal(f)
		budget -= len(b)
		r.record.Frames = append(r.record.Frames, f)
	}
}

// Inspect records the detached state at an explicit Smalltalk send.
//
// Implements: J-20@1/AC-09.
func Inspect(ctx context.Context, label string, value any) {
	Event(ctx, "Inspect", map[string]any{"label": label, "value": value})
}

// Event records an instantaneous observation.
//
// Implements: J-20@1/AC-10, J-20@1/AC-12.
func Event(ctx context.Context, kind string, details map[string]any) {
	Start(ctx, kind, details)(nil, nil)
}

// Start inserts an interaction now and returns a completion callback for its reply.
//
// Implements: J-20@1/AC-10.
func Start(ctx context.Context, kind string, details map[string]any) func(map[string]any, error) {
	noop := func(map[string]any, error) {}
	r := current(ctx)
	if r == nil {
		return noop
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.available() {
		return noop
	}
	e := Interaction{Kind: kind, Started: time.Now(), Details: map[string]any{}, Outcome: "cancelled"}
	if r.site != nil {
		e.Site = r.location(r.site())
	}
	i := len(r.record.Interactions)
	r.add(&e, details)
	r.record.Interactions = append(r.record.Interactions, e)
	return func(reply map[string]any, err error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.done {
			return
		}
		e := &r.record.Interactions[i]
		e.DurationMs = float64(time.Since(e.Started)) / float64(time.Millisecond)
		e.Outcome = outcome(err)
		if err != nil {
			e.Error = r.clean(err.Error(), 2048)
		}
		r.add(e, reply)
	}
}

// add accounts for encoded detail bytes during collection.
//
// Implements: J-20@1/AC-02.
func (r *Recorder) add(e *Interaction, data map[string]any) {
	for k, v := range data {
		if r.remaining <= 0 {
			r.record.Truncated = true
			return
		}
		if credential.MatchString(k + "=value") {
			v = "[redacted]"
		}
		a := r.detached(v, min(maxDetail, r.remaining))
		b, _ := json.Marshal(a)
		r.remaining -= len(b) + len(k) + 4
		e.Details[k] = a
	}
}

// outcome distinguishes cooperative termination from a failed operation.
//
// Implements: J-20@1/AC-01.
func outcome(err error) string {
	if err == nil {
		return "success"
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "cancelled"
	}
	return "failure"
}

// Finish transfers ownership of detached data and empties contexts retained by blocks.
//
// Implements: J-20@1/AC-01, J-20@1/AC-03.
func (r *Recorder) Finish(err error) Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.record.Origin = r.clean(r.record.Origin, 512)
	r.record.DurationMs = float64(time.Since(r.record.Started)) / float64(time.Millisecond)
	r.record.Outcome = outcome(err)
	if err != nil && r.record.Error == "" {
		r.record.Error = r.clean(err.Error(), 4096)
	}
	if r.lateSecrets && !r.withheld {
		// A transport can discover a credential after the initiating send.
		for i := range r.record.Interactions {
			event := &r.record.Interactions[i]
			event.Site = r.location(event.Site)
			event.Error = r.clean(event.Error, 2048)
			event.Details = r.scrub(event.Details).(map[string]any)
		}
	}
	if r.withheld {
		r.record.Origin = "Execution"
		r.record.Frames = []Frame{}
		r.record.Interactions = []Interaction{}
		r.record.Truncated = true
		if err != nil {
			r.record.Error = "Execution stopped. Details withheld."
		}
	}
	result := r.record
	r.record = Record{}
	r.done = true
	r.site = nil
	r.secrets = nil
	return result
}

// Truncated reports that a producer omitted part of a snapshot.
//
// Implements: J-20@1/AC-02.
func Truncated(ctx context.Context) {
	if r := current(ctx); r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.done {
			r.record.Truncated = true
		}
	}
}
