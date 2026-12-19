package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

func LoadHotkeys(paths Paths) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(paths.HotkeysFile())
	if err != nil {
		data, err = os.ReadFile("hotkeys.yaml")
	}
	if err != nil {
		return out
	}
	_ = yaml.Unmarshal(data, &out)
	return out
}

func ResolveAlias(aliases map[string]string, text string) string {
	if alias, ok := aliases[text]; ok {
		return alias
	}
	return text
}
