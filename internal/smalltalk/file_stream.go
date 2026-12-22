package smalltalk

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

const maxFileText = 256 << 10

// fileStream tracks a code-point cursor over a memory buffer or buffered project file.
//
// Implements: J-13@1/AC-09, J-17@1/AC-01, J-19@1/AC-05.
type fileStream struct {
	reader        *bufio.Reader
	iterating     bool
	file          io.ReadSeekCloser
	path          string
	text          []rune
	pos           int
	bytes         int
	write, closed bool
}

// fileReference creates a path receiver scoped to the current source run.
//
// Implements: J-13@1/AC-08.
func (f *frame) fileReference(name string) *object.Object {
	value := f.rt.NewFileCapability("FileSystem")
	if f.budget.paths == nil {
		f.budget.paths = make(map[*object.Object]string)
	}
	f.budget.paths[value] = name
	return value
}

// pathMessage navigates confined paths, proposes directories, and opens streams.
//
// Implements: J-13@1/AC-08, J-13@1/AC-09, J-19@1/AC-04.
func (f *frame) pathMessage(name, selector string, args []*object.Object) (*object.Object, error) {
	files := f.budget.files
	switch selector {
	case "/":
		child, ok := args[0].Text()
		if !ok || args[0].Class().Name() != "String" || child == "." || !fs.ValidPath(child) || strings.ContainsAny(child, "\\:\x00") {
			return nil, errors.New("expected a relative path inside the project directory")
		}
		return f.fileReference(path.Join(name, child)), nil
	case "parent":
		return f.fileReference(path.Dir(name)), nil
	case "basename":
		return f.rt.String(path.Base(name)), nil
	case "exists", "isDirectory", "isFile":
		info, err := files.Info(f.ctx, name)
		if err != nil {
			return nil, err
		}
		return f.rt.Boolean(info != nil && (selector == "exists" || selector == "isDirectory" && info.IsDir() || selector == "isFile" && info.Mode().IsRegular())), nil
	case "children":
		names, err := files.Children(f.ctx, name)
		if err != nil {
			return nil, err
		}
		children, err := f.rt.Array(int64(len(names)))
		if err != nil {
			return nil, err
		}
		for i, child := range names {
			if _, err := f.rt.SendContext(f.ctx, children, "at:put:", f.rt.Integer(int64(i+1)), f.fileReference(path.Join(name, child))); err != nil {
				return nil, err
			}
		}
		return children, nil
	case "createDirectory", "ensureCreateDirectory":
		info, err := files.Info(f.ctx, name)
		if err != nil {
			return nil, err
		}
		if info != nil {
			if selector == "ensureCreateDirectory" && info.IsDir() {
				return f.fileReference(name), nil
			}
			return nil, errors.New("directory destination already exists")
		}
		return f.fileReference(name), files.StageDirectory(f.ctx, name)
	case "readStream", "writeStream", "readStreamDo:", "writeStreamDo:":
		stream := &fileStream{path: name, write: strings.HasPrefix(selector, "write")}
		if !stream.write && files.Open != nil {
			file, err := files.Open(f.ctx, name)
			if err != nil {
				return nil, err
			}
			stream.file = file
			stream.reader = bufio.NewReaderSize(file, 4096)
		} else if !stream.write {
			text, err := files.Read(f.ctx, name)
			if err != nil {
				return nil, err
			}
			stream.text, stream.bytes = []rune(text), len(text)
		}
		value := f.rt.NewFileCapability("FileStream")
		if f.budget.streams == nil {
			f.budget.streams = make(map[*object.Object]*fileStream)
		}
		f.budget.streams[value] = stream
		if len(args) == 0 {
			return value, nil
		}
		defer stream.release()
		result, err := f.rt.SendContext(f.ctx, args[0], "value:", value)
		if err != nil {
			return nil, err
		}
		_, err = f.streamMessage(value, stream, "close", nil)
		return result, err
	}
	return nil, errors.New("message not understood by FileSystem: " + selector)
}

// streamMessage dispatches bounded text I/O and stages completed writes.
//
// Implements: J-13@1/AC-09, J-16@14/AC-50, J-17@1/AC-01, J-17@1/AC-02, J-17@1/AC-03, J-19@1/AC-04.
func (f *frame) streamMessage(value *object.Object, stream *fileStream, selector string, args []*object.Object) (*object.Object, error) {
	if selector == "close" {
		if !stream.closed && stream.write && stream.path != "" {
			if err := f.budget.files.StageWrite(f.ctx, stream.path, string(stream.text)); err != nil {
				return nil, err
			}
		}
		stream.release()
		return value, nil
	}
	if stream.closed {
		return nil, errors.New(value.Class().Name() + " is closed")
	}
	if stream.iterating && selector != "position" && selector != "atEnd" {
		return nil, errors.New("cannot reposition input during CSV iteration")
	}
	if stream.file != nil {
		switch selector {
		case "position":
			return f.rt.Integer(int64(stream.pos)), nil
		case "atEnd":
			_, err := stream.reader.Peek(1)
			if err == io.EOF {
				return f.rt.Boolean(true), nil
			}
			return f.rt.Boolean(false), err
		case "reset":
			if _, err := stream.file.Seek(0, io.SeekStart); err != nil {
				return nil, err
			}
			stream.reader.Reset(stream.file)
			stream.pos = 0
			return value, nil
		case "next", "peek", "next:", "upToEnd":
			return f.readFilePart(stream, selector, args)
		}
		if err := stream.load(); err != nil {
			return nil, err
		}
	}
	switch selector {
	case "print:":
		return value, f.printOn(args[0], value)
	case "cr", "lf", "tab", "space", "crlf":
		return f.streamMessage(value, stream, "nextPutAll:", []*object.Object{f.rt.String(map[string]string{"cr": "\r", "lf": "\n", "tab": "\t", "space": " ", "crlf": "\r\n"}[selector])})
	case "position":
		return f.rt.Integer(int64(stream.pos)), nil
	case "position:", "reset":
		var position int64
		if selector == "position:" {
			var ok bool
			position, ok = args[0].Integer()
			if !ok || position < 0 || position > int64(len(stream.text)) {
				return nil, errors.New(value.Class().Name() + " position is out of range")
			}
		}
		stream.pos = int(position)
		return value, nil
	case "peek":
		if stream.pos == len(stream.text) {
			return f.rt.Nil(), nil
		}
		return f.rt.String(string(stream.text[stream.pos])), nil
	case "upTo:":
		delimiter, ok := args[0].Text()
		kind := args[0].Class().Name()
		if !ok || (kind != "String" && kind != "Character") || utf8.RuneCountInString(delimiter) != 1 {
			return nil, errors.New("upTo: requires one character")
		}
		ch, _ := utf8.DecodeRuneInString(delimiter)
		start := stream.pos
		for stream.pos < len(stream.text) && stream.text[stream.pos] != ch {
			stream.pos++
		}
		text := string(stream.text[start:stream.pos])
		if stream.pos < len(stream.text) {
			stream.pos++
		}
		return f.rt.String(text), nil
	case "atEnd":
		return f.rt.Boolean(stream.pos == len(stream.text)), nil
	case "contents":
		return f.rt.String(string(stream.text)), nil
	case "next", "next:", "upToEnd":
		remaining := len(stream.text) - stream.pos
		count := int64(remaining)
		if selector == "next" {
			if remaining == 0 {
				return f.rt.Nil(), nil
			}
			count = 1
		}
		if selector == "next:" {
			var ok bool
			count, ok = args[0].Integer()
			if !ok || count < 0 {
				return nil, errors.New("next: requires a nonnegative Integer")
			}
			count = min(count, int64(remaining))
		}
		end := stream.pos + int(count)
		text := string(stream.text[stream.pos:end])
		stream.pos = end
		return f.rt.String(text), nil
	case "nextPut:", "nextPutAll:":
		if !stream.write {
			return nil, errors.New(value.Class().Name() + " is read-only")
		}
		text, ok := args[0].Text()
		expected := "String"
		if selector == "nextPut:" {
			expected = "Character"
		}
		if !ok || args[0].Class().Name() != expected {
			return nil, errors.New(selector + " requires a " + expected)
		}
		if len(text) > maxFileText || !utf8.ValidString(text) {
			return nil, errors.New("stream requires bounded UTF-8 text")
		}
		runes := []rune(text)
		end := stream.pos + len(runes)
		replaced := len(string(stream.text[stream.pos:min(end, len(stream.text))]))
		size := stream.bytes + len(text) - replaced
		if size > maxFileText {
			return nil, errors.New(value.Class().Name() + " exceeds 256 KiB")
		}
		if grow := end - len(stream.text); grow > 0 {
			stream.text = append(stream.text, make([]rune, grow)...)
		}
		copy(stream.text[stream.pos:end], runes)
		stream.pos, stream.bytes = end, size
		return args[0], nil
	}
	return nil, errors.New("message not understood by " + value.Class().Name() + ": " + selector)
}

// release closes a read handle or discards an unfinished proposal.
//
// Implements: J-19@1/AC-04.
func (s *fileStream) release() {
	if s.file != nil {
		s.file.Close()
		s.file = nil
		s.reader = nil
	}
	s.closed = true
	s.text = nil
}

// load materializes only bounded files for random access and token parsing.
//
// Implements: J-19@1/AC-05.
func (s *fileStream) load() error {
	if s.file == nil {
		return nil
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(s.file, maxFileText+1))
	if err != nil {
		return err
	}
	if len(b) > maxFileText || !utf8.Valid(b) || utf8.RuneCount(b) < s.pos {
		s.release()
		return errors.New("FileSystem requires UTF-8 text up to 256 KiB")
	}
	s.text = []rune(string(b))
	s.bytes = len(b)
	s.file.Close()
	s.file = nil
	s.reader = nil
	return nil
}

// readFilePart consumes only requested characters, bounding each returned String.
//
// Implements: J-19@1/AC-04, J-19@1/AC-05.
func (f *frame) readFilePart(s *fileStream, sel string, args []*object.Object) (*object.Object, error) {
	count := int64(maxFileText + 1)
	single := sel == "peek" || sel == "next"
	if single {
		count = 1
	}
	if sel == "next:" {
		n, ok := args[0].Integer()
		if !ok || n < 0 {
			return nil, errors.New("next: requires a nonnegative Integer")
		}
		count = n
	}
	var b strings.Builder
	for range count {
		if err := f.ctx.Err(); err != nil {
			return nil, err
		}
		ch, n, err := s.reader.ReadRune()
		if err == io.EOF {
			if single {
				return f.rt.Nil(), nil
			}
			break
		}
		if err != nil {
			return nil, err
		}
		if ch == utf8.RuneError && n == 1 || b.Len()+n > maxFileText {
			return nil, errors.New("FileSystem requires UTF-8 text up to 256 KiB")
		}
		b.WriteRune(ch)
		if sel == "peek" {
			if err := s.reader.UnreadRune(); err != nil {
				return nil, err
			}
		} else {
			s.pos++
		}
	}
	return f.rt.String(b.String()), nil
}
