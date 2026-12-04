package workspace

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// TestMarkdownContextWorkflow verifies scoped prompts, JSON text round trips,
// and review of the same accepted input with two immutable policy revisions.
//
// Verifies: J-11@1/AC-01, J-11@1/AC-02, J-11@1/AC-03, J-11@1/AC-04, J-11@1/AC-08, J-11@1/AC-09, J-11@6/AC-18, J-11@6/AC-19, J-11@6/AC-20.
func TestMarkdownContextWorkflow(t *testing.T) {
	prompts := make(chan string, 3)
	service := NewWithModelExecution(nil, "fake", func(_ context.Context, prompt string) (string, error) {
		prompts <- prompt
		if strings.HasPrefix(prompt, "Return only") {
			return `{"sections":[{"number":"1","title":"Deployment","children":[{"number":"1.1","title":"Rollback","children":[]}]}]}`, nil
		}
		return "Review completed.", nil
	})
	path := filepath.Join(t.TempDir(), "markdown.db")
	if err := service.Open(path, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Shutdown() })
	if _, err := service.StageMarkdownExample(); err != nil {
		t.Fatal(err)
	}
	model := agent.Reference{Identifier: "openai-smalltalk", Version: 1}
	local := agent.Reference{Identifier: "local-smalltalk", Version: 1}
	submit := func(strategy agent.Reference, query string, selections []agent.Reference, input string) agent.Record {
		t.Helper()
		version := markdownDocumentRevision
		switch query {
		case markdownPreprocess:
			version = markdownModelRevision
		case markdownReview:
			version = markdownReviewRevision
		}
		run, err := service.StartSourceWithContexts(strategy, agent.Reference{Identifier: query, Version: version}, selections, input)
		if err != nil {
			t.Fatal(err)
		}
		record := waitModelRun(t, service, run, agent.Succeeded)
		if err := service.Release(); err != nil {
			t.Fatal(err)
		}

		return record
	}
	if _, err := service.StartSourceWithInputs(model, agent.Reference{Identifier: markdownPreprocess, Version: markdownModelRevision}, agent.Reference{Identifier: "missing"}, ""); err == nil {
		t.Fatal("missing Context selection succeeded")
	}
	preprocess := submit(model, markdownPreprocess, []agent.Reference{{Identifier: "MarkdownStructure"}}, "")
	documentID, err := service.AcceptExecution("", preprocess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prompt := <-prompts; !strings.Contains(prompt, markdownFixture) || !strings.Contains(prompt, "Number headings") {
		t.Fatal(prompt)
	}
	if err := service.Save(); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(false); err != nil {
		t.Fatal(err)
	}
	if err := service.Open(path, false); err != nil {
		t.Fatal(err)
	}
	submit(local, "markdown-document", nil, documentID)
	preview := service.ExecutionPreview()
	if preview == nil || !strings.Contains(preview.Value, "1.1 Rollback") {
		t.Fatalf("round-trip TOC: %+v", preview)
	}
	review := agent.Reference{Identifier: "EditorialPolicy", Version: 1}
	terminology := agent.Reference{Identifier: "ProjectTerminology", Version: 1}
	if err := service.Stage(project.Revision{Kind: "context", Identifier: terminology.Identifier, Version: 1, Text: "Use deployment terminology."}); err != nil {
		t.Fatal(err)
	}
	first := submit(model, markdownReview, []agent.Reference{review, terminology}, documentID)
	firstID, err := service.AcceptExecution("", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Stage(project.Revision{Kind: "context", Identifier: "EditorialPolicy", Version: 2, Text: "Keep blacklist in quoted source."}); err != nil {
		t.Fatal(err)
	}
	second := submit(model, markdownReview, []agent.Reference{{Identifier: "EditorialPolicy"}, terminology}, documentID)
	secondID, err := service.AcceptExecution("Second review", second.ID)
	if err != nil {
		t.Fatal(err)
	}
	p1, p2 := <-prompts, <-prompts
	if first.Context != review || second.Context.Version != 2 || !strings.Contains(p1, "Replace blacklist with blocklist.") || !strings.Contains(p2, "Keep blacklist in quoted source.") {
		t.Fatalf("unexpected revisions or prompts: %v %v %q %q", first.Context, second.Context, p1, p2)
	}
	_, doc1, _ := strings.Cut(p1, "\nMarkdown:\n")
	_, doc2, _ := strings.Cut(p2, "\nMarkdown:\n")
	doc1, _, _ = strings.Cut(doc1, "\n\nProject Context (")
	doc2, _, _ = strings.Cut(doc2, "\n\nProject Context (")
	if !slices.Equal(first.Contexts, []agent.Reference{review, terminology}) || !slices.Equal(second.Contexts, []agent.Reference{{Identifier: "EditorialPolicy", Version: 2}, terminology}) ||
		!strings.HasSuffix(p1, "Project Context (ProjectTerminology@1):\nUse deployment terminology.") ||
		!strings.HasSuffix(p2, "Project Context (ProjectTerminology@1):\nUse deployment terminology.") {
		t.Fatalf("unexpected ordered contexts: %v, %v", first.Contexts, second.Contexts)
	}
	if doc1 != markdownFixture || doc2 != markdownFixture || len(prompts) != 0 {
		t.Fatal("review changed or reprocessed the document")
	}
	if err := service.Save(); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(false); err != nil {
		t.Fatal(err)
	}
	if err := service.Open(path, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{firstID: "EditorialPolicy@1", secondID: "EditorialPolicy@2"} {
		saved, err := service.SavedExecution(name)
		if err != nil || saved.Context != want || len(saved.Contexts) != 2 || saved.Contexts[1] != terminology || saved.Label == "" {
			t.Fatalf("saved provenance %+v: %v", saved, err)
		}
	}
}
