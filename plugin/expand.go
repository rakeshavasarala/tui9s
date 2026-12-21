package plugin

import (
	"fmt"
	"strings"
)

type refKind int

const (
	refScalar refKind = iota
	refList
)

type token struct {
	lit  string
	name string
	kind refKind
	ref  bool
}

// ParseTemplate tokenises a plugin argument or env value.
func ParseTemplate(s string) ([]token, error) {
	var out []token
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			out = append(out, token{lit: lit.String()})
			lit.Reset()
		}
	}
	i := 0
	for i < len(s) {
		if s[i] != '$' {
			lit.WriteByte(s[i])
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '$' {
			lit.WriteByte('$')
			i += 2
			continue
		}
		flush()
		name, n, err := readRef(s[i:])
		if err != nil {
			return nil, err
		}
		kind := refScalar
		if strings.HasSuffix(name, "_LIST") {
			kind = refList
		}
		out = append(out, token{name: name, kind: kind, ref: true})
		i += n
	}
	flush()
	return out, nil
}

func readRef(s string) (string, int, error) {
	if len(s) < 2 || s[0] != '$' {
		return "", 0, fmt.Errorf("invalid $ reference")
	}
	if s[1] == '{' {
		end := strings.IndexByte(s, '}')
		if end < 0 {
			return "", 0, fmt.Errorf("unclosed ${} reference")
		}
		name := s[2:end]
		if !validName(name) {
			return "", 0, fmt.Errorf("invalid variable %q", name)
		}
		return name, end + 1, nil
	}
	j := 1
	if j >= len(s) || s[j] < 'A' || s[j] > 'Z' {
		return "", 0, fmt.Errorf("invalid $ reference")
	}
	j++
	for j < len(s) && (s[j] == '_' || (s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= '0' && s[j] <= '9')) {
		j++
	}
	return s[1:j], j, nil
}

func validName(name string) bool {
	if name == "" || name[0] < 'A' || name[0] > 'Z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if c != '_' && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func stripOptional(arg string) (string, bool, error) {
	if strings.HasPrefix(arg, "??") {
		return arg[1:], false, nil
	}
	if strings.HasPrefix(arg, "?") {
		return arg[1:], true, nil
	}
	return arg, false, nil
}

func refsOf(tokens []token) []token {
	var out []token
	for _, t := range tokens {
		if t.ref {
			out = append(out, t)
		}
	}
	return out
}

func isWholeList(arg string, tokens []token) bool {
	refs := refsOf(tokens)
	if len(refs) != 1 || refs[0].kind != refList {
		return false
	}
	return arg == "$"+refs[0].name || arg == "${"+refs[0].name+"}"
}

// CheckArg validates one argument against the plugin and its scopes.
func CheckArg(plugin string, arg string, workdir, multi bool, provided map[string]map[string]bool, scopes []string, rowVars map[string]bool) error {
	body, optional, err := stripOptional(arg)
	if err != nil {
		return err
	}
	tokens, err := ParseTemplate(body)
	if err != nil {
		return fmt.Errorf("%s: %v", plugin, err)
	}
	refs := refsOf(tokens)
	if isWholeList(body, tokens) {
		if !multi {
			return fmt.Errorf("%s: %s is allowed only with multi: true", plugin, refs[0].name)
		}
		base := strings.TrimSuffix(refs[0].name, "_LIST")
		if err := checkName(plugin, base, optional, provided, scopes, rowVars, multi, workdir, false); err != nil {
			return err
		}
		return nil
	}
	for _, r := range refs {
		if r.kind == refList {
			return fmt.Errorf("%s: %s must be the whole argument", plugin, r.name)
		}
		if err := checkName(plugin, r.name, optional, provided, scopes, rowVars, multi, workdir, false); err != nil {
			return err
		}
	}
	return nil
}

// CheckEnv validates one env value.
func CheckEnv(plugin, value string, workdir, multi bool, provided map[string]map[string]bool, scopes []string, rowVars map[string]bool) error {
	if strings.HasPrefix(value, "?") {
		return fmt.Errorf("%s: ? is not allowed in env values", plugin)
	}
	tokens, err := ParseTemplate(value)
	if err != nil {
		return fmt.Errorf("%s: %v", plugin, err)
	}
	for _, r := range refsOf(tokens) {
		if r.kind == refList {
			return fmt.Errorf("%s: %s is not allowed in env values", plugin, r.name)
		}
		if err := checkName(plugin, r.name, false, provided, scopes, rowVars, multi, workdir, true); err != nil {
			return err
		}
	}
	return nil
}

func checkName(plugin, name string, optional bool, provided map[string]map[string]bool, scopes []string, rowVars map[string]bool, multi, workdir, env bool) error {
	_ = env
	if name == "WORKDIR" && !workdir {
		return fmt.Errorf("%s: $WORKDIR requires workdir: true", plugin)
	}
	if multi && rowVars[name] {
		return fmt.Errorf("%s: $%s is a row variable and cannot be used with multi: true", plugin, name)
	}
	have := 0
	for _, sc := range scopes {
		if provided[sc][name] {
			have++
		}
	}
	if have == 0 {
		return fmt.Errorf("%s: $%s is not provided by any of its scopes", plugin, name)
	}
	if have != len(scopes) && !optional {
		return fmt.Errorf("%s: $%s is not provided by every scope", plugin, name)
	}
	return nil
}

// ExpandArg expands one argument. A dropped optional argument returns nil, nil.
func ExpandArg(chord, plugin, arg string, vars map[string]string, lists map[string][]string) ([]string, error) {
	body, optional, _ := stripOptional(arg)
	tokens, err := ParseTemplate(body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %v", FormatChord(chord), plugin, err)
	}
	if isWholeList(body, tokens) {
		name := refsOf(tokens)[0].name
		vals := lists[name]
		if len(vals) == 0 && optional {
			return nil, nil
		}
		out := make([]string, len(vals))
		copy(out, vals)
		return out, nil
	}
	var b strings.Builder
	empty := ""
	for _, t := range tokens {
		if !t.ref {
			b.WriteString(t.lit)
			continue
		}
		v := vars[t.name]
		if v == "" {
			empty = t.name
		}
		b.WriteString(v)
	}
	if empty != "" {
		if optional {
			return nil, nil
		}
		return nil, fmt.Errorf("%s %s: $%s is empty", FormatChord(chord), plugin, empty)
	}
	return []string{b.String()}, nil
}

// ExpandEnv expands one env value.
func ExpandEnv(chord, plugin, value string, vars map[string]string) (string, error) {
	tokens, err := ParseTemplate(value)
	if err != nil {
		return "", fmt.Errorf("%s %s: %v", FormatChord(chord), plugin, err)
	}
	var b strings.Builder
	for _, t := range tokens {
		if !t.ref {
			b.WriteString(t.lit)
			continue
		}
		v := vars[t.name]
		if v == "" {
			return "", fmt.Errorf("%s %s: $%s is empty", FormatChord(chord), plugin, t.name)
		}
		b.WriteString(v)
	}
	return b.String(), nil
}

func NamesIn(s string) []string {
	tokens, err := ParseTemplate(s)
	if err != nil {
		return nil
	}
	var out []string
	for _, t := range refsOf(tokens) {
		out = append(out, t.name)
	}
	return out
}
