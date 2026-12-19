package resource

import "context"

type RefreshPolicy int

const (
	RefreshTimed RefreshPolicy = iota
	RefreshOnDemand
)

type ConfirmLevel int

const (
	ConfirmNone ConfirmLevel = iota
	ConfirmYesNo
	ConfirmType
)

type Meta struct {
	Name        string
	Aliases     []string
	Title       string
	AdminOnly   bool
	Refresh     RefreshPolicy
	IntervalSec int
}

type Column struct {
	Name     string
	Width    int
	Sort     string // string, int, time, size
	WideOnly bool
}

type Page struct {
	Rows  []Row
	Next  string
	Total int
}

type Row struct {
	Key    string
	Cells  []string
	Sort   []any
	Object any
}

type Detail struct {
	Title string
	Lines []string
	Raw   []byte
}

type Result struct {
	Message string
	Refresh bool
}

type Capabilities struct {
	ReadOnly      bool
	Admin         bool
	User          string
	WritesEnabled bool
}

type Action struct {
	Binding string
	Name    string
	Mutates bool
	Confirm ConfirmLevel
	Run     func(ctx context.Context, r Row) (Result, error)
}

type Resource interface {
	Meta() Meta
	Columns(wide bool) []Column
	List(ctx context.Context, s Scope, cursor string) (Page, error)
	Describe(ctx context.Context, r Row) (Detail, error)
	Raw(ctx context.Context, r Row) ([]byte, error)
	Actions(r Row, caps Capabilities) []Action
	Child(r Row) (view string, s Scope, ok bool)
}

func FilterActions(actions []Action, caps Capabilities) []Action {
	out := make([]Action, 0, len(actions))
	for _, a := range actions {
		if a.Mutates && (caps.ReadOnly || !caps.WritesEnabled) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func Col(name string, width int, sort string) Column {
	return Column{Name: name, Width: width, Sort: sort}
}

func WideCol(name string, width int, sort string) Column {
	return Column{Name: name, Width: width, Sort: sort, WideOnly: true}
}

func VisibleCols(cols []Column, wide bool) []Column {
	if wide {
		return cols
	}
	out := make([]Column, 0, len(cols))
	for _, c := range cols {
		if !c.WideOnly {
			out = append(out, c)
		}
	}
	return out
}
