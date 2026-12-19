package ui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rivo/tview"
)

type ConfirmRequest struct {
	ContextID string
	Action    string
	Targets   []resource.Row
	Need      string
}

func ConfirmMessage(req ConfirmRequest) string {
	msg := fmt.Sprintf("ctx: %s\naction: %s\ncount: %d\n", req.ContextID, req.Action, len(req.Targets))
	for _, t := range req.Targets {
		msg += t.Key + "\n"
	}
	if req.Need != "" {
		msg += "\ntype " + req.Need + " to confirm"
	} else {
		msg += "\npress y to confirm, n to cancel"
	}
	return msg
}

func ConfirmAccepted(need, val string) bool {
	val = strings.TrimSpace(val)
	if need != "" {
		return val == need
	}
	return val == "y" || val == "Y"
}

func ConfirmDialog(req ConfirmRequest, onDone func(ok bool, mismatch bool)) (tview.Primitive, *tview.InputField) {
	input := tview.NewInputField().SetLabel("> ")
	tv := tview.NewTextView().SetText(ConfirmMessage(req))
	form := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(tv, 0, 1, false).AddItem(input, 1, 0, true)
	form.SetBorder(true).SetTitle(" confirm ")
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

func PromptDialog(title, label string, onDone func(ok bool, value string)) (tview.Primitive, *tview.InputField) {
	input := tview.NewInputField().SetLabel(label)
	input.SetDoneFunc(func(key tcell.Key) {
		if key != tcell.KeyEnter {
			onDone(false, "")
			return
		}
		onDone(true, strings.TrimSpace(input.GetText()))
	})
	box := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(input, 1, 0, true)
	box.SetBorder(true).SetTitle(" " + title + " ")
	return box, input
}
