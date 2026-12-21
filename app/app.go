package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rakeshavasarala/tui9s/config"
	"github.com/rakeshavasarala/tui9s/dao"
	"github.com/rakeshavasarala/tui9s/plugin"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rakeshavasarala/tui9s/safety"
	"github.com/rakeshavasarala/tui9s/ui"
	"github.com/rivo/tview"
	"github.com/sahilm/fuzzy"
)

type Frame struct {
	View     string
	Scope    resource.Scope
	Title    string
	Filter   string
	SortCol  int
	SortDesc bool
	Cursor   string
}

type Host interface {
	Header() ui.HeaderInfo
	Views() map[string]resource.Resource
	Caps() resource.Capabilities
	Aliases() map[string]string
	Favourites() map[string]string
	Ready() bool
	Hint() string
	UserMessage(err error) string
	ContextID() string
	FillScope(resource.Scope) resource.Scope
	InheritScope(parent, child resource.Scope) resource.Scope
	TitleScope(resource.Scope) string
	Crumbs(stack []Frame) string
	ConfirmNeed(view string, scope resource.Scope, act resource.Action, targets int) string
	Columns(view string, page resource.Page, wide bool, res resource.Resource) []resource.Column
	Completions() []string
	HandleCommand(a *App, cmd string, fields []string, raw string) bool
	HandleKey(a *App, ev *tcell.EventKey) bool
	HandleBinding(a *App, binding string, row resource.Row) bool
	HandleDrill(a *App, frame Frame, row resource.Row) bool
	HandleFavourite(a *App, n string) bool
	Offline(a *App, view string) bool
	CellStyle(text string) tcell.Color
}

type Options struct {
	Name        string
	Skin        config.Skin
	Hotkeys     map[string]string
	ReadOnly    bool
	Refresh     time.Duration
	Headless    bool
	Crumbsless  bool
	DefaultView string
	StartScope  resource.Scope
	LogFile     string
	Host        Host
}

type pendingAction struct {
	action resource.Action
	row    resource.Row
	rows   []resource.Row
	need   string
}

type App struct {
	tv     *tview.Application
	pages  *tview.Pages
	layout *tview.Flex
	body   *tview.Flex
	header *tview.TextView
	hints  *tview.TextView
	table  *ui.Table
	footer *tview.TextView
	cmd    *tview.InputField
	filter *tview.InputField
	status *tview.TextView
	skin   config.Skin

	opts     Options
	host     Host
	dao      *dao.DAO
	logger   interface{ Close() error }
	logFile  string
	name     string
	hotkeys  map[string]string
	readOnly bool

	stack      []Frame
	rows       []resource.Row
	allRows    []resource.Row
	page       resource.Page
	wide       bool
	flash      string
	flashUntil time.Time
	cancel     context.CancelFunc
	mode       string
	pending    pendingAction

	catalog      plugin.Catalog
	runs         *plugin.Manager
	pendingPlug  pendingPlugin
	pendingWork  string
	outputID     int
	outputFollow bool
	outputQuery  string
	pageName     string
}

func New(opts Options) (*App, error) {
	if opts.Name == "" {
		opts.Name = "tui9s"
	}
	if opts.Refresh <= 0 {
		opts.Refresh = 30 * time.Second
	}
	if opts.DefaultView == "" {
		opts.DefaultView = "repos"
	}
	if opts.Host == nil {
		return nil, fmt.Errorf("app host is required")
	}
	if opts.LogFile == "" {
		opts.LogFile = filepath.Join(os.TempDir(), opts.Name+".log")
	}
	logger, closer, err := config.SetupLogger(opts.LogFile, "info")
	if err != nil {
		return nil, err
	}
	_ = logger
	a := &App{
		tv:       tview.NewApplication(),
		pages:    tview.NewPages(),
		opts:     opts,
		host:     opts.Host,
		dao:      dao.New(),
		skin:     opts.Skin,
		logger:   closer,
		logFile:  opts.LogFile,
		name:     opts.Name,
		hotkeys:  opts.Hotkeys,
		readOnly: opts.ReadOnly,
	}
	if a.hotkeys == nil {
		a.hotkeys = map[string]string{}
	}
	if a.skin.Fg == "" {
		a.skin = config.DefaultSkin()
	}
	a.buildUI()
	a.loadPlugins()
	return a, nil
}

func (a *App) Application() *tview.Application { return a.tv }
func (a *App) DAO() *dao.DAO                   { return a.dao }
func (a *App) Table() *ui.Table                { return a.table }
func (a *App) ReadOnly() bool                  { return a.readOnly }
func (a *App) SetReadOnly(v bool)              { a.readOnly = v }
func (a *App) Mode() string                    { return a.mode }
func (a *App) Current() Frame                  { return a.current() }
func (a *App) SetFlash(msg string)             { a.flash = msg }
func (a *App) Rows() []resource.Row            { return a.rows }

func (a *App) views() map[string]resource.Resource {
	out := map[string]resource.Resource{}
	if a.host != nil {
		for k, v := range a.host.Views() {
			out[k] = v
		}
	}
	for k, v := range a.coreViews() {
		out[k] = v
	}
	return out
}

func (a *App) buildUI() {
	a.header = tview.NewTextView().SetDynamicColors(true)
	a.hints = tview.NewTextView().SetDynamicColors(true)
	a.table = ui.NewTable(a.skin)
	if a.host != nil {
		a.table.SetCellStyle(a.host.CellStyle)
	}
	a.footer = tview.NewTextView().SetDynamicColors(true)
	a.cmd = ui.CommandBar()
	a.filter = ui.FilterPrompt()
	a.status = tview.NewTextView().SetDynamicColors(true)

	a.body = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.header, 1, 0, false).
		AddItem(a.hints, 1, 0, false).
		AddItem(a.table, 0, 1, true).
		AddItem(a.status, 0, 0, false).
		AddItem(a.footer, 1, 0, false)

	a.layout = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.body, 0, 1, true)

	a.pages.AddPage("main", a.layout, true, true)
	a.tv.SetRoot(a.pages, true).EnableMouse(false)
	a.tv.SetInputCapture(a.onKey)

	start := a.opts.DefaultView
	scope := a.opts.StartScope
	if a.host != nil {
		scope = a.host.FillScope(scope)
	}
	a.Push(start, scope, start)
}

func (a *App) Run() error {
	defer func() {
		if rec := recover(); rec != nil {
			if a.logger != nil {
				_ = a.logger.Close()
			}
			fmt.Fprintf(os.Stderr, "%s crashed: %v\n%s\nlog: %s\n", a.name, rec, debug.Stack(), a.logFile)
		}
	}()
	return a.tv.Run()
}

func (a *App) Stop() { a.tv.Stop() }

func (a *App) Queue(fn func()) { a.tv.QueueUpdateDraw(fn) }

func (a *App) current() Frame {
	if len(a.stack) == 0 {
		return Frame{View: a.opts.DefaultView}
	}
	return a.stack[len(a.stack)-1]
}

func (a *App) SetCurrent(f Frame) {
	if len(a.stack) == 0 {
		a.stack = append(a.stack, f)
		return
	}
	a.stack[len(a.stack)-1] = f
}

func (a *App) Push(view string, scope resource.Scope, title string) {
	if a.host != nil {
		scope = a.host.FillScope(scope)
	}
	a.stack = append(a.stack, Frame{View: view, Scope: scope, Title: title, SortCol: 0})
	a.Reload(false)
}

func (a *App) Reset(view string, scope resource.Scope, title string) {
	a.stack = nil
	a.Push(view, scope, title)
}

func (a *App) Pop() {
	if len(a.stack) <= 1 {
		return
	}
	a.stack = a.stack[:len(a.stack)-1]
	a.Reload(false)
}

func (a *App) Reload(force bool) {
	if a.cancel != nil {
		a.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	frame := a.current()
	res, ok := a.views()[frame.View]
	if !ok {
		if a.host != nil && a.host.Offline(a, frame.View) {
			return
		}
		a.Flashf("unknown view %s", frame.View)
		return
	}
	core := frame.View == "plugins" || frame.View == "runs"
	if a.host != nil && !a.host.Ready() && !core {
		if a.host.Offline(a, frame.View) {
			return
		}
		a.flash = a.host.Hint()
		if a.flash == "" {
			a.flash = "no context"
		}
		a.RenderChrome()
		return
	}
	interval := a.opts.Refresh
	if res.Meta().IntervalSec > 0 {
		interval = time.Duration(res.Meta().IntervalSec) * time.Second
	}
	onDemand := res.Meta().Refresh == resource.RefreshOnDemand
	go func() {
		ch := a.dao.Watch(ctx, frame.View, res, frame.Scope, interval, onDemand || force)
		for upd := range ch {
			upd := upd
			a.tv.QueueUpdateDraw(func() {
				a.applyUpdate(res, upd)
			})
			if force {
				return
			}
		}
	}()
}

func (a *App) applyUpdate(res resource.Resource, upd dao.Update) {
	frame := a.current()
	if upd.Err != nil && len(upd.Page.Rows) == 0 {
		msg := upd.Err.Error()
		if a.host != nil {
			msg = a.host.UserMessage(upd.Err)
		}
		a.allRows = []resource.Row{{Key: "error", Cells: []string{msg}, Sort: []any{msg}}}
		a.rows = a.allRows
		a.table.SetData([]resource.Column{{Name: "ERROR", Width: 80}}, a.rows, "")
		a.flash = msg
		a.RenderChrome()
		return
	}
	if upd.Err != nil {
		msg := upd.Err.Error()
		if a.host != nil {
			msg = a.host.UserMessage(upd.Err)
		}
		a.flash = "refresh failed: " + msg
	}
	a.page = upd.Page
	a.allRows = upd.Page.Rows
	a.applyFilterSort()
	cols := a.columns(res, frame)
	keep := frame.Cursor
	a.table.SetData(cols, a.rows, keep)
	a.RenderChrome()
	go a.loadMore(res, frame)
}

func (a *App) columns(res resource.Resource, frame Frame) []resource.Column {
	cols := res.Columns(a.wide)
	if a.host != nil {
		return a.host.Columns(frame.View, a.page, a.wide, res)
	}
	return cols
}

func (a *App) loadMore(res resource.Resource, frame Frame) {
	ch := dao.LoadMore(context.Background(), res, frame.Scope, a.page.Next, len(a.allRows), dao.DefaultPageCap, dao.DefaultPageTimeout)
	for page := range ch {
		page := page
		a.tv.QueueUpdateDraw(func() {
			if a.current().View != frame.View {
				return
			}
			a.allRows = append(a.allRows, page.Rows...)
			a.page.Next = page.Next
			a.page.Total = page.Total
			a.applyFilterSort()
			cols := a.columns(res, frame)
			a.table.SetData(cols, a.rows, a.table.SelectedKey())
			a.RenderChrome()
		})
	}
}

func (a *App) applyFilterSort() {
	frame := a.current()
	rows := a.allRows
	if frame.Filter != "" {
		rows = FilterRows(rows, frame.Filter)
	}
	if frame.SortCol >= 0 {
		SortRows(rows, frame.SortCol, frame.SortDesc)
	}
	a.rows = rows
}

func (a *App) RenderChrome() {
	frame := a.current()
	res := a.views()[frame.View]
	title := frame.View
	if res != nil {
		title = res.Meta().Title
	}
	count := fmt.Sprintf("%d", len(a.rows))
	if a.page.Next != "" {
		count = fmt.Sprintf("%d+", len(a.allRows))
	} else if a.page.Total > 0 {
		count = fmt.Sprintf("%d", a.page.Total)
	}
	scope := "all"
	if a.host != nil {
		if s := a.host.TitleScope(frame.Scope); s != "" {
			scope = s
		}
	}
	filter := ""
	if frame.Filter != "" {
		filter = " /" + frame.Filter
	}

	if !a.opts.Headless && a.host != nil && a.host.Header() != nil {
		a.header.SetText(a.host.Header().HeaderText(a.readOnly))
	} else {
		a.header.SetText("")
	}

	hints := ""
	if res != nil {
		row, _ := a.table.SelectedRow()
		var pairs [][2]string
		for _, act := range res.Actions(row, a.caps()) {
			pairs = append(pairs, [2]string{act.Binding, act.Name})
		}
		pairs = append(pairs, a.pluginHints()...)
		hints = ui.Hints(pairs)
	} else {
		hints = ui.Hints(a.pluginHints())
	}
	a.hints.SetText(hints)

	flash := ""
	if a.flash != "" && time.Now().Before(a.flashUntil) || a.flash != "" && a.flashUntil.IsZero() {
		flash = "  [red]" + a.flash + "[-]"
	}
	crumbs := ""
	if a.host != nil {
		crumbs = a.host.Crumbs(a.stack)
	}
	if a.opts.Crumbsless {
		crumbs = ""
	}
	a.footer.SetText(ui.Footer(crumbs, title, scope, count, filter, a.opts.Refresh.String(), flash))
	a.renderStatus()
}

func (a *App) caps() resource.Capabilities {
	if a.host == nil {
		return resource.Capabilities{ReadOnly: a.readOnly, WritesEnabled: !a.readOnly}
	}
	return a.host.Caps()
}

func (a *App) Flashf(format string, args ...any) {
	a.flash = fmt.Sprintf(format, args...)
	a.flashUntil = time.Now().Add(5 * time.Second)
	a.RenderChrome()
}

func (a *App) onKey(ev *tcell.EventKey) *tcell.EventKey {
	if a.mode == "page" {
		return a.handlePageKey(ev)
	}
	if a.mode == "output" {
		return a.handleOutputKey(ev)
	}
	if a.mode == "cmd" || a.mode == "filter" || a.mode == "prompt" || a.mode == "confirm" || a.mode == "output-search" {
		if ev.Key() == tcell.KeyEscape {
			a.CloseModal()
			return nil
		}
		return ev
	}
	if a.mode == "detail" {
		if ev.Key() == tcell.KeyEscape || ev.Rune() == 'q' {
			a.CloseModal()
			return nil
		}
		return ev
	}

	if a.tryPlugin(ev) {
		return nil
	}

	switch ev.Key() {
	case tcell.KeyEnter:
		if a.handleCoreEnter() {
			return nil
		}
		a.drill()
		return nil
	case tcell.KeyEscape:
		if a.current().Filter != "" {
			f := a.current()
			f.Filter = ""
			a.SetCurrent(f)
			a.applyFilterSort()
			res := a.views()[a.current().View]
			a.table.SetData(a.columns(res, a.current()), a.rows, a.table.SelectedKey())
			a.RenderChrome()
			return nil
		}
		a.Pop()
		return nil
	case tcell.KeyCtrlR:
		if a.refreshBlocked() {
			return nil
		}
		a.dao.DropAll()
		a.Reload(true)
		return nil
	case tcell.KeyCtrlA:
		a.showAliases()
		return nil
	case tcell.KeyCtrlW:
		a.wide = !a.wide
		a.Reload(false)
		return nil
	case tcell.KeyCtrlQ:
		a.tv.Stop()
		return nil
	case tcell.KeyCtrlD:
		a.RunBinding("ctrl-d")
		return nil
	case tcell.KeyCtrlK:
		a.RunBinding("ctrl-k")
		return nil
	case tcell.KeyCtrlF:
		return tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone)
	case tcell.KeyCtrlB:
		return tcell.NewEventKey(tcell.KeyPgUp, 0, tcell.ModNone)
	}

	r := ev.Rune()
	if mapped, ok := a.hotkeys[string(r)]; ok && mapped != "" {
		r = []rune(mapped)[0]
	}
	if r == ':' {
		a.OpenCommand()
		return nil
	}
	if r == '/' {
		a.OpenFilter()
		return nil
	}
	if r == '?' {
		a.ShowHelp()
		return nil
	}
	if r == 'j' {
		return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
	}
	if r == 'k' {
		return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
	}
	if r == 'g' {
		a.table.Select(1, 0)
		return nil
	}
	if r == 'G' {
		a.table.Select(a.table.GetRowCount()-1, 0)
		return nil
	}
	if r >= '0' && r <= '9' {
		a.favourite(string(r))
		return nil
	}
	if r == ' ' {
		a.table.ToggleMark()
		row, _ := a.table.SelectedRow()
		res := a.views()[a.current().View]
		if res != nil {
			a.table.SetData(a.columns(res, a.current()), a.rows, row.Key)
		}
		return nil
	}
	if r >= 'A' && r <= 'Z' {
		a.sortByLetter(byte(r))
		return nil
	}
	if a.host != nil && a.host.HandleKey(a, ev) {
		return nil
	}
	if r != 0 && a.hasBinding(string(r)) {
		a.RunBinding(string(r))
		return nil
	}
	return ev
}

func (a *App) hasBinding(binding string) bool {
	res := a.views()[a.current().View]
	if res == nil {
		return binding == "d" || binding == "y" || binding == "e"
	}
	row, _ := a.table.SelectedRow()
	for _, act := range res.Actions(row, a.caps()) {
		if act.Binding == binding {
			return true
		}
	}
	return binding == "d" || binding == "y" || binding == "e"
}

func (a *App) drill() {
	frame := a.current()
	row, ok := a.table.SelectedRow()
	if !ok {
		return
	}
	frame.Cursor = row.Key
	a.SetCurrent(frame)
	if a.host != nil && a.host.HandleDrill(a, frame, row) {
		return
	}
	res := a.views()[frame.View]
	if res == nil {
		return
	}
	view, scope, ok := res.Child(row)
	if !ok {
		return
	}
	if a.host != nil {
		scope = a.host.InheritScope(frame.Scope, scope)
	}
	a.Push(view, scope, view)
}

func (a *App) OpenCommand() {
	a.mode = "cmd"
	a.cmd.SetText("")
	a.cmd.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			text := strings.TrimSpace(a.cmd.GetText())
			a.CloseModal()
			a.RunCommand(text)
			return
		}
		if key == tcell.KeyEscape {
			a.CloseModal()
		}
	})
	a.cmd.SetAutocompleteFunc(func(current string) []string {
		return a.complete(current)
	})
	flex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(a.cmd, 1, 0, true)
	a.pages.AddPage("cmd", flex, true, true)
	a.tv.SetFocus(a.cmd)
}

func (a *App) complete(current string) []string {
	names := []string{"q", "quit", "plugins", "runs"}
	if a.host != nil {
		names = append(names, a.host.Completions()...)
		for alias := range a.host.Aliases() {
			names = append(names, alias)
		}
	}
	for name := range a.views() {
		names = append(names, name)
	}
	matches := fuzzy.Find(current, names)
	var out []string
	seen := map[string]bool{}
	for _, m := range matches {
		if !seen[m.Str] {
			seen[m.Str] = true
			out = append(out, m.Str)
		}
	}
	return out
}

func (a *App) OpenFilter() {
	a.mode = "filter"
	a.filter.SetText(a.current().Filter)
	a.filter.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			filter := a.filter.GetText()
			a.CloseModal()
			if a.handleProductFilter(filter) {
				return
			}
			f := a.current()
			f.Filter = filter
			a.SetCurrent(f)
			a.applyFilterSort()
			res := a.views()[a.current().View]
			cols := a.columns(res, a.current())
			a.table.SetData(cols, a.rows, "")
			a.RenderChrome()
			return
		}
		if key == tcell.KeyEscape {
			a.CloseModal()
		}
	})
	flex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(a.filter, 1, 0, true)
	a.pages.AddPage("filter", flex, true, true)
	a.tv.SetFocus(a.filter)
}

func (a *App) CloseModal() {
	a.pages.RemovePage("cmd")
	a.pages.RemovePage("filter")
	a.pages.RemovePage("detail")
	a.pages.RemovePage("help")
	a.pages.RemovePage("confirm")
	a.pages.RemovePage("prompt")
	a.pages.RemovePage("output")
	if a.pageName != "" {
		a.pages.RemovePage(a.pageName)
		a.pageName = ""
	}
	a.mode = "table"
	a.tv.SetFocus(a.table)
}

func (a *App) RunCommand(text string) {
	if text == "" {
		return
	}
	if a.host != nil {
		text = config.ResolveAlias(a.host.Aliases(), text)
	}
	fields := strings.Fields(text)
	cmd := fields[0]
	if cmd == "q" || cmd == "quit" {
		a.tv.Stop()
		return
	}
	if a.host != nil && a.host.HandleCommand(a, cmd, fields, text) {
		return
	}
	res, ok := a.views()[cmd]
	if !ok {
		a.Flashf("unknown command %s", cmd)
		return
	}
	if res.Meta().AdminOnly && a.caps().User != "" && !a.caps().Admin {
		a.Flashf("not permitted for %s", a.caps().User)
		return
	}
	scope := resource.Scope{}
	if a.host != nil {
		scope = a.host.FillScope(scope)
	}
	a.Reset(res.Meta().Name, scope, res.Meta().Name)
}

func (a *App) ShowHelp() {
	res := a.views()[a.current().View]
	var pairs [][2]string
	if res != nil {
		row, _ := a.table.SelectedRow()
		for _, act := range res.Actions(row, a.caps()) {
			pairs = append(pairs, [2]string{act.Binding, act.Name})
		}
	}
	pairs = append(pairs, a.pluginHints()...)
	tv := tview.NewTextView().SetText(ui.HelpText(pairs)).SetScrollable(true)
	tv.SetBorder(true).SetTitle(" help ")
	a.mode = "detail"
	a.pages.AddPage("help", ui.Centered(tv, 80, 20), true, true)
}

func (a *App) showAliases() {
	var names []string
	for n := range a.views() {
		names = append(names, n)
	}
	sort.Strings(names)
	tv := tview.NewTextView().SetText(strings.Join(names, "\n")).SetScrollable(true)
	tv.SetBorder(true).SetTitle(" views and aliases ")
	a.mode = "detail"
	a.pages.AddPage("help", ui.Centered(tv, 40, 24), true, true)
}

func (a *App) RunBinding(binding string) {
	res := a.views()[a.current().View]
	if res == nil {
		return
	}
	row, _ := a.table.SelectedRow()
	for _, act := range res.Actions(row, a.caps()) {
		if act.Binding != binding {
			continue
		}
		if err := (safety.Gate{ReadOnly: a.readOnly}).Check(act.Mutates, act.Name); err != nil {
			a.Flashf("read-only mode")
			return
		}
		switch binding {
		case "d":
			a.ShowDetail(false)
			return
		case "y":
			a.ShowDetail(true)
			return
		case "e":
			if a.host != nil && a.host.HandleBinding(a, binding, row) {
				return
			}
			a.OpenEditor()
			return
		}
		if a.host != nil && a.host.HandleBinding(a, binding, row) {
			return
		}
		if act.Confirm != resource.ConfirmNone {
			a.Confirm(act, row)
			return
		}
		if act.Run != nil {
			a.ExecAction(act, row)
		}
		return
	}
	if binding == "d" {
		a.ShowDetail(false)
	}
	if binding == "y" {
		a.ShowDetail(true)
	}
	if binding == "e" {
		a.OpenEditor()
	}
}

func (a *App) ShowDetail(raw bool) {
	res := a.views()[a.current().View]
	row, ok := a.table.SelectedRow()
	if !ok || res == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var text string
		if raw {
			b, err := res.Raw(ctx, row)
			if err != nil {
				text = err.Error()
			} else {
				text = string(b)
			}
		} else {
			d, err := res.Describe(ctx, row)
			if err != nil {
				text = err.Error()
			} else {
				text = strings.Join(d.Lines, "\n")
			}
		}
		a.tv.QueueUpdateDraw(func() {
			title := "describe"
			if raw {
				title = "raw"
			}
			tv := ui.DetailView(title, text)
			a.mode = "detail"
			a.pages.AddPage("detail", ui.Centered(tv, 90, 28), true, true)
		})
	}()
}

func (a *App) OpenEditor() {
	res := a.views()[a.current().View]
	row, ok := a.table.SelectedRow()
	if !ok || res == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		b, err := res.Raw(ctx, row)
		if err != nil {
			a.tv.QueueUpdateDraw(func() { a.Flashf("%v", err) })
			return
		}
		f, err := os.CreateTemp("", a.name+"-*.json")
		if err != nil {
			return
		}
		_, _ = f.Write(b)
		_ = f.Close()
		_ = os.Chmod(f.Name(), 0o400)
		editor := os.Getenv("EDITOR")
		if editor == "" {
			editor = "vi"
		}
		a.tv.Suspend(func() {
			cmd := exec.Command(editor, f.Name())
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			_ = cmd.Run()
		})
		_ = os.Remove(f.Name())
	}()
}

func (a *App) ShowText(title, text string) {
	tv := tview.NewTextView().SetText(text).SetScrollable(true)
	tv.SetBorder(true).SetTitle(" " + title + " ")
	a.mode = "detail"
	a.pages.AddPage("detail", ui.Centered(tv, 90, 28), true, true)
}

func (a *App) Confirm(act resource.Action, row resource.Row) {
	marked := a.table.Marked()
	targets := []resource.Row{row}
	if len(marked) > 0 {
		targets = marked
	}
	need := ""
	if safety.NeedsTypedConfirm(act.Confirm, len(targets)) && a.host != nil {
		need = a.host.ConfirmNeed(a.current().View, a.current().Scope, act, len(targets))
	}
	ctxID := ""
	if a.host != nil {
		ctxID = a.host.ContextID()
	}
	req := ui.ConfirmRequest{ContextID: ctxID, Action: act.Name, Targets: targets, Need: need}
	a.pending = pendingAction{action: act, row: row, rows: targets, need: need}
	form, input := ui.ConfirmDialog(req, func(ok bool, mismatch bool) {
		a.CloseModal()
		if mismatch {
			a.Flashf("confirmation did not match")
			return
		}
		if !ok {
			return
		}
		for _, t := range targets {
			a.ExecAction(act, t)
		}
		a.table.ClearMarks()
	})
	a.mode = "confirm"
	a.pages.AddPage("confirm", ui.Centered(form, 70, 16), true, true)
	a.tv.SetFocus(input)
}

func (a *App) ExecAction(act resource.Action, row resource.Row) {
	if act.Run == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := act.Run(ctx, row)
		a.tv.QueueUpdateDraw(func() {
			if err != nil {
				a.Flashf("%v", err)
				return
			}
			if res.Message != "" {
				a.Flashf("%s", res.Message)
			}
			if res.Refresh {
				a.Reload(true)
			}
		})
	}()
}

func (a *App) Prompt(title, label string, onSubmit func(string)) {
	box, input := ui.PromptDialog(title, label, func(ok bool, value string) {
		a.CloseModal()
		if ok {
			onSubmit(value)
		}
	})
	a.mode = "prompt"
	a.pages.AddPage("prompt", ui.Centered(box, 60, 5), true, true)
	a.tv.SetFocus(input)
}

func (a *App) sortByLetter(letter byte) {
	res := a.views()[a.current().View]
	if res == nil {
		return
	}
	cols := a.columns(res, a.current())
	for i, c := range cols {
		if len(c.Name) > 0 && c.Name[0] == letter {
			f := a.current()
			if f.SortCol == i {
				f.SortDesc = !f.SortDesc
			} else {
				f.SortCol = i
				f.SortDesc = false
			}
			a.SetCurrent(f)
			a.applyFilterSort()
			a.table.SetData(cols, a.rows, a.table.SelectedKey())
			a.RenderChrome()
			return
		}
	}
}

func (a *App) favourite(n string) {
	if a.host != nil && a.host.HandleFavourite(a, n) {
		return
	}
	if a.host == nil {
		return
	}
	if q, ok := a.host.Favourites()[n]; ok {
		a.RunCommand(q)
	}
}

func (a *App) Suspend(fn func()) { a.tv.Suspend(fn) }

func (a *App) SetFocusTable() { a.tv.SetFocus(a.table) }
