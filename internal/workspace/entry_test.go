package workspace

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestRunEntry verifies that staged run methods own execution and completion selection.
//
// Verifies: J-12@1/AC-04, J-12@1/AC-05, J-12@1/AC-10, J-16@1/AC-01.
func TestRunEntry(t *testing.T) {
	for _, withModel := range []bool{false, true} {
		var prompts []string
		service := NewWithSourceExecution(nil)
		if withModel {
			service = NewWithModelExecution(nil, "fixture", func(_ context.Context, text string) (string, error) {
				prompts = append(prompts, text)
				return "response", nil
			})
		}
		check(t, service.Open(filepath.Join(t.TempDir(), "entry.db"), true))
		result := "local"
		source := "run\n ^ 'local'"
		if withModel {
			result = "response"
			source = "run\n | prompt | prompt := Prompt new task: 'instruction'. prompt brief: 'Policy'. Model complete: prompt. ^ Model complete: (Prompt new task: 'separate instruction')"
			check(t, service.Stage(project.Revision{Kind: "brief", Identifier: "Policy", Version: 1, Text: "Use plain language."}))
		}
		def := smalltalk.Definition{Schema: smalltalk.Schema, Class: "Application", Superclass: "Object", Workspace: "1 unknownMessage"}
		text, err := smalltalk.Encode(def)
		check(t, err)
		check(t, service.Stage(project.Revision{Kind: "query", Identifier: "app", Version: 1, Text: text}))
		if _, err := service.StartEntry(agent.Reference{Identifier: "app", Version: 1}); err == nil {
			t.Fatal("class without a run method was accepted")
		}
		def.Methods = []smalltalk.Method{{Protocol: "execution", Selector: "run", Source: source}}
		text, err = smalltalk.Encode(def)
		check(t, err)
		check(t, service.Stage(project.Revision{Kind: "query", Identifier: "app", Version: 2, Text: text}))
		run, err := service.StartEntry(agent.Reference{Identifier: "app", Version: 2})
		check(t, err)
		waitModelRun(t, service, run, agent.Succeeded)
		preview := service.ExecutionPreview()
		if preview == nil || preview.Value != result {
			t.Fatalf("entry result: %+v", preview)
		}
		if withModel && (len(prompts) != 2 || !strings.Contains(prompts[0], "Policy@1") || prompts[1] != "Task: separate instruction") {
			t.Fatalf("entry prompts: %v", prompts)
		}
		if !withModel && len(prompts) != 0 {
			t.Fatal("local entry contacted a model")
		}
		check(t, service.Release())
		check(t, service.Shutdown())
	}
}

// TestBundledEntryPoints verifies the staged demo entry points can actually launch.
//
// Verifies: J-12@1/AC-10, J-16@1/AC-01.
func TestBundledEntryPoints(t *testing.T) {
	s := NewWithModelExecution(nil, "fixture", func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Task: Return only") {
			return `{"sections":[]}`, nil
		}
		return "reply", nil
	})
	t.Cleanup(func() { _ = s.Shutdown() })
	check(t, s.Open(filepath.Join(t.TempDir(), "demos.db"), true))
	local, _, err := reviewFixture()
	check(t, err)
	local, err = WithDemoEntry(local)
	check(t, err)
	check(t, s.Stage(local))
	_, _, err = s.StageModelExample()
	check(t, err)
	_, err = s.StageMarkdownExample()
	check(t, err)
	for _, ref := range []agent.Reference{
		{Identifier: local.Identifier, Version: local.Version},
		{Identifier: modelExample, Version: 2},
		{Identifier: markdownPreprocess, Version: markdownModelRevision},
		{Identifier: markdownReview, Version: markdownReviewRevision},
	} {
		run, err := s.StartEntry(ref)
		check(t, err)
		waitModelRun(t, s, run, agent.Succeeded)
		check(t, s.Release())
	}
}
