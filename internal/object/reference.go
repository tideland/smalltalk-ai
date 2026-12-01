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
	"collect:":        {Protocol: "enumerating", Header: "collect: aBlock", Description: "Apply the block to each element and return its results in an OrderedCollection."},
	"select:":         {Protocol: "enumerating", Header: "select: aBlock", Description: "Return an OrderedCollection of the elements for which the block answers true."},
	"to:":             {Protocol: "intervals", Header: "to: anInteger", Description: "Create a lazy inclusive interval with step 1."},
	"to:by:":          {Protocol: "intervals", Header: "to: anInteger by: aStep", Description: "Create a lazy inclusive interval with the given nonzero step."},
	"ifTrue:":         {Protocol: "controlling", Header: "ifTrue: aBlock", Description: "Evaluate the block and return its result when the receiver is true. Otherwise return nil."},
	"ifFalse:":        {Protocol: "controlling", Header: "ifFalse: aBlock", Description: "Evaluate the block and return its result when the receiver is false. Otherwise return nil."},
	"ifTrue:ifFalse:": {Protocol: "controlling", Header: "ifTrue: trueBlock ifFalse: falseBlock", Description: "Evaluate only the selected block and return its result."},
}

// BuiltinMethods returns detached descriptions for effective kernel methods and constructors.
//
// Implements: J-08@2/AC-05.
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
