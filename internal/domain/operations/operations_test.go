package operations_test

import (
	"errors"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

var env = operations.Env{Base: 1, System: func(c shared.SystemAccountCode) (shared.AccountID, error) {
	ids := map[shared.SystemAccountCode]shared.AccountID{shared.SysFxGain: 91, shared.SysFxLoss: 92, shared.SysRevaluationGain: 93,
		shared.SysRevaluationLoss: 94, shared.SysOpeningEquity: 95}
	if id, ok := ids[c]; ok {
		return id, nil
	}
	return 0, shared.NotFound("system account", c)
}}

func price(qty shared.Quantity, value shared.Amount) *pricing.Price {
	p, _ := pricing.NewPrice(2, 20261001, qty, value, "", 0)
	return &p
}

func TestRevalueAll(t *testing.T) {
	h := operations.Header{Date: 20261031}
	usd := operations.Account{ID: 10, CommodityID: 2, Type: shared.TypeAsset, Role: shared.RoleCash}
	loan := operations.Account{ID: 11, CommodityID: 2, Type: shared.TypeLiability, Role: shared.RoleLoan}
	gold := operations.Account{ID: 12, CommodityID: 3, Type: shared.TypeAsset, Role: shared.RoleInvestment}
	eur := operations.Account{ID: 13, CommodityID: 4, Type: shared.TypeAsset, Role: shared.RoleCash}
	items := []operations.RevalueItem{
		{Account: usd, CommodityKind: shared.CommodityCurrency, Balance: ledger.Balance{Qty: 10_000, Value: 950_000}, Price: price(100, 9600)},
		{Account: loan, CommodityKind: shared.CommodityCurrency, Balance: ledger.Balance{Qty: -10_000, Value: -900_000}, Price: price(100, 9600)},
		{Account: gold, CommodityKind: shared.CommoditySecurity, Balance: ledger.Balance{Qty: 5, Value: 500}, Price: price(1, 90)},
		{Account: eur, CommodityKind: shared.CommodityCurrency, Balance: ledger.Balance{Qty: 100, Value: 10_000}},
	}
	d, warns, err := operations.RevalueAll(env, h, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 1 || warns[0] != "NO_PRICE:13" || d.Kind != shared.KindRevaluation {
		t.Fatalf("warnings %v", warns)
	}
	// USD +10 000 (доход), кредит −60 000 (расход), золото −50 (уценка)
	want := []struct {
		acc shared.AccountID
		qty shared.Quantity
		val shared.Amount
	}{{10, 0, 10_000}, {11, 0, -60_000}, {12, 0, -50}, {91, -10_000, 0}, {92, 60_000, 0}, {94, 50, 0}}
	if len(d.Lines) != len(want) {
		t.Fatalf("lines %+v", d.Lines)
	}
	for i, w := range want {
		l := d.Lines[i]
		if l.AccountID != w.acc || l.Qty != w.qty || (w.val != 0 && (l.Value == nil || *l.Value != w.val)) {
			t.Fatalf("line %d = %+v, want %+v", i+1, l, w)
		}
	}
	// повтор после переоценки: Δ = 0 → строк нет
	items[0].Balance.Value, items[1].Balance.Value, items[2].Balance.Value = 960_000, -960_000, 450
	d, warns, err = operations.RevalueAll(env, h, items[:3])
	if err != nil || len(d.Lines) != 0 || len(warns) != 1 || warns[0] != operations.WarnNothingToRevalue {
		t.Fatalf("repeat: %v %+v %v", err, d.Lines, warns)
	}
}

func TestRevalueChecks(t *testing.T) {
	h := operations.Header{Date: 20261031}
	base := operations.Account{ID: 1, CommodityID: 1, Type: shared.TypeAsset}
	if _, err := operations.Revalue(env, h, operations.RevalueItem{Account: base}); !errors.Is(err, shared.ErrValidation) {
		t.Fatalf("base: %v", err)
	}
	usd := operations.Account{ID: 10, CommodityID: 2, Type: shared.TypeAsset}
	if _, err := operations.Revalue(env, h, operations.RevalueItem{Account: usd, Balance: ledger.Balance{Qty: 1}}); !errors.Is(err, shared.ErrNoPrice) {
		t.Fatalf("no price: %v", err)
	}
	nv := shared.Amount(700)
	d, err := operations.Revalue(env, h, operations.RevalueItem{Account: usd, Balance: ledger.Balance{Qty: 10, Value: 1000}, NewValue: &nv,
		CommodityKind: shared.CommodityGoods})
	if err != nil || len(d.Lines) != 2 || *d.Lines[0].Value != -300 || d.Lines[1].AccountID != 94 || d.Lines[1].Qty != 300 {
		t.Fatalf("explicit: %v %+v", err, d.Lines)
	}
}

func TestOpeningBalance(t *testing.T) {
	d, err := operations.OpeningBalance(env, operations.OpeningBalanceInput{Header: operations.Header{Date: 20261001},
		Account: operations.Account{ID: 5, CommodityID: 1}, Qty: 100})
	if err != nil || len(d.Lines) != 2 || d.Lines[1].AccountID != 95 || d.Lines[1].CarryFromLine != 1 || d.Kind != shared.KindOpening {
		t.Fatalf("opening %v %+v", err, d)
	}
	if _, err := operations.OpeningBalance(env, operations.OpeningBalanceInput{Account: operations.Account{ID: 5}}); err == nil {
		t.Fatal("zero opening accepted")
	}
}
