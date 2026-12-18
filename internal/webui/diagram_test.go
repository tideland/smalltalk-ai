package webui

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// TestDiagramSandbox verifies isolation, per-response nonces and local renderer delivery.
//
// Verifies: J-17@1/AC-17, J-17@1/AC-22.
func TestDiagramSandbox(t *testing.T) {
	app := fixture(t)
	var last string
	for range 2 {
		r := httptest.NewRequest("GET", "http://"+app.host+"/assets/diagram.html", nil)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		policy := w.Header().Get("Content-Security-Policy")
		_, part, ok := strings.Cut(policy, "'nonce-")
		nonce, _, _ := strings.Cut(part, "'")
		if w.Code != 200 || !ok || nonce == "" || nonce == last || !strings.Contains(policy, "default-src 'none'") || !strings.Contains(policy, "sandbox allow-scripts") || strings.Contains(policy, "allow-same-origin") {
			t.Fatal(policy)
		}
		last = nonce
		body := w.Body.String()
		if strings.Count(body, "<script nonce=\""+nonce+"\">") != 2 || strings.Count(strings.ToLower(body), "</script>") != 2 || !strings.Contains(body, "mermaid.initialize") || strings.Contains(body, app.token) {
			t.Fatal("unexpected renderer document")
		}
	}
}
