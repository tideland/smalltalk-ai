package workspace

import (
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const markdownPreprocess = "markdown-preprocessor"
const markdownReview = "markdown-reviewer"
const markdownModelRevision = 10
const markdownReviewRevision = 10
const markdownDocumentRevision = 5

const markdownFixture = `# Deployment
Use the blacklist to restrict inbound traffic.

## Rollback
Keep the previous image available.`

// StageMarkdownExample stages a repeatable Markdown workflow and its two Briefs.
//
// Implements: J-11@1/AC-08, J-11@1/AC-09.
func (s *Service) StageMarkdownExample() (project.Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return project.Revision{}, err
	}
	revisions, err := markdownExample()
	if err != nil {
		return project.Revision{}, err
	}
	for _, revision := range revisions {
		if err := s.validateStage(revision); err != nil {
			return project.Revision{}, err
		}
		if existing, ok := s.project.Revision(revision.Kind, revision.Identifier, revision.Version); ok && existing != revision {
			return project.Revision{}, fmt.Errorf("%w: %s@%d", project.ErrConflict, revision.Identifier, revision.Version)
		}
	}
	for _, revision := range revisions {
		if err := s.putStage(revision); err != nil {
			return project.Revision{}, err
		}
	}
	return revisions[0], nil
}

// markdownExample defines editable Smalltalk classes backed by a fixed text fixture.
//
// Implements: J-11@1/AC-08, J-11@1/AC-09, J-11@6/AC-20, J-12@1/AC-05, J-13@1/AC-04, J-13@1/AC-05, J-16@1/AC-01, J-19@1/AC-11.
func markdownExample() ([]project.Revision, error) {
	definitions := []struct {
		identifier, class string
		slots, imports    []string
		workspace         string
		methods           []smalltalk.Method
	}{
		{markdownPreprocess, "MarkdownPreprocessor", nil, []string{"MarkdownReader", "EditorialDocument"},
			"MarkdownPreprocessor new prepare", []smalltalk.Method{{Protocol: "preprocessing", Selector: "prepare", Source: `prepare
    | source prompt reply tree data document |
    source := MarkdownReader new asString.
    prompt := Prompt new task: 'Return only a JSON object with a sections array. Each section has number and title Strings and a children array of the same shape. Preserve order and use empty children arrays for leaves.'.
    prompt input: 'Markdown' text: source.
    prompt brief: #MarkdownStructure improving:
        'Check the Markdown headings against the reply. If it missed a heading, misnumbered a section, or attached a child to the wrong parent, add a reusable rule that prevents that specific error. Keep the existing rules that worked.'.
    reply := Model complete: prompt.
    tree := JSONDecoder decode: reply.
    data := Dictionary new.
    data at: 'source' put: source.
    data at: 'sections' put: (tree at: 'sections').
    document := EditorialDocument new fromJSON: (JSONDecoder decode: (JSONEncoder encode: data)).
    Transcript show: document tableOfContents.
    PreparedDocument := document toJSON asJSONString.
    ^ PreparedDocument`},
				{Protocol: "execution", Selector: "prepared", Source: "prepared\n    (PreparedDocument = nil) ifTrue: [ self prepare ].\n    ^ PreparedDocument"},
				{Protocol: "execution", Selector: "run", Source: "run\n    ^ self prepare"}}},
		{markdownReview, "MarkdownReviewer", nil, []string{"EditorialDocument", "MarkdownPreprocessor"}, "MarkdownReviewer new review",
			[]smalltalk.Method{{Protocol: "reviewing", Selector: "review", Source: `review
    | document |
    document := EditorialDocument new fromJSON: (JSONDecoder decode: Prompt documentJSON).
    ^ self reviewText: document asString`},
				{Protocol: "execution", Selector: "run", Source: "run\n    ^ self reviewText: (EditorialDocument new fromJSON: (JSONDecoder decode: MarkdownPreprocessor new prepared)) asString"},
				{Protocol: "reviewing", Selector: "reviewText:", Source: `reviewText: text
    | prompt |
    prompt := Prompt new task: 'Review the Markdown using the selected editorial policy.'.
    prompt input: 'Markdown' text: text.
    prompt brief: #EditorialPolicy.
    ^ Model complete: prompt`}}},
		{"markdown-reader", "MarkdownReader", nil, nil, "MarkdownReader new asString",
			[]smalltalk.Method{{Protocol: "reading", Selector: "asString", Source: "asString\n    ^ '" + markdownFixture + "'"}}},
		{"markdown-section", "MarkdownSection", []string{"number", "title", "children"}, nil, "MarkdownSection new",
			[]smalltalk.Method{
				{Protocol: "mapping", Selector: "jsonFieldMap", Source: `jsonFieldMap
    | fields |
    fields := Dictionary new.
    fields at: 'number' put: 'number String required nonNull'.
    fields at: 'title' put: 'title String required nonNull'.
    fields at: 'children' put: 'children []MarkdownSection required nonNull'.
    ^ fields`},
				{Protocol: "reading", Selector: "appendContentsTo:", Source: `appendContentsTo: lines
    lines add: (number , ' ' , title).
    children do: [:child | child appendContentsTo: lines]`},
			}},
		{"markdown-document", "EditorialDocument", []string{"source", "sections"}, []string{"MarkdownSection"},
			"(EditorialDocument new fromJSON: (JSONDecoder decode: Prompt documentJSON)) tableOfContents",
			[]smalltalk.Method{
				{Protocol: "mapping", Selector: "jsonFieldMap", Source: `jsonFieldMap
    | fields |
    fields := Dictionary new.
    fields at: 'source' put: 'source String required nonNull'.
    fields at: 'sections' put: 'sections []MarkdownSection required nonNull'.
    ^ fields`},
				{Protocol: "reading", Selector: "asString", Source: "asString\n    ^ source"},
				{Protocol: "reading", Selector: "tableOfContents", Source: `tableOfContents
    | lines text |
    lines := OrderedCollection new.
    sections do: [:section | section appendContentsTo: lines].
    text := ''.
    lines do: [:line | text := text , line , '
'].
    ^ text`},
			}},
	}
	var revisions []project.Revision
	for _, definition := range definitions {
		var shared []string
		if definition.identifier == markdownPreprocess {
			shared = []string{"PreparedDocument"}
		}
		text, err := smalltalk.Encode(smalltalk.Definition{ClassVariables: shared, Schema: smalltalk.Schema, Class: definition.class, Superclass: "Markdown",
			Slots: definition.slots, Imports: definition.imports, Methods: definition.methods, Workspace: definition.workspace})
		if err != nil {
			return nil, err
		}
		version := 2
		switch definition.identifier {
		case markdownPreprocess:
			version = markdownModelRevision
		case markdownReview:
			version = markdownReviewRevision
		case "markdown-document":
			version = markdownDocumentRevision
		}
		revisions = append(revisions, project.Revision{Kind: "query", Identifier: definition.identifier, Version: version, Text: text})
	}
	return append(revisions,
		project.Revision{Kind: "agent", Identifier: "openai-smalltalk", Version: 1, Text: modelStrategy},
		project.Revision{Kind: "agent", Identifier: "local-smalltalk", Version: 1, Text: localStrategy},
		project.Revision{Kind: "brief", Identifier: "MarkdownStructure", Version: 1, Text: "Number headings hierarchically starting from 1. Treat level two headings as children of the preceding level one heading."},
		project.Revision{Kind: "brief", Identifier: "EditorialPolicy", Version: 1, Text: "Replace blacklist with blocklist."},
	), nil
}
