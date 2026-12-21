package app

import (
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// StatusHost is optional. Products that omit it keep the table flush with the footer.
type StatusHost interface {
	StatusLine() string
}

// RefreshHost is optional. When RefreshBlocked is true, Ctrl-R shows the remaining wait
// and does not drop the cache or reload.
type RefreshHost interface {
	RefreshBlocked() (blocked bool, remaining time.Duration)
}

// FilterHost is optional. HandleFilter runs when the user submits /. A true return
// skips the client-side substring filter so the product can apply a server-side filter.
type FilterHost interface {
	HandleFilter(a *App, filter string) bool
}

func (a *App) statusHost() StatusHost {
	if h, ok := a.host.(StatusHost); ok {
		return h
	}
	return nil
}

func (a *App) refreshHost() RefreshHost {
	if h, ok := a.host.(RefreshHost); ok {
		return h
	}
	return nil
}

func (a *App) filterHost() FilterHost {
	if h, ok := a.host.(FilterHost); ok {
		return h
	}
	return nil
}

func (a *App) renderStatus() {
	line := ""
	if h := a.statusHost(); h != nil {
		line = h.StatusLine()
	}
	if a.status == nil {
		return
	}
	a.status.SetText(line)
	if a.body == nil {
		return
	}
	if line == "" {
		a.body.ResizeItem(a.status, 0, 0)
		return
	}
	a.body.ResizeItem(a.status, 1, 0)
}

func (a *App) refreshBlocked() bool {
	h := a.refreshHost()
	if h == nil {
		return false
	}
	blocked, remaining := h.RefreshBlocked()
	if !blocked {
		return false
	}
	if remaining < 0 {
		remaining = 0
	}
	a.Flashf("retry in %s", remaining.Truncate(time.Second))
	return true
}

func (a *App) handleProductFilter(filter string) bool {
	h := a.filterHost()
	if h == nil {
		return false
	}
	return h.HandleFilter(a, filter)
}

// ShowPage draws a full-screen product page. HandleKey receives keys while it is showing.
func (a *App) ShowPage(name string, page tview.Primitive) {
	if name == "" || page == nil {
		return
	}
	if a.pageName != "" && a.pageName != name {
		a.pages.RemovePage(a.pageName)
	}
	a.pageName = name
	a.mode = "page"
	a.pages.RemovePage(name)
	a.pages.AddPage(name, page, true, true)
	a.tv.SetFocus(page)
}

// HidePage removes the named product page, or the current one when name is empty.
func (a *App) HidePage(name string) {
	if name == "" {
		name = a.pageName
	}
	if name != "" {
		a.pages.RemovePage(name)
	}
	if name == a.pageName || a.pageName == "" {
		a.pageName = ""
		a.mode = "table"
		a.tv.SetFocus(a.table)
		a.Reload(false)
	}
}

func (a *App) handlePageKey(ev *tcell.EventKey) *tcell.EventKey {
	if a.host != nil && a.host.HandleKey(a, ev) {
		return nil
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		a.HidePage(a.pageName)
		return nil
	case tcell.KeyCtrlQ:
		a.tv.Stop()
		return nil
	}
	if ev.Rune() == 'q' {
		a.HidePage(a.pageName)
		return nil
	}
	return ev
}
