package workspace

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// LibraryLimit bounds the UTF-8 library file in bytes.
//
// Implements: J-20@4/AC-24.
const LibraryLimit = 4 << 20

// libraryFile is a portable selection without project state or installation metadata.
//
// Implements: J-20@3/AC-20, J-20@3/AC-22.
type libraryFile struct {
	Format      string         `json:"format"`
	Version     int            `json:"version"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Classes     []libraryClass `json:"classes"`
	Briefs      []libraryBrief `json:"briefs"`
}

// libraryClass stores the exact staged definition and exporting revision.
//
// Implements: J-20@3/AC-20.
type libraryClass struct {
	Identifier string               `json:"identifier"`
	Revision   int                  `json:"revision"`
	Definition smalltalk.Definition `json:"definition"`
}

// libraryBrief carries one explicitly selected revision without prior history.
//
// Implements: J-20@3/AC-22.
type libraryBrief struct {
	Title    string `json:"title"`
	Revision int    `json:"revision"`
	Text     string `json:"text"`
	Learn    bool   `json:"learn"`
}

// LibrarySelection identifies staged classes by name and active Briefs by title.
//
// Implements: J-20@3/AC-20, J-20@3/AC-21.
type LibrarySelection struct {
	Name, Description            string
	Classes, Briefs              []string
	ClassVersions, BriefVersions map[string]int
}

// LibraryItem describes a proposed class revision or active Brief replacement.
//
// Implements: J-20@3/AC-21, J-20@3/AC-22.
type LibraryItem struct {
	Name, Superclass, Identifier, OriginID string
	Version, OriginVersion                 int
	Missing, Learn                         bool
}

// LibraryPreview binds confirmation to the file and destination catalog.
//
// Implements: J-20@3/AC-21.
type LibraryPreview struct {
	Name, Description, Digest string
	Classes, Briefs           []LibraryItem
}

// validate checks the file envelope and all entries without activating source.
//
// Implements: J-20@3/AC-20, J-20@3/AC-21, J-20@3/AC-22.
func (f libraryFile) validate() error {
	if f.Format != "stai-library" || f.Version != 1 || strings.TrimSpace(f.Name) == "" || len(f.Name) > 256 || strings.IndexFunc(f.Name, unicode.IsControl) >= 0 || len(f.Description) > 4096 || len(f.Classes) == 0 || len(f.Classes)+len(f.Briefs) > 256 {
		return errors.New("expected a version 1 library with a name, at least one class and at most 256 items")
	}
	seen := map[string]bool{}
	for _, c := range f.Classes {
		if seen[c.Definition.Class] || c.Revision < 1 || c.Identifier == "" || len(c.Identifier) > 1024 || strings.TrimSpace(c.Identifier) != c.Identifier || strings.IndexFunc(c.Identifier, unicode.IsControl) >= 0 {
			return errors.New("duplicate library class or invalid origin")
		}
		seen[c.Definition.Class] = true
		if _, err := smalltalk.Encode(c.Definition); err != nil {
			return err
		}
		if err := smalltalk.ValidateWorkspace(c.Definition.Workspace); err != nil {
			return err
		}
	}
	clear(seen)
	for _, b := range f.Briefs {
		if seen[b.Title] || !validBriefTitle(b.Title) || b.Revision < 1 || len(b.Text) > smalltalk.MaxSource {
			return errors.New("duplicate or invalid library Brief")
		}
		seen[b.Title] = true
	}
	return nil
}

// ExportLibrary reads staged definitions under the same ownership lock as Save.
//
// Implements: J-20@3/AC-20, J-20@3/AC-22.
func (s *Service) ExportLibrary(id string, selection LibrarySelection) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return "", err
	}
	if id != s.project.ID() {
		return "", project.ErrConflict
	}
	if len(selection.Classes) == 0 || len(selection.Classes)+len(selection.Briefs) > 256 {
		return "", errors.New("select at least one class and at most 256 items")
	}
	classes, err := s.classes()
	if err != nil {
		return "", err
	}
	catalog := map[string]ClassRevision{}
	for _, c := range classes {
		catalog[c.Class] = c
	}
	file := libraryFile{"stai-library", 1, strings.TrimSpace(selection.Name), selection.Description, []libraryClass{}, []libraryBrief{}}
	total := 0
	for _, name := range selection.Classes {
		c, ok := catalog[name]
		if !ok {
			return "", fmt.Errorf("unknown project class %s", name)
		}
		if selection.ClassVersions != nil && selection.ClassVersions[name] != c.Version {
			return "", project.ErrConflict
		}
		r, _ := s.project.Revision("query", c.Identifier, c.Version)
		total += len(r.Text)
		if total > LibraryLimit {
			return "", errors.New("library exceeds 4 MiB")
		}
		d, _, err := smalltalk.Decode(r.Text)
		if err != nil {
			return "", err
		}
		file.Classes = append(file.Classes, libraryClass{c.Identifier, c.Version, d})
	}
	latest := newBriefEdits(s.project).latest
	for _, title := range selection.Briefs {
		key := activeBriefID(s.project, title)
		r, ok := s.project.Revision("brief", key, latest[key])
		if !ok || !validBriefTitle(title) {
			return "", fmt.Errorf("unknown Brief %s", title)
		}
		total += len(r.Text)
		if total > LibraryLimit {
			return "", errors.New("library exceeds 4 MiB")
		}
		if selection.BriefVersions != nil && selection.BriefVersions[title] != r.Version {
			return "", project.ErrConflict
		}
		file.Briefs = append(file.Briefs, libraryBrief{title, r.Version, r.Text, briefLearns(s.project, key)})
	}
	if err := file.validate(); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if len(data) > LibraryLimit {
		return "", errors.New("library exceeds 4 MiB")
	}
	return string(data), err
}

// ImportLibrary previews the file or revalidates and stages a confirmed selection under exclusive ownership.
//
// Implements: J-20@3/AC-21, J-20@3/AC-22, J-20@3/AC-23.
func (s *Service) ImportLibrary(id, source string, selection *LibrarySelection, expected string) (LibraryPreview, error) {
	var view LibraryPreview
	if len(source) > LibraryLimit || !utf8.ValidString(source) {
		return view, errors.New("expected UTF-8 library up to 4 MiB")
	}
	if err := checkLibraryFields(json.NewDecoder(strings.NewReader(source)), 0, ""); err != nil {
		return view, err
	}
	var file libraryFile
	dec := json.NewDecoder(strings.NewReader(source))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return view, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return view, errors.New("unexpected data after library")
	}
	if err := file.validate(); err != nil {
		return view, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return view, err
	}
	if s.project.ID() != id {
		return view, project.ErrConflict
	}
	classes, err := s.browserClasses()
	if err != nil {
		return view, err
	}
	catalog := map[string]ClassRevision{}
	used := map[string]bool{}
	for _, c := range classes {
		catalog[c.Class] = c
	}
	for _, r := range s.project.Revisions() {
		if r.Kind == "query" {
			used[r.Identifier] = true
		}
	}
	view.Name, view.Description = file.Name, file.Description
	view.Briefs = []LibraryItem{}
	for _, c := range file.Classes {
		d := c.Definition
		local := catalog[d.Class]
		if local.Builtin {
			return view, fmt.Errorf("reserved class %s", d.Class)
		}
		if local.Identifier == "" {
			local.Identifier = "class." + d.Class
			for n := 2; used[local.Identifier]; n++ {
				local.Identifier = fmt.Sprintf("class.%s.%d", d.Class, n)
			}
		}
		_, present := catalog[d.Superclass]
		view.Classes = append(view.Classes, LibraryItem{Name: d.Class, Superclass: d.Superclass, Missing: !present, Identifier: local.Identifier, Version: local.Version + 1, OriginID: c.Identifier, OriginVersion: c.Revision})
	}
	latest := newBriefEdits(s.project).latest
	for _, b := range file.Briefs {
		key := activeBriefID(s.project, b.Title)
		if latest[key] == 0 {
			key = ""
		}
		view.Briefs = append(view.Briefs, LibraryItem{Name: b.Title, Version: latest[key], Identifier: key, OriginVersion: b.Revision, Learn: b.Learn})
	}
	hash := sha256.New()
	io.WriteString(hash, source)
	if err := json.NewEncoder(hash).Encode(view); err != nil {
		return view, err
	}
	view.Digest = fmt.Sprintf("%x", hash.Sum(nil))
	if selection == nil {
		return view, nil
	}
	if expected != view.Digest {
		return view, project.ErrConflict
	}
	return view, s.stageLibrary(file, view, *selection)
}

// stageLibrary orders selected parents first and restores all staged changes on any error.
//
// Implements: J-20@3/AC-21, J-20@3/AC-22.
func (s *Service) stageLibrary(file libraryFile, view LibraryPreview, selection LibrarySelection) error {
	if len(selection.Classes) > len(view.Classes) || len(selection.Briefs) > len(view.Briefs) {
		return errors.New("invalid library selection")
	}
	if len(selection.Classes) == 0 {
		return errors.New("select at least one class")
	}
	selected := map[string]int{}
	for i, c := range view.Classes {
		if slices.Contains(selection.Classes, c.Name) {
			selected[c.Name] = i
		}
	}
	if len(selected) != len(selection.Classes) {
		return errors.New("unknown or duplicate library class")
	}
	var order []int
	visiting, done := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(name string) error {
		if visiting[name] {
			return fmt.Errorf("cyclic superclass for %s", name)
		}
		if done[name] {
			return nil
		}
		visiting[name] = true
		i := selected[name]
		c := view.Classes[i]
		if _, ok := selected[c.Superclass]; ok {
			if err := visit(c.Superclass); err != nil {
				return err
			}
		} else if c.Missing {
			return fmt.Errorf("%s requires superclass %s", name, c.Superclass)
		}
		delete(visiting, name)
		done[name] = true
		order = append(order, i)
		return nil
	}
	for _, name := range selection.Classes {
		if err := visit(name); err != nil {
			return err
		}
	}
	rollback := s.project.SourceRollback()
	dirty := s.state.Dirty
	committed := false
	defer func() {
		if !committed {
			rollback()
			s.state.Dirty = dirty
		}
	}()
	for _, i := range order {
		c := view.Classes[i]
		text, err := smalltalk.Encode(file.Classes[i].Definition)
		if err != nil {
			return err
		}
		r := project.Revision{Kind: "query", Identifier: c.Identifier, Version: c.Version, Text: text, OriginID: c.OriginID, OriginVersion: c.OriginVersion}
		if err := s.validateStage(r); err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
		if err := s.putStage(r); err != nil {
			return err
		}
	}
	count := 0
	for i, b := range file.Briefs {
		if !slices.Contains(selection.Briefs, b.Title) {
			continue
		}
		brief := BriefFile{FormatVersion: 1, Title: b.Title, Learn: b.Learn, Revisions: []BriefFileText{{Number: b.Revision, Text: b.Text}}}
		if err := s.importBriefLocked(brief, b.Title, view.Briefs[i].Identifier); err != nil {
			return err
		}
		count++
	}
	if count != len(selection.Briefs) {
		return errors.New("unknown or duplicate library Brief")
	}
	committed = true
	return nil
}

// checkLibraryFields rejects ambiguous object keys and incomplete definitions before typed decoding.
// Class and Brief entries share the same nesting level.
//
// Implements: J-20@3/AC-21.
func checkLibraryFields(dec *json.Decoder, level int, field string) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token == nil && field != "slots" && field != "methods" && field != "imports" && field != "classVariables" {
		return fmt.Errorf("unexpected null in library field %s", field)
	}
	switch token {
	case json.Delim('{'):
		required := [][]string{
			{"format", "version", "name", "description", "classes", "briefs"},
			{"identifier", "revision", "definition"},
			{"schema", "class", "superclass", "slots", "methods", "workspace"},
			{"protocol", "selector", "source"},
		}
		if field == "briefs-item" {
			required[1] = []string{"title", "revision", "text", "learn"}
		}
		if level >= len(required) {
			return errors.New("unexpected object in library")
		}
		seen := map[string]bool{}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[strings.ToLower(name)] {
				return fmt.Errorf("duplicate or invalid library field %v", key)
			}
			seen[strings.ToLower(name)] = true
			if err := checkLibraryFields(dec, level+1, name); err != nil {
				return err
			}
		}
		for _, name := range required[level] {
			if !seen[name] {
				return fmt.Errorf("missing library field %s", name)
			}
		}
	case json.Delim('['):
		if (level != 1 && level != 3) || field == "element" || strings.HasSuffix(field, "-item") {
			return errors.New("unexpected array in library")
		}
		entry := "element"
		if level == 1 {
			entry = field + "-item"
		}
		for dec.More() {
			if err := checkLibraryFields(dec, level, entry); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = dec.Token()
	return err
}
