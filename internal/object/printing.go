package object

import (
	"fmt"
	"strings"
)

// Character constructs a Unicode character from one source code point.
//
// Implements: J-17@1/AC-03.
func (r *Runtime) Character(ch rune) *Object { return r.newObject(r.classes["Character"], string(ch)) }

// Understands checks the whole method chain before applying a printing default.
//
// Implements: J-17@1/AC-02.
func (o *Object) Understands(selector string) bool {
	for c := o.class; c != nil; c = c.superclass {
		if _, ok := c.methods[selector]; ok {
			return true
		}
	}
	return false
}

// PrintNumber formats exact numbers without converting through floating point.
//
// Implements: J-17@1/AC-04, J-17@1/AC-05.
func (r *Runtime) PrintNumber(o *Object, selector string, args ...*Object) (*Object, error) {
	if !r.Owns(o) {
		return nil, ErrObject
	}
	for _, arg := range args {
		if !r.Owns(arg) {
			return nil, ErrObject
		}
	}
	if len(args) != strings.Count(selector, ":") {
		return nil, ErrArity
	}
	if selector == "printShowingDecimalPlaces:" {
		n, ok := args[0].Integer()
		if q := rational(o); q != nil && ok && n >= 0 && n <= 1000 {
			return r.String(q.FloatString(int(n))), nil
		}
	} else if i, ok := o.ExactInteger(); ok {
		if selector == "printStringBase:" {
			if base, ok := args[0].Integer(); ok && base >= 2 && base <= 36 {
				return r.String(strings.ToUpper(i.Text(int(base)))), nil
			}
		} else if selector == "printPaddedWith:to:" {
			width, ok := args[1].Integer()
			if !ok || width < 0 || width > 65536 || args[0].class != r.classes["Character"] {
				return nil, fmt.Errorf("padding requires a Character and an Integer width from 0 to 65536")
			}
			pad, _ := args[0].Text()
			text := i.String()
			fill := strings.Repeat(pad, max(0, int(width)-len(text)))
			if i.Sign() < 0 && pad == "0" {
				return r.String("-" + fill + text[1:]), nil
			}
			return r.String(fill + text), nil
		}
	}
	return nil, fmt.Errorf("invalid %s receiver or arguments", selector)
}
