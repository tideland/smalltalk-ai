package object

// NewTextDocument wraps a validated Markdown source or CSV representation.
//
// Implements: J-19@1/AC-01.
func (r *Runtime) NewTextDocument(class, text string) *Object {
	if class != "CSVDocument" && class != "MarkdownDocument" {
		return nil
	}
	return r.newObject(r.classes[class], documentText(text))
}

// documentText separates document storage from ordinary String arguments.
//
// Implements: J-19@1/AC-01.
type documentText string

// DocumentText returns the private serialized source of a text document.
//
// Implements: J-19@1/AC-02.
func (o *Object) DocumentText() string { return string(o.payload.(documentText)) }

// NewCSVCodec creates a transient receiver for execution-local options.
//
// Implements: J-19@1/AC-06.
func (r *Runtime) NewCSVCodec(name string) *Object {
	if name != "CSVEncoder" && name != "CSVDecoder" {
		return nil
	}
	return r.newObject(r.classes[name], fileCapability{})
}

// EmptyJSON distinguishes empty containers from scalar values.
//
// Implements: J-19@1/AC-02.
func (o *Object) EmptyJSON() bool {
	switch v := o.payload.(jsonDocument).root.payload.(type) {
	case dictionary:
		return len(v) == 0
	case *orderedCollection:
		return len(v.elements) == 0
	}
	return false
}
