package dict

import (
	"slices"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Состав справочников совпадает с Go-константами перечислений (shared.EnumValues).
func TestCodesMatchEnums(t *testing.T) {
	got := Codes()
	for table, want := range shared.EnumValues() {
		g := slices.Clone(got[table])
		w := slices.Clone(want)
		slices.Sort(g)
		slices.Sort(w)
		// account_roles: group повторяется по типам
		g = slices.Compact(g)
		if !slices.Equal(g, w) {
			t.Errorf("%s: dict %v != enums %v", table, g, w)
		}
	}
}
