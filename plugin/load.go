package plugin

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rakeshavasarala/tui9s/resource"
	"gopkg.in/yaml.v3"
)

var nameRE = regexp.MustCompile(`^[a-z0-9-]+$`)

var knownFields = map[string]bool{
	"shortCut": true, "description": true, "scopes": true, "command": true, "args": true,
	"steps": true, "when": true, "workdir": true, "background": true, "confirm": true,
	"readOnly": true, "multi": true, "env": true, "timeout": true, "enabled": true,
}

// LoadOptions controls plugin discovery and validation.
type LoadOptions struct {
	Defaults  []byte
	ConfigDir string
	Views     []View
	Reserved  []string
	AppVars   []string
}

type partial struct {
	name        string
	source      string
	file        string
	line        int
	shortCut    *string
	description *string
	scopes      []string
	scopesSet   bool
	command     *string
	args        []string
	argsSet     bool
	steps       []Step
	stepsSet    bool
	when        map[string]string
	whenSet     bool
	workdir     *bool
	background  *bool
	confirm     *bool
	readOnly    *bool
	multi       *bool
	env         map[string]*string
	envSet      bool
	timeout     *time.Duration
	timeoutSet  bool
	enabled     *bool
	err         string
	errLine     int
}

// Load reads defaults, plugins.yaml and plugins.d, then merges and validates.
func Load(opts LoadOptions) Catalog {
	views := indexViews(opts.Views)
	appVars := append([]string{}, AppVarNames()...)
	appVars = append(appVars, opts.AppVars...)
	reserved := reservedSet(opts.Reserved)

	layers := []layer{}
	if len(opts.Defaults) > 0 {
		layers = append(layers, layer{name: "default", file: "defaults", data: opts.Defaults})
	}
	if opts.ConfigDir != "" {
		user := filepath.Join(opts.ConfigDir, "plugins.yaml")
		if data, err := os.ReadFile(user); err == nil {
			layers = append(layers, layer{name: "file", file: user, data: data})
		}
		dir := filepath.Join(opts.ConfigDir, "plugins.d")
		if entries, err := os.ReadDir(dir); err == nil {
			var names []string
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				n := e.Name()
				if strings.HasSuffix(n, ".yaml") || strings.HasSuffix(n, ".yml") {
					names = append(names, n)
				}
			}
			sort.Strings(names)
			for _, n := range names {
				path := filepath.Join(dir, n)
				data, err := os.ReadFile(path)
				if err != nil {
					continue
				}
				layers = append(layers, layer{name: "file", file: path, data: data})
			}
		}
	}

	order := []string{}
	byName := map[string]*partial{}
	records := []Record{}

	for _, ly := range layers {
		parts, fileErr := parseLayer(ly)
		if fileErr != "" {
			records = append(records, Record{Status: "error", Error: fileErr, Source: ly.name, File: ly.file})
			continue
		}
		for _, p := range parts {
			if p.err != "" {
				records = append(records, Record{Plugin: Plugin{Name: p.name}, Status: "error", Error: p.err, Source: p.source, File: p.file, Line: p.line})
				continue
			}
			cur, ok := byName[p.name]
			if !ok {
				cp := p
				byName[p.name] = &cp
				order = append(order, p.name)
				continue
			}
			mergePartial(cur, p)
		}
	}

	var plugins []Plugin
	seenRecord := map[string]bool{}
	for _, name := range order {
		p := byName[name]
		if p == nil {
			continue
		}
		pl, err := finish(*p, views, appVars, reserved)
		if err != nil {
			records = append(records, Record{Plugin: Plugin{Name: name}, Status: "error", Error: err.Error(), Source: p.source, File: p.file, Line: p.line})
			seenRecord[name] = true
			continue
		}
		status := "loaded"
		if !pl.Enabled {
			status = "disabled"
		} else {
			plugins = append(plugins, pl)
		}
		records = append(records, Record{Plugin: pl, Status: status, Source: pl.Source, File: pl.File, Line: pl.Line})
		seenRecord[name] = true
	}

	clashCheck(plugins, &records)

	kept := plugins[:0]
	failed := map[string]bool{}
	for _, r := range records {
		if r.Status == "error" && r.Plugin.Name != "" {
			failed[r.Plugin.Name] = true
		}
	}
	for _, p := range plugins {
		if !failed[p.Name] {
			kept = append(kept, p)
		}
	}
	_ = seenRecord
	return Catalog{Plugins: kept, Records: records}
}

type layer struct {
	name string
	file string
	data []byte
}

func parseLayer(ly layer) ([]partial, string) {
	var root yaml.Node
	if err := yaml.Unmarshal(ly.data, &root); err != nil {
		return nil, fmt.Sprintf("%s: %v", ly.file, err)
	}
	doc := root
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		doc = *root.Content[0]
	}
	pluginsNode := mappingValue(&doc, "plugins")
	if pluginsNode == nil {
		return nil, ""
	}
	if pluginsNode.Kind != yaml.MappingNode {
		return nil, fmt.Sprintf("%s:%d: plugins must be a map", ly.file, pluginsNode.Line)
	}
	var out []partial
	for i := 0; i < len(pluginsNode.Content); i += 2 {
		key := pluginsNode.Content[i]
		val := pluginsNode.Content[i+1]
		p := partial{name: key.Value, source: ly.name, file: ly.file, line: key.Line, env: map[string]*string{}}
		if !nameRE.MatchString(p.name) {
			p.err = fmt.Sprintf("%s:%d: plugin name %q must be lowercase letters, digits and -", ly.file, key.Line, p.name)
			p.errLine = key.Line
			out = append(out, p)
			continue
		}
		if val.Kind != yaml.MappingNode {
			p.err = fmt.Sprintf("%s:%d: plugin %s must be a map", ly.file, val.Line, p.name)
			out = append(out, p)
			continue
		}
		if err := decodePartial(&p, val); err != nil {
			p.err = err.Error()
		}
		out = append(out, p)
	}
	return out, ""
}

func decodePartial(p *partial, node *yaml.Node) error {
	seenCmd, seenSteps := false, false
	for i := 0; i < len(node.Content); i += 2 {
		k := node.Content[i]
		v := node.Content[i+1]
		if !knownFields[k.Value] {
			return fmt.Errorf("%s:%d: %s: unknown field %s", p.file, k.Line, p.name, k.Value)
		}
		switch k.Value {
		case "shortCut":
			s := v.Value
			p.shortCut = &s
		case "description":
			s := v.Value
			p.description = &s
		case "scopes":
			list, err := stringList(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: scopes: %v", p.file, v.Line, p.name, err)
			}
			p.scopes = list
			p.scopesSet = true
		case "command":
			s := v.Value
			p.command = &s
			seenCmd = true
		case "args":
			list, err := stringList(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: args: %v", p.file, v.Line, p.name, err)
			}
			p.args = list
			p.argsSet = true
		case "steps":
			steps, err := decodeSteps(p, v)
			if err != nil {
				return err
			}
			p.steps = steps
			p.stepsSet = true
			seenSteps = true
		case "when":
			m, err := stringMap(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: when: %v", p.file, v.Line, p.name, err)
			}
			p.when = m
			p.whenSet = true
		case "workdir":
			b, err := boolVal(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: workdir: %v", p.file, v.Line, p.name, err)
			}
			p.workdir = &b
		case "background":
			b, err := boolVal(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: background: %v", p.file, v.Line, p.name, err)
			}
			p.background = &b
		case "confirm":
			b, err := boolVal(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: confirm: %v", p.file, v.Line, p.name, err)
			}
			p.confirm = &b
		case "readOnly":
			b, err := boolVal(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: readOnly: %v", p.file, v.Line, p.name, err)
			}
			p.readOnly = &b
		case "multi":
			b, err := boolVal(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: multi: %v", p.file, v.Line, p.name, err)
			}
			p.multi = &b
		case "env":
			if v.Kind != yaml.MappingNode {
				return fmt.Errorf("%s:%d: %s: env must be a map", p.file, v.Line, p.name)
			}
			if p.env == nil {
				p.env = map[string]*string{}
			}
			for j := 0; j < len(v.Content); j += 2 {
				ek := v.Content[j].Value
				ev := v.Content[j+1]
				if ev.Tag == "!!null" || ev.Value == "null" && ev.Kind == yaml.ScalarNode && ev.Tag == "!!null" {
					p.env[ek] = nil
					continue
				}
				if ev.Kind != yaml.ScalarNode {
					return fmt.Errorf("%s:%d: %s: env %s must be a string", p.file, ev.Line, p.name, ek)
				}
				s := ev.Value
				p.env[ek] = &s
			}
			p.envSet = true
		case "timeout":
			d, err := time.ParseDuration(v.Value)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: timeout: %v", p.file, v.Line, p.name, err)
			}
			p.timeout = &d
			p.timeoutSet = true
		case "enabled":
			b, err := boolVal(v)
			if err != nil {
				return fmt.Errorf("%s:%d: %s: enabled: %v", p.file, v.Line, p.name, err)
			}
			p.enabled = &b
		}
	}
	if seenCmd && seenSteps {
		return fmt.Errorf("%s:%d: %s: command and steps cannot both be set", p.file, p.line, p.name)
	}
	return nil
}

func decodeSteps(p *partial, node *yaml.Node) ([]Step, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s:%d: %s: steps must be a list", p.file, node.Line, p.name)
	}
	var steps []Step
	for _, item := range node.Content {
		if item.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s:%d: %s: step must be a map", p.file, item.Line, p.name)
		}
		st := Step{}
		for i := 0; i < len(item.Content); i += 2 {
			k := item.Content[i].Value
			v := item.Content[i+1]
			switch k {
			case "command":
				st.Command = v.Value
			case "args":
				list, err := stringList(v)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %s: step args: %v", p.file, v.Line, p.name, err)
				}
				st.Args = list
			default:
				return nil, fmt.Errorf("%s:%d: %s: unknown step field %s", p.file, item.Content[i].Line, p.name, k)
			}
		}
		if st.Command == "" {
			return nil, fmt.Errorf("%s:%d: %s: step command is required", p.file, item.Line, p.name)
		}
		steps = append(steps, st)
	}
	return steps, nil
}

func mergePartial(dst *partial, src partial) {
	dst.source = src.source
	dst.file = src.file
	dst.line = src.line
	if src.shortCut != nil {
		dst.shortCut = src.shortCut
	}
	if src.description != nil {
		dst.description = src.description
	}
	if src.scopesSet {
		dst.scopes = src.scopes
		dst.scopesSet = true
	}
	if src.command != nil {
		dst.command = src.command
		dst.steps = nil
		dst.stepsSet = false
		if !src.argsSet {
			dst.args = nil
			dst.argsSet = true
		}
	}
	if src.argsSet {
		dst.args = src.args
		dst.argsSet = true
	}
	if src.stepsSet {
		dst.steps = src.steps
		dst.stepsSet = true
		dst.command = nil
		dst.args = nil
		dst.argsSet = false
	}
	if src.whenSet {
		dst.when = src.when
		dst.whenSet = true
	}
	if src.workdir != nil {
		dst.workdir = src.workdir
	}
	if src.background != nil {
		dst.background = src.background
	}
	if src.confirm != nil {
		dst.confirm = src.confirm
	}
	if src.readOnly != nil {
		dst.readOnly = src.readOnly
	}
	if src.multi != nil {
		dst.multi = src.multi
	}
	if src.envSet {
		if dst.env == nil {
			dst.env = map[string]*string{}
		}
		for k, v := range src.env {
			if v == nil {
				delete(dst.env, k)
				continue
			}
			dst.env[k] = v
		}
		dst.envSet = true
	}
	if src.timeoutSet {
		dst.timeout = src.timeout
		dst.timeoutSet = true
	}
	if src.enabled != nil {
		dst.enabled = src.enabled
	}
}

func finish(p partial, views map[string]View, appVars []string, reserved map[string]bool) (Plugin, error) {
	loc := func(msg string) error {
		return fmt.Errorf("%s:%d: %s: %s", p.file, p.line, p.name, msg)
	}
	enabled := true
	if p.enabled != nil {
		enabled = *p.enabled
	}
	if p.shortCut == nil || p.description == nil || !p.scopesSet {
		return Plugin{}, loc("missing required field")
	}
	chord, err := ParseChord(*p.shortCut)
	if err != nil {
		return Plugin{}, loc(err.Error())
	}
	if reserved[chord] {
		return Plugin{}, loc("reserved shortCut " + FormatChord(chord))
	}
	scopes, err := canonScopes(p.scopes, views)
	if err != nil {
		return Plugin{}, loc(err.Error())
	}
	pl := Plugin{
		Name:        p.name,
		ShortCut:    chord,
		Description: *p.description,
		Scopes:      scopes,
		When:        p.when,
		Enabled:     enabled,
		Source:      p.source,
		File:        p.file,
		Line:        p.line,
		Timeout:     DefaultTimeout,
	}
	if p.command != nil {
		pl.Command = *p.command
		pl.Args = p.args
	}
	if p.stepsSet {
		pl.Steps = p.steps
	}
	if pl.Command == "" && len(pl.Steps) == 0 {
		return Plugin{}, loc("command or steps is required")
	}
	if pl.Command != "" && len(pl.Steps) > 0 {
		return Plugin{}, loc("command and steps cannot both be set")
	}
	if p.workdir != nil {
		pl.WorkDir = *p.workdir
	}
	if p.background != nil {
		pl.Background = *p.background
	}
	if p.confirm != nil {
		pl.Confirm = *p.confirm
	}
	if p.readOnly != nil {
		pl.ReadOnly = *p.readOnly
	}
	if p.multi != nil {
		pl.Multi = *p.multi
	}
	if p.timeoutSet {
		if !pl.Background {
			return Plugin{}, loc("timeout is only valid with background: true")
		}
		pl.Timeout = *p.timeout
	}
	if p.envSet {
		pl.Env = map[string]string{}
		for k, v := range p.env {
			if v != nil {
				pl.Env[k] = *v
			}
		}
	}
	if err := checkWhen(pl, views); err != nil {
		return Plugin{}, loc(err.Error())
	}
	if err := checkVars(pl, views, appVars); err != nil {
		return Plugin{}, loc(err.Error())
	}
	warnShell(pl)
	if err := ValidateMerged(pl); err != nil {
		return Plugin{}, loc("merged schema: " + err.Error())
	}
	return pl, nil
}

func canonScopes(scopes []string, views map[string]View) ([]string, error) {
	if len(scopes) == 1 && scopes[0] == "all" {
		var out []string
		seen := map[string]bool{}
		for _, v := range views {
			if v.Name == "plugins" || v.Name == "runs" || v.Name == "help" {
				continue
			}
			if seen[v.Name] {
				continue
			}
			seen[v.Name] = true
			out = append(out, v.Name)
		}
		sort.Strings(out)
		return out, nil
	}
	var out []string
	seen := map[string]bool{}
	for _, s := range scopes {
		v, ok := views[s]
		if !ok {
			return nil, fmt.Errorf("unknown scope %s", s)
		}
		if v.Name == "plugins" || v.Name == "runs" || v.Name == "help" {
			return nil, fmt.Errorf("scope %s is a core view", s)
		}
		if !seen[v.Name] {
			seen[v.Name] = true
			out = append(out, v.Name)
		}
	}
	return out, nil
}

func checkWhen(p Plugin, views map[string]View) error {
	if len(p.When) == 0 {
		return nil
	}
	if len(p.When) != 1 {
		return fmt.Errorf("when supports only kind")
	}
	kind, ok := p.When["kind"]
	if !ok {
		return fmt.Errorf("when supports only kind")
	}
	if kind != "file" && kind != "folder" {
		return fmt.Errorf("when.kind must be file or folder")
	}
	for _, sc := range p.Scopes {
		v := views[sc]
		if !v.HasKind() {
			return fmt.Errorf("when requires a KIND column on %s", sc)
		}
	}
	return nil
}

func checkVars(p Plugin, views map[string]View, appVars []string) error {
	provided := map[string]map[string]bool{}
	rowVars := map[string]bool{}
	for _, sc := range p.Scopes {
		set := map[string]bool{}
		for _, n := range appVars {
			set[n] = true
		}
		v := views[sc]
		if v.Provider != nil {
			for _, n := range v.Provider.VarNames() {
				set[n] = true
			}
			for _, n := range resource.RowVarNames(v.Provider) {
				rowVars[n] = true
			}
		}
		provided[sc] = set
	}
	check := func(args []string) error {
		for _, a := range args {
			if err := CheckArg(p.Name, a, p.WorkDir, p.Multi, provided, p.Scopes, rowVars); err != nil {
				return err
			}
		}
		return nil
	}
	if err := check(p.Args); err != nil {
		return err
	}
	for _, st := range p.Steps {
		if err := check(st.Args); err != nil {
			return err
		}
	}
	for _, v := range p.Env {
		if err := CheckEnv(p.Name, v, p.WorkDir, p.Multi, provided, p.Scopes, rowVars); err != nil {
			return err
		}
	}
	return nil
}

func clashCheck(plugins []Plugin, records *[]Record) {
	for i := 0; i < len(plugins); i++ {
		for j := i + 1; j < len(plugins); j++ {
			a, b := plugins[i], plugins[j]
			if a.ShortCut != b.ShortCut {
				continue
			}
			if scopesOverlap(a.Scopes, b.Scopes) {
				msg := fmt.Sprintf("%s:%d: %s: shortCut %s clashes with %s", b.File, b.Line, b.Name, FormatChord(b.ShortCut), a.Name)
				*records = append(*records, Record{Plugin: b, Status: "error", Error: msg, Source: b.Source, File: b.File, Line: b.Line})
			}
		}
	}
}

func scopesOverlap(a, b []string) bool {
	set := map[string]bool{}
	for _, s := range a {
		set[s] = true
	}
	for _, s := range b {
		if set[s] {
			return true
		}
	}
	return false
}

func warnShell(p Plugin) {
	cmds := []string{p.Command}
	for _, s := range p.Steps {
		cmds = append(cmds, s.Command)
	}
	for _, c := range cmds {
		base := filepath.Base(c)
		if base == "sh" || base == "bash" || base == "zsh" {
			log.Printf("plugin %s uses a shell (%s); tui9s does not wrap commands in a shell", p.Name, c)
		}
	}
}

func indexViews(views []View) map[string]View {
	out := map[string]View{}
	for _, v := range views {
		out[v.Name] = v
		for _, a := range v.Aliases {
			out[a] = v
		}
	}
	return out
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func stringList(node *yaml.Node) ([]string, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("want a list")
	}
	var out []string
	for _, c := range node.Content {
		if c.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("want strings")
		}
		out = append(out, c.Value)
	}
	return out, nil
}

func stringMap(node *yaml.Node) (map[string]string, error) {
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("want a map")
	}
	out := map[string]string{}
	for i := 0; i < len(node.Content); i += 2 {
		out[node.Content[i].Value] = node.Content[i+1].Value
	}
	return out, nil
}

func boolVal(node *yaml.Node) (bool, error) {
	switch strings.ToLower(node.Value) {
	case "true", "yes":
		return true, nil
	case "false", "no":
		return false, nil
	}
	return false, fmt.Errorf("want a boolean")
}

// ViewsFromRegistry builds plugin views from a product registry.
func ViewsFromRegistry(reg map[string]resource.Resource) []View {
	seen := map[string]bool{}
	var out []View
	for name, res := range reg {
		if res == nil {
			continue
		}
		canon := res.Meta().Name
		if canon == "" {
			canon = name
		}
		if seen[canon] {
			continue
		}
		seen[canon] = true
		v := View{Name: canon, Aliases: res.Meta().Aliases, Columns: res.Columns(true)}
		if p, ok := res.(resource.VarProvider); ok {
			v.Provider = p
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// MatchWhen reports whether a row matches the plugin filter.
func MatchWhen(p Plugin, view View, row resource.Row) bool {
	if len(p.When) == 0 {
		return true
	}
	want := p.When["kind"]
	got := rowKind(view, row)
	return got == want
}

func rowKind(view View, row resource.Row) string {
	idx := -1
	for i, c := range view.Columns {
		if c.Name == "KIND" {
			idx = i
			break
		}
	}
	if idx >= 0 && idx < len(row.Cells) {
		return strings.ToLower(row.Cells[idx])
	}
	return ""
}

// KindMismatch counts rows that fail when.kind.
func KindMismatch(p Plugin, view View, rows []resource.Row) int {
	n := 0
	for _, r := range rows {
		if !MatchWhen(p, view, r) {
			n++
		}
	}
	return n
}
