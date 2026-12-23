package webui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/workspace"
)

const maxBriefFile = 16 << 20

// briefFilePath confines exchange to JSON filenames in the daemon Brief directory.
//
// Implements: J-14@1/AC-02.
func (s *Server) briefFilePath(name string) (string, error) {
	if s.briefs == "" || filepath.Base(name) != name || strings.HasPrefix(name, ".") ||
		strings.ContainsAny(name, "\\:") || filepath.Ext(name) != ".json" {
		return "", errors.New("select a JSON filename from the Brief directory")
	}
	return filepath.Join(s.briefs, name), nil
}

// readBriefFile reads and validates a bounded UTF-8 Brief exchange file.
//
// Implements: J-14@1/AC-02.
func (s *Server) readBriefFile(name string) (workspace.BriefFile, string, error) {
	var file workspace.BriefFile
	path, err := s.briefFilePath(name)
	if err != nil {
		return file, "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return file, "", err
	}
	if !info.Mode().IsRegular() {
		return file, "", errors.New("Brief exchange requires a regular JSON file")
	}
	stream, err := os.Open(path)
	if err != nil {
		return file, "", err
	}
	defer stream.Close()
	data, err := io.ReadAll(io.LimitReader(stream, maxBriefFile+1))
	if err != nil {
		return file, "", err
	}
	if len(data) > maxBriefFile || !utf8.Valid(data) {
		return file, "", errors.New("Brief exchange requires bounded UTF-8 JSON")
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return file, "", err
	}
	digest := sha256.Sum256(data)
	return file, hex.EncodeToString(digest[:]), file.Validate()
}

// writeBriefFile publishes a full export without replacing an existing file.
//
// Implements: J-14@1/AC-02.
func (s *Server) writeBriefFile(name string, file workspace.BriefFile) error {
	path, err := s.briefFilePath(name)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > maxBriefFile {
		return errors.New("encoded Brief exceeds the exchange file limit")
	}
	return publishExchange(path, append(data, '\n'))
}

// publishExchange publishes a complete private file without replacing an existing entry.
//
// Implements: J-14@1/AC-02, J-20@4/AC-24.
func publishExchange(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".exchange-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(temp.Name(), path)
}
