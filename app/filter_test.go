package app

import (
	"testing"

	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/stretchr/testify/require"
)

func TestFilterRows(t *testing.T) {
	rows := []resource.Row{
		{Key: "docker-local", Cells: []string{"docker-local", "LOCAL"}},
		{Key: "maven", Cells: []string{"maven", "LOCAL"}},
	}
	got := FilterRows(rows, "docker")
	require.Len(t, got, 1)
	got = FilterRows(rows, "!docker")
	require.Len(t, got, 1)
	require.Equal(t, "maven", got[0].Key)
}
