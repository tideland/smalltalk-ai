package project

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
	bolt "go.etcd.io/bbolt"
)

// CopySaved copies the committed database into a new project with fresh scope.
// A supplied open source must be owned by the caller for the duration of the copy.
//
// Implements: J-14@1/AC-05.
func CopySaved(source, destination string, openSource *Project, bindings object.Bindings, builder BindingBuilder, rebind func(copy *Project, sourceScope string) error) error {
	if openSource == nil {
		p, err := connect(source, nil, true)
		if err != nil {
			return err
		}
		defer p.Close()
		openSource = p
	}
	file, err := os.CreateTemp(filepath.Dir(destination), ".project-copy-*")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	err = openSource.db.View(func(tx *bolt.Tx) error {
		_, err := tx.WriteTo(file)
		return err
	})
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	copy, err := connect(path, bindings, false)
	if err != nil {
		return err
	}
	defer copy.Close()
	copy.builder = builder
	var sourceScope string
	if err := copy.db.Update(func(tx *bolt.Tx) error {
		meta, _, err := layout(tx)
		if err != nil {
			return err
		}
		snapshot, err := decode(meta.Get([]byte("snapshot")))
		if err != nil {
			return err
		}
		if snapshot.Scope != string(meta.Get([]byte("scope"))) {
			return fmt.Errorf("%w: source project scope mismatch", ErrData)
		}
		sourceScope = snapshot.Scope
		snapshot.Scope = classlib.NewRuntime().Scope()
		data, err := encode(snapshot)
		if err != nil {
			return err
		}
		return writeState(meta, snapshot.Scope, 1, data)
	}); err != nil {
		return err
	}
	if err := copy.load(); err != nil {
		return err
	}
	if rebind != nil {
		if err := rebind(copy, sourceScope); err != nil {
			return err
		}
		if err := copy.Save(); err != nil {
			return err
		}
	}
	if err := copy.Close(); err != nil {
		return err
	}
	return os.Link(path, destination)
}
