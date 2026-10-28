package desktop

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// Все ключи, на которые ссылается меню, должны быть в базовом языке.
func TestMenuKeysTranslated(t *testing.T) {
	keys := []string{"menu.preferences", "menu.settings", "menu.language", "menu.wal", "menu.export", "menu.exchange", "menu.exportChart", "menu.importChart", "native.importTitle", "native.exportTitle", "native.filterExport"}

	for _, g := range opGroups {
		keys = append(keys, g.titleKey)
		for _, it := range g.items {
			keys = append(keys, it.key)
		}
	}

	for _, it := range reportItems {
		keys = append(keys, it.key)
	}

	for _, k := range keys {
		if i18n.T(i18n.Default, k) == k {
			t.Errorf("no translation for %q", k)
		}
	}
}
