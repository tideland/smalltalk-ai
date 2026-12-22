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
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const dataDirectoryRoot = "__data-directory"
const maxDataText = 256 << 10

// FileWrite describes one proposed output for display and approval.
//
// Implements: J-11@3/AC-14, J-13@1/AC-08.
type FileWrite struct {
	ID, Path  string
	Replace   bool
	Directory bool
}

// fileWrite retains the proposal and observed identities until application.
//
// Implements: J-11@3/AC-14, J-11@3/AC-15, J-13@1/AC-08.
type fileWrite struct {
	verifiedUI bool
	FileWrite
	text                      string
	directory, target, parent fs.FileInfo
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

// projectFilesDirectory creates a private sibling directory for one daemon project.
//
// Implements: J-14@1/AC-01.
func projectFilesDirectory(projectPath string) (string, error) {
	path := projectPath + ".files"
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	root, err := openDataDirectory(path, projectPath)
	if err != nil {
		return "", err
	}
	return path, root.Close()
}

// openDataDirectory confines file operations to the configured data directory.
//
// Implements: J-11@3/AC-13, J-11@3/AC-15.
func openDataDirectory(directory, projectPath string) (*os.Root, error) {
	canonical, err := filepath.EvalSymlinks(directory)
	if err != nil || canonical != directory {
		return nil, errors.New("project data directory is unavailable or has changed")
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
// Implements: J-11@3/AC-13, J-19@1/AC-04.
func readDataText(ctx context.Context, root *os.Root, name string) (string, error) {
	file, err := openData(ctx, root, name)
	if err != nil {
		return "", err
	}
	defer file.Close()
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
// Implements: J-11@3/AC-13, J-11@3/AC-14, J-13@1/AC-08, J-13@1/AC-09, J-19@1/AC-05.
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
		Info: func(ctx context.Context, name string) (fs.FileInfo, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			root, err := acquire()
			if err != nil {
				return nil, err
			}
			local, err := directoryPath(name)
			if err != nil {
				return nil, err
			}
			info, err := root.Lstat(local)
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return info, err
		},
		Children: func(ctx context.Context, name string) ([]string, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			root, err := acquire()
			if err != nil {
				return nil, err
			}
			local, err := directoryPath(name)
			if err != nil {
				return nil, err
			}
			dir, err := root.OpenRoot(local)
			if err != nil {
				return nil, err
			}
			defer dir.Close()
			file, err := dir.Open(".")
			if err != nil {
				return nil, err
			}
			defer file.Close()
			const maxChildren = 4096
			names, err := file.Readdirnames(maxChildren + 1)
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			if len(names) > maxChildren {
				return nil, errors.New("directory listing exceeds 4096 entries")
			}
			sort.Strings(names)
			return names, ctx.Err()
		},
		StageDirectory: func(ctx context.Context, name string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			local, err := dataPath(name)
			if err != nil {
				return err
			}
			root, err := acquire()
			if err != nil {
				return err
			}
			if _, err := root.Lstat(local); !errors.Is(err, fs.ErrNotExist) {
				return errors.New("directory destination must be absent")
			}
			parent, err := root.Stat(filepath.Dir(local))
			if err != nil || !parent.IsDir() {
				return errors.New("directory parent is unavailable")
			}
			dir, err := root.Stat(".")
			if err != nil {
				return err
			}
			return s.stageFileProposal(&fileWrite{
				FileWrite: FileWrite{ID: rand.Text(), Path: name, Directory: true},
				directory: dir, parent: parent,
			})
		},
		Open: func(ctx context.Context, name string) (io.ReadSeekCloser, error) {
			root, err := acquire()
			if err != nil {
				return nil, err
			}
			return openData(ctx, root, name)
		},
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
			return s.stageFileProposal(&fileWrite{
				FileWrite: FileWrite{ID: rand.Text(), Path: name, Replace: target != nil},
				text:      text, directory: dir, target: target,
			})
		},
	}, func() {
		if root != nil {
			root.Close()
		}
	}
}

// directoryPath accepts the data root as well as validated child paths.
//
// Implements: J-13@1/AC-08.
func directoryPath(name string) (string, error) {
	if name == "." {
		return name, nil
	}
	return dataPath(name)
}

// stageFileProposal records the single mutation allowed for a run.
//
// Implements: J-13@1/AC-08, J-13@1/AC-09.
func (s *Service) stageFileProposal(proposal *fileWrite) error {
	s.observation.Lock()
	defer s.observation.Unlock()
	if s.fileWrite != nil {
		return errors.New("only one filesystem mutation may be proposed per run")
	}
	s.fileWrite = proposal
	return nil
}

// PendingFileWrite describes the verified run's proposal after access is restored.
//
// Implements: J-11@3/AC-14, J-11@3/AC-15, J-14@1/AC-07.
func (s *Service) PendingFileWrite() *FileWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.access() != nil {
		return nil
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	if s.fileWrite == nil || (!s.fileWrite.verifiedUI && (s.run == nil || s.run.Snapshot().State != agent.Succeeded)) {
		return nil
	}
	result := s.fileWrite.FileWrite
	return &result
}

// ApplyFileWrite publishes the confirmed proposal without truncating existing files.
//
// Implements: J-11@3/AC-14, J-11@3/AC-15, J-13@1/AC-08, J-13@1/AC-09, J-14@1/AC-07, J-19@1/AC-04.
func (s *Service) ApplyFileWrite(id string, replace bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	return s.applyWrite(id, replace)
}

// ResolveApplicationWrite applies or discards one verified proposal for the current outer panel.
//
// Implements: J-19@1/AC-04, J-19@1/AC-15.
func (s *Service) ResolveApplicationWrite(a SettingsAccess, id string, replace, discard bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settingsActive() || !s.settingsPanel(a) {
		return ErrBusy
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	if s.fileWrite == nil || !s.fileWrite.verifiedUI || s.fileWrite.ID != id {
		return errors.New("stale file proposal")
	}
	if discard {
		s.fileWrite = nil
		return nil
	}
	return s.applyWrite(id, replace)
}

// applyWrite checks destination identity under both service and observation locks.
//
// Implements: J-19@1/AC-04.
func (s *Service) applyWrite(id string, replace bool) error {
	write := s.fileWrite
	if write == nil || id != write.ID || (!write.verifiedUI && (s.run == nil || s.run.Snapshot().State != agent.Succeeded)) {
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
	if write.Directory {
		parent, err := root.OpenRoot(filepath.Dir(name))
		if err != nil {
			return err
		}
		defer parent.Close()
		info, err := parent.Stat(".")
		if err != nil || !os.SameFile(write.parent, info) {
			return errors.New("directory parent changed; run the query again")
		}
		if err := parent.Mkdir(filepath.Base(name), 0700); err != nil {
			return err
		}
		s.fileWrite = nil
		return nil
	}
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

// openData opens a confined regular file without reading its contents.
//
// Implements: J-19@1/AC-05.
func openData(ctx context.Context, root *os.Root, name string) (io.ReadSeekCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, err := dataPath(name)
	if err != nil {
		return nil, err
	}
	info, err := regularFile(root, name)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, fs.ErrNotExist
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}

	info, err = file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, errors.New("FileSystem requires a regular file")
	}
	return file, nil
}
