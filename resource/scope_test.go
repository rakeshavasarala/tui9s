package resource

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScopeKeyIncludesLevelsAndFilters(t *testing.T) {
	a := Scope{Levels: map[string]string{"repo": "r", "path": "p"}, Filter: map[string]string{"severity": "High"}}
	b := Scope{Levels: map[string]string{"path": "p", "repo": "r"}, Filter: map[string]string{"severity": "High"}}
	require.Equal(t, a.Key(), b.Key())
	c := a.WithFilter("severity", "Low")
	require.NotEqual(t, a.Key(), c.Key())
	require.Equal(t, "r", a.Get("repo"))
	require.Equal(t, "High", a.FilterValue("severity"))
}

func TestFilterActionsReadOnly(t *testing.T) {
	actions := []Action{
		{Binding: "d", Name: "describe"},
		{Binding: "ctrl-d", Name: "delete", Mutates: true},
	}
	got := FilterActions(actions, Capabilities{ReadOnly: true, WritesEnabled: false})
	require.Len(t, got, 1)
	require.Equal(t, "d", got[0].Binding)
}

func TestFormatBytes(t *testing.T) {
	require.Equal(t, "1.0 KiB", FormatBytes(1024))
	require.Equal(t, int64(1024*1024), ParseSize("1 MiB"))
}
