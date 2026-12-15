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

// TestMarkdownBriefWorkflow verifies scoped prompts, JSON text round trips,
// and review of the same accepted input with two immutable policy revisions.
//
// Verifies: J-12@1/AC-05, J-11@1/AC-01, J-11@1/AC-02, J-11@1/AC-03, J-11@1/AC-04, J-11@1/AC-08, J-11@1/AC-09, J-11@6/AC-18, J-11@6/AC-19, J-11@6/AC-20, J-16@1/AC-08.
func TestMarkdownBriefWorkflow(t *testing.T) {
	prompts := make(chan string, 3)
	service := NewWithModelExecution(nil, "fake", func(_ context.Context, prompt string) (string, error) {
		prompts <- prompt
		if strings.HasPrefix(prompt, "Task: Return only") {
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
		run, err := service.StartSourceWithBriefs(strategy, agent.Reference{Identifier: query, Version: version}, selections, input)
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
		t.Fatal("missing Brief selection succeeded")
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
	if err := service.Stage(project.Revision{Kind: "brief", Identifier: terminology.Identifier, Version: 1, Text: "Use deployment terminology."}); err != nil {
		t.Fatal(err)
	}
	first := submit(model, markdownReview, []agent.Reference{review, terminology}, documentID)
	firstID, err := service.AcceptExecution("", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Stage(project.Revision{Kind: "brief", Identifier: "EditorialPolicy", Version: 2, Text: "Keep blacklist in quoted source."}); err != nil {
		t.Fatal(err)
	}
	second := submit(model, markdownReview, []agent.Reference{{Identifier: "EditorialPolicy"}, terminology}, documentID)
	secondID, err := service.AcceptExecution("Second review", second.ID)
	if err != nil {
		t.Fatal(err)
	}
	p1, p2 := <-prompts, <-prompts
	if first.Brief != review || second.Brief.Version != 2 || !strings.Contains(p1, "Replace blacklist with blocklist.") || !strings.Contains(p2, "Keep blacklist in quoted source.") {
		t.Fatalf("unexpected revisions or prompts: %v %v %q %q", first.Brief, second.Brief, p1, p2)
	}
	_, doc1, _ := strings.Cut(p1, "\nInput Markdown: ")
	_, doc2, _ := strings.Cut(p2, "\nInput Markdown: ")
	doc1, _, _ = strings.Cut(doc1, "\n\nProject Brief (")
	doc2, _, _ = strings.Cut(doc2, "\n\nProject Brief (")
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
		if len(saved.Completions) != 1 || saved.Completions[0].Connection != "environment" ||
			saved.Completions[0].Model != "fake" || !slices.Equal(saved.Completions[0].Briefs, []agent.Reference{{Identifier: "EditorialPolicy", Version: map[string]int{firstID: 1, secondID: 2}[name]}}) {
			t.Fatalf("unexpected saved completion references: %+v", saved.Completions)
		}
		if err != nil || saved.Brief != want || len(saved.Briefs) != 2 || saved.Briefs[1] != terminology || saved.Label == "" {
			t.Fatalf("saved provenance %+v: %v", saved, err)
		}
	}
}

// TestPreparedReview checks preparation on first use and document reuse after reopening.
//
// Verifies: J-16@2/AC-09.
func TestPreparedReview(t *testing.T) {
	preparations, reviews := 0, 0
	s := NewWithModelExecution(nil, "fixture", func(_ context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "MarkdownStructure@") {
			preparations++
			return `{"sections":[]}`, nil
		}
		reviews++
		if !strings.Contains(prompt, markdownFixture) {
			t.Error("missing original Markdown")
		}
		return "Reviewed", nil
	})
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "markdown.db")
	check(t, s.Open(path, true))
	_, err := s.StageMarkdownExample()
	check(t, err)
	for i := range 2 {
		if i == 1 {
			check(t, s.Save())
			check(t, s.Close(false))
			check(t, s.Open(path, false))
		}
		run, err := s.StartEntry(agent.Reference{Identifier: markdownReview, Version: markdownReviewRevision})
		check(t, err)
		waitModelRun(t, s, run, agent.Succeeded)
		check(t, s.Release())
	}
	if preparations != 1 || reviews != 2 {
		t.Fatalf("prepared %d times, reviewed %d", preparations, reviews)
	}
}
