package smalltalk

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
)

// diagnosticTransport answers one outbound request without a network listener.
//
// Implements: J-20@1/AC-13.
type diagnosticTransport struct{ calls int }

// RoundTrip returns a fixture containing data excluded from HTTP evidence.
//
// Implements: J-20@1/AC-13, J-20@1/AC-14.
func (d *diagnosticTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	d.calls++
	req.Body.Close()
	return &http.Response{StatusCode: 201, Header: http.Header{"Set-Cookie": {"SENTINEL-cookie"}}, Body: io.NopCloser(strings.NewReader("SENTINEL-result"))}, nil
}

// TestHTTPDiagnostics checks that only transport metadata survives the request.
//
// Verifies: J-20@1/AC-10, J-20@1/AC-13, J-20@1/AC-14, J-20@1/AC-17.
func TestHTTPDiagnostics(t *testing.T) {
	transport := new(diagnosticTransport)
	ctx, rec := diagnostics.New(context.WithValue(t.Context(), networkKey{}, httpNetwork{transport: transport}), "Workspace")
	_, err := Execute(ctx, classlib.NewRuntime(), `HTTPClient request: 'POST' url: 'https://user:SENTINEL-pass@example.test/path?query=SENTINEL-query#SENTINEL-fragment' body: 'SENTINEL-request'`, "http")
	if err != nil {
		t.Fatal(err)
	}
	record := rec.Finish(err)
	raw, err := json.Marshal(record)
	if err != nil || transport.calls != 1 || len(record.Interactions) != 1 || strings.Contains(string(raw), "SENTINEL") {
		t.Fatal("unsafe or missing HTTP interaction")
	}
	event := record.Interactions[0]
	if event.Kind != "HTTP" || event.Outcome != "success" || event.Details["destination"] != "https://example.test" || event.Details["method"] != "POST" || event.Details["status"] != float64(201) {
		t.Error("incorrect request metadata")
	}
}
