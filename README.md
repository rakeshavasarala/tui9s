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
- `testkit` screen, golden, clock, and fixture helpers

tui9s does not import JFrog or Azure packages.

## Versioning

Releases use semver tags. Tools pin a version.

## License

Apache-2.0
