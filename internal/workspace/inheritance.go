package workspace

import (
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// activateSource installs the latest staged source ancestors before activating
// the exact selected query. The execution trace identifies each source ancestor.
//
// Implements: J-10@2/AC-09.
func activateSource(p *project.Project, query project.Revision) (smalltalk.Definition, []string, error) {
	rt := p.Runtime()
	def, source, err := smalltalk.Decode(query.Text)
	if err != nil || !source || def.Superclass == "Object" {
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
	seen := map[string]bool{def.Class: true}
	var ancestors []project.Revision
	for name := def.Superclass; ; {
		parent, staged := byName[name]
		if !staged {
			break
		}
		if seen[name] {
			return def, nil, fmt.Errorf("source class inheritance cycle at %s", name)
		}
		seen[name] = true
		revision, _ := p.Revision("query", parent.Identifier, parent.Version)
		ancestors = append(ancestors, revision)
		name = parent.Superclass
	}
	var trace []string
	for i := len(ancestors) - 1; i >= 0; i-- {
		parent := ancestors[i]
		if _, err := smalltalk.Activate(rt, sourceRevision(parent)); err != nil {
			return def, trace, err
		}
		trace = append(trace, fmt.Sprintf("superclass query %s@%d", parent.Identifier, parent.Version))
	}
	def, err = smalltalk.Activate(rt, sourceRevision(query))
	return def, trace, err
}
