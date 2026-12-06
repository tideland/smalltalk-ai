package openai

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestListModels verifies discovery transport, catalog validation, and safe errors.
//
// Verifies: J-12@1/AC-03, J-12@1/AC-08.
func TestListModels(t *testing.T) {
	for _, test := range []struct {
		name, body string
		status     int
		models     []string
	}{
		{"catalog", `{"data":[{"id":"second"},{"id":"first"},{"id":"first"}]}`, 200, []string{"first", "second"}},
		{"malformed", "{\"data\":[{\"id\":\"\xff\"}]}", 200, nil},
		{"denied", "private response test-key", 401, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.Method != http.MethodGet || request.URL.Path != "/v1/models" || request.Header.Get("Authorization") != "Bearer test-key" {
					t.Fatalf("unexpected model catalog request: %s %s", request.Method, request.URL.Path)
				}
				return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body))}, nil
			})}
			models, err := listModels(context.Background(), client, "test-key")
			if !slices.Equal(models, test.models) || (err == nil) != (test.models != nil) || (err != nil && strings.Contains(err.Error(), "test-key")) {
				t.Fatalf("models %v, error %v", models, err)
			}
		})
	}
}
