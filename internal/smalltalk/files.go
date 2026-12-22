package smalltalk

import (
	"context"
	"errors"
	"io"
	"io/fs"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// TextFiles supplies the host operations granted to one source execution.
//
// Implements: J-11@3/AC-13, J-11@3/AC-14, J-13@1/AC-08, J-13@1/AC-09, J-19@1/AC-05.
type TextFiles struct {
	Open           func(context.Context, string) (io.ReadSeekCloser, error)
	Info           func(context.Context, string) (fs.FileInfo, error)
	Children       func(context.Context, string) ([]string, error)
	StageDirectory func(context.Context, string) error
	Read           func(context.Context, string) (string, error)
	StageWrite     func(context.Context, string, string) error
}

// fileMessage reads text or proposes a write using the run-scoped host capability.
//
// Implements: J-11@3/AC-13, J-11@3/AC-14.
func (f *frame) fileMessage(e expr, depth int) (*object.Object, error) {
	files := f.budget.files
	if files.Read == nil || files.StageWrite == nil {
		return nil, errors.New("configure the project data directory in Settings → Data Sources")
	}
	value, err := f.eval(e.args[1], depth)
	if err != nil {
		return nil, err
	}
	name, ok := value.Text()
	if !ok {
		return nil, errors.New("FileSystem requires a String path")
	}
	if e.text == "readText:" {
		text, err := files.Read(f.ctx, name)
		if err != nil {
			return nil, err
		}
		return f.rt.String(text), nil
	}
	value, err = f.eval(e.args[2], depth)
	if err != nil {
		return nil, err
	}
	text, ok := value.Text()
	if !ok {
		return nil, errors.New("FileSystem requires a String to write")
	}
	if err := files.StageWrite(f.ctx, name, text); err != nil {
		return nil, err
	}
	return value, nil
}
