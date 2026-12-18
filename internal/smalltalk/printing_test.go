package smalltalk

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// checkPrinting evaluates complete Workspace expressions against their expected text.
//
// Implements: J-17@1/AC-01, J-17@1/AC-02, J-17@1/AC-03, J-17@1/AC-04, J-17@1/AC-05, J-17@1/AC-06, J-17@1/AC-07.
func checkPrinting(t *testing.T, rt *object.Runtime, examples map[string]string, invalid ...string) {
	t.Helper()
	for src, want := range examples {
		v, err := Execute(t.Context(), rt, src, "printing")
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got, ok := v.Text(); !ok || v.Class().Name() != "String" || got != want {
			t.Errorf("%s: got %s %.100q, want %q", src, v.Class().Name(), got, want)
		}
	}
	for _, src := range invalid {
		if _, err := Execute(t.Context(), rt, src, "printing"); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

// TestStreamPrinting checks character output, cursor semantics, closed streams and transient handles.
//
// Verifies: J-17@1/AC-01, J-17@1/AC-02, J-17@1/AC-03.
func TestStreamPrinting(t *testing.T) {
	rt := classlib.NewRuntime()
	for _, name := range []string{"WriteStream", "ReadStream", "FileStream"} {
		c, ok := rt.Class(name)
		if !ok || c.Superclass().Name() != "Stream" {
			t.Fatalf("invalid hierarchy for %s", name)
		}
	}
	checkPrinting(t, rt, map[string]string{
		"WriteStream new contents": "",
		"String streamContents: [:w | w nextPut: $😃. w nextPutAll: 'äß'. w position: 1. w nextPut: $0. w print: w position]": "😃02",
		"String streamContents: [:w | w nextPut: Character tab. w space. w crlf. w lf. w cr. w nextPut: $]]":                 "\t \r\n\n\r]",
		"String streamContents: [:w | w print: 'I''m'. w nextPutAll: 'I''m' asString. w print: $0]":                          "'I''m'I'm$0",
		"($ä = 'ä') printString":           "false",
		"($ä = $ä) printString":            "true",
		"(ReadStream on: 'Ä😃;x') upTo: $;": "Ä😃",
		"| w | w := WriteStream new. w nextPutAll: 'hello'. w reset. w nextPut: $H. w contents": "Hello",
		"String streamContents: [:w | w print: nil. w space. w print: #Hello]":                  "nil #Hello",
	},
		"$",
		"WriteStream new nextPut: 'x'",
		"WriteStream new nextPutAll: $x",
		"WriteStream new close contents",
		"(ReadStream on: 'x') close next",
		"(ReadStream on: '') print: 1",
		"String streamContents: [:w | w nextPutAll: (0 printPaddedWith: $😃 to: 65536). w nextPut: $😃]",
		"WriteStream new position: 1",
	)
	for _, src := range []string{"WriteStream new", "ReadStream on: 'x'"} {
		v, err := Execute(t.Context(), rt, src, "streams")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = rt.Capture(map[string]*object.Object{"s": v}); !errors.Is(err, object.ErrFileCapability) {
			t.Fatalf("captured %s: %v", src, err)
		}
	}
}

// TestCharacterSnapshot checks that Unicode identity and type survive project restoration.
//
// Verifies: J-17@1/AC-03.
func TestCharacterSnapshot(t *testing.T) {
	rt := classlib.NewRuntime()
	snapshot, err := rt.Capture(map[string]*object.Object{"letter": rt.Character('😃')})
	if err != nil {
		t.Fatal(err)
	}
	_, roots, err := classlib.Restore(snapshot, nil)
	if err != nil {
		t.Fatal(err)
	}
	if text, ok := roots["letter"].Text(); !ok || text != "😃" || roots["letter"].Class().Name() != "Character" {
		t.Fatal("incorrect Character restoration")
	}
	for i, v := range snapshot.Objects {
		if v.ID == snapshot.Roots["letter"] {
			snapshot.Objects[i].Text = "ab"
		}
	}
	if _, _, err := classlib.Restore(snapshot, nil); err == nil {
		t.Fatal("accepted a two-character payload")
	}
}

// TestFilePrinting verifies that a completed file write remains a proposal and typed reads share the same cursor.
//
// Verifies: J-17@1/AC-01, J-17@1/AC-02, J-17@1/AC-03.
func TestFilePrinting(t *testing.T) {
	var proposals []string
	files := TextFiles{
		Info: func(context.Context, string) (fs.FileInfo, error) { return nil, nil },
		Read: func(context.Context, string) (string, error) { return "42;😃", nil },
		StageWrite: func(_ context.Context, path, text string) error {
			proposals = append(proposals, path+"="+text)
			return nil
		},
	}
	src := `| f |
 f := FileSystem workingDirectory / 'file'.
 f readStreamDo: [:s |
     f writeStreamDo: [:w |
         w print: (Integer readFrom: s).
         s next.
         w nextPut: $;.
         w nextPutAll: s upToEnd.
         w lf
     ]
 ].
 f writeStream nextPut: $x`
	_, _, err := ExecuteWithFiles(t.Context(), classlib.NewRuntime(), src, "files", nil, nil, "", false, nil, files)
	if err != nil || len(proposals) != 1 || proposals[0] != "file=42;😃\n" {
		t.Fatalf("proposals %q, err %v", proposals, err)
	}
}

// TestBookingPrinting exercises an inherited project method and bounds recursive printing.
//
// Verifies: J-17@1/AC-02, J-17@1/AC-03.
func TestBookingPrinting(t *testing.T) {
	rt := classlib.NewRuntime()
	for _, d := range []Definition{
		{Class: "Booking", Superclass: "Object", Methods: []Method{
			{Protocol: "printing", Selector: "printOn:", Source: "printOn: stream\n stream nextPutAll: 'Booking '. stream print: 42"},
			{Protocol: "converting", Selector: "asString", Source: "asString\n ^ 'raw'"}}},
		{Class: "Credit", Superclass: "Booking"},
		{Class: "Loop", Superclass: "Object", Methods: []Method{{Protocol: "printing", Selector: "printOn:", Source: "printOn: stream\n stream print: self"}}},
	} {
		d.Schema = Schema
		text, err := Encode(d)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Activate(rt, Revision{Kind: "query", Identifier: d.Class, Version: 1, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	checkPrinting(t, rt, map[string]string{
		"Booking new printString": "Booking 42",
		"Credit new asString":     "raw",
		"String streamContents: [:s | s print: Credit new. s nextPut: $/. Booking new printOn: s]": "Booking 42/Booking 42",
	})
	if _, err := Execute(t.Context(), rt, "Loop new printString", "loop"); err == nil || !strings.Contains(err.Error(), "depth") {
		t.Fatalf("recursive printing: %.200v", err)
	}
}

// TestNumberPrinting checks sign placement, radix limits, exact and binary rounding and nonfinite output.
//
// Verifies: J-17@1/AC-04, J-17@1/AC-05.
func TestNumberPrinting(t *testing.T) {
	checkPrinting(t, classlib.NewRuntime(), map[string]string{
		"42 printPaddedWith: $0 to: 4":                      "0042",
		"10000 printPaddedWith: $0 to: 4":                   "10000",
		"0 printPaddedWith: $0 to: 0":                       "0",
		"0 printPaddedWith: $0 to: 4":                       "0000",
		"-42 printPaddedWith: $0 to: 5":                     "-0042",
		"-42 printPaddedWith: Character space to: 5":        "  -42",
		"3 printPaddedWith: $🟢 to: 3":                       "🟢🟢3",
		"255 printStringBase: 16":                           "FF",
		"-42 printStringBase: 2":                            "-101010",
		"18446744073709551616 printStringBase: 16":          "10000000000000000",
		"18446744073709551616 printShowingDecimalPlaces: 2": "18446744073709551616.00",
		"String streamContents: [:w | w print: 123456789012345678901. w space. w print: (1 / 3). w space. w print: (Decimal fromString: '2.30'). w space. w print: 2.5]": "123456789012345678901 1/3 2.30 2.5",
		"(1 / 8) printShowingDecimalPlaces: 2":                                        "0.13",
		"(-1 / 8) printShowingDecimalPlaces: 2":                                       "-0.13",
		"(Decimal fromString: '9.995') printShowingDecimalPlaces: 2":                  "10.00",
		"(Decimal fromString: '-9.995') printShowingDecimalPlaces: 2":                 "-10.00",
		"(Decimal fromString: '123456789012345678.225') printShowingDecimalPlaces: 2": "123456789012345678.23",
		"0.125 printShowingDecimalPlaces: 2":                                          "0.12",
		"Float nan printShowingDecimalPlaces: 3":                                      "NaN",
		"Float infinity printString":                                                  "+Inf",
		"Float negativeInfinity printShowingDecimalPlaces: 0":                         "-Inf",
		"(1 printShowingDecimalPlaces: 1000) size asString":                           "1002",
	},
		"0 printPaddedWith: $0 to: -1",
		"2 printPaddedWith: $0 to: 65537",
		"42 printPaddedWith: '0' to: 3",
		"1 printPaddedWith: $0 to: 2.5",
		"3 printStringBase: 1",
		"4 printStringBase: 37",
		"1 printShowingDecimalPlaces: -1",
		"1.5 printShowingDecimalPlaces: 1001",
		"(2 / 3) printShowingDecimalPlaces: 1001",
	)
}

// TestTemporalPrinting checks normalized clock values and signed nanosecond boundaries.
//
// Verifies: J-17@1/AC-06.
func TestTemporalPrinting(t *testing.T) {
	examples := map[string]string{}
	for expr, want := range map[string]string{
		"Date fromString: '2024-02-29'":                    "2024-02-29",
		"Time fromString: '23:59:59.1200'":                 "23:59:59.12",
		"DateTime fromString: '2024-03-01T01:00:00+02:00'": "2024-02-29T23:00:00Z",
		"Duration fromString: '-9223372036854775808ns'":    "-2562047h47m16.854775808s",
		"Duration fromString: '9223372036854775807ns'":     "2562047h47m16.854775807s",
		"Duration seconds: 0":                              "0s",
	} {
		examples["("+expr+") printString"] = want
		examples["String streamContents: [:w | w print: ("+expr+")]"] = want
	}
	checkPrinting(t, classlib.NewRuntime(), examples, "Duration fromString: '9223372036854775808ns'", "Date fromString: '2023-02-29'")
}

// TestFieldFormatting checks one-based and named replacement, escaping, data isolation and malformed inputs.
//
// Verifies: J-17@1/AC-07.
func TestFieldFormatting(t *testing.T) {
	checkPrinting(t, classlib.NewRuntime(), map[string]string{
		"'{{{2}}} = {1}' format: {42 printPaddedWith: $0 to: 4. 'id'}":                                      "{id} = 0042",
		"| d | d := Dictionary new. d at: 'prompt' put: 'A\n{other}'. 'Task: {prompt}\n{prompt}' format: d": "Task: A\n{other}\nA\n{other}",
		`| fields |
fields := Dictionary new.
fields at: 'task' put: 'Summarize the bookings'.
fields at: 'input' put: ('Booking {1} = {2} USD' format:
    {42 printPaddedWith: $0 to: 4. (1 / 8) printShowingDecimalPlaces: 2}).
'Task: {task}
Input: {input}
Return {{summary}}.' format: fields`: "Task: Summarize the bookings\nInput: Booking 0042 = 0.13 USD\nReturn {summary}.",
		"| args | args := OrderedCollection new. args add: 'one'. '{1}' format: args": "one",
		"'{2}{1}' format: {1 + 2. '😃'.}":                                              "😃3",
		"'{{}}' format: {}":                                                           "{}",
	},
		"'{0}' format: {1}",
		"'{1}' format: {}",
		"'{1' format: {1}",
		"'{}' format: {}",
		"'x}' format: {}",
		"'{a}' format: Dictionary new",
		"'{1 + 1}' format: {2}",
		"'{01}' format: {3}",
		"{1. 2",
		"{1 2}",
	)
}
