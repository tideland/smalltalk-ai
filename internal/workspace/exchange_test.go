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
// Verifies: J-19@1/AC-12, J-19@1/AC-13, J-19@1/AC-14.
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
	file, err := s.ExportClass(id, "daily-plan-example", 2)
	check(t, err)
	if strings.Contains(file, "127.0.0.1") {
		t.Fatal("endpoint leaked")
	}
	check(t, s.Close(true))
	dest := filepath.Join(dir, "to.db")
	check(t, s.Open(dest, true))
	id = s.Snapshot().ID
	for _, bad := range []string{file + "{}", file + "\xff", strings.Replace(file, "{", `{"format":"wrong",`, 1), strings.Replace(file, `"workspace": ""`, `"workspace": "("`, 1), strings.Replace(file, "stai-class", "other", 1), strings.Replace(file, "DailyPlan", "MCP", 1), strings.Replace(file, "\"run\"", "\"oops\"", 1), strings.Repeat("x", 524289)} {
		if _, err := s.ImportClass(id, bad, true, "class.DailyPlan", 1); err == nil {
			t.Fatal("accepted malformed file")
		}
	}
	preview, err := s.ImportClass(id, file, false, "", 0)
	check(t, err)
	if s.Snapshot().Dirty || preview.Version != 1 || preview.OriginVersion != 2 {
		t.Fatal("preview mutated destination")
	}
	local, err := s.ImportClass(id, file, true, preview.Identifier, 1)
	check(t, err)
	if _, err = s.ImportClass(id, file, true, local.Identifier, 1); err == nil {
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
	_, err = s.ImportClass(s.Snapshot().ID, file, true, r.Identifier, 3)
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
