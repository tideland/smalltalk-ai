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
	"String/asInteger":            {Protocol: "converting", Header: "asInteger", Description: "Parse a signed decimal 64-bit Integer."},
	"<":                           {Protocol: "comparing", Header: "< anObject", Description: "Test whether the receiver is less than an argument of the same scalar class."},
	"<=":                          {Protocol: "comparing", Header: "<= anObject", Description: "Test whether the receiver is less than or equal to an argument of the same scalar class."},
	">":                           {Protocol: "comparing", Header: "> anObject", Description: "Test whether the receiver is greater than an argument of the same scalar class."},
	">=":                          {Protocol: "comparing", Header: ">= anObject", Description: "Test whether the receiver is greater than or equal to an argument of the same scalar class."},
}

// BuiltinMethods returns detached descriptions for effective kernel methods and constructors.
//
// Implements: J-08@2/AC-05, J-11@1/AC-06.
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
			ref.Selector, ref.Owner = selector, owner.name
			refs = append(refs, ref)
		}
	}
	switch c.name {
	case "Object", "Array", "Dictionary", "Set", "OrderedCollection":
		refs = append(refs, MethodReference{Protocol: "instance creation", Selector: "new", Header: "new", Owner: c.name + " class",
			Description: "Create a new instance."})
	}
	if c.name == "Array" {
		refs = append(refs, MethodReference{Protocol: "instance creation", Selector: "new:", Header: "new: aSize", Owner: "Array class",
			Description: "Create a fixed-size array whose elements are initialized to nil."})
	}
	slices.SortFunc(refs, func(a, b MethodReference) int {
		if result := strings.Compare(a.Protocol, b.Protocol); result != 0 {
			return result
		}
		return strings.Compare(a.Selector, b.Selector)
	})
	return refs
}
