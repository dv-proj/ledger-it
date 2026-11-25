package database

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// shortPair возвращает парный счет недостач USD ("ASSETH"); счет создается при первом обращении.
func (e *inventEnv) shortPair() ledger.AccountID {
	e.t.Helper()
	if id := e.queryInt(`SELECT ifnull((SELECT id FROM ledger_accounts WHERE full_code = 'ASSETH'), 0)`); id != 0 {
		return ledger.AccountID(id)
	}
	return e.createOK(ledger.AccountInput{Code: "ASSETH", Name: "ASSETH", Currency: "USD", Kind: ledger.KindAssets}).ID
}

// eurShortPair возвращает парный счет недостач EUR ("EUROS2"); счет создается при первом обращении.
func (e *inventEnv) eurShortPair() ledger.AccountID {
	e.t.Helper()
	if id := e.queryInt(`SELECT ifnull((SELECT id FROM ledger_accounts WHERE full_code = 'EUROS2'), 0)`); id != 0 {
		return ledger.AccountID(id)
	}
	return e.createOK(ledger.AccountInput{Code: "EUROS2", Name: "EUROS2", Currency: "EUR", Kind: ledger.KindAssets}).ID
}

// cor возвращает значения корректировки: склад MAIN, парный счет излишков (from_account) - USD ASSET, недостач
// (to_account) - USD ASSETH, переданные строки (счета строк задаются в строках).
func (e *inventEnv) cor(lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: inventDT, Note: "correction", OperationID: ledger.InventCorrectionOperation,
		FromLocationID: ledger.LocationID(e.loc), FromAccountID: e.usd, ToAccountID: e.shortPair(), Lines: lines}
}

// rawLines возвращает значения строк журнала как они хранятся в БД: "qty/amount" через запятую по порядку id.
func (e *inventEnv) rawLines(id ledger.InventJournalID) string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull(group_concat(qty || '/' || amount, ','), '') FROM (SELECT qty, amount FROM invent_trans
	  WHERE invent_journal_id = ? ORDER BY id)`, int64(id))
}

// Структура корректировки проверяется при сохранении: склад, знаки строк, парные счета и их валюты, справочники.
func TestCorrectionSaveViolations(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	cp := env.newCounterparty("CUST")
	loc2 := env.location("WH2")
	virtual, trading := ledger.AccountID(env.virtualAccount()), ledger.AccountID(env.tradingAccount())
	ok := env.ln(2, 100, env.usd2)
	mod := func(f func(in *ledger.InventInput)) ledger.InventInput {
		in := env.cor(ok)
		f(&in)
		return in
	}
	tests := []struct {
		name string
		in   ledger.InventInput
		want [][2]string
	}{
		{"surplus", env.cor(ok), nil},
		{"shortage", env.cor(env.ln(-2, -100, env.usd2)), nil},
		{"counterparty", mod(func(in *ledger.InventInput) { in.CounterpartyID = cp }), nil},
		{"second location equals first", mod(func(in *ledger.InventInput) { in.ToLocationID = in.FromLocationID }), nil},
		{"pair accounts unset (draft)", mod(func(in *ledger.InventInput) { in.FromAccountID, in.ToAccountID = 0, 0 }), nil},
		{"line account unset (draft)", env.cor(env.ln(2, 100, 0)), nil},
		{"qty only", env.cor(env.ln(2, 0, env.usd2)), nil},
		{"amount only", env.cor(env.ln(0, -5, env.usd2)), nil},
		{"both zero", env.cor(env.ln(0, 0, env.usd2)), nil},
		{"negative amount_sum", mod(func(in *ledger.InventInput) { in.AmountSum = -100 }), nil},
		{"no from location", mod(func(in *ledger.InventInput) { in.FromLocationID = 0 }),
			[][2]string{{"from_location_id", ledger.KeyInventLocationRequired}}},
		{"second location differs", mod(func(in *ledger.InventInput) { in.ToLocationID = loc2 }),
			[][2]string{{"to_location_id", ledger.KeyInventLocationMismatch}}},
		{"second location only", mod(func(in *ledger.InventInput) { in.FromLocationID, in.ToLocationID = 0, loc2 }),
			[][2]string{{"from_location_id", ledger.KeyInventLocationRequired}, {"to_location_id", ledger.KeyInventLocationMismatch}}},
		{"unknown from location", mod(func(in *ledger.InventInput) { in.FromLocationID = 9999 }),
			[][2]string{{"from_location_id", ledger.KeyInventLocationUnknown}}},
		{"pair currencies differ", mod(func(in *ledger.InventInput) { in.ToAccountID = env.eur }),
			[][2]string{{"from_account_id", ledger.KeyInventPairCurrencyMismatch}, {"to_account_id", ledger.KeyInventPairCurrencyMismatch}}},
		{"unknown pair accounts", mod(func(in *ledger.InventInput) { in.FromAccountID, in.ToAccountID = 9998, 9999 }),
			[][2]string{{"from_account_id", ledger.KeyInventAccountUnknown}, {"to_account_id", ledger.KeyInventAccountUnknown}}},
		{"virtual pair account", mod(func(in *ledger.InventInput) { in.FromAccountID = virtual }),
			[][2]string{{"from_account_id", ledger.KeyInventAccountInvalid}}},
		{"trading pair account", mod(func(in *ledger.InventInput) { in.ToAccountID = trading }),
			[][2]string{{"to_account_id", ledger.KeyInventAccountInvalid}}},
		{"virtual line account", env.cor(env.ln(2, 100, virtual)), [][2]string{{"lines[0].account_id", ledger.KeyInventAccountInvalid}}},
		{"unknown counterparty", mod(func(in *ledger.InventInput) { in.CounterpartyID = 9999 }),
			[][2]string{{"counterparty_id", ledger.KeyInventCounterpartyUnknown}}},
		{"unknown item", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = 9999 }),
			[][2]string{{"lines[0].item_id", ledger.KeyInventItemUnknown}}},
		{"service", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = env.service }),
			[][2]string{{"lines[0].item_id", ledger.KeyInventItemService}}},
		{"qty up, amount down", env.cor(env.ln(2, -100, env.usd2)), [][2]string{{"lines[0].amount", ledger.KeyInventLineSignMismatch}}},
		{"qty down, amount up", env.cor(ok, env.ln(-2, 100, env.usd2)), [][2]string{{"lines[1].amount", ledger.KeyInventLineSignMismatch}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j, vs, err := env.svc.CreateInventJournal(env.ctx, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got := pairsOf(vs); len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Fatalf("violations = %v, want %v", got, tt.want)
			}
			if len(tt.want) == 0 && (j.ID == 0 || j.Operation.ID != ledger.InventCorrectionOperation) {
				t.Errorf("journal = %+v", j)
			}
		})
	}
}

// Сохраненная корректировка: значения строк и сумма шапки хранятся со своим знаком как введены, поля шапки как заданы
// (второе место хранения не меняется), amount_sum при одной валюте - сумма строк со знаком, при разных - введенное
// значение; парные счета по умолчанию от контрагента не подставляются.
func TestCorrectionSave(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	cp := env.createCounterparty(ledger.CounterpartyInput{Code: "P", Name: "Parent", IncomeAccount: env.usd2, WriteoffAccount: env.usd})
	in := env.cor(env.ln(5, 1000, env.usd2), env.ln(-2, -300, env.usd2), env.ln(0, 0, env.usd2), env.ln(3, 0, env.usd2))
	in.CounterpartyID, in.ToLocationID, in.AmountSum = cp.ID, in.FromLocationID, 99999 // сумма шапки игнорируется
	j := env.newJ(in)
	if j.AmountSum != 700 || j.Counterparty.ID != cp.ID || j.FromLocation.ID != ledger.LocationID(env.loc) ||
		j.ToLocation.ID != ledger.LocationID(env.loc) || j.FromAccount.ID != env.usd || j.ToAccount.ID != env.shortPair() ||
		j.Operation.ID != ledger.InventCorrectionOperation || j.Operation.Label != "Correction" || j.Posted || len(j.Lines) != 4 {
		t.Fatalf("journal = %+v", j)
	}
	for i, l := range j.Lines {
		if l.Account.ID != env.usd2 || l.Qty != []ledger.Quantity{5, -2, 0, 3}[i] || l.Amount != []ledger.Amount{1000, -300, 0, 0}[i] {
			t.Errorf("line %d = %+v", i, l)
		}
	}
	// В БД - как введено, со знаком.
	if got := env.rawLines(j.ID); got != "5/1000,-2/-300,0/0,3/0" {
		t.Errorf("raw lines = %s", got)
	}
	if got := env.queryInt(`SELECT amount_sum FROM invent_journal WHERE id = ?`, int64(j.ID)); got != 700 {
		t.Errorf("raw amount_sum = %d", got)
	}
	if got := env.queryStr(`SELECT ifnull(to_location_id, 'N') || '/' || from_location_id FROM invent_journal WHERE id = ?`, int64(j.ID)); got !=
		itoa(env.loc)+"/"+itoa(env.loc) {
		t.Errorf("raw locations = %s", got)
	}
	// Изменение: нетто отрицательное, одна пара счетов EUR (разные валюты - сумма вводится со знаком), строки заменены.
	upd := env.cor(env.ln(-2, -300, env.usd2))
	upd.FromAccountID, upd.ToAccountID, upd.AmountSum = env.eur, env.eur, -270
	got, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, upd)
	if err != nil || len(vs) > 0 || got.AmountSum != -270 || got.ToAccount.Currency.ID != "EUR" || len(got.Lines) != 1 ||
		got.ToLocation.ID != 0 {
		t.Fatalf("update: %+v, %v, %v", got, vs, err)
	}
	if env.rawLines(j.ID) != "-2/-300" || env.queryInt(`SELECT amount_sum FROM invent_journal WHERE id = ?`, int64(j.ID)) != -270 {
		t.Error("raw values after update")
	}
	// Фильтр списка включает корректировку.
	env.newJ(env.in(env.ln(1, 1, env.usd2)))
	list, err := env.svc.ListInventJournals(env.ctx, ledger.InventFilter{Operation: ledger.InventCorrectionOperation})
	if err != nil || len(list) != 1 || list[0].ID != j.ID || list[0].AmountSum != -270 || list[0].Lines[0].Qty != -2 {
		t.Errorf("filtered list = %+v, err = %v", list, err)
	}
	if vs, err = env.svc.DeleteInventJournal(env.ctx, j.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete: %v, %v", vs, err)
	}
}

// Корректировка: парного счета по умолчанию нет; счет строки подбирается как у списания (единственный счет остатка в
// месте хранения, иначе счет группы) и подставляется при сохранении.
func TestCorrectionDefaults(t *testing.T) {
	env := newInventEnv(t)
	cp := env.createCounterparty(ledger.CounterpartyInput{Code: "P", Name: "Parent", IncomeAccount: env.usd2, WriteoffAccount: env.usd})
	grpID := ledger.ItemGroupID(env.queryInt(`SELECT id FROM item_group WHERE code = 'GOODS'`))
	if _, vs, err := env.svc.UpdateItemGroup(env.ctx, grpID, ledger.ItemGroupInput{Code: "GOODS", Name: "GOODS", DefaultAccount: env.eur}); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	env.receive(5, 1500, env.usd2)
	loc, loc2 := ledger.LocationID(env.loc), env.location("WH2")
	resolve := func(l ledger.LocationID) ledger.InventDefaults {
		t.Helper()
		d, err := env.svc.ResolveInventDefaults(env.ctx, ledger.InventCorrectionOperation, cp.ID, l, []ledger.ItemID{env.item})
		if err != nil || len(d.Items) != 1 {
			t.Fatalf("resolve: %+v, %v", d, err)
		}
		return d
	}
	if d := resolve(loc); d.PairAccount.ID != 0 || d.Items[0].Account.ID != env.usd2 {
		t.Errorf("with stock: pair %d, line %d", d.PairAccount.ID, d.Items[0].Account.ID)
	}
	if d := resolve(loc2); d.PairAccount.ID != 0 || d.Items[0].Account.ID != env.eur {
		t.Errorf("no stock: pair %d, line %d", d.PairAccount.ID, d.Items[0].Account.ID)
	}
	if d := resolve(0); d.Items[0].Account.ID != env.eur {
		t.Errorf("no location: line %d", d.Items[0].Account.ID)
	}
	// При сохранении подставляется счет строки; парные счета остаются пустыми.
	in := env.cor(env.ln(1, 10, 0))
	in.CounterpartyID, in.FromAccountID, in.ToAccountID = cp.ID, 0, 0
	j := env.newJ(in)
	if j.Lines[0].Account.ID != env.usd2 || j.FromAccount.ID != 0 || j.ToAccount.ID != 0 {
		t.Errorf("saved: line account %d, pair accounts %d/%d", j.Lines[0].Account.ID, j.FromAccount.ID, j.ToAccount.ID)
	}
}

// Излишек при одной валюте: дебет счета строки с номенклатурой, местом хранения и количеством, кредит парного счета
// излишков с контрагентом; остатки растут; отмена возвращает все.
func TestPostCorrectionSurplus(t *testing.T) {
	env := newInventEnv(t)
	cp := env.newCounterparty("CUST")
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()
	loc := ledger.LocationID(env.loc)

	in := env.cor(env.ln(3, 900, env.usd2))
	in.CounterpartyID, in.AmountSum = cp, 99999
	j := env.postJ(env.newJ(in).ID)
	if env.batchCount() != batches+1 || j.AmountSum != 900 || j.Operation.ID != ledger.InventCorrectionOperation {
		t.Errorf("batches = %d, amount_sum = %d", env.batchCount(), j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	if b.DateTime != inventDT || b.Notes != "№"+itoa(int64(j.ID))+" correction" || b.Operation.ID != ledger.InventCorrection || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	if want := []string{"ASSET2: 900", "ASSET: -900"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if l := b.Lines[0]; l.Item.ID != env.item || l.Location.ID != loc || l.Qty != 3 || l.Counterparty.ID != 0 {
		t.Errorf("stock line = %+v", l)
	}
	if l := b.Lines[1]; l.Item.ID != 0 || l.Qty != 0 || l.Counterparty.ID != cp {
		t.Errorf("pair line = %+v", l)
	}
	if got := env.stockOn(loc, env.usd2); got != "3/900" {
		t.Errorf("stock = %s, want 3/900", got)
	}
	if env.moved(b0, "ASSET2") != 900 || env.moved(b0, "ASSET") != -900 || env.moved(b0, "ASSETH") != 0 {
		t.Error("balances")
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("rates = %v, want none", got)
	}
	if env.rawLines(j.ID) != "3/900" || env.queryInt(`SELECT amount_sum FROM invent_journal WHERE id = ?`, int64(j.ID)) != 900 ||
		env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("raw values or bypass marker")
	}
	// Разнесенный журнал не меняется и не разносится повторно.
	before := env.invDump()
	if _, vs, err := env.svc.PostInventJournal(env.ctx, j.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", ledger.KeyInventAlreadyPosted}}) {
		t.Errorf("repost: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", ledger.KeyInventPosted}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by rejected operations")
	}
	un := env.unpostJ(j.ID)
	if un.Posted || un.AmountSum != 900 || len(un.Lines) != 1 {
		t.Errorf("unposted = %+v", un)
	}
	if got := env.stockOn(loc, env.usd2); got != "0/0" && got != "none" {
		t.Errorf("stock after unposting = %s", got)
	}
	if env.moved(b0, "ASSET2") != 0 || env.moved(b0, "ASSET") != 0 || env.batchCount() != batches {
		t.Error("balances or batches changed after unposting")
	}
}

// Недостача: кредит счета строки с отрицательными количеством и суммой, дебет парного счета недостач с контрагентом.
func TestPostCorrectionShortage(t *testing.T) {
	env := newInventEnv(t)
	cp := env.newCounterparty("CUST")
	env.receive(5, 1500, env.usd2)
	b0 := env.snapshot()
	loc := ledger.LocationID(env.loc)

	in := env.cor(env.ln(-2, -600, env.usd2))
	in.CounterpartyID = cp
	j := env.postJ(env.newJ(in).ID)
	if j.AmountSum != -600 {
		t.Errorf("amount_sum = %d", j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	if want := []string{"ASSET2: -600", "ASSETH: 600"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if l := b.Lines[0]; l.Item.ID != env.item || l.Location.ID != loc || l.Qty != -2 || b.Lines[1].Counterparty.ID != cp {
		t.Errorf("lines = %+v", b.Lines)
	}
	if got := env.stockOn(loc, env.usd2); got != "3/900" {
		t.Errorf("stock = %s, want 3/900", got)
	}
	if env.moved(b0, "ASSET2") != -600 || env.moved(b0, "ASSETH") != 600 || env.moved(b0, "ASSET") != 0 {
		t.Error("balances")
	}
	env.unpostJ(j.ID)
	if got := env.stockOn(loc, env.usd2); got != "5/1500" {
		t.Errorf("stock after unposting = %s", got)
	}
}

// Излишки и недостачи в одном документе: по строке на каждую, по одной парной проводке на направление; остаток меняется
// на нетто.
func TestPostCorrectionBothDirections(t *testing.T) {
	env := newInventEnv(t)
	cp := env.newCounterparty("CUST")
	env.receive(5, 1500, env.usd2)
	b0 := env.snapshot()
	loc := ledger.LocationID(env.loc)

	in := env.cor(env.ln(2, 400, env.usd2), env.ln(-1, -100, env.usd2), env.ln(1, 50, env.usd2))
	in.CounterpartyID = cp
	j := env.postJ(env.newJ(in).ID)
	if j.AmountSum != 350 {
		t.Errorf("amount_sum = %d, want 350", j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	if want := []string{"ASSET2: 400", "ASSET2: -100", "ASSET2: 50", "ASSET: -450", "ASSETH: 100"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[3].Counterparty.ID != cp || b.Lines[4].Counterparty.ID != cp || b.Lines[0].Qty != 2 || b.Lines[1].Qty != -1 {
		t.Errorf("lines = %+v", b.Lines)
	}
	if got := env.stockOn(loc, env.usd2); got != "7/1850" {
		t.Errorf("stock = %s, want 7/1850", got)
	}
	if env.moved(b0, "ASSET2") != 350 || env.moved(b0, "ASSET") != -450 || env.moved(b0, "ASSETH") != 100 {
		t.Error("balances")
	}
	env.unpostJ(j.ID)
	if got := env.stockOn(loc, env.usd2); got != "5/1500" {
		t.Errorf("stock after unposting = %s", got)
	}
}

// Количество без суммы и сумма без количества: остатки меняются по тому полю, которое задано; пара парных проводок
// создается для каждого направления, даже при нулевой сумме.
func TestPostCorrectionQtyOnlyAmountOnly(t *testing.T) {
	env := newInventEnv(t)
	env.receive(5, 1500, env.usd2)
	loc := ledger.LocationID(env.loc)

	// Только количество (излишек): стоимость остатка не меняется, парная проводка нулевая.
	q := env.postJ(env.newJ(env.cor(env.ln(2, 0, env.usd2))).ID)
	b := env.batchOf(q.BatchID)
	if want := []string{"ASSET2: 0", "ASSET: 0"}; !reflect.DeepEqual(lineCodes(b), want) || b.Lines[0].Qty != 2 {
		t.Errorf("qty-only lines = %v, %+v", lineCodes(b), b.Lines[0])
	}
	if got := env.stockOn(loc, env.usd2); got != "7/1500" {
		t.Errorf("stock = %s, want 7/1500", got)
	}
	// Только сумма (недостача и излишек): количество не меняется.
	a := env.postJ(env.newJ(env.cor(env.ln(0, -300, env.usd2), env.ln(0, 100, env.usd2), env.ln(-1, 0, env.usd2))).ID)
	b = env.batchOf(a.BatchID)
	if want := []string{"ASSET2: -300", "ASSET2: 100", "ASSET2: 0", "ASSET: -100", "ASSETH: 300"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("amount-only lines = %v, want %v", lineCodes(b), want)
	}
	if l := b.Lines[0]; l.Item.ID != env.item || l.Location.ID != loc || l.Qty != 0 || b.Lines[2].Qty != -1 {
		t.Errorf("amount-only line = %+v", l)
	}
	if got := env.stockOn(loc, env.usd2); got != "6/1300" {
		t.Errorf("stock = %s, want 6/1300", got)
	}
	if a.AmountSum != -200 {
		t.Errorf("amount_sum = %d, want -200", a.AmountSum)
	}
	env.unpostJ(a.ID)
	env.unpostJ(q.ID)
	if got := env.stockOn(loc, env.usd2); got != "5/1500" {
		t.Errorf("stock after unposting = %s", got)
	}
}

// Остатки защищены при разноске: нельзя уйти в минус по количеству и по стоимости, нельзя оставить стоимость без
// количества и добавить стоимость в отсутствующий остаток; журнал и БД не меняются.
func TestPostCorrectionStockInsufficient(t *testing.T) {
	env := newInventEnv(t)
	other := env.createOK(ledger.AccountInput{Code: "ASSET3", Name: "ASSET3", Currency: "USD", Kind: ledger.KindAssets}).ID
	income := env.receive(5, 1500, env.usd2)
	for name, in := range map[string]ledger.InventInput{
		"qty too big":               env.cor(env.ln(-6, 0, env.usd2)),
		"amount too big":            env.cor(env.ln(0, -1600, env.usd2)),
		"all qty, part of amount":   env.cor(env.ln(-5, -1000, env.usd2)),
		"another account":           env.cor(env.ln(-1, -100, other)),
		"amount only, no stock row": env.cor(env.ln(0, 100, other)),
	} {
		j := env.newJ(in)
		vs := env.woViolations(j.ID)
		if len(vs) != 1 || vs[0].Key != ledger.KeyStockInsufficient || vs[0].Field != "lines" {
			t.Errorf("%s: violations = %+v", name, vs)
		}
	}
	// Количество без суммы добавляется и в отсутствующий остаток.
	env.postJ(env.newJ(env.cor(env.ln(2, 0, other))).ID)
	if got := env.stockOn(ledger.LocationID(env.loc), other); got != "2/0" {
		t.Errorf("stock = %s, want 2/0", got)
	}
	// Все количество без суммы списано, стоимость осталась: остаток недопустим.
	j := env.newJ(env.cor(env.ln(-5, 0, env.usd2)))
	if vs := env.woViolations(j.ID); len(vs) != 1 || vs[0].Key != ledger.KeyStockInsufficient {
		t.Errorf("violations = %+v", vs)
	}
	// Излишек отменить нельзя, если товар уже списан.
	cor := env.postJ(env.newJ(env.cor(env.ln(3, 900, env.usd2))).ID)
	env.postJ(env.newJ(env.wo(env.ln(7, 2100, env.usd2))).ID)
	before := env.invDump()
	_, vs, err := env.svc.UnpostInventJournal(env.ctx, cor.ID)
	if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines", ledger.KeyStockUnpostInsufficient}}) {
		t.Fatalf("unpost correction: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by a rejected unposting")
	}
	_ = income
}

// Строка с нулями в обоих полях хранится, но при разноске игнорируется; журнал без действующих строк не разносится.
func TestPostCorrectionZeroLines(t *testing.T) {
	env := newInventEnv(t)
	loc := ledger.LocationID(env.loc)
	j := env.postJ(env.newJ(env.cor(env.ln(1, 100, env.usd2), env.ln(0, 0, 0))).ID)
	if len(j.Lines) != 2 || env.rawLines(j.ID) != "1/100,0/0" {
		t.Errorf("journal lines = %d, raw = %s", len(j.Lines), env.rawLines(j.ID))
	}
	if b := env.batchOf(j.BatchID); !reflect.DeepEqual(lineCodes(b), []string{"ASSET2: 100", "ASSET: -100"}) {
		t.Errorf("lines = %v", lineCodes(b))
	}
	if got := env.stockOn(loc, env.usd2); got != "1/100" {
		t.Errorf("stock = %s", got)
	}
	// Нет действующих строк: пустой журнал, только нули, только строка без счета с нулями.
	for name, in := range map[string]ledger.InventInput{
		"no lines":   env.cor(),
		"zero line":  env.cor(env.ln(0, 0, env.usd2)),
		"two zeroes": env.cor(env.ln(0, 0, env.usd2), env.ln(0, 0, 0)),
	} {
		id := env.newJ(in).ID
		if vs := env.woViolations(id); !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines", ledger.KeyInventLinesRequired}}) {
			t.Errorf("%s: violations = %v", name, pairsOf(vs))
		}
	}
}

// Парный счет нужен только для направления, строки которого есть; нужен склад; нужны счета действующих строк.
func TestPostCorrectionRules(t *testing.T) {
	env := newInventEnv(t)
	env.receive(5, 1500, env.usd2)
	surplus, shortage := env.ln(1, 100, env.usd2), env.ln(-1, -100, env.usd2)
	noFrom := func(in *ledger.InventInput) { in.FromAccountID = 0 }
	noTo := func(in *ledger.InventInput) { in.ToAccountID = 0 }
	noBoth := func(in *ledger.InventInput) { in.FromAccountID, in.ToAccountID = 0, 0 }
	noMod := func(in *ledger.InventInput) {}
	for name, tc := range map[string]struct {
		lines []ledger.InventLineInput
		mod   func(in *ledger.InventInput)
		want  [][2]string
	}{
		"surplus only, no shortage account": {[]ledger.InventLineInput{surplus}, noTo, nil},
		"shortage only, no surplus account": {[]ledger.InventLineInput{shortage}, noFrom, nil},
		"surplus without its account": {[]ledger.InventLineInput{surplus}, noFrom,
			[][2]string{{"from_account_id", ledger.KeyInventPairAccountRequired}}},
		"shortage without its account": {[]ledger.InventLineInput{shortage}, noTo,
			[][2]string{{"to_account_id", ledger.KeyInventPairAccountRequired}}},
		"both without accounts": {[]ledger.InventLineInput{surplus, shortage}, noBoth,
			[][2]string{{"from_account_id", ledger.KeyInventPairAccountRequired}, {"to_account_id", ledger.KeyInventPairAccountRequired}}},
		"qty-only surplus needs its account": {[]ledger.InventLineInput{env.ln(1, 0, env.usd2)}, noFrom,
			[][2]string{{"from_account_id", ledger.KeyInventPairAccountRequired}}},
		"pair is the line account": {[]ledger.InventLineInput{env.ln(1, 100, env.usd)}, noMod,
			[][2]string{{"lines[0].account_id", ledger.KeyInventAccountsSame}}},
		"line accounts in different currencies": {[]ledger.InventLineInput{surplus, env.ln(1, 5, env.eur)}, noMod,
			[][2]string{{"lines", ledger.KeyInventLinesCurrencyMixed}}},
	} {
		in := env.cor(tc.lines...)
		tc.mod(&in)
		id := env.newJ(in).ID
		if tc.want == nil {
			env.postJ(id)
			continue
		}
		if got := env.postViolations(id); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
	// У действующей строки нет счета (черновик без счета по умолчанию).
	id := env.newJ(env.cor(surplus)).ID
	if err := env.exec(`UPDATE invent_trans SET ledger_account_id = NULL, currency_id = NULL WHERE invent_journal_id = ?`, int64(id)); err != nil {
		t.Fatal(err)
	}
	if got := env.postViolations(id); !reflect.DeepEqual(got, [][2]string{{"lines[0].account_id", ledger.KeyInventLineAccountRequired}}) {
		t.Errorf("no line account: violations = %v", got)
	}
	// Журнал без места хранения не разносится (на сохранение место обязательно, поэтому правится в БД).
	id = env.newJ(env.cor(surplus)).ID
	if err := env.exec(`UPDATE invent_journal SET from_location_id = NULL WHERE id = ?`, int64(id)); err != nil {
		t.Fatal(err)
	}
	if got := env.postViolations(id); !reflect.DeepEqual(got, [][2]string{{"from_location_id", ledger.KeyInventLocationRequired}}) {
		t.Errorf("no location: violations = %v", got)
	}
}

// Разные валюты строк и парных счетов: amount_sum - нетто в валюте пары; парные суммы делятся по формуле, нетто
// равно amount_sum; торговые проводки и курс выводятся из нетто-сумм.
func TestPostCorrectionTwoCurrencies(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	env.receive(5, 1500, env.usd2)
	b0, rates := env.snapshot(), env.rates()
	loc := ledger.LocationID(env.loc)

	// Излишки 140 USD, недостачи 40 USD: нетто +100 USD = 90 EUR; парные суммы 126 и 36.
	in := env.cor(env.ln(2, 140, env.usd2), env.ln(-1, -40, env.usd2))
	in.FromAccountID, in.ToAccountID, in.AmountSum = env.eur, env.eurShortPair(), 90
	j := env.postJ(env.newJ(in).ID)
	if j.AmountSum != 90 {
		t.Errorf("amount_sum = %d", j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	want := []string{"ASSET2: 140", "ASSET2: -40", "EUROS: -126", "EUROS2: 36", cTradingOf("EUR") + ": 90", cTradingOf("USD") + ": -100"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if !b.Lines[4].AccountIsTrading || !b.Lines[5].AccountIsTrading || b.Lines[4].Item.ID != 0 || b.Lines[0].Qty != 2 || b.Lines[1].Qty != -1 {
		t.Errorf("lines = %+v", b.Lines)
	}
	for code, w := range map[string]int64{"ASSET2": 100, "EUROS": -126, "EUROS2": 36, cTradingOf("EUR"): 90, cTradingOf("USD"): -100, "ASSET": 0} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	if got := env.stockOn(loc, env.usd2); got != "6/1600" {
		t.Errorf("stock = %s, want 6/1600", got)
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 9/10"}) {
		t.Errorf("new rates = %v", got)
	}
	env.unpostJ(j.ID)
	if got := env.stockOn(loc, env.usd2); got != "5/1500" {
		t.Errorf("stock after unposting = %s", got)
	}
	for _, code := range []string{"ASSET2", "EUROS", "EUROS2", cTradingOf("EUR"), cTradingOf("USD")} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unposting = %d", code, got)
		}
	}

	// Только недостача: вся сумма - парная проводка недостач.
	sh := env.cor(env.ln(-2, -600, env.usd2))
	sh.FromAccountID, sh.ToAccountID, sh.AmountSum = 0, env.eurShortPair(), -540
	b = env.batchOf(env.postJ(env.newJ(sh).ID).BatchID)
	if want = []string{"ASSET2: -600", "EUROS2: 540", cTradingOf("EUR") + ": -540", cTradingOf("USD") + ": 600"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("shortage lines = %v, want %v", lineCodes(b), want)
	}
}

// Разные валюты: нарушения amount_sum и курса; нулевые суммы строк курса не требуют.
func TestPostCorrectionTwoCurrenciesRules(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	env.receive(5, 1500, env.usd2)
	rates := env.rates()
	mk := func(sum ledger.Amount, lines ...ledger.InventLineInput) ledger.InventJournalID {
		in := env.cor(lines...)
		in.FromAccountID, in.ToAccountID, in.AmountSum = env.eur, env.eurShortPair(), sum
		return env.newJ(in).ID
	}
	for name, tc := range map[string]struct {
		id   ledger.InventJournalID
		want [][2]string
	}{
		"no amount_sum":      {mk(0, env.ln(1, 100, env.usd2)), [][2]string{{"amount_sum", ledger.KeyInventAmountSumRequired}}},
		"wrong sign":         {mk(-50, env.ln(1, 100, env.usd2)), [][2]string{{"amount_sum", ledger.KeyInventAmountSumSign}}},
		"wrong sign, short":  {mk(50, env.ln(-1, -100, env.usd2)), [][2]string{{"amount_sum", ledger.KeyInventAmountSumSign}}},
		"zero net":           {mk(0, env.ln(1, 100, env.usd2), env.ln(-1, -100, env.usd2)), [][2]string{{"lines", ledger.KeyBatchRateSign}}},
		"zero net, with sum": {mk(10, env.ln(1, 100, env.usd2), env.ln(-1, -100, env.usd2)), [][2]string{{"lines", ledger.KeyBatchRateSign}}},
		"zero amounts, sum":  {mk(10, env.ln(1, 0, env.usd2)), [][2]string{{"amount_sum", ledger.KeyInventAmountSumSign}}},
	} {
		if got := env.postViolations(tc.id); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
	// Все суммы нулевые: курс не нужен, парные проводки нулевые.
	j := env.postJ(mk(0, env.ln(1, 0, env.usd2), env.ln(-1, 0, env.usd2)))
	b := env.batchOf(j.BatchID)
	if want := []string{"ASSET2: 0", "ASSET2: 0", "EUROS: 0", "EUROS2: 0", cTradingOf("EUR") + ": 0", cTradingOf("USD") + ": 0"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("zero lines = %v, want %v", lineCodes(b), want)
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("rates = %v, want none", got)
	}
}

// У валюты нет торгового счета: нарушение в поле парного счета (валюта пары) и в поле "lines" (валюта строк).
func TestPostCorrectionTradingMissing(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	del := func(cur string) {
		t.Helper()
		id := env.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = ?`, cur)
		if vs, err := env.svc.DeleteAccount(env.ctx, ledger.AccountID(id)); err != nil || len(vs) > 0 {
			t.Fatalf("delete trading account %s: %v, %v", cur, vs, err)
		}
	}
	mk := func(shortage bool) ledger.InventJournalID {
		in := env.cor(env.ln(1, 100, env.usd2))
		in.FromAccountID, in.ToAccountID, in.AmountSum = env.eur, env.eurShortPair(), 90
		if shortage {
			in = env.cor(env.ln(-1, -100, env.usd2))
			in.FromAccountID, in.ToAccountID, in.AmountSum = 0, env.eur, -90
		}
		return env.newJ(in).ID
	}
	surplus, shortage := mk(false), mk(true)
	del("EUR")
	_, vs, err := env.svc.PostInventJournal(env.ctx, surplus)
	if err != nil || len(vs) != 1 || vs[0].Field != "from_account_id" || vs[0].Key != ledger.KeyInventTradingAccountMissing || vs[0].Params["currency_id"] != "EUR" {
		t.Errorf("surplus: violations = %+v, err = %v", vs, err)
	}
	if _, vs, err = env.svc.PostInventJournal(env.ctx, shortage); err != nil || len(vs) != 1 || vs[0].Field != "to_account_id" ||
		vs[0].Key != ledger.KeyInventTradingAccountMissing {
		t.Errorf("shortage: violations = %+v, err = %v", vs, err)
	}
	env.ensureEUR()
	del("USD")
	if _, vs, err = env.svc.PostInventJournal(env.ctx, surplus); err != nil || len(vs) != 1 || vs[0].Field != "lines" ||
		vs[0].Key != ledger.KeyInventTradingAccountMissing || vs[0].Params["currency_id"] != "USD" {
		t.Errorf("lines currency: violations = %+v, err = %v", vs, err)
	}
}

// Нарушения проводок (например, контрагент обязателен у парного счета) указывают поле журнала в params["invent_field"].
func TestPostCorrectionViolationFields(t *testing.T) {
	env := newInventEnv(t)
	env.receive(5, 1500, env.usd2)
	req := env.createOK(ledger.AccountInput{Code: "REQ", Name: "REQ", Currency: "USD", Kind: ledger.KindAssets,
		CounterpartyRequired: ledger.RequirementYes}).ID
	in := env.cor(env.ln(1, 100, env.usd2), env.ln(-1, -50, env.usd2))
	in.FromAccountID = req
	_, vs, err := env.svc.PostInventJournal(env.ctx, env.newJ(in).ID)
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyBatchCounterpartyRequired || vs[0].Params[ledger.ParamInventField] != "counterparty_id" {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	// С контрагентом журнала та же парная проводка проходит.
	in.CounterpartyID = env.newCounterparty("CUST")
	env.postJ(env.newJ(in).ID)
}

// Переводы названий типа операции и нарушений корректировки есть во всех языках и содержат свои параметры.
func TestCorrectionTexts(t *testing.T) {
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		for key, param := range map[string]string{
			ledger.InventCorrectionOperation.NameKey(): "", ledger.InventCorrection.NameKey(): "", ledger.KeyInventLocationMismatch: "",
			ledger.KeyInventLineSignMismatch: "", ledger.KeyInventPairCurrencyMismatch: "{currencies}", ledger.KeyInventAmountSumSign: "",
		} {
			if got := i18n.T(lang, key); got == key || got == "" || (param != "" && !strings.Contains(got, param)) {
				t.Errorf("%s %s = %q", lang, key, got)
			}
		}
	}
}
