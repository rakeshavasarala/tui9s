package ui

import "github.com/gdamore/tcell/v2"

func Color(name string) tcell.Color {
	return tcell.GetColor(name)
}
