package plugin

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"
)

func TestParseChord(t *testing.T) {
	got, err := ParseChord("Alt-X")
	require.NoError(t, err)
	require.Equal(t, "alt-x", got)
	got, err = ParseChord("ctrl-t")
	require.NoError(t, err)
	require.Equal(t, "ctrl-t", got)
	_, err = ParseChord("x")
	require.Error(t, err)
	_, err = ParseChord("Shift-x")
	require.Error(t, err)
}

func TestChordFromEventAltAndCtrl(t *testing.T) {
	ev := tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModAlt)
	got, ok := ChordFromEvent(ev)
	require.True(t, ok)
	require.Equal(t, "alt-x", got)

	ev = tcell.NewEventKey(tcell.KeyCtrlT, 0, tcell.ModCtrl)
	got, ok = ChordFromEvent(ev)
	require.True(t, ok)
	require.Equal(t, "ctrl-t", got)

	ev = tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModNone)
	_, ok = ChordFromEvent(ev)
	require.False(t, ok)
}
