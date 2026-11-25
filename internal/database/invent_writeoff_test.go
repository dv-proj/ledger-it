package database

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// wo возвращает значения журнала списания: парный счет (to_account) - USD ASSET, место (from_location) MAIN,
// переданные строки.
func (e *inventEnv) wo(lines ...ledger.InventLineInput) ledger.InventInput {
	in := e.in(lines...)
	in.OperationID, in.Note = ledger.InventWriteoffOperation, "writeoff"
	in.FromLocationID, in.ToLocationID = in.ToLocationID, 0
	in.ToAccountID, in.FromAccountID = in.FromAccountID, 0
	return in
}

// receive оприходует на счет acc (USD) qty единиц товара на сумму amount поступлением с счетом шапки ASSET.
func (e *inventEnv) receive(qty ledger.Quantity, amount ledger.Amount, acc ledger.AccountID) ledger.InventJournal {
	e.t.Helper()
	return e.postJ(e.newJ(e.in(e.ln(qty, amount, acc))).ID)
}

// woViolations разносит журнал, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *inventEnv) woViolations(id ledger.InventJournalID) []ledger.Violation {
	e.t.Helper()
	before := e.invDump()
	_, vs, err := e.svc.PostInventJournal(e.ctx, id)
	if err != nil || len(vs) == 0 {
		e.t.Fatalf("post journal %d: violations = %+v, err = %v, want violations", id, vs, err)
	}
	if e.invDump() != before {
		e.t.Error("the database changed by a rejected posting")
	}
	return vs
}

// Разноска списания при одной валюте: дебет счета шапки с контрагентом, кредит счета строки с номенклатурой, местом
// хранения и отрицательным количеством; остатки уменьшаются; отмена возвращает все.
func TestPostWriteoffSameCurrency(t *testing.T) {
	env := newInventEnv(t)
	cp := env.newCounterparty("CUST")
	env.receive(5, 1500, env.usd2)
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()

	in := env.wo(env.ln(2, 600, env.usd2))
	in.CounterpartyID, in.AmountSum = cp, 99999 // сумма шапки игнорируется
	j := env.postJ(env.newJ(in).ID)
	if env.batchCount() != batches+1 || j.AmountSum != 600 || j.Operation.ID != ledger.InventWriteoffOperation {
		t.Errorf("batches = %d, amount_sum = %d, operation = %+v", env.batchCount(), j.AmountSum, j.Operation)
	}
	b := env.batchOf(j.BatchID)
	if b.DateTime != inventDT || b.Notes != "№"+itoa(int64(j.ID))+" writeoff" || b.Operation.ID != ledger.InventWriteoff || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	if want := []string{"ASSET: 600", "ASSET2: -600"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].Counterparty.ID != cp || b.Lines[0].Item.ID != 0 || b.Lines[0].Qty != 0 {
		t.Errorf("header line = %+v", b.Lines[0])
	}
	if l := b.Lines[1]; l.Item.ID != env.item || l.Location.ID != ledger.LocationID(env.loc) || l.Qty != -2 || l.Counterparty.ID != 0 {
		t.Errorf("line = %+v", l)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "3/900" {
		t.Errorf("stock = %s, want 3/900", got)
	}
	for code, want := range map[string]int64{"ASSET": 600, "ASSET2": -600} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("rates = %v, want none", got)
	}
	if env.queryInt(`SELECT ledger_batch_id FROM invent_journal WHERE id = ?`, int64(j.ID)) != int64(j.BatchID) ||
		env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("journal is not linked or the bypass marker leaked")
	}

	// Разнесенное списание не меняется и не разносится повторно.
	before := env.invDump()
	if _, vs, err := env.svc.PostInventJournal(env.ctx, j.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.invent_already_posted"}}) {
		t.Errorf("repeat post: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.invent_posted"}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by rejected operations")
	}

	// Отмена: остатки и счета возвращаются, операция главной книги удалена.
	un := env.unpostJ(j.ID)
	if un.Posted || un.AmountSum != 600 || len(un.Lines) != 1 {
		t.Errorf("unposted = %+v", un)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock after unposting = %s, want 5/1500", got)
	}
	for _, code := range []string{"ASSET", "ASSET2"} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unposting = %d", code, got)
		}
	}
	if env.batchCount() != batches {
		t.Error("the batch was not deleted")
	}
	// Журнал снова удаляется.
	if vs, err := env.svc.DeleteInventJournal(env.ctx, j.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete after unpost: %v, %v", vs, err)
	}
}

// Списание при разных валютах: зеркальная пара торговых проводок, курс в exchange_rates.
func TestPostWriteoffTwoCurrencies(t *testing.T) {
	env := newInventEnv(t)
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"EUR"}); err != nil {
			t.Fatal(err)
		}
	})
	env.receive(5, 1500, env.usd2)
	b0, rates := env.snapshot(), env.rates()
	in := env.wo(env.ln(2, 1000, env.usd2))
	setPair(&in, env.eur)
	in.AmountSum = 1350 // 1350 EUR за 1000 USD
	j := env.postJ(env.newJ(in).ID)
	if j.AmountSum != 1350 {
		t.Errorf("amount_sum = %d", j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	want := []string{"EUROS: 1350", "ASSET2: -1000", cTradingOf("EUR") + ": -1350", cTradingOf("USD") + ": 1000"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].AccountIsTrading || !b.Lines[2].AccountIsTrading || !b.Lines[3].AccountIsTrading || b.Lines[2].Item.ID != 0 {
		t.Errorf("trading lines = %+v / %+v", b.Lines[2], b.Lines[3])
	}
	for code, w := range map[string]int64{"EUROS": 1350, "ASSET2": -1000, cTradingOf("EUR"): -1350, cTradingOf("USD"): 1000, "ASSET": 0} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "3/500" {
		t.Errorf("stock = %s, want 3/500", got)
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 27/20"}) {
		t.Errorf("new rates = %v", got)
	}
	env.unpostJ(j.ID)
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock after unposting = %s", got)
	}
	for _, code := range []string{"EUROS", "ASSET2", cTradingOf("EUR"), cTradingOf("USD")} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unposting = %d", code, got)
		}
	}
}

// Остатка не хватает: нарушение error.stock_insufficient, ничего не создается. Отмена поступления после списания -
// error.stock_unpost_insufficient.
func TestPostWriteoffStockInsufficient(t *testing.T) {
	env := newInventEnv(t)
	income := env.receive(5, 1500, env.usd2)
	other := env.createOK(ledger.AccountInput{Code: "ASSET3", Name: "ASSET3", Currency: "USD", Kind: ledger.KindAssets}).ID
	for name, in := range map[string]ledger.InventInput{
		"qty too big":             env.wo(env.ln(6, 100, env.usd2)),
		"amount too big":          env.wo(env.ln(2, 1600, env.usd2)),
		"all qty, part of amount": env.wo(env.ln(5, 1000, env.usd2)),
		"another account":         env.wo(env.ln(1, 100, other)),
	} {
		j := env.newJ(in)
		vs := env.woViolations(j.ID)
		if len(vs) != 1 || vs[0].Key != ledger.KeyStockInsufficient || vs[0].Field != "lines" {
			t.Errorf("%s: violations = %+v", name, vs)
		}
	}
	// Списание всего остатка: нулевой остаток.
	all := env.postJ(env.newJ(env.wo(env.ln(5, 1500, env.usd2))).ID)
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "0/0" {
		t.Errorf("stock = %s, want 0/0", got)
	}
	env.unpostJ(all.ID)
	// Часть товара списана - поступление уже не отменить.
	env.postJ(env.newJ(env.wo(env.ln(2, 600, env.usd2))).ID)
	before := env.invDump()
	_, vs, err := env.svc.UnpostInventJournal(env.ctx, income.ID)
	if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines", ledger.KeyStockUnpostInsufficient}}) {
		t.Fatalf("unpost income: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by a rejected unposting")
	}
}

// Сумма строки списания может быть нулевой (движение без стоимости), как и у поступления.
func TestPostWriteoffZeroAmount(t *testing.T) {
	env := newInventEnv(t)
	env.receive(5, 1500, env.usd2)
	rates := env.rates()

	// Нулевая строка вместе с ненулевой разносится: стоимость остатка уменьшается только на ненулевую.
	j := env.postJ(env.newJ(env.wo(env.ln(1, 500, env.usd2), env.ln(1, 0, env.usd2))).ID)
	if j.AmountSum != 500 {
		t.Errorf("amount_sum = %d, want 500", j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	if want := []string{"ASSET: 500", "ASSET2: -500", "ASSET2: 0"}; !reflect.DeepEqual(lineCodes(b), want) || b.Lines[2].Qty != -1 {
		t.Errorf("lines = %v, line = %+v, want %v", lineCodes(b), b.Lines[2], want)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "3/1000" {
		t.Errorf("stock = %s, want 3/1000", got)
	}
	env.unpostJ(j.ID)
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock after unposting = %s, want 5/1500", got)
	}

	// Все строки нулевые: списание разносится, остаток уменьшается по количеству, стоимость не меняется.
	stockBefore := env.stockRow(env.item, ledger.LocationID(env.loc), "USD")
	zj := env.postJ(env.newJ(env.wo(env.ln(1, 0, env.usd2))).ID)
	if zj.AmountSum != 0 {
		t.Errorf("amount_sum = %d, want 0", zj.AmountSum)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "4/1500" || stockBefore != "5/1500" {
		t.Errorf("stock = %s (before %s), want 4/1500 (5/1500)", got, stockBefore)
	}
	if got := env.queryInt(`SELECT count(*) FROM item_stocks WHERE qty = 0 AND amount > 0`); got != 0 {
		t.Errorf("rows with qty=0 and amount>0: %d", got)
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("rates = %v, want none", got)
	}
	// Поступление с нулевой суммой строки разносится.
	env.postJ(env.newJ(env.in(env.ln(1, 0, env.usd2))).ID)
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock after zero income = %s, want 5/1500", got)
	}
}

// Правила разноски списания: полнота данных, знак количества, валюты, одинаковые счета.
func TestPostWriteoffRules(t *testing.T) {
	env := newInventEnv(t)
	env.receive(5, 1500, env.usd2)
	noAcc := env.goods(env.createGroup("NOACC").ID, "NoAccount")
	good := func() ledger.InventInput { return env.wo(env.ln(2, 600, env.usd2)) }
	cases := []struct {
		name string
		in   ledger.InventInput
		want [][2]string
	}{
		{"no lines", ledger.InventInput{OperationID: "writeoff", DateTime: inventDT, FromLocationID: ledger.LocationID(env.loc), ToAccountID: env.usd},
			[][2]string{{"lines", "error.invent_lines_required"}}},
		{"no header account", func() ledger.InventInput { in := good(); setPair(&in, 0); return in }(),
			[][2]string{{"to_account_id", "error.invent_header_account_required"}}},
		{"no line account", env.wo(ledger.InventLineInput{ItemID: noAcc.ID, Qty: 1, Amount: 100}),
			[][2]string{{"lines[0].account_id", "error.invent_line_account_required"}}},
		{"mixed currencies", env.wo(env.ln(1, 100, env.usd2), env.ln(1, 100, env.eur)),
			[][2]string{{"lines", "error.invent_lines_currency_mixed"}}},
		{"amount_sum required", func() ledger.InventInput { in := good(); setPair(&in, env.eur); return in }(),
			[][2]string{{"amount_sum", "error.invent_amount_sum_required"}}},
		{"same account", func() ledger.InventInput { in := good(); in.Lines[0].AccountID = env.usd; return in }(),
			[][2]string{{"lines[0].account_id", "error.invent_accounts_same"}}},
	}
	for _, tc := range cases {
		vs := env.woViolations(env.newJ(tc.in).ID)
		if !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, want %v", tc.name, pairsOf(vs), tc.want)
		}
	}
	// Счет шапки требует контрагента, а у журнала его нет: нарушение привязано к контрагенту журнала.
	if err := env.exec(`UPDATE ledger_accounts SET counterparty_required = 1 WHERE full_code = 'ASSET'`); err != nil {
		t.Fatal(err)
	}
	vs := env.woViolations(env.newJ(good()).ID)
	if len(vs) != 1 || vs[0].Key != ledger.KeyBatchCounterpartyRequired || vs[0].Params[ledger.ParamInventField] != "counterparty_id" {
		t.Errorf("header counterparty: %+v", vs)
	}
}

// Счета по умолчанию списания: шапка - действующий счет списания контрагента (не счет источника поступлений),
// строка - единственный счет остатка номенклатуры в месте хранения, иначе счет группы.
func TestWriteoffDefaults(t *testing.T) {
	env := newInventEnv(t)
	acc3 := env.createOK(ledger.AccountInput{Code: "ASSET3", Name: "ASSET3", Currency: "USD", Kind: ledger.KindAssets}).ID
	parent := env.createCounterparty(ledger.CounterpartyInput{Code: "P", Name: "Parent", IncomeAccount: env.usd2, WriteoffAccount: env.usd})
	child := env.createCounterparty(ledger.CounterpartyInput{Code: "K", Name: "Kid", Parent: parent.ID})
	onlyIncome := env.createCounterparty(ledger.CounterpartyInput{Code: "I", Name: "Inc", IncomeAccount: env.usd2})
	grpID := ledger.ItemGroupID(env.queryInt(`SELECT id FROM item_group WHERE code = 'GOODS'`))
	if _, vs, err := env.svc.UpdateItemGroup(env.ctx, grpID, ledger.ItemGroupInput{Code: "GOODS", Name: "GOODS", DefaultAccount: env.eur}); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	loc := ledger.LocationID(env.loc)
	resolve := func(op ledger.InventOperationID, cp ledger.CounterpartyID, l ledger.LocationID) ledger.InventDefaults {
		t.Helper()
		d, err := env.svc.ResolveInventDefaults(env.ctx, op, cp, l, []ledger.ItemID{env.item})
		if err != nil || len(d.Items) != 1 {
			t.Fatalf("resolve: %+v, %v", d, err)
		}
		return d
	}

	// Шапка: счет списания (свой или предка); у поступления - счет источника поступлений.
	for name, tc := range map[string]struct {
		op   ledger.InventOperationID
		cp   ledger.CounterpartyID
		want ledger.AccountID
	}{
		"writeoff own":       {ledger.InventWriteoffOperation, parent.ID, env.usd},
		"writeoff inherited": {ledger.InventWriteoffOperation, child.ID, env.usd},
		"writeoff unset":     {ledger.InventWriteoffOperation, onlyIncome.ID, 0},
		"writeoff unknown":   {ledger.InventWriteoffOperation, 9999, 0},
		"writeoff none":      {ledger.InventWriteoffOperation, 0, 0},
		"income":             {ledger.InventIncomeOperation, child.ID, env.usd2},
		"default is income":  {"", child.ID, env.usd2},
	} {
		if got := resolve(tc.op, tc.cp, loc).PairAccount.ID; got != tc.want {
			t.Errorf("%s: header = %d, want %d", name, got, tc.want)
		}
	}

	// Строка: нет остатка - счет группы.
	if got := resolve("writeoff", 0, loc).Items[0].Account.ID; got != env.eur {
		t.Errorf("no stock: line account = %d, want the group account %d", got, env.eur)
	}
	// Остаток на одном счете - он (а не счет группы); у поступления и без места хранения - счет группы.
	env.receive(5, 1500, env.usd2)
	if got := resolve("writeoff", 0, loc).Items[0].Account; got.ID != env.usd2 || got.Currency.ID != "USD" || got.FullCode != "ASSET2" {
		t.Errorf("one stock account: %+v", got)
	}
	if got := resolve("income", 0, loc).Items[0].Account.ID; got != env.eur {
		t.Errorf("income: line account = %d, want the group account", got)
	}
	if got := resolve("writeoff", 0, 0).Items[0].Account.ID; got != env.eur {
		t.Errorf("no location: line account = %d, want the group account", got)
	}
	// Остаток в другом месте хранения не учитывается.
	other, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "OTHER", Name: "Other"})
	if err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	if got := resolve("writeoff", 0, other.ID).Items[0].Account.ID; got != env.eur {
		t.Errorf("another location: line account = %d, want the group account", got)
	}
	// Два счета с остатком - неоднозначно, берется счет группы.
	env.receive(1, 100, acc3)
	if got := resolve("writeoff", 0, loc).Items[0].Account.ID; got != env.eur {
		t.Errorf("two stock accounts: line account = %d, want the group account", got)
	}
	// Остаток с нулевым количеством не считается: после списания всего на ASSET3 снова один счет.
	env.postJ(env.newJ(env.wo(env.ln(1, 100, acc3))).ID)
	if got := resolve("writeoff", 0, loc).Items[0].Account.ID; got != env.usd2 {
		t.Errorf("zero stock ignored: line account = %d, want %d", got, env.usd2)
	}

	// Сохранение журнала списания подставляет те же счета.
	in := ledger.InventInput{DateTime: inventDT, OperationID: "writeoff", CounterpartyID: child.ID, FromLocationID: loc,
		Lines: []ledger.InventLineInput{{ItemID: env.item, Qty: 1, Amount: 10}}}
	j := env.newJ(in)
	if j.ToAccount.ID != env.usd || j.FromAccount.ID != 0 || j.Lines[0].Account.ID != env.usd2 {
		t.Errorf("saved defaults: pair %d, override %d, line %d", j.ToAccount.ID, j.FromAccount.ID, j.Lines[0].Account.ID)
	}
	in.OperationID, in.FromLocationID, in.ToLocationID = "income", 0, loc
	j = env.newJ(in)
	if j.FromAccount.ID != env.usd2 || j.ToAccount.ID != 0 || j.Lines[0].Account.ID != env.eur {
		t.Errorf("saved income defaults: pair %d, override %d, line %d", j.FromAccount.ID, j.ToAccount.ID, j.Lines[0].Account.ID)
	}
}

// Фильтр списка журналов по типам операций: один тип, несколько, объединение, без повторов.
func TestListInventJournalsByOperations(t *testing.T) {
	env := newInventEnv(t)
	inc := env.newJ(env.in(env.ln(1, 100, env.usd2)))
	out1 := env.newJ(env.wo(env.ln(1, 100, env.usd2)))
	out2 := env.newJ(env.wo(env.ln(1, 200, env.usd2)))
	env.postJ(inc.ID)
	ids := func(f ledger.InventFilter) []ledger.InventJournalID {
		t.Helper()
		list, err := env.svc.ListInventJournals(env.ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var res []ledger.InventJournalID
		for _, j := range list {
			res = append(res, j.ID)
		}
		return res
	}
	for name, tc := range map[string]struct {
		f    ledger.InventFilter
		want []ledger.InventJournalID
	}{
		"all":                {ledger.InventFilter{}, []ledger.InventJournalID{out2.ID, out1.ID, inc.ID}},
		"empty list":         {ledger.InventFilter{Operations: []ledger.InventOperationID{}}, []ledger.InventJournalID{out2.ID, out1.ID, inc.ID}},
		"one operation":      {ledger.InventFilter{Operation: "writeoff"}, []ledger.InventJournalID{out2.ID, out1.ID}},
		"operations":         {ledger.InventFilter{Operations: []ledger.InventOperationID{"income"}}, []ledger.InventJournalID{inc.ID}},
		"both":               {ledger.InventFilter{Operations: []ledger.InventOperationID{"income", "writeoff"}}, []ledger.InventJournalID{out2.ID, out1.ID, inc.ID}},
		"union":              {ledger.InventFilter{Operation: "income", Operations: []ledger.InventOperationID{"writeoff", "income", ""}}, []ledger.InventJournalID{out2.ID, out1.ID, inc.ID}},
		"unknown":            {ledger.InventFilter{Operations: []ledger.InventOperationID{"nope"}}, nil},
		"with posted filter": {ledger.InventFilter{Operations: []ledger.InventOperationID{"income", "writeoff"}, Posted: ledger.PostedNo}, []ledger.InventJournalID{out2.ID, out1.ID}},
	} {
		if got := ids(tc.f); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: ids = %v, want %v", name, got, tc.want)
		}
	}
}

// Счет списания контрагента: свое значение, иначе ближайшего предка; независимо от счета источника поступлений.
func TestCounterpartyWriteoffAccountInheritance(t *testing.T) {
	env := newInventEnv(t)
	root := env.createCounterparty(ledger.CounterpartyInput{Code: "R", Name: "R", IncomeAccount: env.eur})
	mid := env.createCounterparty(ledger.CounterpartyInput{Parent: root.ID, Code: "M", Name: "M"})
	leaf := env.createCounterparty(ledger.CounterpartyInput{Parent: mid.ID, Code: "L", Name: "L"})
	check := func(step string, want map[string][2]ledger.AccountRef) {
		t.Helper()
		got := env.counterparties()
		for fc, w := range want {
			if got[fc].WriteoffAccount != w[0] || got[fc].WriteoffAccountEffective != w[1] {
				t.Errorf("%s: %s = own %+v, effective %+v, want %+v", step, fc, got[fc].WriteoffAccount, got[fc].WriteoffAccountEffective, w)
			}
		}
	}
	none, usd, usd2 := ledger.AccountRef{}, ref(env.usd, "ASSET"), ref(env.usd2, "ASSET2")
	check("none", map[string][2]ledger.AccountRef{"R": {none, none}, "R~M": {none, none}, "R~M~L": {none, none}})
	set := func(c ledger.Counterparty, acc ledger.AccountID) ledger.Counterparty {
		in := env.counterpartyInput(env.counterpartyByID(c.ID).FullCode)
		in.WriteoffAccount = acc
		return env.updateCounterparty(c.ID, in)
	}
	got := set(root, env.usd)
	if got.WriteoffAccount != usd || got.WriteoffAccountEffective != usd || got.IncomeAccount.ID != env.eur {
		t.Errorf("update result = %+v / %+v, income %+v", got.WriteoffAccount, got.WriteoffAccountEffective, got.IncomeAccount)
	}
	check("parent", map[string][2]ledger.AccountRef{"R": {usd, usd}, "R~M": {none, usd}, "R~M~L": {none, usd}})
	set(leaf, env.usd2)
	check("own", map[string][2]ledger.AccountRef{"R~M": {none, usd}, "R~M~L": {usd2, usd2}})
	set(leaf, 0)
	set(mid, env.usd2)
	check("nearest ancestor", map[string][2]ledger.AccountRef{"R~M": {usd2, usd2}, "R~M~L": {none, usd2}})
	if n := env.queryInt(`SELECT count(*) FROM counterparty WHERE writeoff_account_id = 0`); n != 0 {
		t.Errorf("zero stored instead of NULL: %d", n)
	}
	// Сохранение счета источника поступлений не сбрасывает счет списания.
	in := env.counterpartyInput("R")
	in.IncomeAccount = env.usd2
	if c := env.updateCounterparty(root.ID, in); c.WriteoffAccount != usd || c.IncomeAccount.ID != env.usd2 {
		t.Errorf("after income update: %+v / %+v", c.WriteoffAccount, c.IncomeAccount)
	}
	// Создание сразу со счетом списания.
	c := env.createCounterparty(ledger.CounterpartyInput{Code: "N", Name: "N", WriteoffAccount: env.eur})
	if c.WriteoffAccount.ID != env.eur || c.WriteoffAccount.FullCode != "EUROS" || c.WriteoffAccountEffective != c.WriteoffAccount || c.IncomeAccount.ID != 0 {
		t.Errorf("created = %+v / %+v", c.WriteoffAccount, c.WriteoffAccountEffective)
	}
}

func TestCounterpartyWriteoffAccountViolations(t *testing.T) {
	env := newInventEnv(t)
	c := env.newCounterparty("C")
	before := env.counterpartyDump()
	for name, tc := range map[string]struct {
		acc int64
		key string
	}{
		"unknown": {9999, ledger.KeyCounterpartyWriteoffAccountUnknown},
		"virtual": {env.virtualAccount(), ledger.KeyCounterpartyWriteoffAccountInvalid},
		"trading": {env.tradingAccount(), ledger.KeyCounterpartyWriteoffAccountInvalid},
	} {
		in := ledger.CounterpartyInput{Code: "X", Name: "X", WriteoffAccount: ledger.AccountID(tc.acc)}
		_, vs, err := env.svc.CreateCounterparty(env.ctx, in)
		want := [][2]string{{"writeoff_account_id", tc.key}}
		if err != nil || !reflect.DeepEqual(violationPairs(vs), want) || vs[0].Params["id"] != itoa(tc.acc) {
			t.Errorf("%s create: violations = %+v, err = %v", name, vs, err)
		}
		in = env.counterpartyInput("C")
		in.WriteoffAccount = ledger.AccountID(tc.acc)
		_, vs, err = env.svc.UpdateCounterparty(env.ctx, c, in)
		if err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
			t.Errorf("%s update: violations = %+v, err = %v", name, vs, err)
		}
	}
	if after := env.counterpartyDump(); after != before {
		t.Errorf("counterparties changed after rejected saves:\nbefore %s\nafter  %s", before, after)
	}
	// Оба счета неверны - оба нарушения.
	_, vs, _ := env.svc.CreateCounterparty(env.ctx, ledger.CounterpartyInput{Code: "Y", Name: "Y", IncomeAccount: 9999, WriteoffAccount: 9998})
	if !reflect.DeepEqual(violationPairs(vs), [][2]string{{"income_account_id", ledger.KeyCounterpartyIncomeAccountUnknown},
		{"writeoff_account_id", ledger.KeyCounterpartyWriteoffAccountUnknown}}) {
		t.Errorf("both violations = %+v", vs)
	}
}

// Триггеры счета списания и защита счета от удаления и смены вида.
func TestCounterpartyWriteoffAccountGuards(t *testing.T) {
	env := newInventEnv(t)
	virt, trad := env.virtualAccount(), env.tradingAccount()
	cp := env.newCounterparty("C1")
	for name, acc := range map[string]int64{"virtual": virt, "trading": trad} {
		env.wantErr(name+" counterparty insert", "writeoff account", `INSERT INTO counterparty (lft, rgt, level, code, full_code, name, writeoff_account_id)
		  VALUES (100, 101, 0, 'X', 'X', 'X', ?)`, acc)
		env.wantErr(name+" counterparty update", "writeoff account", `UPDATE counterparty SET writeoff_account_id = ? WHERE id = ?`, acc, int64(cp))
	}
	if env.queryInt(`SELECT count(*) FROM pragma_index_list('counterparty') l JOIN pragma_index_info(l.name) i
	  WHERE i.name = 'writeoff_account_id' AND i.seqno = 0`) == 0 {
		t.Error("writeoff_account_id has no index")
	}
	// Внешний ключ: неизвестный счет отклоняется.
	env.wantErr("unknown account", "FOREIGN KEY", `UPDATE counterparty SET writeoff_account_id = 9999 WHERE id = ?`, int64(cp))

	// Счет списания не становится виртуальным и торговым (триггер) и не удаляется.
	acc := env.createOK(ledger.AccountInput{Code: "WO", Name: "WO", Currency: "USD", Kind: ledger.KindAssets}).ID
	env.updateCounterparty(cp, ledger.CounterpartyInput{Code: "C1", Name: "C1", WriteoffAccount: acc})
	env.wantErr("virtual", "virtual or trading", `UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(acc))
	env.wantErr("trading", "virtual or trading", `UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ?`, int64(acc))
	in := env.input("WO")
	in.Kind = ledger.KindTrading
	if vs := env.updateRejected(acc, in); !reflect.DeepEqual(pairsOf(vs), [][2]string{{ledger.FieldAccountKind, ledger.KeyAccountKindReferenced}}) {
		t.Errorf("make trading: %v", vs)
	}
	vs, err := env.svc.DeleteAccount(env.ctx, acc)
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyAccountWriteoffOfCounterparty || vs[0].Field != "id" || vs[0].Params["full_code"] != "C1" {
		t.Errorf("delete: %+v, %v", vs, err)
	}
	if env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE id = ?`, int64(acc)) != 1 {
		t.Error("the account was deleted")
	}
	env.updateCounterparty(cp, ledger.CounterpartyInput{Code: "C1", Name: "C1"})
	if vs, err = env.svc.DeleteAccount(env.ctx, acc); err != nil || len(vs) > 0 {
		t.Errorf("delete after clearing: %+v, %v", vs, err)
	}
}

// Переводы новых нарушений и названий есть во всех языках и содержат свои параметры.
func TestWriteoffTexts(t *testing.T) {
	keys := map[string]string{
		ledger.KeyCounterpartyWriteoffAccountUnknown: "{id}", ledger.KeyCounterpartyWriteoffAccountInvalid: "",
		ledger.KeyAccountWriteoffOfCounterparty: "{full_code}",
		ledger.InventWriteoff.NameKey():         "", ledger.InventWriteoffOperation.NameKey(): "",
	}
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		for key, param := range keys {
			if got := i18n.T(lang, key); got == key || !strings.Contains(got, param) {
				t.Errorf("%s %s = %q", lang, key, got)
			}
		}
	}
}

// Миграция 00021: Down убирает столбец, индекс и триггеры, восстанавливает триггер 00020 и допускает повторное применение.
func TestMigration21DownAndUp(t *testing.T) {
	env := newTestEnv(t)
	db, err := openSQL(env.ctx, string(env.path("d.ledgerit")))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.UpTo(env.ctx, 21); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 20); err != nil {
		t.Fatal(err)
	}
	left := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE '%writeoff%'`)
	cols := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('counterparty') WHERE name = 'writeoff_account_id'`)
	kind := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'invent_account_kind_update'
	  AND sql NOT LIKE '%writeoff_account_id%'`)
	if left != 0 || cols != 0 || kind != 1 {
		t.Errorf("objects left after Down: %d, columns: %d, old trigger restored: %d", left, cols, kind)
	}
	if _, err = p.UpTo(env.ctx, 21); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// Открытие БД схемы 00020: счета списания у контрагентов пусты, строки списания добавлены на языке БД,
// счет источника поступлений сохранен.
func TestMigration21OnExistingDatabase(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("old20.ledgerit")
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA application_id = "+itoa(ApplicationID))
	if _, err = p.UpTo(env.ctx, 20); err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA user_version = 20")
	mustExecDB(t, env, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(t, env, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'ru_RU', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(t, env, db, `INSERT INTO counterparty (lft, rgt, level, code, full_code, name) VALUES (1, 2, 0, 'C', 'C', 'Contractor')`)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(`SELECT label || '=' || sort_order FROM invent_operation WHERE id = 'writeoff'`); got != "Списание=500" {
		t.Errorf("invent operation = %q", got)
	}
	if got := env.queryStr(`SELECT label || '=' || is_auto FROM ledger_operation WHERE id = 'invent_writeoff'`); got != "Списание товаров=1" {
		t.Errorf("ledger operation = %q", got)
	}
	cs, err := env.svc.ListCounterparties(env.ctx)
	if err != nil || len(cs) != 1 || cs[0].WriteoffAccount.ID != 0 || cs[0].WriteoffAccountEffective.ID != 0 {
		t.Errorf("counterparties = %+v, err = %v", cs, err)
	}
}
