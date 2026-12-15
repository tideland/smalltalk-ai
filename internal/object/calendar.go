package object

import (
	"fmt"
	"strings"
	"time"
)

// temporal holds canonical UTC text or a signed duration.
//
// Implements: J-16@1/AC-05.
type temporal string

var layouts = map[string]string{"Date": time.DateOnly, "DateTime": time.RFC3339Nano, "Time": "15:04:05.999999999", "Duration": ""}

// calendarText validates and normalizes values before construction or restore.
//
// Implements: J-16@1/AC-05.
func calendarText(name, text string) (temporal, error) {
	if name == "Duration" {
		d, err := time.ParseDuration(text)
		return temporal(d.String()), err
	}
	t, err := time.Parse(layouts[name], text)
	if err != nil {
		return "", err
	}
	t = t.UTC()
	if t.Year() < 0 || t.Year() > 9999 {
		return "", fmt.Errorf("date out of range")
	}
	return temporal(t.Format(layouts[name])), nil
}

// Calendar constructs an immutable date, clock reading, timestamp or interval.
//
// Implements: J-16@1/AC-05.
func (r *Runtime) Calendar(name, sel string, args ...*Object) (*Object, error) {
	if _, ok := layouts[name]; !ok {
		return nil, ErrClass
	}
	if len(args) != strings.Count(sel, ":") {
		return nil, ErrArity
	}
	for _, arg := range args {
		if err := r.checkObject(arg); err != nil {
			return nil, err
		}
	}
	var text string
	switch {
	case sel == "fromString:":
		text, _ = args[0].Text()
	case sel == "seconds:" && name == "Duration":
		n, ok := args[0].Integer()
		if !ok {
			return nil, fmt.Errorf("expected integer seconds")
		}
		text = fmt.Sprintf("%ds", n)
	case sel == "today" && name == "Date", sel == "now" && (name == "DateTime" || name == "Time"):
		text = time.Now().UTC().Format(layouts[name])
	default:
		return nil, fmt.Errorf("unknown %s %s", name, sel)
	}
	v, err := calendarText(name, text)
	if err != nil {
		return nil, err
	}
	return r.newObject(r.classes[name], v), nil
}

// installCalendar registers components and checked duration arithmetic.
//
// Implements: J-16@1/AC-05.
func (r *Runtime) installCalendar(root *Class) {
	for _, name := range []string{"Date", "DateTime", "Time", "Duration"} {
		c := r.newClass(name, root, true)
		r.addNative(c, "asString", 0, func(a *Activation) (*Object, error) { return r.String(string(a.receiver.payload.(temporal))), nil })
		var components []string
		if name == "Date" || name == "DateTime" {
			components = append(components, "year", "month", "day")
		}
		if name == "Time" || name == "DateTime" {
			components = append(components, "hour", "minute", "second")
		}
		if name == "Duration" {
			components = []string{"asSeconds", "asNanoSeconds"}
		}
		for _, sel := range components {
			r.addNative(c, sel, 0, func(a *Activation) (*Object, error) {
				text := string(a.receiver.payload.(temporal))
				if name == "Duration" {
					d, _ := time.ParseDuration(text)
					if sel == "asSeconds" {
						return r.Float(d.Seconds()), nil
					}
					return r.Integer(int64(d)), nil
				}
				t, _ := time.Parse(layouts[name], text)
				return r.Integer(int64(map[string]int{"year": t.Year(), "month": int(t.Month()), "day": t.Day(), "hour": t.Hour(), "minute": t.Minute(), "second": t.Second()}[sel])), nil
			})
		}
		r.addNative(c, "+", 1, func(a *Activation) (*Object, error) {
			if a.args[0].class != r.classes["Duration"] {
				return nil, fmt.Errorf("expected Duration")
			}
			d, _ := time.ParseDuration(string(a.args[0].payload.(temporal)))
			text := string(a.receiver.payload.(temporal))
			if name == "Duration" {
				v, _ := time.ParseDuration(text)
				sum := v + d
				if d > 0 && sum < v || d < 0 && sum > v {
					return nil, fmt.Errorf("duration overflow")
				}
				return r.newObject(c, temporal(sum.String())), nil
			}
			if name == "Date" && d%(24*time.Hour) != 0 {
				return nil, fmt.Errorf("Date requires whole days")
			}
			t, _ := time.Parse(layouts[name], text)
			t = t.Add(d)
			if name != "Time" && (t.Year() < 0 || t.Year() > 9999) {
				return nil, fmt.Errorf("date out of range")
			}
			return r.newObject(c, temporal(t.Format(layouts[name]))), nil
		})
	}
}
