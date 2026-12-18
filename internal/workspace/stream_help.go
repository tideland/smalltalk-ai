package workspace

// streamMethodHelp explains text, printing and file messages in the built-in browser.
// It returns an empty string for selectors outside these protocols.
//
// Implements: J-17@3/AC-25.
func streamMethodHelp(owner, selector string) string {
	switch owner {
	case "Stream", "ReadStream", "WriteStream", "FileStream":
		if selector == "close" && owner == "FileStream" {
			return "Close the file stream. Closing a writer proposes its buffered text for owner approval. Repeated closes have no effect."
		}
		return streamHelp[selector]
	case "FileSystem":
		return pathHelp[selector]
	case "LargeInteger":
		owner = "Integer"
	}
	return printingHelp[owner+"/"+selector]
}

// streamHelp documents cursor movement, end-of-input and the values returned by writes.
var streamHelp = map[string]string{
	"position":    "Return the number of Unicode code points before the cursor. The initial position is zero.",
	"position:":   "Move the cursor to an Integer offset from zero through the buffer length in Unicode code points. Return the stream.",
	"reset":       "Move the cursor to the beginning without clearing the buffer. Return the stream.",
	"contents":    "Return the whole buffer as a String without moving the cursor.",
	"close":       "Close the stream and discard its buffer. Further access fails, but closing it again is harmless.",
	"next":        "Consume one Unicode code point and return it as a one-character String, or nil at the end.",
	"next:":       "Read up to the requested nonnegative Integer count of Unicode code points. Return a String, empty at the end.",
	"peek":        "Return the next one-character String without advancing, or nil at the end.",
	"upTo:":       "Read up to a Character or one-character String. Consume the delimiter but omit it from the result. If absent, return all remaining text.",
	"upToEnd":     "Return the remaining text as a String and advance to the end.",
	"atEnd":       "Return true if the cursor is at the end of the buffer.",
	"print:":      "Send printOn: to the object with this writable stream. Return the stream. Strings print with quotes.",
	"nextPut:":    "Write one Character such as $x at the cursor, replacing or extending the text. Advance and return the Character.",
	"nextPutAll:": "Write a String verbatim at the cursor, replacing or extending the text. Advance and return the String.",
	"cr":          "Write a carriage return and return the written String.",
	"lf":          "Write a line feed and return the written String.",
	"crlf":        "Write a carriage return followed by a line feed and return the two-character String.",
	"space":       "Write one space and return the written String.",
	"tab":         "Write a horizontal tab and return the written String.",
}

// pathHelp distinguishes path navigation from changes that require owner approval.
var pathHelp = map[string]string{
	"/":                     "Append a relative path String and return a new reference inside the project data directory. This does not create a file.",
	"parent":                "Return a reference to the containing directory. The project data directory is its own parent.",
	"basename":              "Return the final path component as a String.",
	"children":              "Return an Array of path references for the immediate entries of this directory.",
	"exists":                "Return true if the referenced path exists.",
	"isDirectory":           "Return true if the path exists and names a directory.",
	"isFile":                "Return true if the path exists and names a regular file.",
	"createDirectory":       "Propose creation of this directory for owner approval. An existing destination signals an error.",
	"ensureCreateDirectory": "Return the directory reference if it exists. Otherwise propose creation for owner approval. An existing file signals an error.",
	"readStream":            "Open the file as a read-only UTF-8 FileStream at position zero. The file may contain up to 256 KiB.",
	"writeStream":           "Open an empty writable FileStream. Closing proposes the complete replacement text for owner approval. The parent directory must exist.",
	"readStreamDo:":         "Pass the open file to a one-argument block such as [:stream | stream upToEnd]. Close the stream and return the block result.",
	"writeStreamDo:":        "Pass an empty writable FileStream to a one-argument block. On success, close the stream, propose the write for approval and return the block result.",
}

// printingHelp describes class-side constructors and conversions that execute in the interpreter.
var printingHelp = map[string]string{
	"ReadStream class/on:":              "Return a read-only stream positioned at the start of the supplied String.",
	"WriteStream class/new":             "Return an empty in-memory text stream. Read contents before closing it. Output is limited to 256 KiB of UTF-8.",
	"Character class/space":             "Return the space Character (U+0020).",
	"Character class/lf":                "Return the line feed Character (U+000A).",
	"Character class/cr":                "Return the carriage return Character (U+000D).",
	"Character class/tab":               "Return the horizontal tab Character (U+0009).",
	"Object/printOn:":                   "Write the receiver's printable representation to an open writable stream. Override this method to customize printString and stream output.",
	"Object/printString":                "Return a String with the receiver's printable representation, honoring printOn: overrides. Strings include quotes and Characters include a dollar sign.",
	"Object/asString":                   "Return plain text for the receiver. Strings retain their contents and Characters lose the dollar prefix. Override this separately from printOn: if needed.",
	"Integer/printPaddedWith:to:":       "Return decimal text padded on the left with a Character to a minimum width of 0 to 65536, including the sign. Zero padding follows a minus sign. Longer values stay intact.",
	"Integer/printStringBase:":          "Return the digits as a String in an Integer base from 2 through 36. For example, 255 printStringBase: 16 returns 'FF'.",
	"Number/printShowingDecimalPlaces:": "Return a String rounded to 0 through 1000 decimal places. Exact numbers round ties away from zero. Floats round ties to even.",
	"String class/streamContents:":      "Pass a fresh WriteStream to a one-argument block and return the text it writes. For example, String streamContents: [:out | out print: 42] returns '42'.",
	"String/format:":                    "Replace {1} from an Array or OrderedCollection, or {name} from a Dictionary with String keys. Values use asString. Double braces for literal braces.",
}
