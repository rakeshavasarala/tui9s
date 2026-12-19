package ui

import (
	"fmt"
	"strings"

	"github.com/rivo/tview"
)

func Centered(p tview.Primitive, w, h int) tview.Primitive {
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(p, h, 0, true).
			AddItem(nil, 0, 1, false), w, 0, true).
		AddItem(nil, 0, 1, false)
}

func DetailView(title, text string) *tview.TextView {
	tv := tview.NewTextView().SetText(text).SetScrollable(true).SetWrap(true)
	tv.SetBorder(true).SetTitle(" " + title + " ")
	return tv
}

func HelpText(actions [][2]string) string {
	var b strings.Builder
	b.WriteString("Global: : command  / filter  Enter drill  Esc back  ? help  Ctrl-R refresh  Ctrl-W wide  Ctrl-Q quit\n\n")
	for _, act := range actions {
		fmt.Fprintf(&b, "  %-8s %s\n", act[0], act[1])
	}
	return b.String()
}

func Hints(actions [][2]string) string {
	hints := ""
	for _, act := range actions {
		hints += fmt.Sprintf("<%s> %s  ", act[0], act[1])
	}
	return "[yellow]" + hints + "[-]"
}

func Footer(crumbs, title, scope, count, filter, refresh, flash string) string {
	return fmt.Sprintf("%s   %s(%s)[%s]%s   ↻ %s%s", crumbs, title, scope, count, filter, refresh, flash)
}

func CommandBar() *tview.InputField {
	return tview.NewInputField().SetLabel(":").SetFieldWidth(0)
}

func FilterPrompt() *tview.InputField {
	return tview.NewInputField().SetLabel("/").SetFieldWidth(0)
}
