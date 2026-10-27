package desktop

import (
	"fmt"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
)

func TestErrTextNewerDB(t *testing.T) {
	a := &App{}
	err := fmt.Errorf("open x: %w", sqlite.ErrNewerDB)
	for _, lang := range []string{"RU_ru", "EN_us"} {
		want := i18n.T(lang, "error.newerDb")
		if want == "error.newerDb" || want == "" {
			t.Fatalf("%s: no translation", lang)
		}
	}
	if got := a.errText(err); got == err.Error() {
		t.Fatalf("errText not localized: %q", got)
	}
}
