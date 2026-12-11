package main

import (
	"log"
	"net/http"
	"time"

	"github.com/tideland/smalltalk-ai/internal/mcpfixture"
)

// main serves the Daily Plan reference data on a local MCP endpoint.
//
// Implements: J-15@1/AC-06.
func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", mcpfixture.ServeHTTP)
	server := &http.Server{Addr: "127.0.0.1:8091", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Print("Planning fixture available at http://127.0.0.1:8091/mcp")
	log.Fatal(server.ListenAndServe())
}
