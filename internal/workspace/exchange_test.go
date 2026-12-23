package workspace

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestExchangeMCP moves one class without its service and exercises a new local edit.
//
// Verifies: J-19@1/AC-12, J-19@1/AC-13, J-19@1/AC-14, J-20@3/AC-20, J-20@3/AC-21.
func TestExchangeMCP(t *testing.T) {
	prior := http.DefaultTransport
	defer func() { http.DefaultTransport = prior }()
	http.DefaultTransport = fixtureTransport{handler: http.HandlerFunc(servePlanningFixture)}
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	dir := t.TempDir()
	check(t, s.Open(filepath.Join(dir, "from.db"), true))
	id := s.Snapshot().ID
	check(t, s.StageDailyPlan(id, "2026-12-11"))
	check(t, s.StageDailyPlan(id, "2026-12-11"))
	selection := LibrarySelection{Name: "Planning", Classes: []string{"DailyPlan"}}
	file, err := s.ExportLibrary(id, selection)
	check(t, err)
	if strings.Contains(file, "127.0.0.1") {
		t.Fatal("endpoint leaked")
	}
	check(t, s.Close(true))
	dest := filepath.Join(dir, "to.db")
	check(t, s.Open(dest, true))
	id = s.Snapshot().ID
	for _, bad := range []string{file + "{}", file + "\xff", strings.Replace(file, "{", `{"format":"wrong",`, 1), strings.Replace(file, `"workspace": ""`, `"workspace": "("`, 1), strings.Replace(file, "stai-library", "other", 1), strings.Replace(file, "DailyPlan", "MCP", 1), strings.Replace(file, "\"run\"", "\"oops\"", 1), strings.Repeat("x", LibraryLimit+1)} {
		if _, err := s.ImportLibrary(id, bad, nil, ""); err == nil {
			t.Fatal("accepted malformed file")
		}
	}
	view, err := s.ImportLibrary(id, file, nil, "")
	check(t, err)
	preview := view.Classes[0]
	if s.Snapshot().Dirty || preview.Version != 1 || preview.OriginVersion != 2 {
		t.Fatal("preview mutated destination")
	}
	_, err = s.ImportLibrary(id, file, &selection, view.Digest)
	check(t, err)
	local, _, err := s.Revision("query", preview.Identifier, 1)
	check(t, err)
	if _, err = s.ImportLibrary(id, file, &selection, view.Digest); err == nil {
		t.Fatal("accepted stale preview")
	}
	run, err := s.StartEntry(agent.Reference{Identifier: local.Identifier, Version: 1})
	check(t, err)
	waitModelRun(t, s, run, agent.Failed)
	check(t, s.EditMCP(id, "", &mcp.Definition{Name: "Planning", Endpoint: "http://127.0.0.1:8091/mcp"}))
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(dest, false))
	r, ok, err := s.Revision("query", local.Identifier, 1)
	check(t, err)
	if !ok || r != local {
		t.Fatal("lost origin")
	}
	d, _, err := smalltalk.Decode(r.Text)
	check(t, err)
	d.Methods[0].Source += "\n    \"Local edit\""
	r.Text, err = smalltalk.Encode(d)
	check(t, err)
	r.Version = 2
	check(t, s.Stage(r))
	run, err = s.StartEntry(agent.Reference{Identifier: r.Identifier, Version: 2})
	check(t, err)
	waitModelRun(t, s, run, agent.Succeeded)
	if !strings.Contains(s.ExecutionPreview().Value, "Team sync") {
		t.Fatal("missing fixture result")
	}
	check(t, s.Release())
	view, err = s.ImportLibrary(s.Snapshot().ID, file, nil, "")
	check(t, err)
	_, err = s.ImportLibrary(s.Snapshot().ID, file, &selection, view.Digest)
	check(t, err)
	if old, _, _ := s.Revision("query", r.Identifier, 2); old != r {
		t.Fatal("lost local edit")
	}
}

// TestStoredFormats verifies project file input, callback ordering and durable document identities.
//
// Verifies: J-19@1/AC-01, J-19@1/AC-02, J-19@1/AC-04, J-19@1/AC-05, J-19@1/AC-08.
func TestStoredFormats(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	path := filepath.Join(dir, "docs.db")
	check(t, s.Open(path, true))
	data := filepath.Join(dir, "data")
	check(t, os.Mkdir(data, 0700))
	check(t, s.SetDataDirectory(data))
	files, closeFiles := s.runFiles(data, path)
	defer closeFiles()
	eval := func(src string) (string, error) {
		v, _, err := smalltalk.ExecuteWithFiles(t.Context(), s.project.Runtime(), src, "formats", nil, nil, "", false, nil, files)
		if err != nil {
			return "", err
		}
		text, _ := v.Text()
		return text, nil
	}
	for format, src := range map[string]string{"JSON": `{"n":123456789012345678901}`, "CSV": "a,b\n1,ä\n", "Markdown": "# A\r\nHello"} {
		check(t, os.WriteFile(filepath.Join(data, format), []byte(src), 0600))
		d, _, err := smalltalk.ExecuteWithFiles(t.Context(), s.project.Runtime(), "(FileSystem workingDirectory / '"+format+"') readStreamDo: [:s | "+format+"Decoder readFrom: s]", "formats", nil, nil, "", false, nil, files)
		check(t, err)
		check(t, s.project.SetRoot(applicationRootPrefix+format+"Value", d))
	}
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	for name, want := range map[string]string{"JSON": `{"n":123456789012345678901}`, "CSV": "a,b\n1,ä\n", "Markdown": "# A\r\nHello"} {
		d, ok := s.project.Root(applicationRootPrefix + name + "Value")
		if !ok || d.Class().Name() != name+"Document" {
			t.Fatal(name)
		}
		check(t, s.project.SetRoot(applicationRootPrefix+name+"Value", d))
		v, _, err := smalltalk.ExecuteWithPromptBriefs(t.Context(), s.project.Runtime(), name+"Value asString", "stored", nil, smalltalk.TranscriptOutput{}, nil, nil, files, smalltalk.PromptBriefAccess{Project: projectSource(s.project)})
		check(t, err)
		if got, _ := v.Text(); got != want {
			t.Fatal(name, got)
		}
	}
	csv := "x\r\n" + strings.Repeat(strings.Repeat("ä", 2000)+"\r\n", 90)
	file := filepath.Join(data, "large.csv")
	check(t, os.WriteFile(file, []byte(csv), 0600))
	got, err := eval(`| count | count := 0. (FileSystem workingDirectory / 'large.csv') readStreamDo: [:s | CSVDecoder readFrom: s do: [:row | count := count + 1]]. count asString`)
	check(t, err)
	if got != "90" {
		t.Fatal(got)
	}
	check(t, os.WriteFile(file, []byte(csv+"\xff"), 0600))
	_, err = eval(`(FileSystem workingDirectory / 'large.csv') readStreamDo: [:s | CSVDecoder readFrom: s do: [:row | 'stop' error: 'first delivered']]`)
	if err == nil || !strings.Contains(err.Error(), "first delivered") {
		t.Fatal(err)
	}
}

// TestExchangeGuides executes the published Workspace snippets in page order.
//
// Verifies: J-19@1/AC-16.
func TestExchangeGuides(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	s.UseProjectFileDirectories()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	path := filepath.Join(dir, "guide.db")
	check(t, s.Open(path, true))
	check(t, s.Stage(project.Revision{Kind: "agent", Identifier: "guide", Version: 1, Text: localStrategy}))
	for page, expected := range map[string][]string{
		"data-types": {"007 = 13.50", "0.33", "12.50", "Kept"},
		"streams":    {"{\"n\":42} ", "007|~a|b~\n", "5", "Proposed", "5"},
	} {
		b, err := os.ReadFile("../../docs/" + page + ".md")
		check(t, err)
		examples := strings.Split(string(b), "```smalltalk\n")[1:]
		if len(examples) != len(expected) {
			t.Fatal(page, len(examples))
		}
		for i, example := range examples {
			src, _, _ := strings.Cut(example, "```")
			text, err := smalltalk.Encode(smalltalk.Definition{Schema: smalltalk.Schema, Class: "Guide", Superclass: "Object", Workspace: src})
			check(t, err)
			version := len(s.project.Revisions()) + 1
			check(t, s.Stage(project.Revision{Kind: "query", Identifier: "examples", Version: version, Text: text}))
			run, err := s.StartSource(agent.Reference{Identifier: "guide", Version: 1}, agent.Reference{Identifier: "examples", Version: version})
			check(t, err)
			waitModelRun(t, s, run, agent.Succeeded)
			if got := s.ExecutionPreview().Value; got != expected[i] {
				t.Errorf("%s %d got %q", page, i, got)
			}
			check(t, s.Release())
			if w := s.PendingFileWrite(); w != nil {
				check(t, s.ApplyFileWrite(w.ID, false))
			}
		}
	}
}

// TestMarkdownClassName checks the standard hierarchy and reuse of the former demo name.
//
// Verifies: J-20@2/AC-19.
func TestMarkdownClassName(t *testing.T) {
	s := NewWithSourceExecution(nil)
	t.Cleanup(func() { _ = s.Shutdown() })
	path := filepath.Join(t.TempDir(), "markdown.db")
	check(t, s.Open(path, true))
	classes, err := s.Classes()
	check(t, err)
	want := map[string]string{"MarkdownDocument": "Document", "MarkdownEncoder": "Encoder", "MarkdownDecoder": "Decoder", "UIMarkdown": "UI"}
	for _, c := range classes {
		if c.Class == "Markdown" {
			t.Fatal("obsolete built-in Markdown")
		}
		if parent, ok := want[c.Class]; ok && c.Builtin && c.Superclass == parent {
			delete(want, c.Class)
		}
	}
	if len(want) != 0 {
		t.Fatal("missing or misplaced Markdown classes", want)
	}
	text, err := smalltalk.Encode(smalltalk.Definition{Schema: smalltalk.Schema, Class: "Markdown", Superclass: "Object", Workspace: "Markdown new"})
	check(t, err)
	rev := project.Revision{Kind: "query", Identifier: "user-markdown", Version: 1, Text: text}
	check(t, s.Stage(rev))
	_, err = smalltalk.Activate(s.project.Runtime(), sourceRevision(rev))
	check(t, err)
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	classes, err = s.Classes()
	check(t, err)
	for _, c := range classes {
		if c.Class == "Markdown" && !c.Builtin && c.Superclass == "Object" {
			return
		}
	}
	t.Fatal("project-defined Markdown missing after reopen")
}

// TestLibraryRoundTrip exercises a child-first selection, optional Briefs and rollback of a late conflict.
//
// Verifies: J-20@3/AC-20, J-20@3/AC-21, J-20@3/AC-22, J-20@3/AC-23.
func TestLibraryRoundTrip(t *testing.T) {
	s := NewWithSourceExecution(nil)
	defer s.Shutdown()
	dir := t.TempDir()
	check(t, s.Open(filepath.Join(dir, "origin.db"), true))
	stage := func(name, parent, method string) {
		t.Helper()
		selector := strings.Fields(method)[0]
		text, err := smalltalk.Encode(smalltalk.Definition{Schema: smalltalk.Schema, Class: name, Superclass: parent, Workspace: "1 / 0", Methods: []smalltalk.Method{{Protocol: "example", Selector: selector, Source: method}}})
		check(t, err)
		check(t, s.Stage(project.Revision{Kind: "query", Identifier: name, Version: 1, Text: text}))
	}
	stage("Processor", "Object", "answer ^ 42")
	stage("Report", "Processor", "run ^ self answer")
	stage("Unrelated", "Object", "run ^ 99")
	brief := func(version int, text string) {
		t.Helper()
		check(t, s.Stage(project.Revision{Kind: "brief", Identifier: "Rules", Version: version, Text: text}))
	}
	brief(1, "old source text")
	brief(2, "Use headings")
	check(t, s.SetBriefLearn("Rules", true))
	check(t, s.Stage(project.Revision{Kind: "brief", Identifier: "Extra", Version: 1, Text: "Optional"}))
	all := LibrarySelection{Name: "Analysis", Description: "Grüße", Classes: []string{"Report", "Processor"}, Briefs: []string{"Rules", "Extra"}}
	stale := all
	stale.BriefVersions = map[string]int{"Rules": 1}
	if _, err := s.ExportLibrary(s.Snapshot().ID, stale); err == nil {
		t.Fatal("exported a changed Brief")
	}
	file, err := s.ExportLibrary(s.Snapshot().ID, all)
	check(t, err)
	if strings.Contains(file, "old source text") || strings.Contains(file, "Unrelated") {
		t.Fatal("unselected content exported")
	}
	check(t, s.Close(true))
	dest := filepath.Join(dir, "target.db")
	check(t, s.Open(dest, true))
	id := s.Snapshot().ID
	brief(1, "local policy")
	check(t, s.Save())
	view, err := s.ImportLibrary(id, file, nil, "")
	check(t, err)
	if view.Description != "Grüße" || !view.Classes[0].Missing || view.Briefs[0].Version != 1 || !view.Briefs[0].Learn || s.Snapshot().Dirty {
		t.Fatal(view)
	}
	for _, bad := range []LibrarySelection{{Classes: []string{"Report"}}, {Classes: all.Classes, Briefs: []string{"Rules", "Unknown"}}} {
		if _, err = s.ImportLibrary(id, file, &bad, view.Digest); err == nil {
			t.Fatal("accepted incomplete selection")
		}
		if _, ok, _ := s.Revision("query", "class.Processor", 1); ok || s.Snapshot().Dirty {
			t.Fatal("partial staging")
		}
		got, err := s.ExportBrief("Rules")
		check(t, err)
		if got.Revisions[0].Text != "local policy" {
			t.Fatal("partial Brief change")
		}
	}
	partial := LibrarySelection{Classes: []string{"Processor"}}
	_, err = s.ImportLibrary(id, file, &partial, view.Digest)
	check(t, err)
	if _, err = s.ImportLibrary(id, file, &all, view.Digest); err == nil {
		t.Fatal("stale confirmation")
	}
	view, err = s.ImportLibrary(id, file, nil, "")
	check(t, err)
	if view.Classes[0].Missing || view.Classes[1].Version != 2 {
		t.Fatal(view)
	}
	_, err = s.ImportLibrary(id, file, &LibrarySelection{Classes: []string{"Report"}, Briefs: []string{"Rules"}}, view.Digest)
	check(t, err)
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(dest, false))
	if _, ok, _ := s.Revision("brief", "Extra", 1); ok {
		t.Fatal("unselected Brief imported")
	}
	got, err := s.ExportBrief("Rules")
	check(t, err)
	if !got.Learn || len(got.Revisions) != 1 || got.Revisions[0] != (BriefFileText{Number: 2, Text: "Use headings"}) {
		t.Fatal(got)
	}
	if old, ok := s.project.Revision("brief", "Rules", 1); !ok || old.Text != "local policy" {
		t.Fatal("lost prior history")
	}
	run, err := s.StartEntry(agent.Reference{Identifier: "class.Report", Version: 1})
	check(t, err)
	waitModelRun(t, s, run, agent.Succeeded)
	if s.ExecutionPreview().Value != "42" {
		t.Fatal(s.ExecutionPreview())
	}
	check(t, s.Release())
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(filepath.Join(dir, "incompatible.db"), true))
	stage("Report", "Object", "run ^ 1")
	check(t, s.Save())
	id = s.Snapshot().ID
	view, err = s.ImportLibrary(id, file, nil, "")
	check(t, err)
	if _, err = s.ImportLibrary(id, file, &all, view.Digest); err == nil || !strings.Contains(err.Error(), "superclass") {
		t.Fatal(err)
	}
	if _, ok, _ := s.Revision("query", "class.Processor", 1); ok || s.Snapshot().Dirty {
		t.Fatal("earlier class survived failure")
	}
}
