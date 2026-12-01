package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// tr возвращает значения перемещения со склада from на склад to с переданными строками.
func (e *journalEnv) tr(from, to ledger.LocationID, lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: inventDT + 200, Note: "move", OperationID: ledger.InventTransferOperation,
		FromLocationID: from, ToLocationID: to, Lines: lines}
}

// Перемещение между складами одной валюты: кредит счета источника, дебет счета получателя, остатки по складам.
func TestPostTransferSameCurrency(t *testing.T) {
	env := newJournalEnv(t)
	env.receive(5, 1500)
	stock2 := env.postableOK(ledger.AccountInput{Code: "STOCK2", Name: "STOCK2", Currency: "USD", Kind: ledger.KindAssets}).ID
	wh2 := env.newLocation("WH2", stock2)
	in := env.tr(env.main, wh2, env.ln(2, 600))
	in.AmountSum = 999 // игнорируется: валюта одна
	j := env.newJ(in)
	if j.Currency.ID != "USD" || j.AmountSum != 600 || j.AmountCurrency.ID != "" || j.Lines[0].Account.ID != env.usd2 ||
		j.ToStock.ID != stock2 {
		t.Fatalf("journal = %+v", j)
	}
	j = env.postJ(j.ID)
	b := env.batchOf(j.BatchID)
	if want := []string{"ASSET2~1: -600", "STOCK2~1: 600"}; !reflect.DeepEqual(lineCodes(b), want) || b.Operation.ID != ledger.InventTransfer {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].Location.ID != env.main || b.Lines[0].Qty != -2 || b.Lines[1].Location.ID != wh2 || b.Lines[1].Qty != 2 {
		t.Errorf("batch lines = %+v", b.Lines)
	}
	if env.invStock(env.item, env.main) != "3/900" || env.invStock(env.item, wh2) != "2/600" {
		t.Errorf("stocks = %s, %s", env.invStock(env.item, env.main), env.invStock(env.item, wh2))
	}
	// Тот же склад источника и получателя допустим.
	same := env.postJ(env.newJ(env.tr(env.main, env.main, env.ln(1, 300))).ID)
	if got := lineCodes(env.batchOf(same.BatchID)); !reflect.DeepEqual(got, []string{"ASSET2~1: -300", "ASSET2~1: 300"}) {
		t.Errorf("same location lines = %v", got)
	}
}

// Перемещение на склад в другой валюте: amount_sum - в валюте получателя (обязательна при сохранении), строки
// получателя - доли amount_sum, остаток округления - строке с наибольшей суммой; торговые проводки, курс.
func TestPostTransferOtherCurrency(t *testing.T) {
	env := newJournalEnv(t)
	other := env.goods(env.createGroup("G2").ID, "Other").ID
	in := env.in(env.ln(1, 100), ledger.InventLineInput{ItemID: other, Qty: 1, Amount: 200})
	env.postJ(env.newJ(in).ID)
	rates := env.rates()
	tin := env.tr(env.main, env.whEUR, env.ln(1, 100), ledger.InventLineInput{ItemID: other, Qty: 1, Amount: 200})
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, tin); err != nil ||
		!reflect.DeepEqual(pairsOf(vs), [][2]string{{"amount_sum", ledger.KeyInventAmountSumRequired}}) {
		t.Errorf("save without amount_sum: %v, %v", vs, err)
	}
	tin.AmountSum = 100
	j := env.newJ(tin)
	if j.Currency.ID != "USD" || j.AmountCurrency.ID != "EUR" || j.AmountSum != 100 || j.LinesSum != 300 {
		t.Fatalf("journal = %+v", j)
	}
	j = env.postJ(j.ID)
	want := []string{"ASSET2~1: -100", "ASSET2~1: -200", "STOCK_EUR~1: 33", "STOCK_EUR~1: 67", cTradingOf("EUR") + ": -100",
		cTradingOf("USD") + ": 300"}
	if got := lineCodes(env.batchOf(j.BatchID)); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	if env.invStock(env.item, env.whEUR) != "1/33" || env.invStock(other, env.whEUR) != "1/67" || env.invStock(env.item, env.main) != "0/0" {
		t.Errorf("stocks = %s, %s", env.invStock(env.item, env.whEUR), env.invStock(other, env.whEUR))
	}
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("rates = %v", got)
	}
}

// Правила перемещения: склады обязательны, у них должны быть счета; неиспользуемые поля; остатка не хватает.
func TestTransferRules(t *testing.T) {
	env := newJournalEnv(t)
	in := env.tr(0, 0, env.ln(1, 10))
	in.AnalyticSetID, in.FromAccountID = env.newAnalyticSet("C"), env.usd
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{
		{"from_location_id", ledger.KeyInventLocationRequired}, {"to_location_id", ledger.KeyInventLocationRequired},
		{"analytic_set_id", ledger.KeyInventFieldUnused}, {"from_account_id", ledger.KeyInventFieldUnused}}) {
		t.Errorf("save: %v, %v", pairsOf(vs), err)
	}
	j := env.newJ(env.tr(env.bare, env.bare, env.ln(1, 10)))
	if got := env.postRejectedJ(j.ID); !reflect.DeepEqual(got, [][2]string{{"from_location_id", ledger.KeyLocationAccountRequired},
		{"to_location_id", ledger.KeyLocationAccountRequired}}) {
		t.Errorf("locations without accounts: %v", got)
	}
	wh2 := env.newLocation("WH2", env.postableOK(ledger.AccountInput{Code: "STOCK2", Name: "STOCK2", Currency: "USD",
		Kind: ledger.KindAssets}).ID)
	j = env.newJ(env.tr(env.main, wh2, env.ln(1, 10)))
	if got := env.postRejectedJ(j.ID); len(got) != 1 || got[0][1] != ledger.KeyStockInsufficient {
		t.Errorf("no stock: %v", got)
	}
}
