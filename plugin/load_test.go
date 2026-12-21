package plugin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rakeshavasarala/tui9s/resource"
	"github.com/stretchr/testify/require"
)

type stubProvider struct {
	names []string
	scope []string
}

func (s stubProvider) VarNames() []string { return s.names }
func (s stubProvider) ScopeVarNames() []string {
	return s.scope
}
func (s stubProvider) Vars(scope resource.Scope, r *resource.Row) map[string]string {
	return map[string]string{}
}

func treeViews() []View {
	return []View{
		{Name: "tree", Aliases: []string{"ls"}, Columns: []resource.Column{{Name: "NAME"}, {Name: "KIND"}}, Provider: stubProvider{names: []string{"ITEM_REF", "KIND", "REPO"}, scope: []string{"REPO"}}},
		{Name: "describe", Aliases: []string{"item"}, Columns: []resource.Column{{Name: "FIELD"}}},
		{Name: "buildruns", Columns: []resource.Column{{Name: "NUMBER"}}, Provider: stubProvider{names: []string{"BUILD", "BUILD_NUMBER", "PROJECT"}, scope: []string{"BUILD", "PROJECT"}}},
		{Name: "repos", Columns: []resource.Column{{Name: "KEY"}}, Provider: stubProvider{names: []string{"REPO"}}},
		{Name: "plugins", Columns: []resource.Column{{Name: "NAME"}}},
		{Name: "runs", Columns: []resource.Column{{Name: "NAME"}}},
	}
}

func TestLoadMergeAndDisable(t *testing.T) {
	dir := t.TempDir()
	defaults := []byte(`
plugins:
  xray-build-scan:
    shortCut: Alt-x
    description: Xray scan
    scopes: [buildruns]
    command: jf
    args: [build-scan, "$BUILD", "$BUILD_NUMBER", --vuln, "?--project=$PROJECT"]
    background: true
    readOnly: true
`)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(`
plugins:
  xray-build-scan: {enabled: false}
`), 0o644))
	cat := Load(LoadOptions{Defaults: defaults, ConfigDir: dir, Views: treeViews(), AppVars: []string{"URL"}})
	require.Empty(t, cat.Plugins)
	require.Equal(t, "disabled", cat.Records[len(cat.Records)-1].Status)
}

func TestLoadOneFieldShortcutOverlay(t *testing.T) {
	dir := t.TempDir()
	defaults := []byte(`
plugins:
  xray-build-scan:
    shortCut: Alt-x
    description: Xray scan
    scopes: [buildruns]
    command: jf
    args: [build-scan, "$BUILD"]
    background: true
    readOnly: true
`)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(`
plugins:
  xray-build-scan: {shortCut: Alt-b}
`), 0o644))
	cat := Load(LoadOptions{Defaults: defaults, ConfigDir: dir, Views: treeViews()})
	require.Len(t, cat.Plugins, 1)
	require.Equal(t, "alt-b", cat.Plugins[0].ShortCut)
	require.NoError(t, ValidateMerged(cat.Plugins[0]))
}

func TestLoadAliasAndAll(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(`
plugins:
  info:
    shortCut: Alt-i
    description: info
    scopes: [ls]
    when: {kind: file}
    command: echo
    args: ["$ITEM_REF"]
    background: true
    readOnly: true
  everywhere:
    shortCut: Alt-e
    description: all views
    scopes: [all]
    command: echo
    readOnly: true
`), 0o644))
	cat := Load(LoadOptions{ConfigDir: dir, Views: treeViews()})
	require.Len(t, cat.Plugins, 2)
	by := map[string]Plugin{}
	for _, p := range cat.Plugins {
		by[p.Name] = p
	}
	require.Equal(t, []string{"tree"}, by["info"].Scopes)
	require.NotContains(t, by["everywhere"].Scopes, "plugins")
	require.NotContains(t, by["everywhere"].Scopes, "runs")
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(`
plugins:
  bad-field:
    shortCut: Alt-z
    description: x
    scopes: [tree]
    command: echo
    nope: 1
  bad-scope:
    shortCut: Alt-y
    description: x
    scopes: [nope]
    command: echo
  reserved:
    shortCut: Ctrl-r
    description: x
    scopes: [tree]
    command: echo
  both:
    shortCut: Alt-q
    description: x
    scopes: [tree]
    command: echo
    steps:
      - command: echo
  timeout-fg:
    shortCut: Alt-t
    description: x
    scopes: [tree]
    command: echo
    timeout: 1s
  when-all:
    shortCut: Alt-w
    description: x
    scopes: [all]
    when: {kind: file}
    command: echo
  when-describe:
    shortCut: Alt-d
    description: x
    scopes: [item]
    when: {kind: file}
    command: echo
  workdir-missing:
    shortCut: Alt-k
    description: x
    scopes: [tree]
    command: echo
    args: ["$WORKDIR"]
`), 0o644))
	cat := Load(LoadOptions{ConfigDir: dir, Views: treeViews()})
	require.Empty(t, cat.Plugins)
	require.GreaterOrEqual(t, len(cat.Records), 8)
	for _, r := range cat.Records {
		require.Equal(t, "error", r.Status, r.Error)
		require.Contains(t, r.Error, "plugins.yaml")
	}
}

func TestLoadEnvNullAndCommandClearsSteps(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "plugins.d"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(`
plugins:
  demo:
    shortCut: Alt-m
    description: demo
    scopes: [tree]
    steps:
      - command: echo
        args: [one]
    env:
      KEEP: a
      DROP: b
    readOnly: true
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.d", "a.yaml"), []byte(`
plugins:
  demo:
    command: echo
    env:
      DROP: null
      KEEP: c
`), 0o644))
	cat := Load(LoadOptions{ConfigDir: dir, Views: treeViews()})
	require.Len(t, cat.Plugins, 1)
	require.Equal(t, "echo", cat.Plugins[0].Command)
	require.Empty(t, cat.Plugins[0].Steps)
	require.Equal(t, "c", cat.Plugins[0].Env["KEEP"])
	_, ok := cat.Plugins[0].Env["DROP"]
	require.False(t, ok)
}

func TestLoadWhenClearedAndSharedChord(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(`
plugins:
  a:
    shortCut: Alt-a
    description: a
    scopes: [tree]
    when: {kind: file}
    command: echo
    readOnly: true
  b:
    shortCut: Alt-a
    description: b
    scopes: [repos]
    command: echo
    args: ["$REPO"]
    readOnly: true
`), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "plugins.d"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.d", "z.yaml"), []byte(`
plugins:
  a:
    when: {}
`), 0o644))
	cat := Load(LoadOptions{ConfigDir: dir, Views: treeViews()})
	require.Len(t, cat.Plugins, 2)
	for _, p := range cat.Plugins {
		if p.Name == "a" {
			require.Empty(t, p.When)
		}
	}
}

func TestLoadListsReplaced(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(`
plugins:
  demo:
    shortCut: Alt-m
    description: demo
    scopes: [tree]
    command: echo
    args: [one, two]
    readOnly: true
`), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "plugins.d"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugins.d", "a.yaml"), []byte(`
plugins:
  demo:
    args: [three]
`), 0o644))
	cat := Load(LoadOptions{ConfigDir: dir, Views: treeViews()})
	require.Equal(t, []string{"three"}, cat.Plugins[0].Args)
}

func TestSpecExamplesValidate(t *testing.T) {
	examples := [][]byte{
		[]byte(`
plugins:
  storage-info:
    shortCut: Alt-i
    description: Storage info via jf api
    scopes: [tree]
    when: {kind: file}
    command: jf
    args: [api, "/artifactory/api/storage/$ITEM_REF"]
    background: true
    readOnly: true
  xray-build-scan: {shortCut: Alt-b}
`),
		[]byte(`
plugins:
  bastion-ssh:
    shortCut: Alt-s
    description: SSH via Bastion
    scopes: [vm]
    command: az
    args: [network, bastion, ssh, --name, hub-bastion, --resource-group, hub-rg,
           --target-resource-id, "$RESOURCE_ID", --auth-type, AAD,
           --subscription, "$SUBSCRIPTION_ID"]
    readOnly: true
  aks-rollout-restart:
    shortCut: Ctrl-t
    description: Restart all deployments in the default namespace
    scopes: [aks]
    workdir: true
    steps:
      - command: az
        args: [aks, get-credentials, -n, "$NAME", -g, "$RESOURCE_GROUP",
               --subscription, "$SUBSCRIPTION_ID", --file, "$WORKDIR/kubeconfig"]
      - command: kubectl
        args: [--kubeconfig, "$WORKDIR/kubeconfig", -n, default, rollout, restart, deployment]
`),
		[]byte(`
plugins:
  xray-build-scan: {enabled: false}
`),
		[]byte(`
plugins:
  xray-build-scan:
    shortCut: Alt-x
    description: Xray scan of this build (jf build-scan)
    scopes: [buildruns]
    command: jf
    args: [build-scan, "$BUILD", "$BUILD_NUMBER", --vuln, "?--project=$PROJECT"]
    background: true
    readOnly: true
`),
	}
	for i, ex := range examples {
		require.NoError(t, ValidateDiskYAML(ex), i)
	}
}
