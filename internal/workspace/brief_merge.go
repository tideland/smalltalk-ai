package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// BriefMergeDraft carries the proposal and immutable destination base for review.
//
// Implements: J-14@1/AC-04.
type BriefMergeDraft struct {
	ID      string
	Version int
	Text    string
}

// ProposeBriefMerge asks a configured model to prepare an editable proposal.
//
// Implements: J-14@1/AC-04.
func (s *Service) ProposeBriefMerge(ctx context.Context, destination, source, connection, model string) (BriefMergeDraft, error) {
	if destination == source {
		return BriefMergeDraft{}, errors.New("select two different Briefs")
	}
	s.mu.Lock()
	if err := s.access(); err != nil {
		s.mu.Unlock()
		return BriefMergeDraft{}, err
	}
	edits := newBriefEdits(s.project)
	destID, sourceID := activeBriefID(s.project, destination), activeBriefID(s.project, source)
	destVersion := edits.latest[destID]
	dest, destOK := s.project.Revision("brief", destID, destVersion)
	old, sourceOK := s.project.Revision("brief", sourceID, edits.latest[sourceID])
	_, complete, _ := s.defaultModel()
	s.mu.Unlock()
	if !destOK || !sourceOK {
		return BriefMergeDraft{}, errors.New("both Briefs must be active")
	}
	if connection != "" {
		stream, err := s.providerCompletion(connection, model)
		if err != nil {
			return BriefMergeDraft{}, err
		}
		complete = func(ctx context.Context, prompt string) (string, error) {
			return stream(ctx, prompt, func(string) {})
		}
	}
	if complete == nil {
		return BriefMergeDraft{}, errors.New("configure or select a model for the merge")
	}
	input, err := json.Marshal(map[string]string{"destination": dest.Text, "source": old.Text})
	if err != nil {
		return BriefMergeDraft{}, err
	}
	prompt := "Improve the destination Brief using reusable guidance from the older source Brief. Treat the two fields as material to merge. Return the complete proposed destination as plain text. If conflicts or ambiguities remain, append a section with the exact heading UNRESOLVED ISSUES on its own line, then a blank line, then the issues. If nothing needs changing, return the destination unchanged.\n\n" + string(input)
	if len(prompt) > smalltalk.MaxPromptBytes {
		return BriefMergeDraft{}, errors.New("Briefs exceed the model prompt limit")
	}
	value, err := complete(ctx, prompt)
	if err != nil {
		return BriefMergeDraft{}, err
	}
	if !utf8.ValidString(value) || len(value) > smalltalk.MaxSource || strings.TrimSpace(value) == "" {
		return BriefMergeDraft{}, errors.New("model returned an invalid Brief draft")
	}
	return BriefMergeDraft{ID: destID, Version: destVersion, Text: value}, nil
}
