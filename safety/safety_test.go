package safety

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/stretchr/testify/require"
)

func TestGateReadOnly(t *testing.T) {
	g := Gate{ReadOnly: true}
	require.Error(t, g.Check(true, "delete"))
	require.NoError(t, g.Check(false, "describe"))
	require.Error(t, g.AllowWrite("DELETE"))
	g.ReadOnly = false
	require.NoError(t, g.AllowWrite("DELETE"))
	require.Error(t, g.AllowWrite("GET"))
}

func TestNeedsTypedConfirm(t *testing.T) {
	require.True(t, NeedsTypedConfirm(resource.ConfirmType, 1))
	require.True(t, NeedsTypedConfirm(resource.ConfirmYesNo, 2))
	require.False(t, NeedsTypedConfirm(resource.ConfirmYesNo, 1))
}

func TestAppendAudit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	require.NoError(t, AppendAudit(path, AuditEntry{Context: "lab", User: "admin", Method: "DELETE", Path: "/x", Status: 204, Summary: "delete"}))
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(b), "method=DELETE")
}
