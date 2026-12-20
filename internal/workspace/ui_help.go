package workspace

// uiMethodHelp explains the arguments, results and callback behavior of a UI message.
//
// Implements: J-17@3/AC-25, J-18@1/AC-17.
func uiMethodHelp(class, selector string) string {
	switch selector {
	case "show":
		return "Make the control visible on the next refresh. An inactive tab or a missing required Agent still hides it."
	case "hide":
		return "Hide the control and its children without clearing their values. Hidden controls cannot receive events."
	case "text:":
		switch class {
		case "UILabel":
			return "Display a plain text caption. For example, label text: 'Departure'."
		case "UIStatus":
			return "Announce a status update as plain text. For example, status text: 'Search complete'."
		case "UITextOutput":
			return "Display read-only text. Give the control more than two rows for scrollable output."
		case "UIIndicator":
			return "Display a short status label. Use foreground: and background: to indicate its state."
		case "UIMarkdown":
			return "Render Markdown from a String. Embedded HTML stays inert. A fenced mermaid block displays a diagram."
		case "UIMermaid":
			return "Render Mermaid source locally as a diagram. Pass the diagram text without Markdown fences."
		}
		return "Set the caption, panel title or input placeholder. Use value: to set an input's editable contents."
	case "foreground:":
		return "Set the text colour with a CSS name or six hexadecimal digits prefixed by #. For example, label foreground: '#88c0d0'."
	case "background:":
		return "Set the cell background with a CSS name or a six-digit colour such as '#2e3440'."
	case "application":
		return "Make this unattached panel a full-screen application. Return it from the entry method to hold the project until the application closes."
	case "direct":
		return "Answer true when launched with --run. Use this to show a Save action only in direct mode."
	case "close":
		return "Request closure after the callback succeeds. A child returns to its parent. The outer application stages changes in the Workbench or saves and exits in direct mode."
	case "save":
		return "Request a project save after a successful callback in direct mode. Keep the application open. Workbench sessions leave changes staged."
	case "refresh":
		return "Publish the active panel during a callback without ending the callback or saving. Use this to show progress before a slow operation."
	case "paddingX:y:":
		return "Set the horizontal and vertical margins of a dialog as integer percentages of the viewport, each from 0 to 45. Full-screen applications have no margins."
	case "columns:rows:":
		return "Define the grid before adding controls. Both dimensions must be integers from 1 to 48. For example, panel columns: 3 rows: 5."
	case "add:column:row:width:height:":
		return "Place an unattached control at a one-based column and row. Width and height count cells. The rectangle must fit the grid without overlapping another control."
	case "enable", "disable":
		return "Enable or disable input on a text input, text area, checkbox, list or dropdown without clearing its value."
	case "column:align:format:":
		return "Before adding rows set a one-based column to #left, #center or #right and a unary display block or nil."
	case "addRow:formats:alignments:":
		return "Append typed fields with parallel display blocks and alignments. Use nil to inherit each column default."
	case "replaceRow:with:":
		return "Replace a one-based row and clear its selection. Other rows retain their identity."
	case "clearRows":
		return "Remove all rows and selection while retaining column definitions."
	case "headers:":
		return "Set 1 to 32 column titles and clear existing rows. Pass an Array or OrderedCollection of Strings, for example table headers: { 'Date'. 'Amount' }."
	case "addRow:":
		return "Append an Array or OrderedCollection with one typed value per column. Set headers first. A table holds up to 1024 rows and each cell accepts up to 512 UTF-8 bytes."
	case "value":
		switch class {
		case "UICheckbox":
			return "Answer the String 'true' or 'false'. Test with checkbox value = 'true'."
		case "UITextInput", "UITextArea", "UISource":
			return "Answer the current text as a String. Each user action submits the visible inputs before evaluating its callback."
		case "UITree":
			return "Answer the full selected path as a String, or an empty String before selection."
		case "UITabs":
			return "Answer the active tab title as a String. The first page added with addPage: is selected initially."
		}
		return "Answer the selected label as a String, or an empty String before selection."
	case "value:":
		switch class {
		case "UICheckbox":
			return "Check or clear the box with the String 'true' or 'false'. The initial value is 'false'."
		case "UITextInput":
			return "Set the editable single-line text. Pass a String of up to 16 KiB in UTF-8."
		case "UITextArea":
			return "Set the editable multiline text. Pass a String of up to 16 KiB in UTF-8."
		case "UISource":
			return "Load up to 16 KiB of UTF-8 Smalltalk source into the editor. Syntax checks use Workspace rules and never execute the text."
		case "UITabs":
			return "Activate a page or tab by its exact title. For example, tabs value: 'Travel'."
		case "UITree":
			return "Select a previously added leaf by its full path, for example tree value: 'Travel/Flights'."
		}
		return "Select an existing item by its exact label without invoking the onSelect: callback."
	case "onChange:":
		switch class {
		case "UICheckbox":
			return "Register a one-argument block for user toggles. The argument is the String 'true' or 'false'."
		case "UISource":
			return "Register a one-argument block that receives the edited source String when the editor loses focus after a change."
		}
		return "Register a one-argument block that receives the new String when the user commits an edit."
	case "addPage:":
		return "Attach an independent UIPanel as a tab. Give the panel a unique nonempty title with text: before adding it. The first page opens automatically."
	case "addItem:":
		switch class {
		case "UITabs":
			return "Add a unique, nonempty tab title to a simple tab strip. For tabs containing panels, use addPage: throughout."
		case "UITree":
			return "Add a unique selectable path such as 'Travel/Flights'. Slashes divide the path into branches and a leaf."
		}
		return "Append a distinct nonempty String label of up to 256 UTF-8 bytes. The control accepts up to 128 labels."
	case "onSelect:":
		if class == "UITable" {
			return "Register [:index :fields | ...] to receive a one-based row number and a typed Array."
		}
		if class == "UITree" {
			return "Register a one-argument block that receives the full path of a leaf selected by the user."
		}
		return "Register a one-argument block that receives the selected label as a String. For example, list onSelect: [:item | status text: item]."
	case "requires:":
		return "Pass the Symbol #Agent to show this button only when an ACP agent is configured. Changing Settings updates availability without running the action."
	case "onAction:":
		return "Register a zero-argument block to run when the user clicks the button. For example, done onAction: [panel close]."
	case "maximum:":
		return "Set the upper limit to an integer from 1 to 1000000, at least as large as the current progress. The default is 100."
	case "progress:":
		return "Set the completed count to an integer between zero and the current maximum. Send refresh to the panel to show intermediate progress."
	}
	return ""
}
