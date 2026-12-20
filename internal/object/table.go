package object

import (
	"fmt"
	"slices"
)

// tableFields validates the width of a row or presentation specification.
//
// Implements: J-18@1/AC-04, J-18@1/AC-06.
func tableFields(o *Object, width int) ([]*Object, error) {
	row, ok := o.payload.(*orderedCollection)
	if !ok || len(row.elements) == 0 || len(row.elements) > 32 || width >= 0 && len(row.elements) != width {
		return nil, fmt.Errorf("expected 1–32 fields matching the table width")
	}
	return slices.Clone(row.elements), nil
}

// tableMessage validates an entire change before publishing display cells and typed values.
//
// Implements: J-18@1/AC-04, J-18@1/AC-05, J-18@1/AC-06.
func (r *Runtime) tableMessage(a *Activation, c *uiControl, selector string) (*Object, error) {
	if c.Kind != "UITable" {
		return nil, fmt.Errorf("%s requires a table", selector)
	}
	if c.formatting {
		return nil, fmt.Errorf("cannot change a table from its cell formatter")
	}
	width := len(c.Items)
	if selector == "headers:" {
		fields, err := tableFields(a.args[0], -1)
		if err != nil {
			return nil, err
		}
		names := make([]string, len(fields))
		for i, v := range fields {
			text, ok := v.Text()
			if !ok || len(text) > 512 {
				return nil, fmt.Errorf("expected table title up to 512 bytes")
			}
			names[i] = text
		}
		c.Items = names
		c.Alignments = make([]string, len(names))
		c.formats = make([]*Object, len(names))
	}
	if selector == "clearRows" || selector == "headers:" {
		c.Table, c.RowIDs, c.CellAlignments, c.rows, c.Value = nil, nil, nil, nil, ""
		return a.receiver, nil
	}
	if selector == "column:align:format:" {
		index, ok := a.args[0].Integer()
		align, _ := a.args[1].Text()
		if !ok || index < 1 || index > int64(width) || len(c.Table) > 0 || !slices.Contains([]string{"left", "right", "center"}, align) {
			return nil, fmt.Errorf("set a valid column and alignment before adding rows")
		}
		format := a.args[2]
		if format != r.Nil() {
			if err := r.ValidateBlock(format, 1); err != nil {
				return nil, err
			}
		}
		c.Alignments = slices.Clone(c.Alignments)
		c.formats = slices.Clone(c.formats)
		c.Alignments[index-1], c.formats[index-1] = align, format
		return a.receiver, nil
	}
	index := len(c.Table)
	input := a.args[0]
	if selector == "replaceRow:with:" {
		n, ok := input.Integer()
		if !ok || n < 1 || n > int64(index) {
			return nil, fmt.Errorf("unknown table row")
		}
		index = int(n) - 1
		input = a.args[1]
	} else if index >= 1024 {
		return nil, fmt.Errorf("table limit of 1024 rows reached")
	}
	fields, err := tableFields(input, width)
	if err != nil {
		return nil, err
	}
	formats, align := slices.Clone(c.formats), slices.Clone(c.Alignments)
	if selector == "addRow:formats:alignments:" {
		overrides, err := tableFields(a.args[1], width)
		if err != nil {
			return nil, err
		}
		positions, err := tableFields(a.args[2], width)
		if err != nil {
			return nil, err
		}
		for i, v := range overrides {
			if v != r.Nil() {
				if err := r.ValidateBlock(v, 1); err != nil {
					return nil, err
				}
				formats[i] = v
			}
			if positions[i] != r.Nil() {
				position, _ := positions[i].Text()
				if !slices.Contains([]string{"left", "right", "center"}, position) {
					return nil, fmt.Errorf("invalid cell alignment")
				}
				align[i] = position
			}
		}
	}
	c.formatting = true
	defer func() { c.formatting = false }()
	cells := make([]string, width)
	for i, v := range fields {
		display := v
		if f := formats[i]; f != nil && f != r.Nil() {
			display, err = r.SendContext(a.context, f, "value:", v)
		} else if _, ok := v.Text(); !ok {
			display, err = r.SendContext(a.context, v, "asString")
		}
		if err != nil {
			return nil, err
		}
		text, ok := display.Text()
		if !ok || len(text) > 512 {
			return nil, fmt.Errorf("column %d requires text up to 512 bytes", i+1)
		}
		cells[i] = text
	}
	id := fmt.Sprint(r.nextID())
	if selector == "replaceRow:with:" {
		if c.RowIDs[index] == c.Value {
			c.Value = ""
		}
		c.Table, c.rows, c.RowIDs, c.CellAlignments = slices.Clone(c.Table), slices.Clone(c.rows), slices.Clone(c.RowIDs), slices.Clone(c.CellAlignments)
		c.Table[index], c.rows[index], c.RowIDs[index], c.CellAlignments[index] = cells, fields, id, align
	} else {
		c.Table = append(c.Table, cells)
		c.rows = append(c.rows, fields)
		c.RowIDs = append(c.RowIDs, id)
		c.CellAlignments = append(c.CellAlignments, align)
	}
	return a.receiver, nil
}
