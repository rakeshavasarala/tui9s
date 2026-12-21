package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rakeshavasarala/tui9s/config"
	"github.com/rakeshavasarala/tui9s/plugin"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rakeshavasarala/tui9s/ui"
)

// PluginHost is optional. Products that omit it still load user plugins.
type PluginHost interface {
	PluginDefaults() []byte
	PluginEnv() (map[string]string, error)
	ReservedChords() []string
	AuditPlugin(e plugin.PluginAuditEntry)
}

// AppVarHost is an optional companion that supplies product-wide variables.
type AppVarHost interface {
	AppVarNames() []string
	AppVars() map[string]string
}

type pendingPlugin struct {
	plugin plugin.Plugin
	runs   []plugin.ExpandedRun
	rows   []resource.Row
	view   plugin.View
}

func (a *App) pluginHost() PluginHost {
	if h, ok := a.host.(PluginHost); ok {
		return h
	}
	return nil
}

func (a *App) loadPlugins() {
	plugin.CleanupWorkDirs()
	opts := plugin.LoadOptions{
		ConfigDir: config.NewPaths(a.name).ConfigDir(),
		Views:     plugin.ViewsFromRegistry(a.productViews()),
	}
	if h := a.pluginHost(); h != nil {
		opts.Defaults = h.PluginDefaults()
		opts.Reserved = h.ReservedChords()
	}
	if h, ok := a.host.(AppVarHost); ok {
		opts.AppVars = h.AppVarNames()
	}
	a.catalog = plugin.Load(opts)
	if a.runs == nil {
		a.runs = plugin.NewManager()
		a.runs.SetOnChange(func() {
			go a.tv.QueueUpdateDraw(func() {
				if a.current().View == "runs" {
					a.Reload(true)
				}
				if a.mode == "output" {
					a.refreshOutput()
				}
			})
		})
	}
}

func (a *App) productViews() map[string]resource.Resource {
	if a.host == nil {
		return nil
	}
	return a.host.Views()
}

func (a *App) coreViews() map[string]resource.Resource {
	return map[string]resource.Resource{
		"plugins": &pluginsView{app: a},
		"runs":    &runsView{app: a},
	}
}

func (a *App) pluginView(name string) plugin.View {
	for _, v := range plugin.ViewsFromRegistry(a.productViews()) {
		if v.Name == name {
			return v
		}
		for _, al := range v.Aliases {
			if al == name {
				return v
			}
		}
	}
	return plugin.View{Name: name}
}

func (a *App) matchPlugin(chord string) (plugin.Plugin, bool) {
	view := a.current().View
	var row resource.Row
	hasRow := false
	if a.table != nil {
		row, hasRow = a.table.SelectedRow()
	}
	marked := []resource.Row{}
	if a.table != nil {
		marked = a.table.Marked()
	}
	pv := a.pluginView(view)
	for _, p := range a.catalog.Plugins {
		if p.ShortCut != chord {
			continue
		}
		if !scopeHas(p.Scopes, pv.Name) {
			continue
		}
		if a.readOnly && !p.ReadOnly {
			continue
		}
		if len(marked) == 0 && hasRow && !plugin.MatchWhen(p, pv, row) {
			continue
		}
		if len(marked) == 0 && !hasRow && len(p.When) > 0 {
			continue
		}
		return p, true
	}
	return plugin.Plugin{}, false
}

func scopeHas(scopes []string, view string) bool {
	for _, s := range scopes {
		if s == view {
			return true
		}
	}
	return false
}

func (a *App) tryPlugin(ev *tcell.EventKey) bool {
	chord, ok := plugin.ChordFromEvent(ev)
	if !ok {
		return false
	}
	p, ok := a.matchPlugin(chord)
	if !ok {
		return false
	}
	a.startPlugin(p)
	return true
}

func (a *App) startPlugin(p plugin.Plugin) {
	label := plugin.FormatChord(p.ShortCut) + " " + p.Name
	rows := a.table.Marked()
	if len(rows) == 0 {
		row, ok := a.table.SelectedRow()
		if !ok {
			a.Flashf("%s: no row selected", label)
			return
		}
		rows = []resource.Row{row}
	}
	pv := a.pluginView(a.current().View)
	if n := plugin.KindMismatch(p, pv, rows); n > 0 {
		kind := "rows"
		switch p.When["kind"] {
		case "file":
			kind = "folders"
		case "folder":
			kind = "files"
		}
		a.Flashf("%s: %d of %d marked rows are %s; unmark them first", label, n, len(rows), kind)
		return
	}

	var productEnv map[string]string
	if h := a.pluginHost(); h != nil {
		env, err := h.PluginEnv()
		if err != nil {
			a.Flashf("%s: %v", label, err)
			return
		}
		productEnv = env
	}
	appVars := map[string]string{}
	if h, ok := a.host.(AppVarHost); ok {
		appVars = h.AppVars()
	}
	workdir := ""
	if p.WorkDir {
		dir, err := plugin.PrepareWorkDir()
		if err != nil {
			a.Flashf("%s: %v", label, err)
			return
		}
		workdir = dir
	}
	in := plugin.ExpandInput{
		Plugin:    p,
		View:      pv.Name,
		Scope:     a.current().Scope,
		Rows:      rows,
		Tool:      a.name,
		Context:   a.host.ContextID(),
		AppVars:   appVars,
		Provider:  pv.Provider,
		PluginEnv: productEnv,
		WorkDir:   workdir,
	}
	expanded, err := plugin.ExpandRuns(in)
	if err != nil {
		a.cleanupWorkDir(workdir)
		a.Flashf("%v", err)
		return
	}
	runner := plugin.Runner{Suspend: func(fn func()) { a.tv.Suspend(fn) }}
	if err := runner.CheckCommands(p); err != nil {
		a.cleanupWorkDir(workdir)
		a.Flashf("%s", err.Error())
		return
	}
	pending := pendingPlugin{plugin: p, runs: expanded, rows: rows, view: pv}
	if p.NeedsConfirm() {
		a.confirmPlugin(pending, workdir)
		return
	}
	a.executePlugin(pending, workdir)
}

func (a *App) confirmPlugin(pending pendingPlugin, workdir string) {
	p := pending.plugin
	lines := plugin.CapConfirmLines(plugin.ConfirmLines(pending.runs))
	need := ""
	if !p.ReadOnly && len(pending.rows) > 1 {
		need = strconv.Itoa(len(pending.rows))
	}
	req := ui.PluginConfirmRequest{
		Name: p.Name, Context: a.host.ContextID(), Runs: len(pending.runs), Steps: len(p.StepList()), Lines: lines, Need: need,
	}
	a.pendingPlug = pending
	a.pendingWork = workdir
	form, input := ui.PluginConfirmDialog(req, func(ok bool, mismatch bool) {
		a.CloseModal()
		if mismatch {
			a.cleanupWorkDir(workdir)
			a.Flashf("confirmation did not match")
			return
		}
		if !ok {
			a.cleanupWorkDir(workdir)
			return
		}
		a.executePlugin(pending, workdir)
	})
	a.mode = "confirm"
	a.pages.AddPage("confirm", ui.Centered(form, 80, 22), true, true)
	a.tv.SetFocus(input)
}

func (a *App) executePlugin(pending pendingPlugin, workdir string) {
	p := pending.plugin
	if p.Background {
		a.runBackground(pending, workdir)
		return
	}
	a.runForeground(pending, workdir)
}

func (a *App) runForeground(pending pendingPlugin, workdir string) {
	p := pending.plugin
	runner := plugin.Runner{Suspend: func(fn func()) { a.tv.Suspend(fn) }}
	go func() {
		var last plugin.Result
		for i, run := range pending.runs {
			ctx := context.Background()
			last = runner.Execute(ctx, run, workdir, nil)
			a.auditPlugin(p, pending, run, last)
			if last.Err != nil || last.Code != 0 {
				break
			}
			_ = i
		}
		a.cleanupWorkDir(workdir)
		a.tv.QueueUpdateDraw(func() {
			a.Flashf("%s %s: exit %s", plugin.FormatChord(p.ShortCut), p.Name, last.Exit)
			if !p.ReadOnly {
				a.Reload(true)
			}
		})
	}()
}

func (a *App) runBackground(pending pendingPlugin, workdir string) {
	p := pending.plugin
	live := &plugin.LiveRun{Name: p.Name, Plugin: p, Started: time.Now(), Rows: len(pending.rows), Status: "queued"}
	a.runs.Enqueue(live, func(run *plugin.LiveRun) {
		ctx, cancel := context.WithTimeout(context.Background(), p.Timeout)
		run.Cancel = cancel
		defer cancel()
		runner := plugin.Runner{}
		var last plugin.Result
		for _, exp := range pending.runs {
			last = runner.Execute(ctx, exp, workdir, run.Output)
			a.auditPlugin(p, pending, exp, last)
			if last.Err != nil || last.Code != 0 {
				break
			}
		}
		run.Duration = time.Since(run.Started)
		run.Exit = last.Exit
		switch last.Exit {
		case "0":
			run.Status = "ok"
		case "cancelled":
			run.Status = "cancelled"
		case "timeout":
			run.Status = "timed out"
		default:
			run.Status = "failed"
		}
		a.cleanupWorkDir(workdir)
		a.tv.QueueUpdateDraw(func() {
			a.Flashf("%s %s: exit %s", plugin.FormatChord(p.ShortCut), p.Name, last.Exit)
			if !p.ReadOnly {
				a.Reload(true)
			}
			if a.mode == "output" && a.outputID == run.ID {
				a.refreshOutput()
			}
		})
	})
	a.Flashf("%s %s started", plugin.FormatChord(p.ShortCut), p.Name)
	a.openOutput(live.ID)
}

func (a *App) auditPlugin(p plugin.Plugin, pending pendingPlugin, run plugin.ExpandedRun, res plugin.Result) {
	h := a.pluginHost()
	if h == nil {
		return
	}
	h.AuditPlugin(plugin.AuditEntry{
		Time: time.Now().UTC(), Tool: a.name, Context: a.host.ContextID(), Plugin: p.Name,
		View: pending.view.Name, ReadOnly: p.ReadOnly, Rows: run.Rows, Cmd: plugin.QuoteSteps(run.Steps),
		Exit: res.Exit, Duration: res.Duration,
	})
}

func (a *App) cleanupWorkDir(dir string) {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

func (a *App) pluginHints() [][2]string {
	view := a.pluginView(a.current().View).Name
	var pairs [][2]string
	for _, p := range a.catalog.Plugins {
		if !scopeHas(p.Scopes, view) {
			continue
		}
		if a.readOnly && !p.ReadOnly {
			continue
		}
		name := p.Description
		if p.ReadOnly {
			name += " (ro)"
		}
		pairs = append(pairs, [2]string{plugin.FormatChord(p.ShortCut), name})
	}
	return pairs
}

func (a *App) openOutput(id int) {
	a.outputID = id
	a.outputFollow = true
	a.outputQuery = ""
	a.mode = "output"
	a.refreshOutput()
}

func (a *App) refreshOutput() {
	run := a.runs.Get(a.outputID)
	text := ""
	title := "output"
	if run != nil {
		text = run.Output.String()
		title = fmt.Sprintf("%s %s", run.Name, run.Status)
		if a.outputQuery != "" {
			text = filterOutput(text, a.outputQuery)
		}
	}
	tv := ui.OutputView(title, text)
	if a.outputFollow {
		tv.ScrollToEnd()
	}
	a.pages.RemovePage("output")
	a.pages.AddPage("output", tv, true, true)
	a.tv.SetFocus(tv)
}

func filterOutput(text, q string) string {
	var keep []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, q) {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n")
}

func (a *App) handleOutputKey(ev *tcell.EventKey) *tcell.EventKey {
	if a.mode == "output-search" {
		return ev
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		a.closeOutput()
		return nil
	case tcell.KeyCtrlC:
		if run := a.runs.Get(a.outputID); run != nil && run.Cancel != nil && (run.Status == "running" || run.Status == "queued") {
			run.Cancel()
		}
		return nil
	}
	switch ev.Rune() {
	case 'q':
		a.closeOutput()
		return nil
	case 'f':
		a.outputFollow = !a.outputFollow
		a.refreshOutput()
		return nil
	case '/':
		a.openOutputSearch()
		return nil
	}
	return ev
}

func (a *App) closeOutput() {
	a.pages.RemovePage("output")
	a.mode = "table"
	a.tv.SetFocus(a.table)
	a.Reload(false)
}

func (a *App) openOutputSearch() {
	a.mode = "output-search"
	a.filter.SetText(a.outputQuery)
	a.filter.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			a.outputQuery = a.filter.GetText()
			a.pages.RemovePage("filter")
			a.mode = "output"
			a.refreshOutput()
			return
		}
		if key == tcell.KeyEscape {
			a.pages.RemovePage("filter")
			a.mode = "output"
			a.refreshOutput()
		}
	})
	flex := ui.Centered(a.filter, 40, 3)
	a.pages.AddPage("filter", flex, true, true)
	a.tv.SetFocus(a.filter)
}

func (a *App) handleCoreEnter() bool {
	if a.current().View != "runs" {
		return false
	}
	row, ok := a.table.SelectedRow()
	if !ok {
		return true
	}
	id, _ := strconv.Atoi(row.Key)
	a.openOutput(id)
	return true
}
