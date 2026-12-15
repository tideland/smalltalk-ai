package smalltalk

import (
	"errors"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// ProjectSource provides access to staged project definitions and application roots.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07, J-16@1/AC-03.
type ProjectSource struct {
	Subclass func(string, string, []string, []string) error
	Install  func(string, Method) error
	Root     func(string) (*object.Object, error)
	Assign   func(string, *object.Object) error
}

// definitionMessage handles project-owned class editing and root lookup.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07, J-16@1/AC-03.
func (f *frame) definitionMessage(class string, e expr, depth int) (*object.Object, bool, error) {
	access := f.budget.briefAccess.Project
	switch {
	case class == "Object" && e.text == "rootAt:":
		if access.Root == nil {
			return nil, true, errors.New("project roots are unavailable")
		}
		key, err := f.identifierArgument(e.args[1], depth)
		if err != nil {
			return nil, true, err
		}
		result, err := access.Root(key)
		return result, true, err
	case e.text == "subclass:instanceVariableNames:classVariableNames:" || e.text == "subclass:instanceVariableNames:" || e.text == "addProtocol:method:":
		name, err := f.symbolArgument(e.args[1], depth)
		if err != nil {
			return nil, true, err
		}
		value, err := f.eval(e.args[2], depth)
		if err != nil {
			return nil, true, err
		}
		text, ok := value.Text()
		if !ok || value.Class().Name() != "String" {
			return nil, true, errors.New("expected a String declaration or method source")
		}
		if strings.HasPrefix(e.text, "subclass:") && access.Subclass != nil {
			if !identifier(name) {
				return nil, true, errors.New("expected a class identifier")
			}
			var shared []string
			if len(e.args) == 4 {
				v, err := f.eval(e.args[3], depth)
				if err != nil {
					return nil, true, err
				}
				s, ok := v.Text()
				if !ok || v.Class().Name() != "String" {
					return nil, true, errors.New("expected class variable names as String")
				}
				shared = strings.Fields(s)
			}
			return f.rt.Symbol(name), true, access.Subclass(class, name, strings.Fields(text), shared)
		}
		if e.text == "addProtocol:method:" && access.Install != nil {
			_, header, err := parseMethod(text, "installed method", f.revision)
			if err != nil {
				return nil, true, err
			}
			return f.rt.Symbol(header.selector), true, access.Install(class, Method{Protocol: name, Selector: header.selector, Source: text})
		}
		return nil, true, errors.New("project class editing is unavailable")
	}
	return nil, false, nil
}

// identifierArgument evaluates an argument and requires a Symbol identifier.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07.
func (f *frame) identifierArgument(e expr, depth int) (string, error) {
	text, err := f.symbolArgument(e, depth)
	if err != nil {
		return "", err
	}
	if !identifier(text) {
		return "", errors.New("expected a Symbol identifier")
	}
	return text, nil
}

// symbolArgument evaluates an argument and requires a nonblank Symbol.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07.
func (f *frame) symbolArgument(e expr, depth int) (string, error) {
	value, err := f.eval(e, depth)
	if err != nil {
		return "", err
	}
	text, ok := value.Text()
	if !ok || value.Class().Name() != "Symbol" || strings.TrimSpace(text) != text || text == "" {
		return "", errors.New("expected a Symbol identifier")
	}
	return text, nil
}

// namedRoot resolves a bare project root while giving registered classes priority.
//
// Implements: J-13@1/AC-07.
func (f *frame) namedRoot(name string) (*object.Object, bool) {
	lookup := f.budget.briefAccess.Project.Root
	if lookup == nil {
		return nil, false
	}
	if _, exists := f.rt.Class(name); exists {
		return nil, false
	}
	value, err := lookup(name)
	return value, err == nil && value != nil
}
