package i18n_test

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

func TestLanguages(t *testing.T) {
	langs := i18n.Languages()
	if len(langs) < 2 || langs[0] != i18n.Default {
		t.Fatalf("languages = %v, want %s first and at least 2", langs, i18n.Default)
	}
}

func TestT(t *testing.T) {
	if got := i18n.T("EN_us", "menu.file"); got != "File" {
		t.Errorf("EN_us menu.file = %q", got)
	}

	if got := i18n.T("unknown", "menu.file"); got != "Файл" {
		t.Errorf("unknown language must fall back to default, got %q", got)
	}

	if got := i18n.T("EN_us", "no.such.key"); got != "no.such.key" {
		t.Errorf("missing key = %q, want key itself", got)
	}

	got := i18n.T("EN_us", "about.version", "version", "1.0")
	if want := "Version: 1.0"; got != want {
		t.Errorf("params: got %q, want %q", got, want)
	}
}
