package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rakeshavasarala/tui9s/plugin"
	"github.com/rakeshavasarala/tui9s/resource"
)

type pluginsView struct{ app *App }

func (v *pluginsView) Meta() resource.Meta {
	return resource.Meta{Name: "plugins", Title: "Plugins", Refresh: resource.RefreshOnDemand}
}
func (v *pluginsView) Columns(wide bool) []resource.Column {
	return []resource.Column{
		resource.Col("NAME", 20, "string"),
		resource.Col("KEY", 10, "string"),
		resource.Col("SCOPES", 20, "string"),
		resource.Col("RO", 4, "string"),
		resource.Col("SOURCE", 16, "string"),
		resource.Col("STATUS", 10, "string"),
		resource.Col("ERROR", 40, "string"),
	}
}
func (v *pluginsView) List(ctx context.Context, s resource.Scope, cursor string) (resource.Page, error) {
	_ = ctx
	_ = s
	_ = cursor
	rows := make([]resource.Row, 0, len(v.app.catalog.Records))
	for _, rec := range v.app.catalog.Records {
		p := rec.Plugin
		ro := ""
		if p.ReadOnly {
			ro = "ro"
		}
		source := rec.Source
		if rec.File != "" && rec.Source != "default" {
			source = rec.File
		}
		errText := rec.Error
		if rec.Line > 0 && rec.File != "" && !strings.Contains(errText, rec.File) {
			errText = fmt.Sprintf("%s:%d: %s", rec.File, rec.Line, rec.Error)
		}
		key := p.Name
		if key == "" {
			key = rec.Error
		}
		rows = append(rows, resource.Row{
			Key: key,
			Cells: []string{
				p.Name, plugin.FormatChord(p.ShortCut), strings.Join(p.Scopes, ","), ro, source, rec.Status, errText,
			},
			Sort: []any{p.Name, p.ShortCut, strings.Join(p.Scopes, ","), ro, source, rec.Status, errText},
		})
	}
	return resource.Page{Rows: rows, Total: len(rows)}, nil
}
func (v *pluginsView) Describe(ctx context.Context, r resource.Row) (resource.Detail, error) {
	return resource.Detail{Title: r.Key, Lines: r.Cells}, nil
}
func (v *pluginsView) Raw(ctx context.Context, r resource.Row) ([]byte, error) {
	return []byte(strings.Join(r.Cells, "\n")), nil
}
func (v *pluginsView) Actions(r resource.Row, caps resource.Capabilities) []resource.Action {
	return []resource.Action{{Binding: "d", Name: "describe"}}
}
func (v *pluginsView) Child(r resource.Row) (string, resource.Scope, bool) {
	return "", resource.Scope{}, false
}

type runsView struct{ app *App }

func (v *runsView) Meta() resource.Meta {
	return resource.Meta{Name: "runs", Title: "Plugin runs", Refresh: resource.RefreshTimed, IntervalSec: 1}
}
func (v *runsView) Columns(wide bool) []resource.Column {
	return []resource.Column{
		resource.Col("NAME", 20, "string"),
		resource.Col("STARTED", 22, "time"),
		resource.Col("ROWS", 6, "int"),
		resource.Col("STATUS", 12, "string"),
		resource.Col("EXIT", 10, "string"),
		resource.Col("DURATION", 10, "string"),
	}
}
func (v *runsView) List(ctx context.Context, s resource.Scope, cursor string) (resource.Page, error) {
	_ = ctx
	_ = s
	_ = cursor
	var runs []*plugin.LiveRun
	if v.app.runs != nil {
		runs = v.app.runs.Snapshot()
	}
	rows := make([]resource.Row, 0, len(runs))
	for _, run := range runs {
		started := run.Started.Format(time.RFC3339)
		state := run.State()
		dur := ""
		if state.Duration > 0 {
			dur = state.Duration.Round(time.Millisecond).String()
		}
		rows = append(rows, resource.Row{
			Key:   strconv.Itoa(run.ID),
			Cells: []string{run.Name, started, strconv.Itoa(run.Rows), state.Status, state.Exit, dur},
			Sort:  []any{run.Name, run.Started, run.Rows, state.Status, state.Exit, state.Duration},
		})
	}
	return resource.Page{Rows: rows, Total: len(rows)}, nil
}
func (v *runsView) Describe(ctx context.Context, r resource.Row) (resource.Detail, error) {
	return resource.Detail{Title: r.Key, Lines: r.Cells}, nil
}
func (v *runsView) Raw(ctx context.Context, r resource.Row) ([]byte, error) {
	return []byte(strings.Join(r.Cells, "\n")), nil
}
func (v *runsView) Actions(r resource.Row, caps resource.Capabilities) []resource.Action {
	return []resource.Action{{Binding: "d", Name: "describe"}}
}
func (v *runsView) Child(r resource.Row) (string, resource.Scope, bool) {
	return "", resource.Scope{}, false
}
