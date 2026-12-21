package app

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rakeshavasarala/tui9s/testkit"
	"github.com/rivo/tview"
	"github.com/stretchr/testify/require"
)

type hookHost struct {
	BaseHost
	mu        sync.Mutex
	status    string
	blocked   bool
	remaining time.Duration
	filter    string
	handled   bool
}

func (h *hookHost) StatusLine() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.status
}

func (h *hookHost) setStatus(s string) {
	h.mu.Lock()
	h.status = s
	h.mu.Unlock()
}

func (h *hookHost) RefreshBlocked() (bool, time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.blocked, h.remaining
}

func (h *hookHost) HandleFilter(a *App, filter string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.filter = filter
	return h.handled
}

func (h *hookHost) gotFilter() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.filter
}

type countingList struct {
	fakeRes
	lists *atomic.Int32
}

func (c countingList) List(ctx context.Context, s resource.Scope, cursor string) (resource.Page, error) {
	c.lists.Add(1)
	return c.fakeRes.List(ctx, s, cursor)
}

func hookResource() fakeRes {
	return fakeRes{
		name: "repos",
		cols: []resource.Column{{Name: "KEY"}},
		rows: []resource.Row{{Key: "web", Cells: []string{"web"}}, {Key: "api", Cells: []string{"api"}}},
	}
}

func snapshot(a *App, screen tcell.SimulationScreen) (mode, filter, dump string, rows int) {
	a.Application().QueueUpdate(func() {
		mode = a.Mode()
		filter = a.Current().Filter
		rows = len(a.Rows())
		dump = testkit.Dump(screen)
	})
	return
}

func waitDump(t *testing.T, a *App, screen tcell.SimulationScreen, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var dump string
	for time.Now().Before(deadline) {
		_, _, dump, _ = snapshot(a, screen)
		if strings.Contains(dump, want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q\n%s", want, dump)
}

func TestStatusLineShownAndHidden(t *testing.T) {
	res := hookResource()
	host := &hookHost{BaseHost: BaseHost{Registry: map[string]resource.Resource{"repos": res}, IsReady: true}, status: "pipeline failed"}
	a, screen := startPluginApp(t, host, "repos")
	waitDump(t, a, screen, "pipeline failed")

	a.Queue(func() {
		host.setStatus("")
		a.RenderChrome()
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, _, dump, _ := snapshot(a, screen)
		if !strings.Contains(dump, "pipeline failed") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("status line still visible")
}

func TestRefreshBlockedSkipsDropAll(t *testing.T) {
	var lists atomic.Int32
	res := countingList{fakeRes: hookResource(), lists: &lists}
	host := &hookHost{
		BaseHost:  BaseHost{Registry: map[string]resource.Resource{"repos": res}, IsReady: true},
		blocked:   true,
		remaining: 42 * time.Second,
	}
	a, screen := startPluginApp(t, host, "repos")
	before := lists.Load()
	screen.InjectKey(tcell.KeyCtrlR, 0, tcell.ModCtrl)
	waitDump(t, a, screen, "retry in 42s")
	require.Equal(t, before, lists.Load())
	mode, _, _, _ := snapshot(a, screen)
	require.True(t, mode == "" || mode == "table")
}

func TestFilterHostTakesOverSlash(t *testing.T) {
	res := hookResource()
	host := &hookHost{
		BaseHost: BaseHost{Registry: map[string]resource.Resource{"repos": res}, IsReady: true},
		handled:  true,
	}
	a, screen := startPluginApp(t, host, "repos")
	screen.InjectKey(tcell.KeyRune, '/', tcell.ModNone)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mode, _, _, _ := snapshot(a, screen)
		if mode == "filter" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mode, _, _, _ := snapshot(a, screen)
	require.Equal(t, "filter", mode)
	for _, r := range "-s failed" {
		screen.InjectKey(tcell.KeyRune, r, tcell.ModNone)
	}
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if host.gotFilter() == "-s failed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.Equal(t, "-s failed", host.gotFilter())
	_, filter, _, rows := snapshot(a, screen)
	require.Equal(t, "", filter)
	require.Equal(t, 2, rows)
}

func TestShowPageAndEscape(t *testing.T) {
	res := hookResource()
	host := &hookHost{BaseHost: BaseHost{Registry: map[string]resource.Resource{"repos": res}, IsReady: true}}
	a, screen := startPluginApp(t, host, "repos")
	page := tview.NewTextView().SetText("job log page")
	a.Queue(func() { a.ShowPage("log", page) })
	waitDump(t, a, screen, "job log page")
	mode, _, _, _ := snapshot(a, screen)
	require.Equal(t, "page", mode)
	screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mode, _, _, _ = snapshot(a, screen)
		if mode == "table" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("page did not close, mode=%s", mode)
}
