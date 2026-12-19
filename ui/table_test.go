package ui

import (
	"testing"

	"github.com/rakeshavasarala/tui9s/config"
	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/rakeshavasarala/tui9s/testkit"
	"github.com/stretchr/testify/require"
)

func TestTableSelectionAndMarks(t *testing.T) {
	_ = testkit.NewScreen(t, 80, 24)
	tbl := NewTable(config.DefaultSkin())
	rows := []resource.Row{
		{Key: "example-repo-local", Cells: []string{"example-repo-local", "LOCAL"}},
		{Key: "artifactory-build-info", Cells: []string{"artifactory-build-info", "LOCAL"}},
	}
	tbl.SetData([]resource.Column{{Name: "KEY"}, {Name: "TYPE"}}, rows, "example-repo-local")
	got, ok := tbl.SelectedRow()
	require.True(t, ok)
	require.Equal(t, "example-repo-local", got.Key)
	tbl.ToggleMark()
	tbl.SetData([]resource.Column{{Name: "KEY"}, {Name: "TYPE"}}, rows, "example-repo-local")
	require.Len(t, tbl.Marked(), 1)
	require.Equal(t, "*example-repo-local", tbl.GetCell(1, 0).Text)
	tbl.ClearMarks()
	require.Empty(t, tbl.Marked())
}
