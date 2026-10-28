package app

import (
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// AccountView — счёт с отображаемым кодом (полный код с текущим разделителем).
type AccountView struct {
	chart.Snapshot
	DisplayCode shared.DisplayCode
}

// ViewOf строит AccountView для счёта.
func ViewOf(a *chart.Account, sep shared.Separator) AccountView {
	s := a.Snapshot()
	return AccountView{Snapshot: s, DisplayCode: s.FullCode.Display(sep)}
}
