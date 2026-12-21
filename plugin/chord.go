package plugin

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

// ParseChord normalises Alt-X / ctrl-t to alt-x / ctrl-t.
func ParseChord(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty shortCut")
	}
	lower := strings.ToLower(s)
	var prefix string
	switch {
	case strings.HasPrefix(lower, "alt-"):
		prefix = "alt-"
		lower = strings.TrimPrefix(lower, "alt-")
	case strings.HasPrefix(lower, "ctrl-"):
		prefix = "ctrl-"
		lower = strings.TrimPrefix(lower, "ctrl-")
	default:
		return "", fmt.Errorf("shortCut %q must be Alt-<k> or Ctrl-<k>", s)
	}
	if len(lower) != 1 {
		return "", fmt.Errorf("shortCut %q must end with one letter or digit", s)
	}
	r := rune(lower[0])
	if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return "", fmt.Errorf("shortCut %q must end with one letter or digit", s)
	}
	if unicode.IsLetter(r) && (r < 'a' || r > 'z') {
		return "", fmt.Errorf("shortCut %q must end with one letter or digit", s)
	}
	return prefix + string(r), nil
}

func FormatChord(chord string) string {
	chord, err := ParseChord(chord)
	if err != nil {
		return chord
	}
	parts := strings.SplitN(chord, "-", 2)
	if len(parts) != 2 {
		return chord
	}
	switch parts[0] {
	case "alt":
		return "Alt-" + parts[1]
	case "ctrl":
		return "Ctrl-" + parts[1]
	}
	return chord
}

// ChordFromEvent maps a tcell key to a plugin chord.
func ChordFromEvent(ev *tcell.EventKey) (string, bool) {
	if ev == nil {
		return "", false
	}
	mod := ev.Modifiers()
	if ev.Key() == tcell.KeyRune {
		r := unicode.ToLower(ev.Rune())
		if mod&tcell.ModAlt != 0 && mod&tcell.ModCtrl == 0 {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return "alt-" + string(r), true
			}
		}
		return "", false
	}
	if mod&tcell.ModAlt != 0 {
		return "", false
	}
	if r, ok := ctrlLetter(ev.Key()); ok {
		return "ctrl-" + string(r), true
	}
	return "", false
}

func ctrlLetter(key tcell.Key) (rune, bool) {
	switch key {
	case tcell.KeyCtrlA:
		return 'a', true
	case tcell.KeyCtrlB:
		return 'b', true
	case tcell.KeyCtrlC:
		return 'c', true
	case tcell.KeyCtrlD:
		return 'd', true
	case tcell.KeyCtrlE:
		return 'e', true
	case tcell.KeyCtrlF:
		return 'f', true
	case tcell.KeyCtrlG:
		return 'g', true
	case tcell.KeyCtrlK:
		return 'k', true
	case tcell.KeyCtrlL:
		return 'l', true
	case tcell.KeyCtrlN:
		return 'n', true
	case tcell.KeyCtrlO:
		return 'o', true
	case tcell.KeyCtrlP:
		return 'p', true
	case tcell.KeyCtrlQ:
		return 'q', true
	case tcell.KeyCtrlR:
		return 'r', true
	case tcell.KeyCtrlT:
		return 't', true
	case tcell.KeyCtrlU:
		return 'u', true
	case tcell.KeyCtrlV:
		return 'v', true
	case tcell.KeyCtrlW:
		return 'w', true
	case tcell.KeyCtrlX:
		return 'x', true
	case tcell.KeyCtrlY:
		return 'y', true
	}
	return 0, false
}

func reservedSet(extra []string) map[string]bool {
	out := map[string]bool{}
	for _, c := range append(CoreReserved(), extra...) {
		n, err := ParseChord(c)
		if err == nil {
			out[n] = true
		}
	}
	return out
}
