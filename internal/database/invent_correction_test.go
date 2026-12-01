package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// corr возвращает значения корректировки склада MAIN: парный счет излишков from, недостач to, переданные строки.
func (e *journalEnv) corr(from, to ledger.AccountID, lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: inventDT + 300, Note: "fix", OperationID: ledger.InventCorrectionOperation,
		FromLocationID: e.main, FromAccountID: from, ToAccountID: to, Lines: lines}
}

// Корректировка в одной валюте: излишек - дебет счета склада и кредит счета излишков, недостача - кредит счета склада
// и дебет счета недостач; нулевая строка игнорируется; значения хранятся со знаком.
func TestPostCorrectionSameCurrency(t *testing.T) {
	env := newJournalEnv(t)
	env.receive(5, 1500)
	other := env.goods(env.createGroup("G2").ID, "Other").ID
	cp := env.newAnalyticSet("INV")
	in := env.corr(env.usd, env.usd, ledger.InventLineInput{ItemID: other, Qty: 2, Amount: 400}, env.ln(0, 0), env.ln(-1, -300))
	in.AnalyticSetID, in.AmountSum = cp, 777 // amount_sum без второй валюты - нетто строк
	j := env.newJ(in)
	if j.Currency.ID != "USD" || j.AmountSum != 100 || j.LinesSum != 100 || j.AmountCurrency.ID != "" || j.Lines[2].Amount != -300 ||
		j.Lines[0].Account.ID != env.usd2 {
		t.Fatalf("journal = %+v", j)
	}
	j = env.postJ(j.ID)
	b := env.batchOf(j.BatchID)
	if want := []string{"ASSET2~1: 400", "ASSET2~1: -300", "ASSET~1: -400", "ASSET~1: 300"}; !reflect.DeepEqual(lineCodes(b), want) ||
		b.Operation.ID != ledger.InventCorrection {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[2].AnalyticSet.ID != cp || b.Lines[3].AnalyticSet.ID != cp || b.Lines[1].Qty != -1 {
		t.Errorf("batch lines = %+v", b.Lines)
	}
	if env.invStock(other, env.main) != "2/400" || env.invStock(env.item, env.main) != "4/1200" {
		t.Errorf("stocks = %s, %s", env.invStock(other, env.main), env.invStock(env.item, env.main))
	}
}

// Корректировка с парными счетами в EUR: amount_sum - нетто в EUR со знаком, делится между парными проводками;
// торговые проводки.
func TestPostCorrectionPairOtherCurrency(t *testing.T) {
	env := newJournalEnv(t)
	env.receive(5, 1500)
	other := env.goods(env.createGroup("G2").ID, "Other").ID
	eur2 := env.postableOK(ledger.AccountInput{Code: "EUROS2", Name: "EUROS2", Currency: "EUR", Kind: ledger.KindAssets}).ID
	in := env.corr(env.eur, eur2, ledger.InventLineInput{ItemID: other, Qty: 2, Amount: 300}, env.ln(-1, -100))
	j := env.newJ(in)
	if j.AmountCurrency.ID != "EUR" || j.LinesSum != 200 {
		t.Fatalf("journal = %+v", j)
	}
	if got := env.postRejectedJ(j.ID); !reflect.DeepEqual(got, [][2]string{{"amount_sum", ledger.KeyInventAmountSumRequired}}) {
		t.Errorf("without amount_sum: %v", got)
	}
	in.AmountSum = -10
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	if got := env.postRejectedJ(j.ID); !reflect.DeepEqual(got, [][2]string{{"amount_sum", ledger.KeyInventAmountSumSign}}) {
		t.Errorf("wrong sign: %v", got)
	}
	in.AmountSum = 210
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	j = env.postJ(j.ID)
	want := []string{"ASSET2~1: 300", "ASSET2~1: -100", "EUROS~1: -315", "EUROS2~1: 105", cTradingOf("EUR") + ": 210", cTradingOf("USD") + ": -200"}
	if got := lineCodes(env.batchOf(j.BatchID)); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

// Правила корректировки при сохранении и разноске.
func TestCorrectionRules(t *testing.T) {
	env := newJournalEnv(t)
	in := env.corr(env.usd, env.eur, env.ln(1, 10))
	in.ToLocationID = env.whEUR
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{
		{"to_location_id", ledger.KeyInventLocationMismatch}, {"from_account_id", ledger.KeyInventPairCurrencyMismatch},
		{"to_account_id", ledger.KeyInventPairCurrencyMismatch}}) {
		t.Errorf("save: %v, %v", pairsOf(vs), err)
	}
	for name, tc := range map[string]struct {
		in   ledger.InventInput
		want [][2]string
	}{
		"pairs required": {env.corr(0, 0, env.ln(1, 10), env.ln(-1, -10)),
			[][2]string{{"from_account_id", ledger.KeyInventPairAccountRequired}, {"to_account_id", ledger.KeyInventPairAccountRequired}}},
		"no effective lines": {env.corr(env.usd, env.usd, env.ln(0, 0)), [][2]string{{"lines", ledger.KeyInventLinesRequired}}},
		"same account":       {env.corr(env.usd2, 0, env.ln(1, 10)), [][2]string{{"from_account_id", ledger.KeyInventAccountsSame}}},
		"location without account": {func() ledger.InventInput {
			in := env.corr(env.usd, 0, env.ln(1, 10))
			in.FromLocationID = env.bare
			return in
		}(), [][2]string{{"from_location_id", ledger.KeyLocationAccountRequired}}},
	} {
		if got := env.postRejectedJ(env.newJ(tc.in).ID); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
	// Недостачи нет на складе: нарушение проведения.
	j := env.newJ(env.corr(0, env.usd, env.ln(-1, -10)))
	if got := env.postRejectedJ(j.ID); len(got) != 1 || got[0][1] != ledger.KeyStockInsufficient {
		t.Errorf("no stock: %v", got)
	}
}
