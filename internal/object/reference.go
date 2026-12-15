package object

import (
	"slices"
	"strings"
)

// MethodReference describes a supported runtime message for the read-only browser.
//
// Implements: J-08@2/AC-05.
type MethodReference struct {
	Protocol, Selector, Header, Owner, Description string
}

// builtinReference supplies headers and concise contracts for registered runtime selectors.
var builtinReference = map[string]MethodReference{
	"fromJSON:":      {Protocol: "converting", Header: "fromJSON: aDocument", Description: "Populate mapped slots from a JSONDocument and return the receiver."},
	"toJSON":         {Protocol: "converting", Header: "toJSON", Description: "Convert the mapped receiver to a JSONDocument."},
	"error:":         {Protocol: "error handling", Header: "error: aString", Description: "Fail the current run with a diagnostic."},
	"yourself":       {Protocol: "accessing", Header: "yourself", Description: "Return the receiver."},
	"=":              {Protocol: "comparing", Header: "= anObject", Description: "Compare primitive values by value and other objects by identity."},
	"size":           {Protocol: "accessing", Header: "size", Description: "Return the number of elements or entries."},
	"at:":            {Protocol: "accessing", Header: "at: anIndex", Description: "Return the element at the given one-based index."},
	"at:put:":        {Protocol: "accessing", Header: "at: anIndex put: anObject", Description: "Replace the element at the given one-based index and return the new value."},
	"Dictionary/at:": {Protocol: "accessing", Header: "at: aKey", Description: "Return the value associated with the key. An absent key signals an error."},
	"Dictionary/at:put:": {Protocol: "accessing", Header: "at: aKey put: anObject",
		Description: "Store the value under the key and return the value."},
	"includesKey:":   {Protocol: "testing", Header: "includesKey: aKey", Description: "Test whether the dictionary contains the key."},
	"includes:":      {Protocol: "testing", Header: "includes: anObject", Description: "Test whether the set contains an equal element."},
	"add:":           {Protocol: "adding", Header: "add: anObject", Description: "Append the element and return it."},
	"Set/add:":       {Protocol: "adding", Header: "add: anObject", Description: "Add the element if an equal member is absent. Return the argument."},
	"do:":            {Protocol: "enumerating", Header: "do: aBlock", Description: "Evaluate a one-argument block for each element in sequence order. Return the receiver."},
	"Dictionary/do:": {Protocol: "enumerating", Header: "do: aBlock", Description: "Evaluate a one-argument block for each initial value in unspecified order. Return the receiver."},
	"Set/do:":        {Protocol: "enumerating", Header: "do: aBlock", Description: "Evaluate a one-argument block once per initial member in unspecified order. Return the receiver."},
	"keysAndValuesDo:": {Protocol: "enumerating", Header: "keysAndValuesDo: aBlock",
		Description: "Evaluate a two-argument block with each initial key and value in unspecified order. Return the receiver."},
	"collect:":                    {Protocol: "enumerating", Header: "collect: aBlock", Description: "Apply the block to each element and return its results in an OrderedCollection."},
	"select:":                     {Protocol: "enumerating", Header: "select: aBlock", Description: "Return an OrderedCollection of the elements for which the block answers true."},
	"to:":                         {Protocol: "intervals", Header: "to: anInteger", Description: "Create a lazy inclusive interval with step 1."},
	"to:by:":                      {Protocol: "intervals", Header: "to: anInteger by: aStep", Description: "Create a lazy inclusive interval with the given nonzero step."},
	"ifTrue:":                     {Protocol: "controlling", Header: "ifTrue: aBlock", Description: "Evaluate the block and return its result when the receiver is true. Otherwise return nil."},
	"ifFalse:":                    {Protocol: "controlling", Header: "ifFalse: aBlock", Description: "Evaluate the block and return its result when the receiver is false. Otherwise return nil."},
	"ifTrue:ifFalse:":             {Protocol: "controlling", Header: "ifTrue: trueBlock ifFalse: falseBlock", Description: "Evaluate only the selected block and return its result."},
	"Decimal/+":                   {Protocol: "arithmetic", Header: "+ aNumber", Description: "Add exactly while preserving the larger scale."},
	"Decimal/-":                   {Protocol: "arithmetic", Header: "- aNumber", Description: "Subtract exactly while preserving the larger scale."},
	"Decimal/*":                   {Protocol: "arithmetic", Header: "* aNumber", Description: "Multiply exactly and add the operand scales."},
	"Decimal/asString":            {Protocol: "converting", Header: "asString", Description: "Format in fixed-point with the stored number of fractional places."},
	"divideBy:scale:rounding:":    {Protocol: "arithmetic", Header: "divideBy: aNumber scale: places rounding: mode", Description: "Divide to the requested scale using a rounding Symbol."},
	"roundToScale:rounding:":      {Protocol: "arithmetic", Header: "roundToScale: places rounding: mode", Description: "Return the requested scale using a rounding Symbol."},
	"normalized":                  {Protocol: "converting", Header: "normalized", Description: "Remove trailing fractional zeros."},
	"scale":                       {Protocol: "accessing", Header: "scale", Description: "Return the number of stored fractional places."},
	"precision":                   {Protocol: "accessing", Header: "precision", Description: "Count the digits of the integer coefficient."},
	"asIntegerExact":              {Protocol: "converting", Header: "asIntegerExact", Description: "Convert to an Integer only when the value is integral."},
	"squared":                     {Protocol: "arithmetic", Header: "squared", Description: "Multiply the receiver by itself using its own arithmetic."},
	"raisedToInteger:":            {Protocol: "arithmetic", Header: "raisedToInteger: exponent", Description: "Raise to an integer power. Negative exponents require Float."},
	"sqrt":                        {Protocol: "arithmetic", Header: "sqrt", Description: "Return a Decimal square root for a Decimal, otherwise a Float."},
	"asFloat":                     {Protocol: "converting", Header: "asFloat", Description: "Convert to binary64, possibly losing precision."},
	"abs":                         {Protocol: "arithmetic", Header: "abs", Description: "Return the absolute value."},
	"negated":                     {Protocol: "arithmetic", Header: "negated", Description: "Return the additive inverse."},
	"isZero":                      {Protocol: "testing", Header: "isZero", Description: "Test whether the value is zero."},
	"isPositive":                  {Protocol: "testing", Header: "isPositive", Description: "Test whether the value is strictly positive."},
	"isNegative":                  {Protocol: "testing", Header: "isNegative", Description: "Test whether the value is strictly negative."},
	"setUp":                       {Protocol: "fixtures", Header: "setUp", Description: "Prepare a fresh test fixture. The default does nothing."},
	"tearDown":                    {Protocol: "fixtures", Header: "tearDown", Description: "Clean up a test fixture. The default does nothing."},
	"assert:":                     {Protocol: "asserting", Header: "assert: aBoolean", Description: "Fail the test unless the argument is true."},
	"deny:":                       {Protocol: "asserting", Header: "deny: aBoolean", Description: "Fail the test unless the argument is false."},
	"assert:equals:":              {Protocol: "asserting", Header: "assert: actual equals: expected", Description: "Fail the test when the values differ."},
	"Integer/+":                   {Protocol: "arithmetic", Header: "+ anInteger", Description: "Add two Integers."},
	"Integer/-":                   {Protocol: "arithmetic", Header: "- anInteger", Description: "Subtract the argument from the receiver."},
	"Integer/*":                   {Protocol: "arithmetic", Header: "* anInteger", Description: "Multiply two Integers."},
	"Integer///":                  {Protocol: "arithmetic", Header: "// anInteger", Description: "Divide and round the quotient toward negative infinity."},
	"Integer/\\\\":                {Protocol: "arithmetic", Header: "\\\\ anInteger", Description: "Return the remainder corresponding to floor division."},
	"Integer/asString":            {Protocol: "converting", Header: "asString", Description: "Return the signed decimal representation."},
	"String/,":                    {Protocol: "concatenating", Header: ", aString", Description: "Join the receiver and argument."},
	"String/size":                 {Protocol: "accessing", Header: "size", Description: "Count Unicode code points."},
	"String/at:":                  {Protocol: "accessing", Header: "at: anIndex", Description: "Return the code point as a one-character String at the one-based index."},
	"String/copyFrom:to:":         {Protocol: "copying", Header: "copyFrom: start to: stop", Description: "Copy the inclusive one-based code-point range."},
	"String/includesSubstring:":   {Protocol: "testing", Header: "includesSubstring: aString", Description: "Test whether the receiver contains the substring."},
	"String/findString:":          {Protocol: "searching", Header: "findString: aString", Description: "Return the first one-based code-point index, or zero when absent."},
	"String/copyReplaceAll:with:": {Protocol: "copying", Header: "copyReplaceAll: search with: replacement", Description: "Replace all nonoverlapping occurrences in a copy."},
	"String/splitOn:":             {Protocol: "converting", Header: "splitOn: delimiter", Description: "Return an OrderedCollection of pieces. An empty delimiter splits by code point."},
	"String/trimBoth":             {Protocol: "converting", Header: "trimBoth", Description: "Remove leading and trailing Unicode whitespace."},
	"String/asUppercase":          {Protocol: "converting", Header: "asUppercase", Description: "Return the Unicode uppercase form."},
	"String/asLowercase":          {Protocol: "converting", Header: "asLowercase", Description: "Return the Unicode lowercase form."},
	"String/asInteger":            {Protocol: "converting", Header: "asInteger", Description: "Parse a signed decimal Integer of either size."},
	"<":                           {Protocol: "comparing", Header: "< anObject", Description: "Test whether the receiver is less than a compatible scalar argument."},
	"<=":                          {Protocol: "comparing", Header: "<= anObject", Description: "Test whether the receiver is less than or equal to a compatible scalar argument."},
	">":                           {Protocol: "comparing", Header: "> anObject", Description: "Test whether the receiver is greater than a compatible scalar argument."},
	">=":                          {Protocol: "comparing", Header: ">= anObject", Description: "Test whether the receiver is greater than or equal to a compatible scalar argument."},
}

// BuiltinMethods returns detached descriptions for effective kernel methods and constructors.
//
// Implements: J-08@2/AC-05, J-11@1/AC-06, J-16@1, J-16@12/AC-42, J-16@14/AC-51.
func (c *Class) BuiltinMethods() []MethodReference {
	var refs []MethodReference
	seen := map[string]bool{}
	for owner := c; owner != nil; owner = owner.superclass {
		for selector, method := range owner.methods {
			if seen[selector] {
				continue
			}
			seen[selector] = true
			if !method.kernel {
				continue
			}
			ref, ok := builtinReference[owner.name+"/"+selector]
			if !ok {
				ref = builtinReference[selector]
			}
			if owner.name == "Float" && (selector == "at:put:" || selector == "basicAt:put:") {
				ref = MethodReference{Header: strings.Replace(selector, "put:", " index put: word", 1), Protocol: "bits", Description: "Return a new Float with one 32-bit word replaced."}
			}
			if ref.Header == "" && owner.name == "Number" {
				ref = MethodReference{Protocol: "mathematics", Header: selector, Description: "Evaluate " + selector + " in binary64 and return a Float. Trigonometric angles are in radians."}
			}
			if ref.Header == "" && (owner.name == "Fraction" || owner.name == "Integer" || owner.name == "Decimal" || owner.name == "Float" || owner.name == "Bag" || selector == "asFloat" || owner.name == "Duration" || layouts[owner.name] != "") {
				header := selector
				if method.arity == 2 {
					header = strings.Replace(selector, ":", ": aValue ", 1) + " aSelector"
				} else if method.arity == 1 {
					header += " aValue"
				}
				ref = MethodReference{Protocol: "operations", Header: header, Description: "Evaluate " + selector + " on a " + owner.name + " value."}
			}
			ref.Selector, ref.Owner = selector, owner.name
			refs = append(refs, ref)
		}
	}
	switch c.name {
	case "Object", "Bag", "Array", "Dictionary", "Set", "OrderedCollection":
		refs = append(refs, MethodReference{Protocol: "instance creation", Selector: "new", Header: "new", Owner: c.name + " class",
			Description: "Create a new instance."})
	}
	if c.name == "Float" {
		for _, sel := range []string{"printOn:base:", "absPrintExactlyOn:base:", "absPrintInexactlyOn:base:", "absPrintOn:base:digitCount:"} {
			refs = append(refs, MethodReference{Protocol: "printing", Owner: "Float", Selector: sel, Header: sel, Description: "Write digits in the supplied radix to a stream."})
		}
	}
	if c.name == "Array" {
		refs = append(refs, MethodReference{Protocol: "instance creation", Selector: "new:", Header: "new: aSize", Owner: "Array class",
			Description: "Create a fixed-size array whose elements are initialized to nil."})
	}
	constructors := map[string]string{"Float": "fromString: fromIEEE32Bit: fromIEEE64Bit: fromIEEE64BitWord: pi twoPi threePi halfPi e zero one machineEpsilon denormalized radix emin emax maxExactInteger precision nan infinity negativeInfinity negativeZero defaultComparisonPrecision isAbstract", "Date": "today fromString:", "Time": "now fromString:", "DateTime": "now fromString:", "Duration": "seconds: fromString:"}
	constructors["Fraction"] = "fromString:"
	switch c.name {
	case "Integer", "Fraction", "Decimal", "Float", "Date", "DateTime", "Time", "Duration":
		refs = append(refs, MethodReference{Owner: c.name + " class", Protocol: "reading", Selector: "readFrom:", Header: "readFrom: input", Description: "Read one value from a stream or parse a complete String."}, MethodReference{Owner: c.name + " class", Protocol: "reading", Selector: "readFrom:ifFail:", Header: "readFrom: input ifFail: block", Description: "Evaluate the block on failure without advancing the cursor."})
	}
	for _, sel := range strings.Fields(constructors[c.name]) {
		header := sel
		if strings.HasSuffix(sel, ":") {
			header += " aValue"
		}
		refs = append(refs, MethodReference{Protocol: "creation", Selector: sel, Header: header, Owner: c.name + " class", Description: "Answer the " + c.name + " class message " + sel + "."})
	}
	if c.name == "Decimal" {
		refs = append(refs,
			MethodReference{Protocol: "instance creation", Selector: "fromString:", Header: "fromString: aString", Owner: "Decimal class", Description: "Parse fixed-point decimal text exactly."},
			MethodReference{Protocol: "instance creation", Selector: "fromInteger:", Header: "fromInteger: anInteger", Owner: "Decimal class", Description: "Construct a scale-zero Decimal from an Integer."},
		)
	}
	slices.SortFunc(refs, func(a, b MethodReference) int {
		if result := strings.Compare(a.Protocol, b.Protocol); result != 0 {
			return result
		}
		return strings.Compare(a.Selector, b.Selector)
	})
	return refs
}
