package object

import "errors"

// GroupMarkdownClass moves a legacy bundled Markdown class below Markdown.
// Both parents have empty layouts, so existing instances retain their slots.
//
// Implements: J-13@1/AC-04, J-19@1/AC-11.
func (r *Runtime) GroupMarkdownClass(class *Class) error {
	if r.checkClass(class) != nil || class.builtin || class.superclass != r.classes["Object"] {
		return errors.New("Markdown migration requires a direct project subclass of Object")
	}
	switch class.name {
	case "MarkdownReader", "MarkdownSection", "EditorialDocument", "MarkdownPreprocessor", "MarkdownReviewer":
		class.superclass = r.classes["Markdown"]
		return nil
	default:
		return errors.New("class has no bundled Markdown migration")
	}
}
