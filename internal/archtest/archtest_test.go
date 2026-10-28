// Пакет archtest проверяет запреты импортов между слоями DDD (AGENTS.md) через go list -deps.
package archtest

import (
	"os/exec"
	"strings"
	"testing"
)

const mod = "github.com/dv-proj/ledger-it/"

type rule struct {
	layer  string   // шаблон пакетов
	banned []string // запрещённые пути (сами и всё под ними)
}

var rules = []rule{
	{"./internal/domain/...", []string{
		"database/sql", "modernc.org/sqlite", mod + "gen", "net/http",
		mod + "internal/app", mod + "internal/infra", mod + "internal/api", mod + "internal/platform",
	}},
	{"./internal/app/...", []string{"database/sql", mod + "gen"}},
	{"./internal/infra/...", []string{mod + "gen"}},
	{"./internal/api/jsonrpc/...", []string{"database/sql"}},
}

func TestLayerImports(t *testing.T) {
	for _, r := range rules {
		t.Run(r.layer, func(t *testing.T) {
			pkgs := list(t, r.layer, "{{.ImportPath}}")
			if len(pkgs) == 0 {
				t.Fatalf("no packages for %s", r.layer)
			}
			for _, pkg := range pkgs {
				for _, dep := range list(t, pkg, "{{range .Deps}}{{.}}\n{{end}}") {
					for _, b := range r.banned {
						if dep == b || strings.HasPrefix(dep, b+"/") {
							t.Errorf("%s imports banned %s", pkg, dep)
						}
					}
				}
			}
		})
	}
}

func list(t *testing.T, pattern, format string) []string {
	t.Helper()
	cmd := exec.Command("go", "list", "-f", format, pattern)
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pattern, err)
	}
	var res []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			res = append(res, l)
		}
	}
	return res
}
