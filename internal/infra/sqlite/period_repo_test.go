package sqlite

import (
	"context"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// PERIOD_CLOSING: пока период в статусе closing, regular внутри него запрещён, closing/revaluation — нет.
func TestGuardClosing(t *testing.T) {
	ctx := context.Background()
	db, _ := openTemp(t)
	mustExec(t, db, "INSERT INTO periods (date_from, date_to, status) VALUES (20261001, 20261031, 'closing')")
	for _, c := range []struct {
		kind shared.TransactionKind
		date shared.Date
		want bool
	}{
		{shared.KindRegular, 20261015, true}, {shared.KindAdjustment, 20261031, true}, {shared.KindReversal, 20261001, true},
		{shared.KindRegular, 20261101, false}, {shared.KindRegular, 20260930, false},
		{shared.KindClosing, 20261031, false}, {shared.KindRevaluation, 20261031, false},
	} {
		err := guardClosing(ctx, db, ledger.Header{Date: c.date, Kind: c.kind})
		e, _ := shared.AsError(err)
		if got := e != nil && e.Name == shared.NamePeriodClosing; got != c.want {
			t.Errorf("%s %d: err = %v, want closing error %v", c.kind, c.date, err, c.want)
		}
	}
}
