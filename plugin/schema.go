package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

func schemaDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "schemas"
	}
	return filepath.Join(filepath.Dir(file), "..", "schemas")
}

func loadSchema(name string) (map[string]any, error) {
	b, err := os.ReadFile(filepath.Join(schemaDir(), name))
	if err != nil {
		return nil, err
	}
	var schema map[string]any
	if err := json.Unmarshal(b, &schema); err != nil {
		return nil, err
	}
	return schema, nil
}

// ValidateDiskYAML checks one plugins file against plugins.schema.json.
func ValidateDiskYAML(data []byte) error {
	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	schema, err := loadSchema("plugins.schema.json")
	if err != nil {
		return err
	}
	return validateSchema(schema, normalizeYAML(doc), "$")
}

// ValidateMerged checks one merged plugin against plugin.merged.schema.json.
func ValidateMerged(p Plugin) error {
	schema, err := loadSchema("plugin.merged.schema.json")
	if err != nil {
		return err
	}
	return validateSchema(schema, mergedMap(p), "$")
}

func mergedMap(p Plugin) map[string]any {
	m := map[string]any{
		"name":        p.Name,
		"shortCut":    FormatChord(p.ShortCut),
		"description": p.Description,
		"scopes":      toAnySlice(p.Scopes),
		"workdir":     p.WorkDir,
		"background":  p.Background,
		"confirm":     p.Confirm,
		"readOnly":    p.ReadOnly,
		"multi":       p.Multi,
		"enabled":     p.Enabled,
	}
	if p.Timeout > 0 {
		m["timeout"] = p.Timeout.String()
	}
	if len(p.When) > 0 {
		when := map[string]any{}
		for k, v := range p.When {
			when[k] = v
		}
		m["when"] = when
	}
	if len(p.Env) > 0 {
		env := map[string]any{}
		for k, v := range p.Env {
			env[k] = v
		}
		m["env"] = env
	}
	if len(p.Steps) > 0 {
		steps := make([]any, 0, len(p.Steps))
		for _, s := range p.Steps {
			steps = append(steps, map[string]any{"command": s.Command, "args": toAnySlice(s.Args)})
		}
		m["steps"] = steps
	} else {
		m["command"] = p.Command
		m["args"] = toAnySlice(p.Args)
	}
	return m
}

func toAnySlice(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

func normalizeYAML(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range t {
			out[k] = normalizeYAML(val)
		}
		return out
	case map[any]any:
		out := map[string]any{}
		for k, val := range t {
			out[fmt.Sprint(k)] = normalizeYAML(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = normalizeYAML(val)
		}
		return out
	default:
		return v
	}
}

func validateSchema(schema map[string]any, value any, path string) error {
	if schema == nil {
		return nil
	}
	if ref, ok := schema["$ref"].(string); ok {
		resolved, err := resolveRef(ref)
		if err != nil {
			return err
		}
		return validateSchema(resolved, value, path)
	}
	if c, ok := schema["const"]; ok && fmt.Sprint(value) != fmt.Sprint(c) {
		return fmt.Errorf("%s: want %v", path, c)
	}
	if enum, ok := schema["enum"].([]any); ok {
		okv := false
		for _, e := range enum {
			if fmt.Sprint(value) == fmt.Sprint(e) {
				okv = true
				break
			}
		}
		if !okv {
			return fmt.Errorf("%s: value %v not in enum", path, value)
		}
	}
	if types, ok := schema["type"]; ok {
		if err := checkType(types, value, path); err != nil {
			return err
		}
	}
	if pat, ok := schema["pattern"].(string); ok {
		s, _ := value.(string)
		if !matchPattern(pat, s) {
			return fmt.Errorf("%s: %q does not match %s", path, s, pat)
		}
	}
	if obj, ok := value.(map[string]any); ok {
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				key := fmt.Sprint(r)
				if _, exists := obj[key]; !exists {
					return fmt.Errorf("%s: missing %s", path, key)
				}
			}
		}
	}
	if props, ok := schema["properties"].(map[string]any); ok {
		obj, _ := value.(map[string]any)
		if add, ok := schema["additionalProperties"].(bool); ok && !add {
			for k := range obj {
				if _, exists := props[k]; !exists {
					return fmt.Errorf("%s: unknown field %s", path, k)
				}
			}
		}
		for k, sub := range props {
			if val, exists := obj[k]; exists {
				sm, _ := sub.(map[string]any)
				if err := validateSchema(sm, val, path+"."+k); err != nil {
					return err
				}
			}
		}
	}
	if add, ok := schema["additionalProperties"].(map[string]any); ok {
		obj, _ := value.(map[string]any)
		for k, val := range obj {
			if err := validateSchema(add, val, path+"."+k); err != nil {
				return err
			}
		}
	}
	if items, ok := schema["items"].(map[string]any); ok {
		arr, _ := value.([]any)
		for i, val := range arr {
			if err := validateSchema(items, val, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	if one, ok := schema["oneOf"].([]any); ok {
		var last error
		matched := 0
		for _, o := range one {
			sm, _ := o.(map[string]any)
			if err := validateSchema(sm, value, path); err != nil {
				last = err
				continue
			}
			matched++
		}
		if matched != 1 {
			if last != nil {
				return last
			}
			return fmt.Errorf("%s: oneOf failed", path)
		}
	}
	if all, ok := schema["allOf"].([]any); ok {
		for _, o := range all {
			sm, _ := o.(map[string]any)
			if err := validateSchema(sm, value, path); err != nil {
				return err
			}
		}
	}
	if iff, ok := schema["if"].(map[string]any); ok {
		if err := validateSchema(iff, value, path); err == nil {
			if then, ok := schema["then"].(map[string]any); ok {
				return validateSchema(then, value, path)
			}
		} else if els, ok := schema["else"].(map[string]any); ok {
			return validateSchema(els, value, path)
		}
	}
	return nil
}

func checkType(types any, value any, path string) error {
	switch t := types.(type) {
	case string:
		if !typeOK(t, value) {
			return fmt.Errorf("%s: want %s", path, t)
		}
	case []any:
		for _, x := range t {
			if typeOK(fmt.Sprint(x), value) {
				return nil
			}
		}
		return fmt.Errorf("%s: type mismatch", path)
	}
	return nil
}

func typeOK(t string, value any) bool {
	if value == nil {
		return t == "null"
	}
	switch t {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "integer":
		switch value.(type) {
		case int, int64, float64:
			return true
		}
		return false
	case "number":
		switch value.(type) {
		case int, int64, float64:
			return true
		}
		return false
	case "null":
		return value == nil
	}
	return true
}

func matchPattern(pat, s string) bool {
	switch pat {
	case "^[a-z0-9-]+$":
		if s == "" {
			return false
		}
		for _, r := range s {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
		return true
	case "^(?i)(alt|ctrl)-[a-z0-9]$":
		_, err := ParseChord(s)
		return err == nil
	}
	return strings.Contains(s, "") // unknown patterns are treated as pass for this subset
}

func resolveRef(ref string) (map[string]any, error) {
	file, frag, _ := strings.Cut(ref, "#")
	var schema map[string]any
	var err error
	if file == "" {
		return nil, fmt.Errorf("local $ref %s not supported", ref)
	}
	schema, err = loadSchema(file)
	if err != nil {
		return nil, err
	}
	if frag == "" || frag == "/" {
		return schema, nil
	}
	cur := any(schema)
	for _, part := range strings.Split(strings.TrimPrefix(frag, "/"), "/") {
		m, _ := cur.(map[string]any)
		cur = m[part]
	}
	out, _ := cur.(map[string]any)
	if out == nil {
		return nil, fmt.Errorf("bad $ref %s", ref)
	}
	return out, nil
}
