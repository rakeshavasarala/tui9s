package plugin

import (
	"time"

	"github.com/rakeshavasarala/tui9s/resource"
)

const (
	DefaultTimeout   = 10 * time.Minute
	MaxBackground    = 4
	MaxKeptRuns      = 20
	WorkDirPrefix    = "tui9s-plugin-"
	ConfirmLineLimit = 20
)

// Step is one command in a plugin.
type Step struct {
	Command string
	Args    []string
}

// Plugin is a fully merged, validated plugin.
type Plugin struct {
	Name        string
	ShortCut    string
	Description string
	Scopes      []string
	Command     string
	Args        []string
	Steps       []Step
	When        map[string]string
	WorkDir     bool
	Background  bool
	Confirm     bool
	ReadOnly    bool
	Multi       bool
	Env         map[string]string
	Timeout     time.Duration
	Enabled     bool
	Source      string
	File        string
	Line        int
}

func (p Plugin) StepList() []Step {
	if len(p.Steps) > 0 {
		return p.Steps
	}
	if p.Command == "" {
		return nil
	}
	return []Step{{Command: p.Command, Args: p.Args}}
}

func (p Plugin) NeedsConfirm() bool {
	return p.Confirm || !p.ReadOnly
}

// Record is one loaded or failed plugin, including disabled defaults.
type Record struct {
	Plugin Plugin
	Status string // loaded, disabled, error
	Error  string
	Source string
	File   string
	Line   int
}

// View describes one product view for load-time checks.
type View struct {
	Name     string
	Aliases  []string
	Columns  []resource.Column
	Provider resource.VarProvider
}

func (v View) HasKind() bool {
	for _, c := range v.Columns {
		if c.Name == "KIND" {
			return true
		}
	}
	return false
}

// Catalog is the load result.
type Catalog struct {
	Plugins []Plugin
	Records []Record
}

func (c Catalog) ByName(name string) (Plugin, bool) {
	for _, p := range c.Plugins {
		if p.Name == name {
			return p, true
		}
	}
	return Plugin{}, false
}

// PluginAuditEntry is the spec name for a plugin audit record.
type PluginAuditEntry = AuditEntry

// AuditEntry is one plugin run written by the product sink.
type AuditEntry struct {
	Time     time.Time
	Tool     string
	Context  string
	Plugin   string
	View     string
	ReadOnly bool
	Rows     int
	Cmd      string
	Exit     string
	Duration time.Duration
}

// CoreReserved is the chord list every product refuses.
func CoreReserved() []string {
	return []string{
		"Ctrl-a", "Ctrl-b", "Ctrl-c", "Ctrl-d", "Ctrl-f", "Ctrl-k", "Ctrl-q", "Ctrl-r", "Ctrl-w",
		"Ctrl-h", "Ctrl-i", "Ctrl-j", "Ctrl-m", "Ctrl-s", "Ctrl-z",
	}
}

// AppVarNames are provided by tui9s for every view.
func AppVarNames() []string {
	return []string{"TOOL", "CONTEXT", "VIEW", "COUNT", "WORKDIR"}
}
