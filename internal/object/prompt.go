package object

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// PromptBrief identifies a named Brief and an optional exact revision.
//
// Implements: J-16@1/AC-01, J-12@1/AC-05.
type PromptBrief struct {
	Name, Improvement string
	Version           int
}

// prompt holds the explicit text and Brief references for one transient prompt.
//
// Implements: J-16@1/AC-01, J-12@1/AC-05.
type prompt struct {
	task, output  string
	inputs, rules []string
	names         map[string]bool
	usedBytes     int
	briefs        []PromptBrief
	limit         int
}

// NewPrompt creates a transient Prompt with a bounded text composition.
//
// Implements: J-16@1/AC-01, J-12@1/AC-05, J-12@1/AC-08.
func (r *Runtime) NewPrompt(limit int) (*Object, error) {
	return r.newObject(r.promptClass, &prompt{limit: limit, names: map[string]bool{}}), nil
}

// Prompt returns a snapshot of a Prompt's composition for a single completion.
//
// Implements: J-16@1/AC-01, J-12@1/AC-05.
func (o *Object) Prompt() (string, []PromptBrief, bool) {
	p, ok := o.payload.(*prompt)
	if !ok {
		return "", nil, false
	}
	if p.task == "" {
		return "", nil, true
	}
	lines := append([]string{"Task: " + p.task}, p.inputs...)
	lines = append(lines, p.rules...)
	if p.output != "" {
		lines = append(lines, "Output: "+p.output)
	}
	return strings.Join(lines, "\n"), append([]PromptBrief(nil), p.briefs...), true
}

// field validates and records a structured section within the prompt budget.
//
// Implements: J-16@1/AC-01.
func (p *prompt) field(key string, args []*Object) error {
	size := map[string]int{"task:": 6, "input:text:": 9, "output:": 9, "rule:": 7}[key]
	var values []string
	for _, arg := range args {
		v, ok := arg.Text()
		if !ok || arg.class.name != "String" || !utf8.ValidString(v) || strings.TrimSpace(v) == "" {
			return fmt.Errorf("Prompt %s requires nonblank UTF-8 Strings", key)
		}
		values = append(values, v)
		size += len(v)
	}
	if size > p.limit-p.usedBytes {
		return fmt.Errorf("prompt exceeds the byte limit")
	}
	v := values[0]
	if key == "task:" && p.task != "" || key == "output:" && p.output != "" || key == "input:text:" && p.names[v] {
		return fmt.Errorf("duplicate Prompt %s", key)
	}
	switch key {
	case "task:":
		p.task = v
	case "output:":
		p.output = v
	case "rule:":
		p.rules = append(p.rules, "Rule: "+v)
	case "input:text:":
		p.names[v] = true
		p.inputs = append(p.inputs, "Input "+v+": "+values[1])
	}
	p.usedBytes += size
	return nil
}

// addBrief validates a named reference and adds it to the ordered composition.
//
// Implements: J-16@1/AC-01, J-12@1/AC-05, J-12@1/AC-07, J-12@1/AC-08.
func (p *prompt) addBrief(name *Object, version int, improvement string) error {
	text, ok := name.Text()
	if !ok || strings.TrimSpace(text) == "" || !utf8.ValidString(text) || len(text)+len(improvement) > p.limit-p.usedBytes {
		return fmt.Errorf("%w: Prompt expects a nonblank Brief name within the byte limit", ErrDefinition)
	}
	p.briefs = append(p.briefs, PromptBrief{Name: text, Version: version, Improvement: improvement})
	p.usedBytes += len(text) + len(improvement)
	return nil
}

// installPrompt registers the native composition protocol on a transient class.
//
// Implements: J-16@1/AC-01, J-12@1/AC-05, J-12@1/AC-07.
func (r *Runtime) installPrompt(root *Class) {
	r.promptClass = &Class{runtime: r, name: "Prompt", superclass: root, methods: make(map[string]nativeMethod), sealed: true}
	for _, key := range []string{"task:", "input:text:", "rule:", "output:"} {
		r.addNative(r.promptClass, key, strings.Count(key, ":"), func(a *Activation) (*Object, error) {
			return a.receiver, a.receiver.payload.(*prompt).field(key, a.args)
		})
	}
	r.addNative(r.promptClass, "brief:", 1, func(a *Activation) (*Object, error) {
		return a.receiver, a.receiver.payload.(*prompt).addBrief(a.args[0], 0, "")
	})
	r.addNative(r.promptClass, "brief:improving:", 2, func(a *Activation) (*Object, error) {
		instruction, ok := a.args[1].Text()
		if !ok || !utf8.ValidString(instruction) {
			return nil, fmt.Errorf("%w: Prompt improvement instruction must be a UTF-8 String", ErrDefinition)
		}
		return a.receiver, a.receiver.payload.(*prompt).addBrief(a.args[0], 0, instruction)
	})
	r.addNative(r.promptClass, "brief:revision:", 2, func(a *Activation) (*Object, error) {
		version, ok := a.args[1].Integer()
		if !ok || version <= 0 || int64(int(version)) != version {
			return nil, fmt.Errorf("%w: Prompt expects a positive Brief revision", ErrDefinition)
		}
		return a.receiver, a.receiver.payload.(*prompt).addBrief(a.args[0], int(version), "")
	})
}

// PromptFields copies the sections in their canonical presentation order
// without executing user code or resolving any Brief a second time.
//
// Implements: J-20@1/AC-11.
func (o *Object) PromptFields() map[string]any {
	p, ok := o.payload.(*prompt)
	if !ok {
		return nil
	}
	return map[string]any{"task": p.task, "inputs": append([]string(nil), p.inputs...), "rules": append([]string(nil), p.rules...), "output": p.output, "references": append([]PromptBrief(nil), p.briefs...)}
}
