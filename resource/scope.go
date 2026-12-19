package resource

import (
	"sort"
	"strings"
)

// Scope is a product-neutral location: named levels plus a filter map.
// jf9s uses context/project/repo/path (and build/buildNo/query).
// az9s uses tenant/subscription/resourceGroup/resource.
type Scope struct {
	Levels map[string]string
	Filter map[string]string
}

func NewScope(levels map[string]string) Scope {
	return Scope{Levels: cloneMap(levels)}
}

func (s Scope) Get(level string) string {
	if s.Levels == nil {
		return ""
	}
	return s.Levels[level]
}

func (s Scope) Clone() Scope {
	return Scope{Levels: cloneMap(s.Levels), Filter: cloneMap(s.Filter)}
}

func (s Scope) With(level, value string) Scope {
	out := s.Clone()
	if out.Levels == nil {
		out.Levels = map[string]string{}
	}
	if value == "" {
		delete(out.Levels, level)
	} else {
		out.Levels[level] = value
	}
	return out
}

func (s Scope) WithFilter(key, value string) Scope {
	out := s.Clone()
	if out.Filter == nil {
		out.Filter = map[string]string{}
	}
	if value == "" {
		delete(out.Filter, key)
	} else {
		out.Filter[key] = value
	}
	return out
}

func (s Scope) FilterValue(key string) string {
	if s.Filter == nil {
		return ""
	}
	return s.Filter[key]
}

// Key is a stable cache identity covering every level and filter.
func (s Scope) Key() string {
	var b strings.Builder
	writeSorted(&b, s.Levels)
	b.WriteByte('|')
	writeSorted(&b, s.Filter)
	return b.String()
}

func writeSorted(b *strings.Builder, m map[string]string) {
	if len(m) == 0 {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(m[k])
	}
}

func cloneMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
