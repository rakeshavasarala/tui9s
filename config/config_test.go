package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPathsHonourXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-config")
	t.Setenv("XDG_STATE_HOME", "/tmp/xdg-state")
	p := NewPaths("jf9s")
	require.Equal(t, "/tmp/xdg-config/jf9s", p.ConfigDir())
	require.Equal(t, "/tmp/xdg-state/jf9s", p.StateDir())
	require.Equal(t, "/tmp/xdg-config/jf9s/hotkeys.yaml", p.HotkeysFile())
	require.Equal(t, "/tmp/xdg-config/jf9s/plugins.yaml", p.PluginsFile())
	require.Equal(t, "/tmp/xdg-config/jf9s/plugins.d", p.PluginsDir())
	az := NewPaths("az9s")
	require.Equal(t, "/tmp/xdg-config/az9s", az.ConfigDir())
}

func TestLoadSkinAndHotkeys(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	p := NewPaths("jf9s")
	require.NoError(t, os.MkdirAll(p.SkinsDir(), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(p.SkinsDir(), "custom.yaml"), []byte("fg: aqua\nbg: black\n"), 0o644))
	require.Equal(t, "aqua", LoadSkin(p, "custom").Fg)
	require.Equal(t, "navy", LoadSkin(p, "light").Header)
	require.NoError(t, os.WriteFile(p.HotkeysFile(), []byte("f: /\n"), 0o644))
	require.Equal(t, "/", LoadHotkeys(p)["f"])
	require.Equal(t, "repos", ResolveAlias(map[string]string{"r": "repos"}, "r"))
}

func TestSetupLogger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	logger, closer, err := SetupLogger(path, "debug")
	require.NoError(t, err)
	logger.Info("ok")
	require.NoError(t, closer.Close())
	_, err = os.Stat(path)
	require.NoError(t, err)
}
