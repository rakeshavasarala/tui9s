package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/stretchr/testify/require"
)

type fakeRes struct {
	name    string
	aliases []string
	cols    []resource.Column
	rows    []resource.Row
	vars    map[string]string
	names   []string
}

func (f fakeRes) Meta() resource.Meta {
	return resource.Meta{Name: f.name, Aliases: f.aliases, Title: f.name, Refresh: resource.RefreshOnDemand}
}
func (f fakeRes) Columns(wide bool) []resource.Column { return f.cols }
func (f fakeRes) List(ctx context.Context, s resource.Scope, cursor string) (resource.Page, error) {
	return resource.Page{Rows: f.rows, Total: len(f.rows)}, nil
}
func (f fakeRes) Describe(ctx context.Context, r resource.Row) (resource.Detail, error) {
	return resource.Detail{Title: r.Key, Lines: r.Cells}, nil
}
func (f fakeRes) Raw(ctx context.Context, r resource.Row) ([]byte, error) { return []byte(r.Key), nil }
func (f fakeRes) Actions(r resource.Row, caps resource.Capabilities) []resource.Action {
	return []resource.Action{{Binding: "x", Name: "xray"}}
}
func (f fakeRes) Child(r resource.Row) (string, resource.Scope, bool) {
	return "", resource.Scope{}, false
}
func (f fakeRes) VarNames() []string { return f.names }
func (f fakeRes) Vars(s resource.Scope, r *resource.Row) map[string]string {
	out := map[string]string{}
	for k, v := range f.vars {
		out[k] = v
	}
	if r != nil {
		out["NAME"] = r.Key
	}
	return out
}

func startPluginApp(t *testing.T, host Host, view string) (*App, tcell.SimulationScreen) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a, err := New(Options{Name: "tui9s", Host: host, DefaultView: view, ReadOnly: false})
	require.NoError(t, err)
	screen := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, screen.Init())
	screen.SetSize(120, 30)
	a.Application().SetScreen(screen)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = a.Run()
	}()
	t.Cleanup(func() {
		a.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		screen.Fini()
	})
	waitRows(t, a)
	return a, screen
}

func waitRows(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		a.Application().QueueUpdate(func() { n = len(a.Rows()) })
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for rows")
}

func TestPluginDefaultsWithoutHost(t *testing.T) {
	res := fakeRes{name: "repos", cols: []resource.Column{{Name: "KEY"}}, rows: []resource.Row{{Key: "r1", Cells: []string{"r1"}}}}
	host := &BaseHost{Registry: map[string]resource.Resource{"repos": res}, IsReady: true, Context: "lab"}
	a, _ := startPluginApp(t, host, "repos")
	require.Empty(t, a.catalog.Plugins)
	a.RunCommand("plugins")
	require.Equal(t, "plugins", a.Current().View)
}

func TestAltXDoesNotTriggerX(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := filepath.Join(dir, "tui9s")
	require.NoError(t, os.MkdirAll(cfg, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cfg, "plugins.yaml"), []byte(`
plugins:
  echo-name:
    shortCut: Alt-x
    description: echo name
    scopes: [repos]
    command: echo
    args: ["$NAME"]
    background: true
    readOnly: true
`), 0o644))
	res := fakeRes{
		name: "repos", cols: []resource.Column{{Name: "KEY"}},
		rows:  []resource.Row{{Key: "web-app", Cells: []string{"web-app"}}},
		names: []string{"NAME"},
	}
	host := &BaseHost{Registry: map[string]resource.Resource{"repos": res}, IsReady: true, Context: "lab"}
	a, err := New(Options{Name: "tui9s", Host: host, DefaultView: "repos"})
	require.NoError(t, err)
	require.Len(t, a.catalog.Plugins, 1)
	screen := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, screen.Init())
	screen.SetSize(120, 30)
	a.Application().SetScreen(screen)
	done := make(chan struct{})
	go func() { defer close(done); _ = a.Run() }()
	t.Cleanup(func() {
		a.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		screen.Fini()
	})
	waitRows(t, a)
	screen.InjectKey(tcell.KeyRune, 'x', tcell.ModAlt)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if a.runs != nil && len(a.runs.Snapshot()) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.NotEmpty(t, a.runs.Snapshot())
	require.Equal(t, "echo-name", a.runs.Snapshot()[0].Name)
}

func TestWhenMismatchFallsThrough(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := filepath.Join(dir, "tui9s")
	require.NoError(t, os.MkdirAll(cfg, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cfg, "plugins.yaml"), []byte(`
plugins:
  files-only:
    shortCut: Alt-i
    description: files
    scopes: [tree]
    when: {kind: file}
    command: echo
    readOnly: true
    background: true
`), 0o644))
	res := fakeRes{
		name: "tree", aliases: []string{"ls"},
		cols: []resource.Column{{Name: "NAME"}, {Name: "KIND"}},
		rows: []resource.Row{{Key: "folder", Cells: []string{"folder", "folder"}}},
	}
	host := &BaseHost{Registry: map[string]resource.Resource{"tree": res, "ls": res}, IsReady: true}
	a, err := New(Options{Name: "tui9s", Host: host, DefaultView: "tree"})
	require.NoError(t, err)
	p, ok := a.matchPlugin("alt-i")
	require.False(t, ok, p.Name)
}

func TestReadOnlyHidesWritePlugin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := filepath.Join(dir, "tui9s")
	require.NoError(t, os.MkdirAll(cfg, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cfg, "plugins.yaml"), []byte(`
plugins:
  write:
    shortCut: Alt-w
    description: write
    scopes: [repos]
    command: echo
`), 0o644))
	res := fakeRes{name: "repos", cols: []resource.Column{{Name: "KEY"}}, rows: []resource.Row{{Key: "r", Cells: []string{"r"}}}}
	host := &BaseHost{Registry: map[string]resource.Resource{"repos": res}, IsReady: true}
	a, err := New(Options{Name: "tui9s", Host: host, DefaultView: "repos", ReadOnly: true})
	require.NoError(t, err)
	_, ok := a.matchPlugin("alt-w")
	require.False(t, ok)
}
