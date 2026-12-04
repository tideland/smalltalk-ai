package workspace

import (
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// activateSource installs the latest staged ancestors and explicit imports before
// activating the exact selected query. Its trace identifies the loaded revisions.
//
// Implements: J-10@2/AC-09, J-11@1/AC-08, J-11@1/AC-09.
func activateSource(p *project.Project, query project.Revision) (smalltalk.Definition, []string, error) {
	rt := p.Runtime()
	def, source, err := smalltalk.Decode(query.Text)
	if err != nil || !source || (def.Superclass == "Object" && len(def.Imports) == 0) {
		def, err := smalltalk.Activate(rt, sourceRevision(query))
		return def, nil, err
	}
	classes, err := sourceClasses(p.Revisions())
	if err != nil {
		return def, nil, err
	}
	byName := make(map[string]ClassRevision, len(classes))
	for _, class := range classes {
		byName[class.Class] = class
	}

	var trace []string
	visiting := map[string]bool{}
	loaded := map[string]bool{}
	var activate func(project.Revision, smalltalk.Definition) error
	activate = func(revision project.Revision, definition smalltalk.Definition) error {
		name := definition.Class
		if visiting[name] {
			return fmt.Errorf("source class inheritance cycle or import cycle at %s", name)
		}
		visiting[name] = true
		defer delete(visiting, name)
		dependencies := append([]string{definition.Superclass}, definition.Imports...)
		for i, dependency := range dependencies {
			if visiting[dependency] {
				return fmt.Errorf("source class inheritance cycle or import cycle at %s", dependency)
			}
			if loaded[dependency] {
				continue
			}
			class, staged := byName[dependency]
			if !staged {
				if i > 0 {
					return fmt.Errorf("source import %s is missing", dependency)
				}
				continue
			}
			dep, _ := p.Revision("query", class.Identifier, class.Version)
			source, _, err := smalltalk.Decode(dep.Text)
			if err != nil {
				return err
			}
			if err = activate(dep, source); err != nil {
				return err
			}
			label := "superclass"
			if i > 0 {
				label = "import"
			}
			trace = append(trace, fmt.Sprintf("%s query %s@%d", label, dep.Identifier, dep.Version))
		}
		if _, err := smalltalk.Activate(rt, sourceRevision(revision)); err != nil {
			return err
		}
		loaded[name] = true
		return nil
	}
	err = activate(query, def)
	return def, trace, err
}
