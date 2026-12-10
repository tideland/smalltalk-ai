package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const briefTitlePrefix = "__brief-title/"
const importedBriefPrefix = "__brief/"
const briefHistoryTitlePrefix = "__brief-history-title/"

// BriefFile is the portable representation of one active Brief.
//
// Implements: J-14@1/AC-02.
type BriefFile struct {
	FormatVersion int             `json:"formatVersion"`
	Title         string          `json:"title"`
	Learn         bool            `json:"learn"`
	Revisions     []BriefFileText `json:"revisions"`
}

// BriefFileText contains the exact text of one immutable numbered revision.
//
// Implements: J-14@1/AC-02.
type BriefFileText struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

// validBriefTitle checks that a title can enter the active catalog.
//
// Implements: J-14@1/AC-02, J-14@1/AC-03.
func validBriefTitle(title string) bool {
	return title != "" && strings.TrimSpace(title) == title && utf8.ValidString(title) &&
		!strings.HasPrefix(title, "__") && !strings.ContainsRune(title, 0)
}

// Validate checks the portable version, title, and ordered full history.
//
// Implements: J-14@1/AC-02.
func (file BriefFile) Validate() error {
	if file.FormatVersion != 1 || !validBriefTitle(file.Title) || len(file.Revisions) == 0 {
		return errors.New("expected a version 1 Brief file with a title and revision history")
	}
	last := 0
	for _, revision := range file.Revisions {
		if revision.Number <= last || !utf8.ValidString(revision.Text) || len(revision.Text) > smalltalk.MaxSource {
			return errors.New("Brief revisions require increasing positive numbers and bounded UTF-8 text")
		}
		last = revision.Number
	}
	return nil
}

// activeBriefID resolves a title to its current immutable history identifier.
// An empty identifier marks a retired title. Initially the title is the ID.
//
// Implements: J-14@1/AC-03.
func activeBriefID(p *project.Project, title string) string {
	if value, ok := p.Root(briefTitlePrefix + title); ok {
		id, _ := value.Text()
		return id
	}
	return title
}

// activeBriefTitles indexes title overrides by identifier for catalog rendering.
//
// Implements: J-14@1/AC-03.
func activeBriefTitles(p *project.Project) map[string]string {
	titles := make(map[string]string)
	for _, root := range p.RootNames() {
		if title, ok := strings.CutPrefix(root, briefTitlePrefix); ok {
			if id := activeBriefID(p, title); id != "" {
				titles[id] = title
			}
		}
	}
	return titles
}

// briefTitle returns a display title for a history still in the active catalog.
//
// Implements: J-14@1/AC-03.
func briefTitle(p *project.Project, titles map[string]string, id string) string {
	if title := titles[id]; title != "" {
		return title
	}
	if !strings.HasPrefix(id, importedBriefPrefix) && activeBriefID(p, id) == id {
		return id
	}
	return ""
}

// ExportBrief reads the complete current active history, including staged revisions.
//
// Implements: J-14@1/AC-02.
func (s *Service) ExportBrief(title string) (BriefFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return BriefFile{}, err
	}
	id := activeBriefID(s.project, title)
	file := BriefFile{FormatVersion: 1, Title: title, Learn: briefLearns(s.project, id)}
	for _, revision := range s.project.Revisions() {
		if revision.Kind == "brief" && revision.Identifier == id {
			file.Revisions = append(file.Revisions, BriefFileText{Number: revision.Version, Text: revision.Text})
		}
	}
	return file, file.Validate()
}

// ImportBrief stages a vetted history before exposing the new active title.
//
// Implements: J-14@1/AC-02, J-14@1/AC-03.
func (s *Service) ImportBrief(file BriefFile, title string, expected string) error {
	if err := file.Validate(); err != nil {
		return err
	}
	if !validBriefTitle(title) {
		return errors.New("invalid Brief title")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	return s.importBriefLocked(file, title, expected)
}

// importBriefLocked stages a validated import while the workspace owns the project.
//
// Implements: J-14@1/AC-02, J-14@1/AC-03.
func (s *Service) importBriefLocked(file BriefFile, title, expected string) error {
	old := activeBriefID(s.project, title)
	if newBriefEdits(s.project).latest[old] == 0 {
		old = ""
	}
	if old != expected {
		return fmt.Errorf("%w: the active Brief changed before import", project.ErrConflict)
	}
	var identifier [16]byte
	if _, err := rand.Read(identifier[:]); err != nil {
		return err
	}
	id := importedBriefPrefix + hex.EncodeToString(identifier[:])
	for _, entry := range file.Revisions {
		if err := s.putStage(project.Revision{Kind: "brief", Identifier: id, Version: entry.Number, Text: entry.Text}); err != nil {
			return err
		}
	}
	rt := s.project.Runtime()
	if err := s.project.SetRoot(briefHistoryTitlePrefix+id, rt.String(title)); err != nil {
		return err
	}
	if err := s.project.SetRoot(learnRootPrefix+id, rt.Boolean(file.Learn)); err != nil {
		return err
	}
	return s.setActiveBrief(title, id)
}

// DeleteBrief retires a title while retaining every stored revision.
//
// Implements: J-14@1/AC-03.
func (s *Service) DeleteBrief(title string, expected string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	id := activeBriefID(s.project, title)
	if id == "" || id != expected || newBriefEdits(s.project).latest[id] == 0 {
		return fmt.Errorf("%w: the active Brief changed before deletion", project.ErrConflict)
	}
	return s.setActiveBrief(title, "")
}

// setActiveBrief changes the title mapping and cancels retired history learning.
//
// Implements: J-14@1/AC-03.
func (s *Service) setActiveBrief(title, id string) error {
	old := activeBriefID(s.project, title)
	if err := s.project.SetRoot(briefTitlePrefix+title, s.project.Runtime().String(id)); err != nil {
		return err
	}
	if s.learningName == old && s.learningCancel != nil {
		s.learningCancel()
	}
	s.state.Dirty = true
	return nil
}

// resolveTitle converts a named Smalltalk reference to an active history ID.
//
// Implements: J-14@1/AC-03.
func (edits *briefEdits) resolveTitle(ref object.PromptBrief) object.PromptBrief {
	ref.Name = activeBriefID(edits.project, ref.Name)
	return ref
}

// resolveActive reads a title or a resolved internal reference during a source run.
//
// Implements: J-14@1/AC-03.
func (edits *briefEdits) resolveActive(ref object.PromptBrief) (smalltalk.BriefInput, error) {
	if !strings.HasPrefix(ref.Name, importedBriefPrefix) {
		ref = edits.resolveTitle(ref)
	}
	return edits.resolve(ref)
}

// stageActive writes a revision to the active history addressed by the source run.
//
// Implements: J-14@1/AC-03.
func (edits *briefEdits) stageActive(ref object.PromptBrief, value string) error {
	if !strings.HasPrefix(ref.Name, importedBriefPrefix) {
		ref = edits.resolveTitle(ref)
	}
	if ref.Name == "" || briefTitle(edits.project, activeBriefTitles(edits.project), ref.Name) == "" {
		return errors.New("Brief is no longer active")
	}
	return edits.stage(ref, value)
}

// BriefIdentity returns the active identifier and latest revision for a title.
//
// Implements: J-14@1/AC-03, J-14@1/AC-04.
func (s *Service) BriefIdentity(title string) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return "", 0, err
	}
	id := activeBriefID(s.project, title)
	version := newBriefEdits(s.project).latest[id]
	if version == 0 {
		return "", 0, nil
	}
	return id, version, nil
}

// StageBriefMerge stages an edited proposal only against its original destination.
//
// Implements: J-14@1/AC-04.
func (s *Service) StageBriefMerge(title, id string, version int, value string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return 0, err
	}
	edits := newBriefEdits(s.project)
	if activeBriefID(s.project, title) != id || edits.latest[id] != version {
		return 0, fmt.Errorf("%w: the destination Brief changed", project.ErrConflict)
	}
	current, ok := s.project.Revision("brief", id, version)
	if !ok {
		return 0, errors.New("destination revision is unavailable")
	}
	if strings.TrimSpace(current.Text) == strings.TrimSpace(value) {
		return version, nil
	}
	if err := s.validateStage(project.Revision{Kind: "brief", Identifier: id, Text: value}); err != nil {
		return 0, err
	}
	if err := edits.stage(object.PromptBrief{Name: id, Version: version}, value); err != nil {
		return 0, err
	}
	return version + 1, s.applyBriefEdits(edits)
}
