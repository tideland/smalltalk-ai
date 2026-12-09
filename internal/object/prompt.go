package object

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// PromptBrief identifies a named Brief and an optional exact revision.
//
// Implements: J-12@1/AC-05.
type PromptBrief struct {
	Name, Improvement string
	Version           int
}

// prompt holds the explicit text and Brief references for one transient prompt.
//
// Implements: J-12@1/AC-05.
type prompt struct {
	text      strings.Builder
	nameBytes int
	briefs    []PromptBrief
	limit     int
}

// NewPrompt creates a transient Prompt with a bounded text composition.
//
// Implements: J-12@1/AC-05, J-12@1/AC-08.
func (r *Runtime) NewPrompt(instructions *Object, limit int) (*Object, error) {
	if err := r.checkObject(instructions); err != nil {
		return nil, err
	}
	p := &prompt{limit: limit}
	if err := p.append(instructions); err != nil {
		return nil, err
	}
	return r.newObject(r.promptClass, p), nil
}

// Prompt returns a snapshot of a Prompt's composition for a single completion.
//
// Implements: J-12@1/AC-05.
func (o *Object) Prompt() (string, []PromptBrief, bool) {
	p, ok := o.payload.(*prompt)
	if !ok {
		return "", nil, false
	}
	return p.text.String(), append([]PromptBrief(nil), p.briefs...), true
}

// append validates and appends a String to the prompt text.
//
// Implements: J-12@1/AC-05, J-12@1/AC-08.
func (p *prompt) append(value *Object) error {
	text, ok := value.Text()
	if !ok || !utf8.ValidString(text) {
		return fmt.Errorf("%w: Prompt expects a UTF-8 String", ErrDefinition)
	}
	if len(text) > p.limit-p.text.Len()-p.nameBytes {
		return fmt.Errorf("%w: prompt exceeds the byte limit", ErrDefinition)
	}
	p.text.WriteString(text)
	return nil
}

// addBrief validates a named reference and adds it to the ordered composition.
//
// Implements: J-12@1/AC-05, J-12@1/AC-07, J-12@1/AC-08.
func (p *prompt) addBrief(name *Object, version int, improvement string) error {
	text, ok := name.Text()
	if !ok || strings.TrimSpace(text) == "" || !utf8.ValidString(text) || len(text)+len(improvement) > p.limit-p.text.Len()-p.nameBytes {
		return fmt.Errorf("%w: Prompt expects a nonblank Brief name within the byte limit", ErrDefinition)
	}
	p.briefs = append(p.briefs, PromptBrief{Name: text, Version: version, Improvement: improvement})
	p.nameBytes += len(text) + len(improvement)
	return nil
}

// installPrompt registers the native composition protocol on a transient class.
//
// Implements: J-12@1/AC-05, J-12@1/AC-07.
func (r *Runtime) installPrompt(root *Class) {
	r.promptClass = &Class{runtime: r, name: "Prompt", superclass: root, methods: make(map[string]nativeMethod), sealed: true}
	r.addNative(r.promptClass, "append:", 1, func(a *Activation) (*Object, error) {
		return a.receiver, a.receiver.payload.(*prompt).append(a.args[0])
	})
	r.addNative(r.promptClass, "addBrief:", 1, func(a *Activation) (*Object, error) {
		return a.receiver, a.receiver.payload.(*prompt).addBrief(a.args[0], 0, "")
	})
	r.addNative(r.promptClass, "addBrief:improving:", 2, func(a *Activation) (*Object, error) {
		instruction, ok := a.args[1].Text()
		if !ok || !utf8.ValidString(instruction) {
			return nil, fmt.Errorf("%w: Prompt improvement instruction must be a UTF-8 String", ErrDefinition)
		}
		return a.receiver, a.receiver.payload.(*prompt).addBrief(a.args[0], 0, instruction)
	})
	r.addNative(r.promptClass, "addBrief:revision:", 2, func(a *Activation) (*Object, error) {
		version, ok := a.args[1].Integer()
		if !ok || version <= 0 || int64(int(version)) != version {
			return nil, fmt.Errorf("%w: Prompt expects a positive Brief revision", ErrDefinition)
		}
		return a.receiver, a.receiver.payload.(*prompt).addBrief(a.args[0], int(version), "")
	})
	for _, suffix := range []string{":", ":improving:", ":revision:"} {
		r.promptClass.methods["addContext"+suffix] = r.promptClass.methods["addBrief"+suffix]
	}

}
