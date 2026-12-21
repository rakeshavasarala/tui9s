package config

import (
	"os"
	"path/filepath"
	"strings"
)

type Paths struct {
	App string
}

func NewPaths(app string) Paths {
	return Paths{App: app}
}

func ExpandHome(p string) string {
	if p == "" {
		return p
	}
	if p == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return p
		}
		return home
	}
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return p
		}
		return filepath.Join(home, p[2:])
	}
	return p
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

func (p Paths) ConfigDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, p.App)
	}
	return filepath.Join(homeDir(), ".config", p.App)
}

func (p Paths) StateDir() string {
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		return filepath.Join(xdg, p.App)
	}
	return filepath.Join(homeDir(), ".local", "state", p.App)
}

func (p Paths) ConfigFile() string {
	return filepath.Join(p.ConfigDir(), "config.yaml")
}

func (p Paths) HotkeysFile() string {
	return filepath.Join(p.ConfigDir(), "hotkeys.yaml")
}

func (p Paths) PluginsFile() string {
	return filepath.Join(p.ConfigDir(), "plugins.yaml")
}

func (p Paths) PluginsDir() string {
	return filepath.Join(p.ConfigDir(), "plugins.d")
}

func (p Paths) SkinsDir() string {
	return filepath.Join(p.ConfigDir(), "skins")
}

func (p Paths) DefaultLogFile() string {
	return filepath.Join(p.StateDir(), p.App+".log")
}

func (p Paths) AuditLogFile() string {
	return filepath.Join(p.StateDir(), "audit.log")
}
