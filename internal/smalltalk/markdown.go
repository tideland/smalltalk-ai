package smalltalk

// MarkdownLayoutUpgrade recognizes the bundled demo's slot-preserving parent change.
//
// Implements: J-13@1/AC-04.
func MarkdownLayoutUpgrade(id string, before, after Definition) bool {
	bundled := map[string]string{
		"markdown-reader": "MarkdownReader", "markdown-section": "MarkdownSection",
		"markdown-document": "MarkdownDocument", "markdown-preprocessor": "MarkdownPreprocessor",
		"markdown-reviewer": "MarkdownReviewer",
	}
	return bundled[id] == before.Class && before.Class == after.Class &&
		before.Superclass == "Object" && after.Superclass == "Markdown" &&
		sameSlotSet(before.Slots, after.Slots)
}
