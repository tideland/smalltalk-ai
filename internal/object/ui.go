package object

import (
	"context"
	"fmt"
	"regexp"
	"slices"
)

var uiColor = regexp.MustCompile(`^(?:#[0-9a-fA-F]{6}|[a-zA-Z]{1,24})$`)

// DirectUIKey lets the host identify direct execution without a durable flag.
//
// Implements: J-17@1/AC-11.
type DirectUIKey struct{}

// UIPlacement identifies one control and its occupied grid cells.
//
// Implements: J-14@1/AC-06, J-17@1/AC-14, J-17@1/AC-15.
type UIPlacement struct {
	Column, Row, Width, Height int
	control                    *Object
}

// UIView describes one transient panel or control for the Workbench.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07, J-17@1/AC-14, J-17@1/AC-15, INC-0002/AC-01, INC-0002/AC-05, J-18@1/AC-04, J-18@1/AC-05, J-18@1/AC-09, J-19@1/AC-15.
type UIView struct {
	WriteID, WritePath            string
	WriteReplace, WriteDirectory  bool
	ID                            ID
	Version                       uint64
	Application, Nested, Editable bool
	Table, CellAlignments         [][]string
	RowIDs, Alignments            []string
	Disabled                      bool
	Kind, Text, Value             string
	Hidden                        bool
	RequiresAgent                 bool `json:"-"`
	Foreground, Background        string
	Horizontal, Vertical          int
	Columns, Rows                 int
	Column, Row, Width, Height    int
	Progress, Maximum             int
	Items                         []string
	Children                      []UIView
}

// uiControl stores presentation values and the optional Smalltalk callback.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07, J-17@1/AC-14, J-17@1/AC-15, J-18@1/AC-04, J-18@1/AC-05, J-18@1/AC-06.
type uiControl struct {
	UIView
	formatting  bool
	rows        [][]*Object
	formats     []*Object
	placements  []UIPlacement
	callback    *Object
	parent      *uiControl
	close, save bool
}

// installUI registers transient presentation classes and their native messages.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07, J-17@1/AC-14, J-17@1/AC-15, INC-0002/AC-05, J-18@1/AC-04, J-18@1/AC-05, J-18@1/AC-06, J-18@1/AC-09.
func (r *Runtime) installUI(root *Class) {
	r.uiClasses = make(map[string]*Class)
	ui := &Class{runtime: r, name: "UI", superclass: root, methods: make(map[string]nativeMethod), builtin: true, sealed: true, abstract: true}
	r.uiClasses[ui.name] = ui
	for _, name := range []string{"UIPanel", "UITextInput", "UIButton", "UIList", "UITextOutput", "UIIndicator", "UIProgressBar", "UITabs", "UIDropdown", "UIMenu", "UITree", "UIRadio", "UICheckbox", "UITextArea", "UILabel", "UIStatus", "UITable", "UIMarkdown", "UISource", "UIMermaid"} {
		r.uiClasses[name] = &Class{runtime: r, name: name, superclass: ui, builtin: true, sealed: true}
	}
	for selector, arity := range map[string]int{
		"application": 0, "close": 0, "save": 0, "direct": 0, "addPage:": 1,
		"enable": 0, "disable": 0, "clearRows": 0, "replaceRow:with:": 2, "column:align:format:": 3, "addRow:formats:alignments:": 3, "headers:": 1, "addRow:": 1, "onChange:": 1,
		"requires:": 1, "show": 0, "hide": 0, "text:": 1, "value": 0, "value:": 1, "foreground:": 1, "background:": 1,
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
// Implements: J-14@1/AC-06, J-14@1/AC-07, J-17@1/AC-14, J-17@1/AC-15.
func (r *Runtime) newUI(class *Class) *Object {
	control := &uiControl{UIView: UIView{Kind: class.name, Columns: 12, Rows: 6, Horizontal: 5, Vertical: 10, Maximum: 100}}
	if class.name == "UICheckbox" {
		control.Value = "false"
	}
	value := r.newObject(class, control)
	control.ID = value.id
	return value
}

// uiMessage validates and applies a presentation message.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07, J-17@1/AC-10, J-17@1/AC-11, J-17@1/AC-14, J-17@1/AC-15, J-17@1/AC-16, INC-0002/AC-05, J-18@1/AC-04, J-18@1/AC-05, J-18@1/AC-06, J-18@1/AC-09.
func (r *Runtime) uiMessage(a *Activation, selector string) (*Object, error) {
	control := a.receiver.payload.(*uiControl)
	fail := func() (*Object, error) {
		return nil, fmt.Errorf("%s received an invalid %s message", control.Kind, selector)
	}
	switch selector {
	case "addPage:":
		page, ok := a.args[0].payload.(*uiControl)
		if control.Kind != "UITabs" || !ok || page.Kind != "UIPanel" || page.Text == "" || len(page.Text) > 256 || slices.Contains(control.Items, page.Text) || len(control.Items) != len(control.placements) {
			return fail()
		}
		if err := control.attach(page, UIPlacement{control: a.args[0]}); err != nil {
			return nil, err
		}
		control.Items = append(control.Items, page.Text)
		if len(control.Items) == 1 {
			control.Value = page.Text
		}
	case "application", "close", "save", "direct":
		if control.Kind != "UIPanel" || control.parent != nil {
			return fail()
		}
		switch selector {
		case "direct":
			return r.Boolean(a.context.Value(DirectUIKey{}) == true), nil
		case "application":
			control.Application = true
			control.Horizontal = 0
			control.Vertical = 0
		case "close":
			control.close = true
		case "save":
			control.save = true
		}
	case "headers:", "addRow:", "clearRows", "replaceRow:with:", "column:align:format:", "addRow:formats:alignments:":
		return r.tableMessage(a, control, selector)
	case "enable", "disable":
		if !slices.Contains([]string{"UITextInput", "UITextArea", "UICheckbox", "UIList", "UIDropdown"}, control.Kind) {
			return fail()
		}
		control.Disabled = selector == "disable"
	case "requires:":
		if control.Kind != "UIButton" || a.args[0].class != r.classes["Symbol"] || a.args[0].payload != "Agent" {
			return fail()
		}
		control.RequiresAgent = true
	case "show", "hide":
		control.Hidden = selector == "hide"
	case "text:", "value:", "foreground:", "background:", "addItem:":
		value, ok := a.args[0].Text()
		if !ok || len(value) > 16384 {
			return fail()
		}
		switch selector {
		case "text:":
			if control.parent != nil && control.parent.Kind == "UITabs" {
				return fail()
			}
			control.Text = value
		case "value:":
			if !control.validInput(value) && !(control.choice() && slices.Contains(control.Items, value)) {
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
			if !control.choice() || len(control.placements) != 0 || len(control.Items) >= 128 || len(value) > 256 || len(value) == 0 || slices.Contains(control.Items, value) {
				return fail()
			}
			control.Items = append(control.Items, value)
		}
	case "value":
		return r.String(control.Value), nil
	case "onAction:", "onSelect:", "onChange:":
		if selector == "onAction:" && control.Kind == "UIButton" {
			if err := r.ValidateBlock(a.args[0], 0); err != nil {
				return nil, err
			}
		} else if selector == "onSelect:" && control.Kind == "UITable" {
			if err := r.ValidateBlock(a.args[0], 2); err != nil {
				return nil, err
			}
		} else if selector == "onSelect:" && control.choice() || selector == "onChange:" && control.input() {
			if err := r.ValidateBlock(a.args[0], 1); err != nil {
				return nil, err
			}
		} else {
			return fail()
		}
		control.callback = a.args[0]
		control.Editable = true
	case "paddingX:y:", "columns:rows:":
		x, xOK := a.args[0].Integer()
		y, yOK := a.args[1].Integer()
		if control.Kind != "UIPanel" || !xOK || !yOK {
			return fail()
		}
		if selector == "paddingX:y:" && !control.Application && x >= 0 && x <= 45 && y >= 0 && y <= 45 {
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

// place adds one grid control after checking bounds, identity, and overlap.
//
// Implements: J-14@1/AC-06, J-17@1/AC-14, J-17@1/AC-15.
func (panel *uiControl) place(args []*Object) error {
	control, ok := args[0].payload.(*uiControl)
	if panel.Kind != "UIPanel" || !ok {
		return fmt.Errorf("a panel can only contain UI controls")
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
	return panel.attach(control, p)
}

// attach keeps grids and tab pages in a bounded tree with a unique event path.
//
// Implements: J-17@1/AC-14, J-17@1/AC-15.
func (panel *uiControl) attach(child *uiControl, placement UIPlacement) error {
	if child.Application || child.parent != nil || len(panel.placements) >= 64 {
		return fmt.Errorf("a container accepts up to 64 independent controls")
	}
	depth := 1
	root := panel
	for root.parent != nil {
		root = root.parent
		depth++
	}
	if root == child {
		return fmt.Errorf("cyclic UI placement")
	}
	count := 0
	root.walk(func(*uiControl) { count++ })
	child.walk(func(*uiControl) { count++ })
	if count > 256 || depth+child.height() > 12 {
		return fmt.Errorf("a UI tree supports up to 256 controls and 12 levels")
	}
	child.parent = panel
	panel.placements = append(panel.placements, placement)
	return nil
}

// height returns the number of control levels including the receiver.
//
// Implements: J-17@1/AC-14.
func (c *uiControl) height() int {
	height := 1
	for _, p := range c.placements {
		height = max(height, 1+p.control.payload.(*uiControl).height())
	}
	return height
}

// walk visits all descendants, including inactive pages, in layout order.
//
// Implements: J-17@1/AC-14, J-17@1/AC-15.
func (c *uiControl) walk(visit func(*uiControl)) {
	visit(c)
	for _, p := range c.placements {
		p.control.payload.(*uiControl).walk(visit)
	}
}

// UIRollback captures presentation values before a callback changes the tree.
// Table rows are immutable after insertion.
//
// Implements: J-17@1/AC-12, J-17@1/AC-15.
func UIRollback(panel *Object) func() {
	states := make(map[*uiControl]uiControl)
	panel.payload.(*uiControl).walk(func(c *uiControl) { states[c] = *c })
	return func() {
		for c, state := range states {
			for _, p := range c.placements[len(state.placements):] {
				p.control.payload.(*uiControl).parent = nil
			}
			*c = state
		}
	}
}

// PanelView returns a detached description of a top-level panel.
//
// Implements: J-14@1/AC-06, J-17@1/AC-14, J-17@1/AC-15, J-17@1/AC-16.
func PanelView(value *Object) (UIView, bool) {
	if value == nil {
		return UIView{}, false
	}
	panel, ok := value.payload.(*uiControl)
	if !ok || panel.Kind != "UIPanel" || panel.parent != nil {
		return UIView{}, false
	}
	return panel.view(), true
}

// view snapshots nested controls and marks inactive pages as hidden.
//
// Implements: J-17@1/AC-14, J-17@1/AC-16, J-18@1/AC-04, J-18@1/AC-05.
func (c *uiControl) view() UIView {
	v := c.UIView
	v.Items = slices.Clone(c.Items)
	v.RowIDs = slices.Clone(c.RowIDs)
	v.Alignments = slices.Clone(c.Alignments)
	v.CellAlignments = slices.Clone(c.CellAlignments)
	for i, row := range v.CellAlignments {
		v.CellAlignments[i] = slices.Clone(row)
	}
	v.Table = slices.Clone(c.Table)
	for i, row := range v.Table {
		v.Table[i] = slices.Clone(row)
	}
	for _, p := range c.placements {
		child := p.control.payload.(*uiControl).view()
		child.Column, child.Row, child.Width, child.Height = p.Column, p.Row, p.Width, p.Height
		if c.Kind == "UITabs" && child.Text != c.Value {
			child.Hidden = true
		}
		v.Children = append(v.Children, child)
	}
	return v
}

// visible collects only active descendants that can receive an event.
//
// Implements: J-17@1/AC-09, J-17@1/AC-15.
func (c *uiControl) visible(controls map[ID]*uiControl) {
	if c.Hidden {
		return
	}
	controls[c.ID] = c
	for _, p := range c.placements {
		child := p.control.payload.(*uiControl)
		if c.Kind != "UITabs" || c.Value == child.Text {
			child.visible(controls)
		}
	}
}

// UIAction validates every input before changing values or selecting a tab.
//
// Implements: J-14@1/AC-07, J-17@1/AC-09, J-17@1/AC-15, J-17@1/AC-17, J-18@1/AC-05, J-18@1/AC-09.
func (r *Runtime) UIAction(panel *Object, id ID, selection string, values map[ID]string) (*Object, []*Object, error) {
	if !r.Owns(panel) {
		return nil, nil, fmt.Errorf("there is no open UI panel")
	}
	root, ok := panel.payload.(*uiControl)
	if !ok || root.Kind != "UIPanel" || root.parent != nil {
		return nil, nil, fmt.Errorf("there is no open UI panel")
	}
	visible := make(map[ID]*uiControl)
	root.visible(visible)
	for key, value := range values {
		c := visible[key]
		if c == nil || !c.validInput(value) {
			return nil, nil, fmt.Errorf("invalid or unavailable UI input")
		}
	}
	target := visible[id]
	if target == nil || target.Disabled || target.callback == nil && !target.choice() {
		return nil, nil, fmt.Errorf("UI control has no event handler")
	}
	var args []*Object
	if target.Kind == "UITable" {
		i := slices.Index(target.RowIDs, selection)
		if i < 0 {
			return nil, nil, fmt.Errorf("table row no longer available")
		}
		row := r.newObject(r.classes["Array"], &orderedCollection{elements: slices.Clone(target.rows[i])})
		args = []*Object{r.Integer(int64(i + 1)), row}
		target.Value = selection
	}
	if target.input() {
		value, ok := values[id]
		if !ok {
			return nil, nil, fmt.Errorf("missing UI edit")
		}
		args = []*Object{r.String(value)}
	}
	if target.choice() {
		if !slices.Contains(target.Items, selection) {
			return nil, nil, fmt.Errorf("UI list selection is unavailable")
		}
		target.Value = selection
		args = []*Object{r.String(selection)}
	}
	for key, value := range values {
		if !visible[key].Disabled {
			visible[key].Value = value
		}
	}
	if target.callback == nil {
		block, err := r.NewBlock(1, func(_ context.Context, args []*Object) (*Object, error) { return args[0], nil })
		return block, args, err
	}
	return target.callback, args, nil
}

// validInput limits incoming text and restricts checkbox values to two states.
//
// Implements: J-17@1/AC-15, J-17@1/AC-17.
func (c *uiControl) validInput(value string) bool {
	return c.input() && len(value) <= 16384 && (c.Kind != "UICheckbox" || value == "true" || value == "false")
}

// input reports controls whose text accompanies every event.
//
// Implements: J-17@1/AC-15, J-17@1/AC-17.
func (c *uiControl) input() bool {
	return c.Kind == "UITextInput" || c.Kind == "UITextArea" || c.Kind == "UISource" || c.Kind == "UICheckbox"
}

// choice reports controls accepting only one of their declared items.
//
// Implements: J-17@1/AC-15.
func (c *uiControl) choice() bool {
	return slices.Contains([]string{"UIList", "UITree", "UITabs", "UIDropdown", "UIMenu", "UIRadio"}, c.Kind)
}

// TakeUIRequests consumes lifecycle requests at the callback boundary.
//
// Implements: J-17@1/AC-10, J-17@1/AC-11.
func TakeUIRequests(panel *Object) (bool, bool) {
	c := panel.payload.(*uiControl)
	close, save := c.close, c.save
	c.close, c.save = false, false
	return close, save
}
