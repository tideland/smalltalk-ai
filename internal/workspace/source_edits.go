package workspace

import (
	"fmt"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const applicationRootPrefix = "__application_"

// projectSource resolves and stages source edits while the runner owns the project.
//
// Implements: J-13@1/AC-05, J-13@1/AC-07, J-16@1/AC-03.
func projectSource(p *project.Project) smalltalk.ProjectSource {
	return smalltalk.ProjectSource{
		Subclass: func(parent, name string, slots, shared []string) error {
			if _, exists := p.Runtime().Class(name); exists {
				return fmt.Errorf("class %s already exists", name)
			}
			classes, err := sourceClasses(p.Revisions())
			if err != nil {
				return err
			}
			for _, class := range classes {
				if class.Class == name {
					return fmt.Errorf("class %s already has a staged definition", name)
				}
			}
			for _, class := range classes {
				if class.Class == parent {
					revision, _ := p.Revision("query", class.Identifier, class.Version)
					if _, _, err := activateSource(p, revision); err != nil {
						return err
					}
					break
				}
			}
			return stageSourceEdit(p, "dynamic-"+name, 1, smalltalk.Definition{
				Schema: smalltalk.Schema, Class: name, Superclass: parent, Slots: slots, ClassVariables: shared, Workspace: name + " new",
			})
		},
		Install: func(name string, method smalltalk.Method) error {
			classes, err := sourceClasses(p.Revisions())
			if err != nil {
				return err
			}
			for _, class := range classes {
				if class.Class != name {
					continue
				}
				revision, _ := p.Revision("query", class.Identifier, class.Version)
				definition, _, err := activateSource(p, revision)
				if err != nil {
					return err
				}
				for i, existing := range definition.Methods {
					if existing.Selector == method.Selector {
						definition.Methods[i] = method
						return stageSourceEdit(p, class.Identifier, class.Version+1, definition)
					}
				}
				definition.Methods = append(definition.Methods, method)
				return stageSourceEdit(p, class.Identifier, class.Version+1, definition)
			}
			return fmt.Errorf("%s is not a project-owned source class", name)
		},
		Root: func(name string) (*object.Object, error) {
			value, ok := p.Root(applicationRootPrefix + name)
			if !ok {
				return nil, fmt.Errorf("project root #%s does not exist", name)
			}
			return value, nil
		},
		Assign: func(name string, value *object.Object) error {
			if strings.HasPrefix(name, "__") {
				return fmt.Errorf("reserved project root name #%s", name)
			}
			key := applicationRootPrefix + name
			if _, exists := p.Root(key); exists {
				return fmt.Errorf("project root #%s is already bound", name)
			}
			return p.SetRoot(key, value)
		},
	}
}

// stageSourceEdit validates, activates, and records the next source revision.
//
// Implements: J-13@1/AC-05.
func stageSourceEdit(p *project.Project, id string, version int, definition smalltalk.Definition) error {
	text, err := smalltalk.Encode(definition)
	if err != nil {
		return err
	}
	revision := project.Revision{Kind: "query", Identifier: id, Version: version, Text: text}
	if _, exists := p.Revision(revision.Kind, revision.Identifier, revision.Version); exists {
		return fmt.Errorf("source revision %s@%d already exists", id, version)
	}
	if _, err := smalltalk.Activate(p.Runtime(), sourceRevision(revision)); err != nil {
		return err
	}
	return p.PutRevision(revision)
}
