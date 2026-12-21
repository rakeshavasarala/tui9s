# tui9s

Shared k9s-style terminal UI core for jf9s and az9s.

tui9s owns tables, keys, dialogs, skins, cache, and safety rules. Product tools supply views, auth, and header fields.

## Packages

- `ui` widgets and chrome
- `app` navigation, commands, and key dispatch
- `resource` view types and generic scope
- `dao` cache, refresh, and paging
- `safety` mutate gate, audit log, and vet analyzer
- `config` XDG paths, skins, hotkeys, aliases, logging
- `plugin` layered `plugins.yaml`, variable expansion, runner, and audit formatting
- `testkit` screen, golden, clock, and fixture helpers
- `schemas` JSON Schemas for plugin files and merged plugins

tui9s does not import JFrog or Azure packages.

## Plugins

Users add custom actions in `~/.config/<tool>/plugins.yaml` and `plugins.d/*.yaml`. Plugins bind `Alt-` or `Ctrl-` chords, expand row variables, and run local commands in the foreground or background. `:plugins` lists what loaded; `:runs` lists recent runs. See `schemas/plugins.schema.json`.

## Versioning

Releases use semver tags. Tools pin a version.

## License

Apache-2.0
