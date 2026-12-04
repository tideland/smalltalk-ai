package workspace

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const dataDirectoryRoot = "__data-directory"
const maxDataText = 256 << 10

// FileWrite describes one proposed output for display and approval.
//
// Implements: J-11@3/AC-14.
type FileWrite struct {
	ID, Path string
	Replace  bool
}

// fileWrite retains the proposal and observed identities until application.
//
// Implements: J-11@3/AC-14, J-11@3/AC-15.
type fileWrite struct {
	FileWrite
	text              string
	directory, target fs.FileInfo
}

// SetDataDirectory stages the canonical, explicitly selected project data root.
//
// Implements: J-11@3/AC-13, J-11@3/AC-15.
func (s *Service) SetDataDirectory(directory string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if directory != "" {
		if !filepath.IsAbs(directory) {
			return errors.New("enter an absolute data directory path")
		}
		var err error
		directory, err = filepath.EvalSymlinks(directory)
		if err != nil {
			return fmt.Errorf("resolve data directory: %w", err)
		}
		root, err := openDataDirectory(directory, s.state.Path)
		if err != nil {
			return err
		}
		root.Close()
	}
	if s.state.DataDirectory == directory {
		return nil
	}
	if err := s.project.SetRoot(dataDirectoryRoot, s.project.Runtime().String(directory)); err != nil {
		return err
	}
	s.state.DataDirectory = directory
	s.state.Dirty = true
	s.observation.Lock()
	s.fileWrite = nil
	s.observation.Unlock()
	return nil
}

// openDataDirectory confines file operations to the configured data directory.
//
// Implements: J-11@3/AC-13, J-11@3/AC-15.
func openDataDirectory(directory, projectPath string) (*os.Root, error) {
	canonical, err := filepath.EvalSymlinks(directory)
	if err != nil || canonical != directory {
		return nil, errors.New("data directory is unavailable or has changed; select it again in Settings")
	}
	projectDir, err := filepath.EvalSymlinks(filepath.Dir(projectPath))
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err != nil {
		root.Close()
		return nil, err
	}
	for parent := projectDir; ; parent = filepath.Dir(parent) {
		ancestor, err := os.Stat(parent)
		if err != nil {
			root.Close()
			return nil, err
		}
		if os.SameFile(info, ancestor) {
			root.Close()
			return nil, errors.New("the data directory must not contain the project database directory")
		}
		if filepath.Dir(parent) == parent {
			return root, nil
		}
	}
}

// dataPath accepts clean slash-separated paths relative to the data root.
//
// Implements: J-11@3/AC-13, J-11@3/AC-14.
func dataPath(name string) (string, error) {
	if name == "." || strings.ContainsAny(name, "\\:\x00") || !fs.ValidPath(name) || !filepath.IsLocal(name) {
		return "", errors.New("FileSystem requires a relative path within the data directory")
	}
	return filepath.FromSlash(name), nil
}

// regularFile checks that a destination is missing or is a regular file.
//
// Implements: J-11@3/AC-13, J-11@3/AC-14.
func regularFile(root *os.Root, name string) (fs.FileInfo, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("FileSystem requires a regular file")
	}
	return info, nil
}

// readDataText reads a bounded regular UTF-8 file from the open data root.
//
// Implements: J-11@3/AC-13.
func readDataText(ctx context.Context, root *os.Root, name string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	name, err := dataPath(name)
	if err != nil {
		return "", err
	}
	info, err := regularFile(root, name)
	if err != nil {
		return "", err
	}
	if info == nil {
		return "", fs.ErrNotExist
	}
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("FileSystem requires a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxDataText+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxDataText || !utf8.Valid(data) {
		return "", errors.New("FileSystem requires UTF-8 text up to 256 KiB")
	}
	return string(data), ctx.Err()
}

// runFiles opens the data root for a source run and records a single proposed write.
//
// Implements: J-11@3/AC-13, J-11@3/AC-14.
func (s *Service) runFiles(directory, projectPath string) (smalltalk.TextFiles, func()) {
	var root *os.Root
	// Open the configured directory only if source actually uses FileSystem.
	acquire := func() (*os.Root, error) {
		if root != nil {
			return root, nil
		}
		var err error
		root, err = openDataDirectory(directory, projectPath)
		return root, err
	}
	if directory == "" {
		return smalltalk.TextFiles{}, func() {}
	}
	return smalltalk.TextFiles{
		Read: func(ctx context.Context, name string) (string, error) {
			root, err := acquire()
			if err != nil {
				return "", err
			}
			return readDataText(ctx, root, name)
		},
		StageWrite: func(ctx context.Context, name, text string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			local, err := dataPath(name)
			if err != nil {
				return err
			}
			if len(text) > maxDataText || !utf8.ValidString(text) {
				return errors.New("FileSystem requires UTF-8 text up to 256 KiB")
			}
			root, err := acquire()
			if err != nil {
				return err
			}
			target, err := regularFile(root, local)
			if err != nil {
				return err
			}
			dir, err := root.Stat(".")
			if err != nil {
				return err
			}
			s.observation.Lock()
			defer s.observation.Unlock()
			if s.fileWrite != nil {
				return errors.New("only one file write may be proposed per run")
			}
			s.fileWrite = &fileWrite{FileWrite: FileWrite{ID: rand.Text(), Path: name, Replace: target != nil},
				text: text, directory: dir, target: target}
			return nil
		},
	}, func() {
		if root != nil {
			root.Close()
		}
	}
}

// PendingFileWrite describes the verified run's proposal after access is restored.
//
// Implements: J-11@3/AC-14, J-11@3/AC-15.
func (s *Service) PendingFileWrite() *FileWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.access() != nil || s.run == nil || s.run.Snapshot().State != agent.Succeeded {
		return nil
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	if s.fileWrite == nil {
		return nil
	}
	result := s.fileWrite.FileWrite
	return &result
}

// ApplyFileWrite publishes the confirmed proposal without truncating existing files.
//
// Implements: J-11@3/AC-14, J-11@3/AC-15.
func (s *Service) ApplyFileWrite(id string, replace bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	write := s.fileWrite
	if s.run == nil || s.run.Snapshot().State != agent.Succeeded || write == nil || id != write.ID {
		return errors.New("the verified file write is no longer available")
	}
	if write.Replace && !replace {
		return errors.New("replacing the file requires confirmation")
	}
	root, err := openDataDirectory(s.state.DataDirectory, s.state.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	directory, err := root.Stat(".")
	if err != nil || !os.SameFile(write.directory, directory) {
		return errors.New("the data directory changed; run the query again")
	}
	name := filepath.FromSlash(write.Path)
	target, err := regularFile(root, name)
	if err != nil {
		return err
	}

	temporary := ".smalltalk-" + rand.Text()
	mode := fs.FileMode(0600)
	if target != nil {
		mode = target.Mode().Perm()
	}
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer root.Remove(temporary)
	_, err = io.WriteString(file, write.text)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	target, err = regularFile(root, name)
	if err != nil {
		return err
	}
	if (target != nil) != write.Replace || (target != nil && (!os.SameFile(target, write.target) ||
		target.Size() != write.target.Size() || !target.ModTime().Equal(write.target.ModTime()))) {
		return errors.New("the destination changed; run the query again")
	}
	if write.Replace {
		err = root.Rename(temporary, name)
	} else {
		err = root.Link(temporary, name)
	}
	if err != nil {
		return err
	}
	s.fileWrite = nil
	return nil
}
