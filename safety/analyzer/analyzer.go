package analyzer

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var allowPost string

var Analyzer = &analysis.Analyzer{
	Name: "tuisafety",
	Doc:  "reports write HTTP methods and tview/tcell imports in resource packages",
	Run:  run,
}

func init() {
	Analyzer.Flags.StringVar(&allowPost, "allow-post", "", "comma-separated path substrings allowed to mention http.MethodPost")
}

func run(pass *analysis.Pass) (any, error) {
	allowed := splitAllow(allowPost)

	for _, f := range pass.Files {
		path := pass.Fset.File(f.Pos()).Name()
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if p == "github.com/rivo/tview" || strings.HasPrefix(p, "github.com/gdamore/tcell") {
				pass.Reportf(imp.Pos(), "%s imports tview/tcell", path)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok || ident.Name != "http" {
				return true
			}
			switch sel.Sel.Name {
			case "MethodDelete", "MethodPut":
				pass.Reportf(sel.Pos(), "%s contains a write method; writes belong in the mutate gate", filepath.Base(path))
			case "MethodPost":
				if !postAllowed(path, allowed) {
					pass.Reportf(sel.Pos(), "%s contains POST; reads that POST belong in the client", filepath.Base(path))
				}
			}
			return true
		})
		_ = token.NoPos
	}
	return nil, nil
}

func splitAllow(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func postAllowed(path string, allowed []string) bool {
	for _, a := range allowed {
		if strings.Contains(path, a) {
			return true
		}
	}
	return false
}
