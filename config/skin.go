package config

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Skin struct {
	Fg         string `yaml:"fg"`
	Bg         string `yaml:"bg"`
	Header     string `yaml:"header"`
	Border     string `yaml:"border"`
	Title      string `yaml:"title"`
	SelectedFg string `yaml:"selectedFg"`
	SelectedBg string `yaml:"selectedBg"`
	Error      string `yaml:"error"`
	Hint       string `yaml:"hint"`
}

func DefaultSkin() Skin {
	return Skin{
		Fg: "white", Bg: "black", Header: "aqua", Border: "blue",
		Title: "aqua", SelectedFg: "black", SelectedBg: "aqua",
		Error: "red", Hint: "yellow",
	}
}

func LightSkin() Skin {
	return Skin{
		Fg: "black", Bg: "white", Header: "navy", Border: "blue",
		Title: "navy", SelectedFg: "white", SelectedBg: "navy",
		Error: "maroon", Hint: "olive",
	}
}

func LoadSkin(paths Paths, name string) Skin {
	if os.Getenv("NO_COLOR") != "" {
		return Skin{Fg: "white", Bg: "black", Header: "white", Border: "white", Title: "white", SelectedFg: "black", SelectedBg: "white", Error: "white", Hint: "white"}
	}
	if name == "light" {
		return LightSkin()
	}
	candidates := []string{
		filepath.Join("skins", name+".yaml"),
		filepath.Join(paths.SkinsDir(), name+".yaml"),
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var s Skin
		if yaml.Unmarshal(data, &s) == nil {
			return s
		}
	}
	return DefaultSkin()
}
