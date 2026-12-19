package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rakeshavasarala/tui9s/resource"
)

func FilterRows(rows []resource.Row, filter string) []resource.Row {
	negate := false
	prop := ""
	term := filter
	if strings.HasPrefix(filter, "!") {
		negate = true
		term = strings.TrimPrefix(filter, "!")
	} else if strings.HasPrefix(filter, "-l ") {
		prop = strings.TrimPrefix(filter, "-l ")
		term = prop
	}
	term = strings.ToLower(term)
	var out []resource.Row
	for _, row := range rows {
		hay := strings.ToLower(strings.Join(row.Cells, " "))
		if prop != "" {
			hay = strings.ToLower(row.Key + " " + strings.Join(row.Cells, " "))
		}
		match := strings.Contains(hay, strings.ToLower(strings.TrimPrefix(term, prop)))
		if prop != "" {
			match = strings.Contains(hay, strings.ToLower(prop))
		}
		if negate {
			match = !match
		}
		if match {
			out = append(out, row)
		}
	}
	return out
}

func SortRows(rows []resource.Row, col int, desc bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		var a, b any
		if col < len(rows[i].Sort) {
			a = rows[i].Sort[col]
		}
		if col < len(rows[j].Sort) {
			b = rows[j].Sort[col]
		}
		cmp := compareAny(a, b)
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
}

func compareAny(a, b any) int {
	switch av := a.(type) {
	case int64:
		bv, _ := b.(int64)
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
		return 0
	case int:
		bv, _ := b.(int)
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
		return 0
	case time.Time:
		bv, _ := b.(time.Time)
		if av.Before(bv) {
			return -1
		}
		if av.After(bv) {
			return 1
		}
		return 0
	default:
		as := strings.ToLower(fmt.Sprint(a))
		bs := strings.ToLower(fmt.Sprint(b))
		return strings.Compare(as, bs)
	}
}
