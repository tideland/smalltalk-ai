package workspace

import (
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
	"os"
	"strings"
	"testing"
)

// TestBrowserMethodHelp checks every published header and its Smalltalk comment.
//
// Verifies: J-17@3/AC-25.
func TestBrowserMethodHelp(t *testing.T) {
	s, _ := testApplication(t)
	check(t, s.StageBank(s.Snapshot().ID))
	classes, err := s.Classes()
	check(t, err)
	count := 0
	for _, class := range classes {
		if !class.Builtin {
			continue
		}
		for _, m := range class.Methods {
			count++
			if m.Owner == "" || len(strings.TrimSpace(m.Description)) < 10 || strings.Contains(m.Description, `"`) || strings.HasPrefix(m.Description, "Answer the "+class.Class+" class message") || strings.HasPrefix(m.Description, "Evaluate "+m.Selector+" on a ") {
				t.Errorf("%s>>%s needs a usable comment: %q", class.Class, m.Selector, m.Description)
			}
			fields := strings.Fields(m.Header)
			if len(fields) == 0 {
				t.Errorf("%s>>%s has no header", class.Class, m.Selector)
				continue
			}
			selector := fields[0]
			for i := 2; i < len(fields); i += 2 {
				selector += fields[i]
			}
			if selector != m.Selector || strings.Contains(selector, ":") && len(fields) != 2*strings.Count(selector, ":") {
				t.Errorf("%s>>%s has incomplete header %q", class.Class, m.Selector, m.Header)
			}
		}
	}
	if count == 0 {
		t.Fatal("missing built-in references")
	}
	t.Logf("checked %d built-in method entries", count)
}

// TestDemoMethodHelp checks the opening comments and executes the documented schema lookup.
//
// Verifies: J-17@3/AC-25, J-16@5/AC-22.
func TestDemoMethodHelp(t *testing.T) {
	s, _ := testApplication(t)
	check(t, s.StageBank(s.Snapshot().ID))
	count := 0
	for _, rev := range s.project.Revisions() {
		if rev.Kind != "query" {
			continue
		}
		def, _, err := smalltalk.Decode(rev.Text)
		check(t, err)
		for _, method := range def.Methods {
			_, body, _ := strings.Cut(method.Source, "\n")
			if !strings.HasPrefix(strings.TrimSpace(body), `"`) {
				t.Errorf("missing comment on %s>>%s", def.Class, method.Selector)
			}
			count++
		}
	}
	if count == 0 {
		t.Fatal("missing demo methods")
	}
	t.Logf("checked %d demo methods", count)
	doc, err := os.ReadFile("../../docs/ai.md")
	check(t, err)
	_, section, _ := strings.Cut(string(doc), "### Discover a tool and its arguments")
	_, section, _ = strings.Cut(section, "```smalltalk\n")
	source, _, ok := strings.Cut(section, "\n```")
	if !ok {
		t.Fatal("missing discovery example")
	}
	resolve, closeSessions := sourceMCP(s.project)
	defer closeSessions(t.Context())
	rt := s.project.Runtime()
	result, _, err := smalltalk.ExecuteWithPromptBriefs(t.Context(), rt, source, "schema", nil, smalltalk.TranscriptOutput{}, nil, nil, smalltalk.TextFiles{}, smalltalk.PromptBriefAccess{MCP: resolve})
	check(t, err)
	encoded, err := rt.EncodeJSON(result)
	check(t, err)
	if text, _ := encoded.Text(); text != `["currency","months"]` {
		t.Fatal(text)
	}
}

// TestMCPDiscovery exercises metadata reads through the embedded DemoBank service.
//
// Verifies: J-17@4/AC-26.
func TestMCPDiscovery(t *testing.T) {
	var transcript strings.Builder
	s, _ := testApplication(t)
	check(t, s.StageBank(s.Snapshot().ID))
	resolve, closeSessions := sourceMCP(s.project)
	defer closeSessions(t.Context())
	rt := s.project.Runtime()
	doc, err := os.ReadFile("../../docs/ai.md")
	check(t, err)
	_, example, _ := strings.Cut(string(doc), "Use a single `tools` request for a menu.")
	_, example, _ = strings.Cut(example, "```smalltalk\n")
	example, _, _ = strings.Cut(example, "\n```")
	const bank = "(MCP connectionNamed: 'DemoBank') "
	for _, tc := range []struct{ source, want, problem string }{
		{bank + "toolNames", `["statement","savings","exchange_rates"]`, ""},
		{bank + "tools size", "3", ""},
		{"(" + bank + "tools at: 2) at: 'name'", `"savings"`, ""},
		{"((" + bank + "tools at: 1) at: 'inputSchema') at: 'required'", `["currency","months"]`, ""},
		{example, `"Read twelve months of USD bookings"`, ""},
		{bank + "descriptionFor: 'missing'", "", "does not advertise"},
		{bank + "descriptionFor: 1", "", "requires a tool name String"},
		{bank + "descriptionFor: ''", "", "requires a tool name String"},
	} {
		result, _, err := smalltalk.ExecuteWithPromptBriefs(t.Context(), rt, tc.source, "discovery", nil, smalltalk.TranscriptOutput{Append: func(s string) { transcript.WriteString(s) }}, nil, nil, smalltalk.TextFiles{}, smalltalk.PromptBriefAccess{MCP: resolve})
		if tc.problem != "" {
			if err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("%s: got %v, want %s", tc.source, err, tc.problem)
			}
			continue
		}
		check(t, err)
		encoded, err := rt.EncodeJSON(result)
		check(t, err)
		if got, _ := encoded.Text(); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.source, got, tc.want)
		}
	}
	if !strings.Contains(transcript.String(), "statement - Read twelve months of USD bookings") {
		t.Fatal(transcript.String())
	}
}
