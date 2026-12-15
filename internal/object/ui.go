package object

import (
	"fmt"
	"regexp"
	"slices"
)

var uiColor = regexp.MustCompile(`^(?:#[0-9a-fA-F]{6}|[a-zA-Z]{1,24})$`)

// UIPlacement identifies one control and its occupied grid cells.
//
// Implements: J-14@1/AC-06.
type UIPlacement struct {
	Column, Row, Width, Height int
	control                    *Object
}

// UIView describes one transient panel or control for the Workbench.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07.
type UIView struct {
	ID                         ID
	Kind, Text, Value          string
	Hidden                     bool
	Foreground, Background     string
	Horizontal, Vertical       int
	Columns, Rows              int
	Column, Row, Width, Height int
	Progress, Maximum          int
	Items                      []string
	Children                   []UIView
}

// uiControl stores presentation values and the optional Smalltalk callback.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07.
type uiControl struct {
	UIView
	placements []UIPlacement
	callback   *Object
}

// installUI registers transient presentation classes and their native messages.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07.
func (r *Runtime) installUI(root *Class) {
	r.uiClasses = make(map[string]*Class)
	ui := &Class{runtime: r, name: "UI", superclass: root, methods: make(map[string]nativeMethod), builtin: true, sealed: true, abstract: true}
	r.uiClasses[ui.name] = ui
	for _, name := range []string{"UIPanel", "UITextInput", "UIButton", "UIList", "UITextOutput", "UIIndicator", "UIProgressBar"} {
		r.uiClasses[name] = &Class{runtime: r, name: name, superclass: ui, builtin: true, sealed: true}
	}
	for selector, arity := range map[string]int{
		"show": 0, "hide": 0, "text:": 1, "value": 0, "value:": 1, "foreground:": 1, "background:": 1,
		"paddingX:y:": 2, "columns:rows:": 2, "add:column:row:width:height:": 5,
		"onAction:": 1, "onSelect:": 1, "addItem:": 1, "progress:": 1, "maximum:": 1,
	} {
		r.addNative(ui, selector, arity, func(a *Activation) (*Object, error) {
			return r.uiMessage(a, selector)
		})
	}
}

// newUI creates a control with bounded default layout and display values.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07.
func (r *Runtime) newUI(class *Class) *Object {
	control := &uiControl{UIView: UIView{Kind: class.name, Columns: 12, Rows: 6, Horizontal: 5, Vertical: 10, Maximum: 100}}
	value := r.newObject(class, control)
	control.ID = value.id
	return value
}

// uiMessage validates and applies a presentation message.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07.
func (r *Runtime) uiMessage(a *Activation, selector string) (*Object, error) {
	control := a.receiver.payload.(*uiControl)
	fail := func() (*Object, error) {
		return nil, fmt.Errorf("%s received an invalid %s message", control.Kind, selector)
	}
	switch selector {
	case "show", "hide":
		control.Hidden = selector == "hide"
	case "text:", "value:", "foreground:", "background:", "addItem:":
		value, ok := a.args[0].Text()
		if !ok || len(value) > 16384 {
			return fail()
		}
		switch selector {
		case "text:":
			control.Text = value
		case "value:":
			if control.Kind != "UITextInput" {
				return fail()
			}
			control.Value = value
		case "foreground:", "background:":
			if !uiColor.MatchString(value) {
				return fail()
			}
			if selector == "foreground:" {
				control.Foreground = value
			} else {
				control.Background = value
			}
		case "addItem:":
			if control.Kind != "UIList" || len(control.Items) >= 128 || len(value) > 256 {
				return fail()
			}
			control.Items = append(control.Items, value)
		}
	case "value":
		return r.String(control.Value), nil
	case "onAction:", "onSelect:":
		if selector == "onAction:" && control.Kind == "UIButton" {
			if err := r.ValidateBlock(a.args[0], 0); err != nil {
				return nil, err
			}
		} else if selector == "onSelect:" && control.Kind == "UIList" {
			if err := r.ValidateBlock(a.args[0], 1); err != nil {
				return nil, err
			}
		} else {
			return fail()
		}
		control.callback = a.args[0]
	case "paddingX:y:", "columns:rows:":
		x, xOK := a.args[0].Integer()
		y, yOK := a.args[1].Integer()
		if control.Kind != "UIPanel" || !xOK || !yOK {
			return fail()
		}
		if selector == "paddingX:y:" && x >= 0 && x <= 45 && y >= 0 && y <= 45 {
			control.Horizontal, control.Vertical = int(x), int(y)
		} else if selector == "columns:rows:" && x >= 1 && x <= 48 && y >= 1 && y <= 48 && len(control.placements) == 0 {
			control.Columns, control.Rows = int(x), int(y)
		} else {
			return fail()
		}
	case "add:column:row:width:height:":
		if err := control.place(a.args); err != nil {
			return nil, err
		}
	case "progress:", "maximum:":
		n, ok := a.args[0].Integer()
		if control.Kind != "UIProgressBar" || !ok || n < 0 || n > 1_000_000 {
			return fail()
		}
		if selector == "maximum:" && n > 0 && n >= int64(control.Progress) {
			control.Maximum = int(n)
		} else if selector == "progress:" && n <= int64(control.Maximum) {
			control.Progress = int(n)
		} else {
			return fail()
		}
	}
	return a.receiver, nil
}

// place adds one leaf control after checking bounds, identity, and overlap.
//
// Implements: J-14@1/AC-06.
func (panel *uiControl) place(args []*Object) error {
	control, ok := args[0].payload.(*uiControl)
	if panel.Kind != "UIPanel" || !ok || control.Kind == "UIPanel" || len(panel.placements) >= 64 {
		return fmt.Errorf("a panel can contain up to 64 leaf controls")
	}
	cells := [4]int{}
	for i, arg := range args[1:] {
		n, ok := arg.Integer()
		if !ok || n < 1 || n > 48 {
			return fmt.Errorf("grid coordinates and spans must be positive integers within the grid")
		}
		cells[i] = int(n)
	}
	p := UIPlacement{Column: cells[0], Row: cells[1], Width: cells[2], Height: cells[3], control: args[0]}
	if p.Column+p.Width-1 > panel.Columns || p.Row+p.Height-1 > panel.Rows {
		return fmt.Errorf("control extends outside the UI grid")
	}
	for _, existing := range panel.placements {
		if p.control == existing.control || p.Column < existing.Column+existing.Width && existing.Column < p.Column+p.Width &&
			p.Row < existing.Row+existing.Height && existing.Row < p.Row+p.Height {
			return fmt.Errorf("controls must be unique and occupy separate grid cells")
		}
	}
	panel.placements = append(panel.placements, p)
	return nil
}

// PanelView returns a detached description when the value is a UIPanel.
//
// Implements: J-14@1/AC-06.
func PanelView(value *Object) (UIView, bool) {
	if value == nil {
		return UIView{}, false
	}
	panel, ok := value.payload.(*uiControl)
	if !ok || panel.Kind != "UIPanel" {
		return UIView{}, false
	}
	view := panel.UIView
	for _, placement := range panel.placements {
		child := placement.control.payload.(*uiControl).UIView
		child.Column, child.Row, child.Width, child.Height = placement.Column, placement.Row, placement.Width, placement.Height
		child.Items = slices.Clone(child.Items)
		view.Children = append(view.Children, child)
	}
	return view, true
}

// UIAction validates client inputs and returns the event block and its arguments.
//
// Implements: J-14@1/AC-07.
func (r *Runtime) UIAction(panel *Object, id ID, selection string, values map[ID]string) (*Object, []*Object, error) {
	if _, ok := PanelView(panel); !ok {
		return nil, nil, fmt.Errorf("there is no open UI panel")
	}
	var target *uiControl
	for _, placement := range panel.payload.(*uiControl).placements {
		control := placement.control.payload.(*uiControl)
		if control.ID == id && !control.Hidden {
			target = control
		}
		if value, ok := values[control.ID]; ok && control.Kind == "UITextInput" {
			if len(value) > 16384 {
				return nil, nil, fmt.Errorf("UI input exceeds the text limit")
			}
		}
	}
	if target == nil || target.callback == nil {
		return nil, nil, fmt.Errorf("UI control has no event handler")
	}
	var args []*Object
	if target.Kind == "UIList" {
		if !slices.Contains(target.Items, selection) {
			return nil, nil, fmt.Errorf("UI list selection is unavailable")
		}
		target.Value = selection
		args = []*Object{r.String(selection)}
	}
	for _, placement := range panel.payload.(*uiControl).placements {
		control := placement.control.payload.(*uiControl)
		if value, ok := values[control.ID]; ok && control.Kind == "UITextInput" {
			control.Value = value
		}
	}
	return target.callback, args, nil
}
