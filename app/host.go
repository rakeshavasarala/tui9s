package app

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rakeshavasarala/tui9s/ui"
)

// BaseHost provides no-op defaults so tools only override what they need.
type BaseHost struct {
	HeaderInfo   ui.HeaderInfo
	Registry     map[string]resource.Resource
	Capabilities resource.Capabilities
	AliasMap     map[string]string
	FavouriteMap map[string]string
	IsReady      bool
	HintText     string
	Context      string
}

func (h *BaseHost) Header() ui.HeaderInfo { return h.HeaderInfo }
func (h *BaseHost) Views() map[string]resource.Resource {
	return h.Registry
}
func (h *BaseHost) Caps() resource.Capabilities { return h.Capabilities }
func (h *BaseHost) Aliases() map[string]string {
	if h.AliasMap == nil {
		return map[string]string{}
	}
	return h.AliasMap
}
func (h *BaseHost) Favourites() map[string]string {
	if h.FavouriteMap == nil {
		return map[string]string{}
	}
	return h.FavouriteMap
}
func (h *BaseHost) Ready() bool  { return h.IsReady || len(h.Registry) > 0 }
func (h *BaseHost) Hint() string { return h.HintText }
func (h *BaseHost) UserMessage(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
func (h *BaseHost) ContextID() string                         { return h.Context }
func (h *BaseHost) FillScope(s resource.Scope) resource.Scope { return s }
func (h *BaseHost) InheritScope(parent, child resource.Scope) resource.Scope {
	out := child.Clone()
	for k, v := range parent.Levels {
		if out.Get(k) == "" && v != "" {
			out = out.With(k, v)
		}
	}
	return out
}
func (h *BaseHost) TitleScope(s resource.Scope) string { return "" }
func (h *BaseHost) Crumbs(stack []Frame) string {
	if len(stack) == 0 {
		return ""
	}
	return "<" + stack[len(stack)-1].View + ">"
}
func (h *BaseHost) ConfirmNeed(view string, scope resource.Scope, act resource.Action, targets int) string {
	return ""
}
func (h *BaseHost) Columns(view string, page resource.Page, wide bool, res resource.Resource) []resource.Column {
	if res == nil {
		return nil
	}
	return res.Columns(wide)
}
func (h *BaseHost) Completions() []string { return nil }
func (h *BaseHost) HandleCommand(a *App, cmd string, fields []string, raw string) bool {
	return false
}
func (h *BaseHost) HandleKey(a *App, ev *tcell.EventKey) bool { return false }
func (h *BaseHost) HandleBinding(a *App, binding string, row resource.Row) bool {
	return false
}
func (h *BaseHost) HandleDrill(a *App, frame Frame, row resource.Row) bool { return false }
func (h *BaseHost) HandleFavourite(a *App, n string) bool                  { return false }
func (h *BaseHost) Offline(a *App, view string) bool                       { return false }
func (h *BaseHost) CellStyle(text string) tcell.Color                      { return tcell.ColorDefault }
