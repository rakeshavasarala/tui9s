package plugin

import (
	"fmt"
	"os"
	"strings"

	"github.com/rakeshavasarala/tui9s/resource"
)

// ExpandInput is everything needed to expand one plugin invocation.
type ExpandInput struct {
	Plugin    Plugin
	View      string
	Scope     resource.Scope
	Rows      []resource.Row
	Tool      string
	Context   string
	AppVars   map[string]string
	Provider  resource.VarProvider
	PluginEnv map[string]string
	WorkDir   string
}

// ExpandRuns builds the expanded runs for the collected rows.
func ExpandRuns(in ExpandInput) ([]ExpandedRun, error) {
	p := in.Plugin
	if p.Multi {
		run, err := expandOne(in, in.Rows, true)
		if err != nil {
			return nil, err
		}
		return []ExpandedRun{run}, nil
	}
	var out []ExpandedRun
	for _, row := range in.Rows {
		run, err := expandOne(in, []resource.Row{row}, false)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, nil
}

func expandOne(in ExpandInput, rows []resource.Row, multi bool) (ExpandedRun, error) {
	p := in.Plugin
	vars := map[string]string{
		"TOOL":    in.Tool,
		"CONTEXT": in.Context,
		"VIEW":    in.View,
		"COUNT":   fmt.Sprintf("%d", len(in.Rows)),
	}
	if in.WorkDir != "" {
		vars["WORKDIR"] = in.WorkDir
	}
	for k, v := range in.AppVars {
		vars[k] = v
	}
	lists := map[string][]string{}
	if in.Provider != nil {
		if multi {
			names := in.Provider.VarNames()
			for _, row := range rows {
				got := in.Provider.Vars(in.Scope, &row)
				for _, n := range names {
					lists[n+"_LIST"] = append(lists[n+"_LIST"], got[n])
				}
			}
			if len(rows) > 0 {
				got := in.Provider.Vars(in.Scope, &rows[0])
				for k, v := range got {
					if !isRowVar(in.Provider, k) {
						vars[k] = v
					}
				}
			} else {
				got := in.Provider.Vars(in.Scope, nil)
				for k, v := range got {
					vars[k] = v
				}
			}
		} else {
			var row *resource.Row
			if len(rows) == 1 {
				row = &rows[0]
			}
			got := in.Provider.Vars(in.Scope, row)
			for k, v := range got {
				vars[k] = v
			}
		}
	}
	env := map[string]string{}
	for k, v := range in.PluginEnv {
		env[k] = v
	}
	for k, v := range p.Env {
		expanded, err := ExpandEnv(p.ShortCut, p.Name, v, vars)
		if err != nil {
			return ExpandedRun{}, err
		}
		env[k] = expanded
	}
	var steps []ExpandedStep
	for _, st := range p.StepList() {
		var args []string
		for _, a := range st.Args {
			got, err := ExpandArg(p.ShortCut, p.Name, a, vars, lists)
			if err != nil {
				return ExpandedRun{}, err
			}
			args = append(args, got...)
		}
		steps = append(steps, ExpandedStep{Command: st.Command, Args: args})
	}
	key := ""
	if len(rows) == 1 {
		key = rows[0].Key
	}
	return ExpandedRun{Plugin: p, Steps: steps, Env: env, Rows: len(in.Rows), RowKey: key}, nil
}

func isRowVar(p resource.VarProvider, name string) bool {
	for _, n := range resource.RowVarNames(p) {
		if n == name {
			return true
		}
	}
	return false
}

// BaseEnv returns the process environment as a map.
func BaseEnv() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		out[k] = v
	}
	return out
}

// MergeEnv overlays product and plugin env onto the process environment.
func MergeEnv(product, pluginEnv map[string]string) []string {
	env := BaseEnv()
	for k, v := range product {
		env[k] = v
	}
	for k, v := range pluginEnv {
		env[k] = v
	}
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}
