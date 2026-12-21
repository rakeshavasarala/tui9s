package ui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type PluginConfirmRequest struct {
	Name    string
	Context string
	Runs    int
	Steps   int
	Lines   []string
	Need    string
}

func PluginConfirmMessage(req PluginConfirmRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "plugin: %s\nctx: %s\n%d runs × %d steps\n\n", req.Name, req.Context, req.Runs, req.Steps)
	for _, line := range req.Lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if req.Need != "" {
		b.WriteString("\ntype " + req.Need + " to confirm")
	} else {
		b.WriteString("\npress y to confirm, n to cancel")
	}
	return b.String()
}

func PluginConfirmDialog(req PluginConfirmRequest, onDone func(ok bool, mismatch bool)) (tview.Primitive, *tview.InputField) {
	input := tview.NewInputField().SetLabel("> ")
	tv := tview.NewTextView().SetText(PluginConfirmMessage(req)).SetScrollable(true)
	form := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(tv, 0, 1, false).AddItem(input, 1, 0, true)
	form.SetBorder(true).SetTitle(" confirm plugin ")
	input.SetDoneFunc(func(key tcell.Key) {
		if key != tcell.KeyEnter {
			onDone(false, false)
			return
		}
		val := strings.TrimSpace(input.GetText())
		if req.Need != "" && val != req.Need {
			onDone(false, true)
			return
		}
		if req.Need == "" && val != "y" && val != "Y" {
			onDone(false, false)
			return
		}
		onDone(true, false)
	})
	return form, input
}

func OutputView(title, text string) *tview.TextView {
	tv := tview.NewTextView().SetText(text).SetScrollable(true).SetWrap(false).SetDynamicColors(false)
	tv.SetBorder(true).SetTitle(" " + title + " ")
	return tv
}
