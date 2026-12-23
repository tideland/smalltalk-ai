package webui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/workspace"
)

const librarySuffix = ".stai.json"

// libraryFilename accepts only visible, portable filenames in the shared directory.
//
// Implements: J-20@4/AC-24.
func libraryFilename(name string) bool {
	return utf8.ValidString(name) && len(name) <= 255 && filepath.IsLocal(name) && filepath.Base(name) == name && strings.HasSuffix(name, librarySuffix) && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, `\:*?"<>|`) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// libraryCommand exchanges libraries through the shared directory without granting project code access.
//
// Implements: J-20@4/AC-24.
func (s *Server) libraryCommand(c command) (any, error) {
	info, err := os.Lstat(s.files)
	if err != nil || !info.IsDir() {
		return nil, errors.New("shared files directory unavailable")
	}
	switch c.Action {
	case "library-files":
		entries, err := os.ReadDir(s.files)
		if err != nil {
			return nil, err
		}
		names := []string{}
		for _, e := range entries {
			if libraryFilename(e.Name()) && e.Type().IsRegular() {
				names = append(names, e.Name())
			}
		}
		return names, nil
	case "export-library":
		name := strings.TrimSpace(c.Library.Name) + librarySuffix
		if !libraryFilename(name) {
			return nil, errors.New("choose a shorter library name without path separators, leading dots or special filename characters")
		}
		source, err := s.Service.ExportLibrary(c.ProjectID, c.Library)
		if err != nil {
			return nil, err
		}
		if err := publishExchange(filepath.Join(s.files, name), []byte(source)); err != nil {
			if errors.Is(err, os.ErrExist) {
				return nil, errors.New("library already exists in files/. Choose a different name.")
			}
			return nil, err
		}
		return name, nil
	}
	if !libraryFilename(c.File) {
		return nil, errors.New("select a library from files/")
	}
	path := filepath.Join(s.files, c.File)
	info, err = os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("select a regular library file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("library changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(file, workspace.LibraryLimit+1))
	if err != nil {
		return nil, err
	}
	if c.Action == "preview-library" {
		return s.Service.ImportLibrary(c.ProjectID, string(data), nil, "")
	}
	return s.Service.ImportLibrary(c.ProjectID, string(data), &c.Library, c.Digest)
}
