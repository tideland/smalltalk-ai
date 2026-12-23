package diagnostics

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// TestHistoryLimits exercises count and byte eviction independently, including clear and copy isolation.
//
// Verifies: J-20@1/AC-01, J-20@1/AC-02, J-20@1/AC-03.
func TestHistoryLimits(t *testing.T) {
	var h History
	for range 21 {
		h.Add(Record{Origin: "Workspace"})
	}
	v := h.View()
	if len(v.Records) != 20 || !strings.Contains(string(v.Records[0]), `"id":2,`) {
		t.Fatal("count eviction")
	}
	v.Records[0][0] = 'x'
	if !json.Valid(h.View().Records[0]) {
		t.Fatal("history is mutable")
	}
	h.Clear()
	if h.bytes != 0 || len(h.View().Records) != 0 {
		t.Fatal("clear")
	}
	large := Record{Interactions: []Interaction{{Details: map[string]any{"response": strings.Repeat("x", 6<<20)}}}}
	for range 3 {
		h.Add(large)
	}
	if len(h.records) != 2 || h.bytes > 16<<20 || !strings.Contains(string(h.records[0][:60]), `"id":24,`) {
		t.Fatal("byte eviction", h.bytes)
	}
}

// TestBoundedFailure retains the first failure after exhausting a single execution's capture budget.
//
// Verifies: J-20@1/AC-02, J-20@1/AC-04, J-20@1/AC-14.
func TestBoundedFailure(t *testing.T) {
	ctx, r := New(t.Context(), "Workspace")
	Secret(ctx, "SENTINEL")
	Inspect(ctx, "test", map[string]any{"name": "temporary password", "value": "PRIVATE", "other": []string{"SENTINEL", "LATE-KEY"}})
	Secret(ctx, "LATE-KEY")
	Event(ctx, "Model", map[string]any{"response": strings.Repeat("x", maxDetail+1), "more": "Authorization: Bearer PRIVATE"})
	for range 600 {
		Event(ctx, "Inspect", nil)
	}
	Failure(ctx, errors.New("first SENTINEL"), []Frame{{Source: "SENTINEL", Bindings: map[string]string{"apiKey": "PRIVATE"}}})
	Failure(ctx, errors.New("second"), nil)
	record := r.Finish(errors.New("outer"))
	b, err := json.Marshal(record)
	if err != nil || len(b) > maxBytes || !record.Truncated || record.Error != "first [redacted]" || len(record.Interactions) != maxEvents || strings.Contains(string(b), "SENTINEL") || strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), "LATE-KEY") || record.FailedAt == nil {
		t.Fatal("unsafe or incomplete failure")
	}
}
