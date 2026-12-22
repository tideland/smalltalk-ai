package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const classFormat = "stai-class"

// classFile contains only the staged source and its exporting identity.
//
// Implements: J-19@1/AC-12.
type classFile struct {
	Format     string               `json:"format"`
	Version    int                  `json:"version"`
	Identifier string               `json:"identifier"`
	Revision   int                  `json:"revision"`
	Definition smalltalk.Definition `json:"definition"`
}

// ExportClass reads one exact revision from the active class catalog.
//
// Implements: J-19@1/AC-12.
func (s *Service) ExportClass(id, key string, version int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return "", err
	}
	if id != s.project.ID() {
		return "", project.ErrConflict
	}
	classes, err := s.classes()
	if err != nil {
		return "", err
	}
	for _, c := range classes {
		if c.Identifier != key || c.Version != version {
			continue
		}
		r, _ := s.project.Revision("query", key, version)
		d, _, err := smalltalk.Decode(r.Text)
		if err != nil {
			return "", err
		}
		data, err := json.MarshalIndent(classFile{classFormat, 1, key, version, d}, "", "  ")
		if len(data) > 512<<10 {
			return "", errors.New("class file exceeds 512 KiB")
		}
		return string(data), err
	}
	return "", errors.New("select the latest staged project class")
}

// ImportClass validates a preview or stages it if its proposed local identity still matches.
//
// Implements: J-19@1/AC-13, J-19@1/AC-14.
func (s *Service) ImportClass(id, source string, stage bool, expected string, version int) (project.Revision, error) {
	var empty project.Revision
	if len(source) > 512<<10 || !utf8.ValidString(source) {
		return empty, errors.New("expected UTF-8 class file up to 512 KiB")
	}
	if err := checkClassFields(json.NewDecoder(strings.NewReader(source)), 0, ""); err != nil {
		return empty, err
	}
	var file classFile
	decoder := json.NewDecoder(strings.NewReader(source))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return empty, err
	}
	if decoder.Decode(new(any)) != io.EOF || file.Format != classFormat || file.Version != 1 ||
		file.Revision < 1 || file.Identifier == "" || len(file.Identifier) > 1024 ||
		strings.TrimSpace(file.Identifier) != file.Identifier || strings.IndexFunc(file.Identifier, unicode.IsControl) >= 0 {
		return empty, errors.New("invalid class file format, version or origin")
	}
	d := file.Definition
	text, err := smalltalk.Encode(d)
	if err != nil {
		return empty, err
	}
	if err = smalltalk.ValidateWorkspace(d.Workspace); err != nil {
		return empty, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = s.access(); err != nil {
		return empty, err
	}
	if id != s.project.ID() {
		return empty, project.ErrConflict
	}
	classes, err := s.browserClasses()
	if err != nil {
		return empty, err
	}
	local := project.Revision{Kind: "query", Identifier: "class." + d.Class, Version: 1, Text: text, OriginID: file.Identifier, OriginVersion: file.Revision}
	for _, c := range classes {
		if c.Class != d.Class {
			continue
		}
		if c.Builtin {
			return empty, fmt.Errorf("reserved class %s", d.Class)
		}
		local.Identifier = c.Identifier
		local.Version = c.Version + 1
	}
	if local.Version == 1 {
		used := map[string]bool{}
		for _, r := range s.project.Revisions() {
			if r.Kind == "query" {
				used[r.Identifier] = true
			}
		}
		for n := 2; used[local.Identifier]; n++ {
			local.Identifier = fmt.Sprintf("class.%s.%d", d.Class, n)
		}
	}
	if err = s.validateStage(local); err != nil {
		return empty, err
	}
	if stage {
		if expected != local.Identifier || version != local.Version {
			return empty, project.ErrConflict
		}
		if err = s.putStage(local); err != nil {
			return empty, err
		}
	}
	return local, nil
}

// checkClassFields rejects ambiguous object keys and incomplete definitions before typed decoding.
// The only object levels are the envelope, its definition and individual method entries.
//
// Implements: J-19@1/AC-13.
func checkClassFields(dec *json.Decoder, level int, field string) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token == nil && field != "slots" && field != "methods" && field != "imports" && field != "classVariables" {
		return fmt.Errorf("unexpected null in class field %s", field)
	}
	switch token {
	case json.Delim('{'):
		required := [][]string{
			{"format", "version", "identifier", "revision", "definition"},
			{"schema", "class", "superclass", "slots", "methods", "workspace"},
			{"protocol", "selector", "source"},
		}
		if level >= len(required) {
			return errors.New("unexpected object in class file")
		}
		seen := map[string]bool{}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[strings.ToLower(name)] {
				return fmt.Errorf("duplicate or invalid class field %v", key)
			}
			seen[strings.ToLower(name)] = true
			if err := checkClassFields(dec, level+1, name); err != nil {
				return err
			}
		}
		for _, name := range required[level] {
			if !seen[name] {
				return fmt.Errorf("missing class field %s", name)
			}
		}
	case json.Delim('['):
		if level != 2 || field == "element" {
			return errors.New("unexpected array in class file")
		}
		for dec.More() {
			if err := checkClassFields(dec, level, "element"); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = dec.Token()
	return err
}
