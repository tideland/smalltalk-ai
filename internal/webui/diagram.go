package webui

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
)

// serveDiagram delivers only the two trusted scripts in an opaque sandbox.
// Model text arrives separately by postMessage and never enters this document's source.
//
// Implements: J-17@1/AC-17.
func serveDiagram(w http.ResponseWriter) {
	page, err := assets.ReadFile("assets/diagram.html")
	if err != nil {
		http.Error(w, "missing diagram page", 500)
		return
	}
	compressed, err := assets.ReadFile("assets/mermaid.min.js.gz")
	if err != nil {
		http.Error(w, "missing renderer", 500)
		return
	}
	script, err := assets.ReadFile("assets/diagram.js")
	if err != nil {
		http.Error(w, "missing diagram handler", 500)
		return
	}
	renderer, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		http.Error(w, "invalid renderer", 500)
		return
	}
	defer renderer.Close()
	nonce := rand.Text()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'; sandbox allow-scripts")
	_, _ = w.Write(page)
	_, _ = fmt.Fprintf(w, "<script nonce=%q>", nonce)
	if _, err := io.Copy(w, renderer); err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "</script><script nonce=%q>%s</script>", nonce, script)
}
