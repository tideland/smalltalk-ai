package acp

import "testing"

// TestFormValidation checks Unicode lengths, choices, required and unknown fields,
// and prevents declined or cancelled requests from carrying content.
//
// Verifies: J-17@1/AC-19, J-17@1/AC-20.
func TestFormValidation(t *testing.T) {
	limit := 2
	f := Form{
		Type: "object",
		Properties: map[string]Field{
			"topic": {Type: "string", MinLength: 1, MaxLength: &limit},
			"style": {Type: "string", Enum: []string{"short", "long"}},
		},
		Required: []string{"topic"},
	}
	for _, a := range []Answer{
		{Action: "decline"},
		{Action: "cancel"},
		{Action: "accept", Content: map[string]string{"topic": "🌊ü", "style": "short"}},
		{Action: "accept", Content: map[string]string{"topic": "X"}},
	} {
		if !f.Valid(a) {
			t.Errorf("valid %s decision rejected", a.Action)
		}
	}
	for _, a := range []Answer{
		{Action: "accept"},
		{Action: "accept", Content: map[string]string{"topic": ""}},
		{Action: "accept", Content: map[string]string{"topic": "abc"}},
		{Action: "accept", Content: map[string]string{"topic": "x", "style": "other"}},
		{Action: "accept", Content: map[string]string{"topic": "x", "extra": "unrequested"}},
		{Action: "decline", Content: map[string]string{"topic": "x"}},
		{Action: "cancel", Content: map[string]string{"topic": "x"}},
		{Action: "authorize"},
	} {
		if f.Valid(a) {
			t.Errorf("invalid %s decision accepted", a.Action)
		}
	}
}
