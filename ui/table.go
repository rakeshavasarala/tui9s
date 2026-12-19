package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rakeshavasarala/tui9s/config"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rivo/tview"
)

type CellStyle func(text string) tcell.Color

type Table struct {
	*tview.Table
	rows     []resource.Row
	cols     []resource.Column
	selected map[string]bool
	style    CellStyle
}

func NewTable(skin config.Skin) *Table {
	t := tview.NewTable()
	t.SetSelectable(true, false)
	t.SetFixed(1, 0)
	t.SetBorders(false)
	t.SetSelectedStyle(tcell.StyleDefault.Foreground(Color(skin.SelectedFg)).Background(Color(skin.SelectedBg)))
	t.SetBackgroundColor(Color(skin.Bg))
	return &Table{Table: t, selected: map[string]bool{}}
}

func (t *Table) SetCellStyle(style CellStyle) { t.style = style }

func (t *Table) SetData(cols []resource.Column, rows []resource.Row, selectedKey string) {
	t.cols = cols
	t.rows = rows
	t.Clear()
	for i, c := range cols {
		cell := tview.NewTableCell(c.Name).
			SetTextColor(tcell.ColorYellow).
			SetSelectable(false).
			SetExpansion(1)
		t.SetCell(0, i, cell)
	}
	selRow := 1
	for r, row := range rows {
		mark := " "
		if t.selected[row.Key] {
			mark = "*"
		}
		for c := range cols {
			text := ""
			if c < len(row.Cells) {
				text = row.Cells[c]
			}
			if c == 0 {
				text = mark + text
			}
			cell := tview.NewTableCell(text).SetExpansion(1).SetTextColor(tcell.ColorWhite)
			if t.style != nil {
				if color := t.style(text); color != tcell.ColorDefault {
					cell.SetTextColor(color)
				}
			}
			t.SetCell(r+1, c, cell)
		}
		if row.Key == selectedKey {
			selRow = r + 1
		}
	}
	if len(rows) > 0 {
		t.Select(selRow, 0)
	}
}

func (t *Table) SelectedRow() (resource.Row, bool) {
	r, _ := t.GetSelection()
	if r <= 0 || r > len(t.rows) {
		return resource.Row{}, false
	}
	return t.rows[r-1], true
}

func (t *Table) SelectedKey() string {
	row, ok := t.SelectedRow()
	if !ok {
		return ""
	}
	return row.Key
}

func (t *Table) ToggleMark() {
	row, ok := t.SelectedRow()
	if !ok {
		return
	}
	if t.selected[row.Key] {
		delete(t.selected, row.Key)
	} else {
		t.selected[row.Key] = true
	}
}

func (t *Table) Marked() []resource.Row {
	var out []resource.Row
	for _, row := range t.rows {
		if t.selected[row.Key] {
			out = append(out, row)
		}
	}
	return out
}

func (t *Table) ClearMarks() { t.selected = map[string]bool{} }

func (t *Table) Rows() []resource.Row { return t.rows }
