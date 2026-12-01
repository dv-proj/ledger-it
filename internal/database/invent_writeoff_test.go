package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// wo возвращает значения журнала списания: склад (from_location) MAIN, парный счет (to_account) - USD ASSET,
// переданные строки.
func (e *inventEnv) wo(lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: inventDT + 100, Note: "writeoff", OperationID: ledger.InventWriteoffOperation,
		FromLocationID: ledger.LocationID(e.loc), ToAccountID: e.usd, Lines: lines}
}

// receive оприходует товар env.item на склад MAIN (qty единиц на сумму amount) и разносит поступление.
func (e *inventEnv) receive(qty ledger.Quantity, amount ledger.Amount) {
	e.t.Helper()
	e.postJ(e.newJ(e.in(e.ln(qty, amount))).ID)
}

// Списание в одной валюте: дебет парного счета на сумму строк с набором аналитик, кредит счета склада с отрицательным
// количеством; остаток уменьшается; нулевая сумма строки допустима.
func TestPostWriteoffSameCurrency(t *testing.T) {
	env := newJournalEnv(t)
	env.receive(5, 1500)
	cp := env.newAnalyticSet("BUY")
	b0 := env.snapshot()
	in := env.wo(env.ln(2, 600), env.ln(1, 0))
	in.AnalyticSetID = cp
	j := env.newJ(in)
	if j.Currency.ID != "USD" || j.AmountSum != 600 || j.AmountCurrency.ID != "" || j.Lines[0].Account.ID != env.usd2 ||
		j.FromStock.ID != env.usd2 || j.ToAccount.ID != env.usd {
		t.Fatalf("journal = %+v", j)
	}
	j = env.postJ(j.ID)
	b := env.batchOf(j.BatchID)
	// Парные проводки строк (нулевая строка - нулевая проводка), затем кредит склада.
	if want := []string{"ASSET~1: 600", "ASSET~1: 0", "ASSET2~1: -600", "ASSET2~1: 0"}; !reflect.DeepEqual(lineCodes(b), want) ||
		b.Operation.ID != ledger.InventWriteoff {
		t.Errorf("lines = %v, want %v (%s)", lineCodes(b), want, b.Operation.ID)
	}
	if b.Lines[0].AnalyticSet.ID != cp || b.Lines[1].AnalyticSet.ID != cp || b.Lines[2].Qty != -2 || b.Lines[3].Qty != -1 ||
		b.Lines[2].Location.ID != env.main {
		t.Errorf("batch lines = %+v", b.Lines)
	}
	if got := env.invStock(env.item, env.main); got != "2/900" {
		t.Errorf("stock = %s", got)
	}
	if env.moved(b0, "ASSET~1") != 600 || env.moved(b0, "ASSET2~1") != -600 {
		t.Error("balances")
	}
	env.unpostJ(j.ID)
	if got := env.invStock(env.item, env.main); got != "5/1500" {
		t.Errorf("stock after unposting = %s", got)
	}
}

// Списание на парный счет в EUR: amount_sum - в EUR (обязательна), торговые проводки, курс.
func TestPostWriteoffPairOtherCurrency(t *testing.T) {
	env := newJournalEnv(t)
	env.receive(5, 1500)
	rates := env.rates()
	in := env.wo(env.ln(2, 600))
	in.ToAccountID = env.eur
	j := env.newJ(in)
	if j.AmountCurrency.ID != "EUR" || j.AmountSum != 0 {
		t.Fatalf("journal = %+v", j)
	}
	if got := env.postRejectedJ(j.ID); !reflect.DeepEqual(got, [][2]string{{"amount_sum", ledger.KeyInventAmountSumRequired}}) {
		t.Errorf("without amount_sum: %v", got)
	}
	in.AmountSum = 540
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	j = env.postJ(j.ID)
	want := []string{"EUROS~1: 540", "ASSET2~1: -600", cTradingOf("EUR") + ": -540", cTradingOf("USD") + ": 600"}
	if got := lineCodes(env.batchOf(j.BatchID)); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("rates = %v", got)
	}
}

// Списание: правила разноски и нарушения проводок (остатка не хватает), склад без счета.
func TestPostWriteoffRules(t *testing.T) {
	env := newJournalEnv(t)
	env.receive(1, 100)
	for name, tc := range map[string]struct {
		in   ledger.InventInput
		want [][2]string
	}{
		"no pair": {func() ledger.InventInput { in := env.wo(env.ln(1, 10)); in.ToAccountID = 0; return in }(),
			[][2]string{{"to_account_id", ledger.KeyInventPairAccountRequired}}},
		"no lines": {env.wo(), [][2]string{{"lines", ledger.KeyInventLinesRequired}}},
		"location without account": {func() ledger.InventInput { in := env.wo(env.ln(1, 10)); in.FromLocationID = env.bare; return in }(),
			[][2]string{{"from_location_id", ledger.KeyLocationAccountRequired}}},
		"same account": {func() ledger.InventInput { in := env.wo(env.ln(1, 10)); in.ToAccountID = env.usd2; return in }(),
			[][2]string{{"to_account_id", ledger.KeyInventAccountsSame}}},
	} {
		if got := env.postRejectedJ(env.newJ(tc.in).ID); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
	// Остатка не хватает: нарушение проведения с полем журнала в параметре invent_field.
	j := env.newJ(env.wo(env.ln(3, 10)))
	_, vs, err := env.svc.PostInventJournal(env.ctx, j.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyStockInsufficient {
		t.Fatalf("insufficient: %+v, %v", vs, err)
	}
	if f := vs[0].Params[ledger.ParamInventField]; f != "" && f != "lines[0].qty" && f != "from_location_id" {
		t.Errorf("invent_field = %q", f)
	}
}

// Сохраненная валюта списания устарела (счет склада сменили на счет другой валюты): разноска берет валюту склада и
// записывает ее в журнал.
func TestPostWriteoffStaleCurrency(t *testing.T) {
	env := newJournalEnv(t)
	loc := env.newLocation("WH_X", env.usd)
	j := env.newJ(ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventWriteoffOperation, FromLocationID: loc,
		ToAccountID: env.eur, AmountSum: 9, Lines: []ledger.InventLineInput{env.ln(1, 0)}})
	if j.Currency.ID != "USD" {
		t.Fatalf("currency = %s", j.Currency.ID)
	}
	env.bindLocation(loc, env.stockEUR)
	if got := env.queryStr(`SELECT currency_id FROM invent_journal WHERE id = ?`, int64(j.ID)); got != "USD" {
		t.Fatalf("stored currency = %s", got)
	}
	// Остатка на складе нет: нарушение, но валюта в черновике не меняется (транзакция откатывается).
	if got := env.postRejectedJ(j.ID); len(got) != 1 || got[0][1] != ledger.KeyStockInsufficient {
		t.Errorf("violations = %v", got)
	}
	if got := env.queryStr(`SELECT currency_id FROM invent_journal WHERE id = ?`, int64(j.ID)); got != "USD" {
		t.Errorf("stored currency after rejected posting = %s", got)
	}
}
