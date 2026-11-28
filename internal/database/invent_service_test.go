package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// inventDT - дата и время журналов в тестах.
const inventDT = 20260301101500

// journalEnv - inventEnv, где склад MAIN привязан к счету ASSET2 (USD), склад WH_EUR - к счету STOCK_EUR (EUR),
// склад BARE создан без счета; есть торговый счет EUR.
type journalEnv struct {
	*inventEnv
	main, whEUR, bare ledger.LocationID
	stockEUR          ledger.AccountID
}

func newJournalEnv(t *testing.T) *journalEnv {
	t.Helper()
	env := newInventEnv(t)
	env.ensureEUR()
	e := &journalEnv{inventEnv: env, main: ledger.LocationID(env.loc)}
	env.bindLocation(e.main, env.usd2)
	e.stockEUR = env.createOK(ledger.AccountInput{Code: "STOCK_EUR", Name: "STOCK_EUR", Currency: "EUR", Kind: ledger.KindAssets}).ID
	e.whEUR = env.newLocation("WH_EUR", e.stockEUR)
	e.bare = env.newLocation("BARE", 0)
	return e
}

// in возвращает значения журнала поступления: парный счет (from_account) - USD ASSET, склад (to_location) MAIN,
// переданные строки.
func (e *inventEnv) in(lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: inventDT, Note: "receipt", ToLocationID: ledger.LocationID(e.loc),
		FromAccountID: e.usd, Lines: lines}
}

// ln возвращает строку журнала с товаром env.item.
func (e *inventEnv) ln(qty ledger.Quantity, amount ledger.Amount) ledger.InventLineInput {
	return ledger.InventLineInput{ItemID: e.item, Qty: qty, Amount: amount}
}

// newJ создает журнал и проверяет отсутствие нарушений.
func (e *inventEnv) newJ(in ledger.InventInput) ledger.InventJournal {
	e.t.Helper()
	j, vs, err := e.svc.CreateInventJournal(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create journal: violations = %+v, err = %v", vs, err)
	}
	return j
}

// postJ разносит журнал и проверяет отсутствие нарушений.
func (e *inventEnv) postJ(id ledger.InventJournalID) ledger.InventJournal {
	e.t.Helper()
	j, vs, err := e.svc.PostInventJournal(e.ctx, id)
	if err != nil || len(vs) > 0 || !j.Posted || j.BatchID == 0 {
		e.t.Fatalf("post journal %d: journal = %+v, violations = %+v, err = %v", id, j, vs, err)
	}
	return j
}

// unpostJ отменяет разноску журнала и проверяет отсутствие нарушений.
func (e *inventEnv) unpostJ(id ledger.InventJournalID) ledger.InventJournal {
	e.t.Helper()
	j, vs, err := e.svc.UnpostInventJournal(e.ctx, id)
	if err != nil || len(vs) > 0 || j.Posted || j.BatchID != 0 {
		e.t.Fatalf("unpost journal %d: journal = %+v, violations = %+v, err = %v", id, j, vs, err)
	}
	return j
}

// postRejectedJ разносит журнал, ожидая нарушения, проверяет, что БД не изменилась, и возвращает пары "поле, ключ".
func (e *inventEnv) postRejectedJ(id ledger.InventJournalID) [][2]string {
	e.t.Helper()
	before := e.invDump()
	_, vs, err := e.svc.PostInventJournal(e.ctx, id)
	if err != nil {
		e.t.Fatalf("post journal %d: %v", id, err)
	}
	if e.invDump() != before {
		e.t.Errorf("post journal %d: the database changed", id)
	}
	return pairsOf(vs)
}

// invStock возвращает остаток номенклатуры на складе в виде "qty/amount" или "none".
func (e *inventEnv) invStock(item ledger.ItemID, loc ledger.LocationID) string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull((SELECT qty || '/' || amount FROM item_stocks WHERE item_id = ? AND location_id = ?), 'none')`,
		int64(item), int64(loc))
}

// invDump дополняет dump журналами, остатками и признаком обхода: по нему проверяется отсутствие изменений.
func (e *inventEnv) invDump() string {
	e.t.Helper()
	return e.dump() + "#" + e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT id || '|' || ifnull(ledger_batch_id, 'N') || '|' ||
	  amount_sum || '|' || ifnull(from_account_id, '') || '|' || ifnull(to_account_id, '') || '|' || ifnull(currency_id, '') || '|' ||
	  note AS x FROM invent_journal ORDER BY id)`) + "#" +
		e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT id || '|' || invent_journal_id || '|' || qty || '|' ||
	  amount AS x FROM invent_trans ORDER BY id)`) + "#" +
		e.queryStr(`SELECT ifnull(group_concat(item_id || '|' || location_id || '|' || qty || '|' || amount, ';'), '')
	  FROM (SELECT * FROM item_stocks ORDER BY item_id, location_id)`) + "#" +
		itoa(e.queryInt(`SELECT count(*) FROM ledger_auto_bypass`))
}

// pairsOf возвращает пары "поле, ключ" нарушений.
func pairsOf(vs []ledger.Violation) [][2]string { return violationPairs(vs) }

// Создание, чтение, изменение (строки заменяются целиком), список с фильтрами и удаление журнала.
func TestInventCreateUpdateDeleteList(t *testing.T) {
	env := newJournalEnv(t)
	ops, err := env.svc.ListInventOperations(env.ctx)
	if err != nil || len(ops) != 4 || ops[0].ID != ledger.InventIncomeOperation || ops[0].Label != "Receipt" ||
		ops[1].ID != ledger.InventTransferOperation || ops[1].Label != "Transfer" ||
		ops[2].ID != ledger.InventCorrectionOperation || ops[2].Label != "Correction" ||
		ops[3].ID != ledger.InventWriteoffOperation || ops[3].Label != "Writeoff" {
		t.Fatalf("operations = %+v, err = %v", ops, err)
	}
	in := env.in(env.ln(2, 1000), env.ln(3, 500))
	in.OperationID = "" // по умолчанию - income
	in.CounterpartyID = env.newCounterparty("C1")
	j := env.newJ(in)
	if j.ID == 0 || j.DateTime != inventDT || j.Note != "receipt" || j.Operation.ID != "income" || j.Operation.Label != "Receipt" ||
		j.Counterparty.ID != in.CounterpartyID || j.Counterparty.FullCode != "C1" || j.ToLocation.ID != env.main ||
		j.ToLocation.Code == "" || j.FromAccount.ID != env.usd || j.FromAccount.FullCode != "ASSET" ||
		j.FromAccount.Currency.ID != "USD" || j.FromAccount.Currency.Denom != 100 || j.AmountSum != 1500 || j.LinesSum != 1500 ||
		j.Currency.ID != "USD" || j.Currency.Denom != 100 || j.AmountCurrency.ID != "" || j.ToStock.ID != env.usd2 || j.Posted ||
		j.BatchID != 0 {
		t.Errorf("journal = %+v", j)
	}
	if len(j.Lines) != 2 || j.Lines[0].ID >= j.Lines[1].ID || j.Lines[0].Item.ID != env.item || j.Lines[0].Item.Name != "Goods" ||
		j.Lines[0].Item.Unit.Code != "pcs" || j.Lines[0].Qty != 2 || j.Lines[0].Amount != 1000 || j.Lines[0].Account.ID != env.usd2 ||
		j.Lines[0].Account.FullCode != "ASSET2" || j.Lines[0].Account.Currency.ID != "USD" || j.Lines[1].Qty != 3 {
		t.Errorf("lines = %+v", j.Lines)
	}
	if got := env.queryStr(`SELECT from_currency_id || '/' || currency_id FROM invent_journal WHERE id = ?`, int64(j.ID)); got != "USD/USD" {
		t.Errorf("stored currencies = %q", got)
	}

	// Пустой журнал без парного счета и без строк сохраняется как черновик; нулевая дата - текущий момент.
	now = func() time.Time { return time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	draft := env.newJ(ledger.InventInput{ToLocationID: env.main})
	if draft.DateTime != 20260506070809 || draft.FromAccount.ID != 0 || draft.FromAccount.Currency.ID != "" ||
		draft.Counterparty.ID != 0 || len(draft.Lines) != 0 || draft.AmountSum != 0 || draft.Currency.ID != "USD" {
		t.Errorf("draft = %+v", draft)
	}
	if got := env.queryStr(`SELECT ifnull(from_currency_id, 'NULL') FROM invent_journal WHERE id = ?`, int64(draft.ID)); got != "NULL" {
		t.Errorf("draft from_currency_id = %q", got)
	}

	// Изменение заменяет строки целиком.
	upd := env.in(env.ln(7, 700))
	upd.Note = "changed"
	got, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, upd)
	if err != nil || len(vs) > 0 || got.ID != j.ID || got.Note != "changed" || len(got.Lines) != 1 || got.Lines[0].Qty != 7 ||
		got.AmountSum != 700 || got.Counterparty.ID != 0 {
		t.Fatalf("update: %+v, %v, %v", got, vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM invent_trans WHERE invent_journal_id = ?`, int64(j.ID)); n != 1 {
		t.Errorf("lines left = %d", n)
	}

	// Список: порядок (дата по убыванию, затем id) и фильтры.
	other := env.in(env.ln(1, 100))
	other.DateTime = 20260401000000
	late := env.newJ(other)
	posted := env.postJ(late.ID)
	list, err := env.svc.ListInventJournals(env.ctx, ledger.InventFilter{})
	if err != nil || len(list) != 3 || list[0].ID != draft.ID || list[1].ID != late.ID || list[2].ID != j.ID {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if !list[1].Posted || list[1].BatchID != posted.BatchID || len(list[1].Lines) != 1 || len(list[0].Lines) != 0 ||
		list[1].Lines[0].Account.ID != env.usd2 || list[1].LinesSum != 100 {
		t.Errorf("list rows = %+v", list)
	}
	for name, tc := range map[string]struct {
		f    ledger.InventFilter
		want []ledger.InventJournalID
	}{
		"from":      {ledger.InventFilter{DateFrom: 20260401000000}, []ledger.InventJournalID{draft.ID, late.ID}},
		"to":        {ledger.InventFilter{DateTo: inventDT}, []ledger.InventJournalID{j.ID}},
		"operation": {ledger.InventFilter{Operation: "income", DateFrom: 20260401000000}, []ledger.InventJournalID{draft.ID, late.ID}},
		"other op":  {ledger.InventFilter{Operation: "other"}, nil},
		"posted":    {ledger.InventFilter{Posted: ledger.PostedYes}, []ledger.InventJournalID{late.ID}},
		"unposted":  {ledger.InventFilter{Posted: ledger.PostedNo}, []ledger.InventJournalID{draft.ID, j.ID}},
	} {
		res, lerr := env.svc.ListInventJournals(env.ctx, tc.f)
		var ids []ledger.InventJournalID
		for _, r := range res {
			ids = append(ids, r.ID)
		}
		if lerr != nil || !reflect.DeepEqual(ids, tc.want) {
			t.Errorf("%s: ids = %v, want %v, err = %v", name, ids, tc.want, lerr)
		}
	}

	// Удаление: строки уходят вместе с журналом; неизвестный id - ошибка.
	if vs, err = env.svc.DeleteInventJournal(env.ctx, j.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: %v, %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM invent_trans WHERE invent_journal_id = ?`, int64(j.ID)); n != 0 {
		t.Errorf("lines of the deleted journal left: %d", n)
	}
	if _, err = env.svc.DeleteInventJournal(env.ctx, j.ID); !errors.Is(err, ErrInventJournalNotFound) {
		t.Errorf("delete unknown: %v", err)
	}
	if _, _, err = env.svc.UpdateInventJournal(env.ctx, 999, upd); !errors.Is(err, ErrInventJournalNotFound) {
		t.Errorf("update unknown: %v", err)
	}
	if _, _, err = env.svc.UpdateInventJournal(env.ctx, 0, upd); !errors.Is(err, ErrInventJournalNotFound) {
		t.Errorf("update id 0: %v", err)
	}
}

func TestInventNoDatabase(t *testing.T) {
	svc := New()
	ctx := t.Context()
	checks := map[string]func() error{
		"operations": func() error { _, err := svc.ListInventOperations(ctx); return err },
		"list":       func() error { _, err := svc.ListInventJournals(ctx, ledger.InventFilter{}); return err },
		"defaults":   func() error { _, err := svc.ResolveInventDefaults(ctx, "", 0, 0, ""); return err },
		"create":     func() error { _, _, err := svc.CreateInventJournal(ctx, ledger.InventInput{}); return err },
		"update":     func() error { _, _, err := svc.UpdateInventJournal(ctx, 1, ledger.InventInput{}); return err },
		"delete":     func() error { _, err := svc.DeleteInventJournal(ctx, 1); return err },
		"post":       func() error { _, _, err := svc.PostInventJournal(ctx, 1); return err },
		"unpost":     func() error { _, _, err := svc.UnpostInventJournal(ctx, 1); return err },
	}
	for name, f := range checks {
		if err := f(); !errors.Is(err, ErrNoDatabase) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// Валюта журнала: у поступления - введенная, пустая - валюта склада, склад без счета - валюта БД по умолчанию; у
// списания и корректировки - валюта склада (введенная не учитывается), склад без счета - пусто.
func TestInventJournalCurrency(t *testing.T) {
	env := newJournalEnv(t)
	for name, tc := range map[string]struct {
		in   ledger.InventInput
		want string
	}{
		"income, location currency":    {ledger.InventInput{DateTime: inventDT, ToLocationID: env.whEUR}, "EUR"},
		"income, chosen currency":      {ledger.InventInput{DateTime: inventDT, ToLocationID: env.whEUR, CurrencyID: "USD"}, "USD"},
		"income, location without acc": {ledger.InventInput{DateTime: inventDT, ToLocationID: env.bare}, "USD"},
		"writeoff ignores input": {ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventWriteoffOperation,
			FromLocationID: env.whEUR, CurrencyID: "USD"}, "EUR"},
		"correction": {ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventCorrectionOperation,
			FromLocationID: env.whEUR}, "EUR"},
		"transfer, source currency": {ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventTransferOperation,
			FromLocationID: env.main, ToLocationID: env.whEUR}, "USD"},
		"writeoff, location without acc": {ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventWriteoffOperation,
			FromLocationID: env.bare, CurrencyID: "USD"}, ""},
	} {
		j := env.newJ(tc.in)
		if string(j.Currency.ID) != tc.want {
			t.Errorf("%s: currency = %q, want %q", name, j.Currency.ID, tc.want)
		}
		if got := env.queryStr(`SELECT ifnull(currency_id, '') FROM invent_journal WHERE id = ?`, int64(j.ID)); got != tc.want {
			t.Errorf("%s: stored currency = %q", name, got)
		}
	}
	// Валюта БД по умолчанию без склада берется из настроек.
	if err := env.exec(`UPDATE settings SET default_currency_id = 'EUR'`); err != nil {
		t.Fatal(err)
	}
	if j := env.newJ(ledger.InventInput{DateTime: inventDT, ToLocationID: env.bare}); j.Currency.ID != "EUR" {
		t.Errorf("default currency = %q, want EUR", j.Currency.ID)
	}
	_, vs, err := env.svc.CreateInventJournal(env.ctx, ledger.InventInput{DateTime: inventDT, ToLocationID: env.main, CurrencyID: "XXX"})
	if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"currency_id", ledger.KeyInventCurrencyUnknown}}) || vs[0].Params["id"] != "XXX" {
		t.Errorf("unknown currency: %v, %v", vs, err)
	}
}

// Парный счет по умолчанию: счет контрагента (свой или ближайшего предка) с подбором по валюте [журнал, склад] среди
// него и его прямых субсчетов; не нашлось - сам счет; явный счет сильнее. ResolveInventDefaults отдает то же.
func TestInventDefaultsFilling(t *testing.T) {
	env := newJournalEnv(t)
	// INC (GBP) с субсчетами INC~E (EUR) и INC~U (USD): сам счет подходит только для GBP.
	inc := env.createOK(ledger.AccountInput{Code: "INC", Name: "INC", Currency: "GBP", Kind: ledger.KindAssets}).ID
	incE := env.createOK(ledger.AccountInput{Parent: inc, Code: "E", Name: "E", Currency: "EUR"}).ID
	incU := env.createOK(ledger.AccountInput{Parent: inc, Code: "U", Name: "U", Currency: "USD"}).ID
	parent := env.createCounterparty(ledger.CounterpartyInput{Code: "P", Name: "Parent", IncomeAccount: inc, WriteoffAccount: env.eur})
	child := env.createCounterparty(ledger.CounterpartyInput{Code: "K", Name: "Kid", Parent: parent.ID})
	none := env.newCounterparty("N")
	plain := env.createCounterparty(ledger.CounterpartyInput{Code: "PL", Name: "Plain", IncomeAccount: env.usd})

	income := func(cp ledger.CounterpartyID, loc ledger.LocationID, cur ledger.CurrencyID) ledger.InventInput {
		return ledger.InventInput{DateTime: inventDT, ToLocationID: loc, CounterpartyID: cp, CurrencyID: cur,
			Lines: []ledger.InventLineInput{env.ln(1, 10)}}
	}
	for name, tc := range map[string]struct {
		in   ledger.InventInput
		want ledger.AccountID
	}{
		"subaccount in location currency": {income(child.ID, env.main, ""), incU},
		"subaccount in EUR location":      {income(child.ID, env.whEUR, ""), incE},
		"journal currency first":          {income(child.ID, env.whEUR, "USD"), incU},
		"own account in currency":         {income(plain.ID, env.whEUR, ""), env.usd},
		"own account in GBP":              {income(child.ID, env.whEUR, "GBP"), inc},
		"no counterparty":                 {income(0, env.main, ""), 0},
		"no income account":               {income(none, env.main, ""), 0},
		"explicit account": {func() ledger.InventInput {
			in := income(child.ID, env.main, "")
			in.FromAccountID = env.eur
			return in
		}(), env.eur},
	} {
		if got := env.newJ(tc.in); got.FromAccount.ID != tc.want {
			t.Errorf("%s: pair = %+v, want %d", name, got.FromAccount, tc.want)
		}
	}
	// Списание: счет списания контрагента в валюте склада - он сам.
	wo := env.newJ(ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventWriteoffOperation, FromLocationID: env.whEUR,
		CounterpartyID: child.ID})
	if wo.ToAccount.ID != env.eur || wo.FromAccount.ID != 0 {
		t.Errorf("writeoff pair = %+v / %+v", wo.ToAccount, wo.FromAccount)
	}
	// Изменение тоже подставляет счет.
	in := income(child.ID, env.whEUR, "")
	upd, vs, err := env.svc.UpdateInventJournal(env.ctx, wo.ID, in)
	if err != nil || len(vs) > 0 || upd.FromAccount.ID != incE {
		t.Errorf("update: %+v, %v, %v", upd, vs, err)
	}

	for name, tc := range map[string]struct {
		op   ledger.InventOperationID
		cp   ledger.CounterpartyID
		loc  ledger.LocationID
		cur  ledger.CurrencyID
		want ledger.AccountID
	}{
		"income, location":       {"", child.ID, env.whEUR, "", incE},
		"income, currency":       {"income", child.ID, env.main, "EUR", incE},
		"income, no location":    {"income", child.ID, 0, "", incU}, // валюта БД по умолчанию - USD
		"income, unknown cur":    {"income", child.ID, env.main, "XXX", incU},
		"no subaccount":          {"income", child.ID, 0, "XXX", inc}, // подходящего нет - сам счет
		"writeoff":               {"writeoff", child.ID, env.main, "", env.eur},
		"transfer":               {"transfer", child.ID, env.main, "", 0},
		"correction":             {"correction", child.ID, env.main, "", 0},
		"no counterparty":        {"income", 0, env.main, "", 0},
		"unknown counterparty":   {"income", 9999, env.main, "", 0},
		"unknown location":       {"income", plain.ID, 9999, "", env.usd},
		"location without stock": {"income", child.ID, env.bare, "", incU},
	} {
		d, derr := env.svc.ResolveInventDefaults(env.ctx, tc.op, tc.cp, tc.loc, tc.cur)
		if derr != nil || d.PairAccount.ID != tc.want {
			t.Errorf("%s: defaults = %+v, err = %v, want %d", name, d, derr, tc.want)
		}
	}
	if d, _ := env.svc.ResolveInventDefaults(env.ctx, "", child.ID, env.whEUR, ""); d.PairAccount.FullCode != "INC~E" ||
		d.PairAccount.Currency.ID != "EUR" {
		t.Errorf("defaults details = %+v", d)
	}
}

// amount_sum: без второй валюты - сумма строк (введенное значение не учитывается), иначе - введенное.
func TestInventAmountSum(t *testing.T) {
	env := newJournalEnv(t)
	same := env.in(env.ln(1, 300), env.ln(1, 200))
	same.AmountSum = 12345
	if j := env.newJ(same); j.AmountSum != 500 || j.AmountCurrency.ID != "" {
		t.Errorf("same currency: amount_sum = %d (%s), want 500", j.AmountSum, j.AmountCurrency.ID)
	}
	diff := env.in(env.ln(1, 300))
	diff.FromAccountID, diff.AmountSum = env.eur, 250
	if j := env.newJ(diff); j.AmountSum != 250 || j.LinesSum != 300 || j.AmountCurrency.ID != "EUR" {
		t.Errorf("pair in EUR: amount_sum = %d, lines_sum = %d, currency %s", j.AmountSum, j.LinesSum, j.AmountCurrency.ID)
	}
	loc := env.in(env.ln(1, 300))
	loc.ToLocationID, loc.CurrencyID, loc.AmountSum = env.whEUR, "USD", 270
	if j := env.newJ(loc); j.AmountSum != 270 || j.AmountCurrency.ID != "EUR" || j.Lines[0].Account.ID != env.stockEUR {
		t.Errorf("location in EUR: %+v", j)
	}
	noPair := env.in(env.ln(1, 300))
	noPair.FromAccountID, noPair.AmountSum = 0, 55
	if j := env.newJ(noPair); j.AmountSum != 300 {
		t.Errorf("no pair: amount_sum = %d", j.AmountSum)
	}
	// Переполнение суммы строк.
	over := env.in(env.ln(1, 1<<62), env.ln(1, 1<<62), env.ln(1, 1<<62))
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, over); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyInventAmountInvalid {
		t.Errorf("overflow: %v, %v", vs, err)
	}
}

// Структурные нарушения при сохранении: ничего не сохраняется.
func TestInventSaveViolations(t *testing.T) {
	env := newJournalEnv(t)
	env.newCounterparty("C1")
	virtual, trading := ledger.AccountID(env.virtualAccount()), ledger.AccountID(env.tradingAccount())
	base := func() ledger.InventInput { return env.in(env.ln(1, 100)) }
	mod := func(f func(in *ledger.InventInput)) ledger.InventInput {
		in := base()
		f(&in)
		return in
	}
	cases := []struct {
		name string
		in   ledger.InventInput
		want [][2]string
	}{
		{"date", mod(func(in *ledger.InventInput) { in.DateTime = 20261340000000 }), [][2]string{{"date_time", "error.invent_date_invalid"}}},
		{"operation", mod(func(in *ledger.InventInput) { in.OperationID = "move" }), [][2]string{{"operation_id", "error.invent_operation_unknown"}}},
		{"counterparty", mod(func(in *ledger.InventInput) { in.CounterpartyID = 9999 }), [][2]string{{"counterparty_id", "error.invent_counterparty_unknown"}}},
		{"currency", mod(func(in *ledger.InventInput) { in.CurrencyID = "XXX" }), [][2]string{{"currency_id", "error.invent_currency_unknown"}}},
		{"no location", mod(func(in *ledger.InventInput) { in.ToLocationID = 0 }), [][2]string{{"to_location_id", "error.invent_location_required"}}},
		{"unknown location", mod(func(in *ledger.InventInput) { in.ToLocationID = 9999 }), [][2]string{{"to_location_id", "error.invent_location_unknown"}}},
		{"unused account", mod(func(in *ledger.InventInput) { in.ToAccountID = env.usd }), [][2]string{{"to_account_id", "error.invent_field_unused"}}},
		{"pair unknown", mod(func(in *ledger.InventInput) { in.FromAccountID = 9999 }), [][2]string{{"from_account_id", "error.invent_account_unknown"}}},
		{"pair virtual", mod(func(in *ledger.InventInput) { in.FromAccountID = virtual }), [][2]string{{"from_account_id", "error.invent_account_invalid"}}},
		{"pair trading", mod(func(in *ledger.InventInput) { in.FromAccountID = trading }), [][2]string{{"from_account_id", "error.invent_account_invalid"}}},
		{"item unknown", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = 9999 }), [][2]string{{"lines[0].item_id", "error.invent_item_unknown"}}},
		{"item service", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = env.service }), [][2]string{{"lines[0].item_id", "error.invent_item_service"}}},
		{"qty zero", mod(func(in *ledger.InventInput) { in.Lines[0].Qty = 0 }), [][2]string{{"lines[0].qty", "error.invent_qty_invalid"}}},
		{"amount negative", mod(func(in *ledger.InventInput) { in.Lines[0].Amount = -1 }), [][2]string{{"lines[0].amount", "error.invent_amount_invalid"}}},
		{"amount sum negative", mod(func(in *ledger.InventInput) { in.AmountSum = -5 }), [][2]string{{"amount_sum", "error.invent_amount_invalid"}}},
		{"all at once", mod(func(in *ledger.InventInput) {
			in.ToLocationID = 0
			in.Lines = append(in.Lines, ledger.InventLineInput{ItemID: env.service, Qty: 0})
		}), [][2]string{{"to_location_id", "error.invent_location_required"}, {"lines[1].qty", "error.invent_qty_invalid"},
			{"lines[1].item_id", "error.invent_item_service"}}},
	}
	for _, tc := range cases {
		before := env.invDump()
		_, vs, err := env.svc.CreateInventJournal(env.ctx, tc.in)
		if err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, pairsOf(vs), err, tc.want)
		}
		if env.invDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
	// Тот же набор правил при изменении существующего журнала: он остается прежним.
	j := env.newJ(base())
	before := env.invDump()
	_, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, cases[len(cases)-1].in)
	if err != nil || len(vs) != 3 || env.invDump() != before {
		t.Errorf("update with violations: %v, %v", vs, err)
	}
	for _, v := range vs {
		if v.Message == "" || strings.Contains(v.Message, "%!") {
			t.Errorf("bad message %q", v.Message)
		}
	}
}

// Правила разноски поступления: каждое нарушение, одно за другим, ничего не меняет.
func TestInventPostRules(t *testing.T) {
	env := newJournalEnv(t)
	gbp := env.createOK(ledger.AccountInput{Code: "GBP_ACC", Name: "GBP_ACC", Currency: "GBP", Kind: ledger.KindAssets}).ID
	good := func() ledger.InventInput { return env.in(env.ln(2, 1000)) }
	cases := []struct {
		name string
		in   ledger.InventInput
		want [][2]string
	}{
		{"no lines", ledger.InventInput{DateTime: inventDT, ToLocationID: env.main, FromAccountID: env.usd},
			[][2]string{{"lines", "error.invent_lines_required"}}},
		{"no pair account", func() ledger.InventInput { in := good(); in.FromAccountID = 0; return in }(),
			[][2]string{{"from_account_id", "error.invent_header_account_required"}}},
		{"location without account", func() ledger.InventInput { in := good(); in.ToLocationID = env.bare; return in }(),
			[][2]string{{"to_location_id", ledger.KeyLocationAccountRequired}}},
		{"amount_sum required", func() ledger.InventInput { in := good(); in.FromAccountID = env.eur; return in }(),
			[][2]string{{"amount_sum", "error.invent_amount_sum_required"}}},
		{"same account", func() ledger.InventInput { in := good(); in.FromAccountID = env.usd2; return in }(),
			[][2]string{{"from_account_id", "error.invent_accounts_same"}}},
		{"three currencies", func() ledger.InventInput {
			in := good()
			in.ToLocationID, in.CurrencyID, in.FromAccountID, in.AmountSum = env.whEUR, "USD", gbp, 100
			return in
		}(), [][2]string{{"from_account_id", ledger.KeyInventCurrenciesTooMany}}},
		{"no trading account", func() ledger.InventInput {
			in := good()
			in.FromAccountID, in.AmountSum = gbp, 100
			return in
		}(), [][2]string{{"from_account_id", "error.invent_trading_account_missing"}}},
	}
	for _, tc := range cases {
		j := env.newJ(tc.in)
		if got := env.postRejectedJ(j.ID); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", tc.name, got, tc.want)
		}
	}
	j := env.newJ(cases[5].in)
	_, vs, _ := env.svc.PostInventJournal(env.ctx, j.ID)
	if len(vs) != 1 || vs[0].Params["currencies"] != "USD, EUR, GBP" {
		t.Errorf("three currencies params = %+v", vs)
	}
	j = env.newJ(cases[2].in)
	if _, vs, _ = env.svc.PostInventJournal(env.ctx, j.ID); len(vs) != 1 || vs[0].Params["location"] != "BARE" {
		t.Errorf("location account params = %+v", vs)
	}
	if _, _, err := env.svc.PostInventJournal(env.ctx, 9999); !errors.Is(err, ErrInventJournalNotFound) {
		t.Errorf("post unknown: %v", err)
	}
	if _, _, err := env.svc.UnpostInventJournal(env.ctx, 9999); !errors.Is(err, ErrInventJournalNotFound) {
		t.Errorf("unpost unknown: %v", err)
	}
}

// Поступление в валюте склада с парным счетом той же валюты: проводки, остатки номенклатуры и счетов, связь с
// журналом; без торговых проводок и курса.
func TestPostInventJournalSameCurrency(t *testing.T) {
	env := newJournalEnv(t)
	cp := env.newCounterparty("SUP")
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()
	in := env.in(env.ln(2, 1000), env.ln(3, 500))
	in.CounterpartyID = cp
	in.AmountSum = 99999 // игнорируется
	j := env.postJ(env.newJ(in).ID)
	if env.batchCount() != batches+1 || j.AmountSum != 1500 {
		t.Errorf("batches = %d, amount_sum = %d", env.batchCount(), j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	if b.DateTime != inventDT || b.Notes != "№"+itoa(int64(j.ID))+" receipt" || b.Operation.ID != ledger.InventIncome || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	if want := []string{"ASSET: -1500", "ASSET2: 1000", "ASSET2: 500"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].Counterparty.ID != cp || b.Lines[0].Item.ID != 0 || b.Lines[0].Location.ID != 0 || b.Lines[0].Qty != 0 {
		t.Errorf("header line = %+v", b.Lines[0])
	}
	for i, wantQty := range map[int]ledger.Quantity{1: 2, 2: 3} {
		l := b.Lines[i]
		if l.Item.ID != env.item || l.Location.ID != env.main || l.Qty != wantQty || l.Counterparty.ID != 0 {
			t.Errorf("line %d = %+v", i, l)
		}
	}
	if got := env.invStock(env.item, env.main); got != "5/1500" {
		t.Errorf("stock = %s", got)
	}
	for code, want := range map[string]int64{"ASSET": -1500, "ASSET2": 1500} {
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

	// Повторная разноска, изменение и удаление разнесенного журнала - нарушения, БД не меняется.
	before := env.invDump()
	if _, vs, err := env.svc.PostInventJournal(env.ctx, j.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.invent_already_posted"}}) {
		t.Errorf("repeat post: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.invent_posted"}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteInventJournal(env.ctx, j.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.invent_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by rejected operations")
	}
	// Сумма шапки, измененная в обход API без второй валюты: разноска приводит amount_sum к сумме строк.
	stale := env.newJ(env.in(env.ln(1, 40)))
	if err := env.exec(`UPDATE invent_journal SET amount_sum = 1 WHERE id = ?`, int64(stale.ID)); err != nil {
		t.Fatal(err)
	}
	if got := env.postJ(stale.ID); got.AmountSum != 40 {
		t.Errorf("amount_sum after posting = %d, want 40", got.AmountSum)
	}
}

// Поступление в валюте склада, парный счет в EUR: amount_sum - в EUR, пара торговых проводок, курс в exchange_rates.
func TestPostInventJournalTwoCurrencies(t *testing.T) {
	env := newJournalEnv(t)
	b0, rates := env.snapshot(), env.rates()
	in := env.in(env.ln(2, 1000), env.ln(3, 500))
	in.FromAccountID, in.AmountSum = env.eur, 1350 // 1350 EUR за 1500 USD
	j := env.postJ(env.newJ(in).ID)
	if j.AmountSum != 1350 || j.AmountCurrency.ID != "EUR" || j.Currency.ID != "USD" {
		t.Errorf("journal = %+v", j)
	}
	b := env.batchOf(j.BatchID)
	want := []string{"EUROS: -1350", "ASSET2: 1000", "ASSET2: 500", cTradingOf("EUR") + ": 1350", cTradingOf("USD") + ": -1500"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].AccountIsTrading || !b.Lines[3].AccountIsTrading || !b.Lines[4].AccountIsTrading || b.Lines[3].Item.ID != 0 ||
		b.Lines[3].Counterparty.ID != 0 {
		t.Errorf("trading lines = %+v / %+v", b.Lines[3], b.Lines[4])
	}
	for code, w := range map[string]int64{"EUROS": -1350, "ASSET2": 1500, cTradingOf("EUR"): 1350, cTradingOf("USD"): -1500, "ASSET": 0} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	if got := env.invStock(env.item, env.main); got != "5/1500" {
		t.Errorf("stock = %s", got)
	}
	// Курс EUR/USD по суммам 1350 и 1500 (сокращен до 9/10), на момент журнала.
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 9/10"}) {
		t.Errorf("new rates = %v", got)
	}
}

// Поступление в валюте парного счета (USD) на склад в EUR: строки получают доли amount_sum (EUR), остаток округления -
// строке с наибольшей суммой.
func TestPostInventJournalLocationCurrency(t *testing.T) {
	env := newJournalEnv(t)
	other := env.goods(env.createGroup("G2").ID, "Other").ID
	in := env.in(env.ln(1, 100), ledger.InventLineInput{ItemID: other, Qty: 1, Amount: 200})
	in.ToLocationID, in.CurrencyID, in.AmountSum = env.whEUR, "USD", 100
	j := env.newJ(in)
	if j.Currency.ID != "USD" || j.AmountCurrency.ID != "EUR" || j.LinesSum != 300 || j.Lines[0].Account.ID != env.stockEUR {
		t.Fatalf("journal = %+v", j)
	}
	j = env.postJ(j.ID)
	want := []string{"ASSET: -300", "STOCK_EUR: 33", "STOCK_EUR: 67", cTradingOf("EUR") + ": -100", cTradingOf("USD") + ": 300"}
	if got := lineCodes(env.batchOf(j.BatchID)); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	if env.invStock(env.item, env.whEUR) != "1/33" || env.invStock(other, env.whEUR) != "1/67" {
		t.Errorf("stocks = %s, %s", env.invStock(env.item, env.whEUR), env.invStock(other, env.whEUR))
	}
}

func TestUnpostInventJournal(t *testing.T) {
	env := newJournalEnv(t)
	b0, rates, batches, lines := env.snapshot(), env.rates(), env.batchCount(), env.queryInt(`SELECT count(*) FROM ledger_trans`)
	in := env.in(env.ln(2, 1000))
	in.FromAccountID, in.AmountSum = env.eur, 900
	j := env.postJ(env.newJ(in).ID)
	rated := env.ratesSince(rates)
	if len(rated) != 1 {
		t.Fatalf("rates = %v", rated)
	}
	un := env.unpostJ(j.ID)
	if un.ID != j.ID || un.Note != "receipt" || un.AmountSum != 900 || len(un.Lines) != 1 {
		t.Errorf("unposted = %+v", un)
	}
	for code, bal := range b0 {
		if got := env.balance(code); got != bal {
			t.Errorf("balance of %s = %d, want %d", code, got, bal)
		}
	}
	// Строка остатка остается с нулевыми значениями, как после обратной проводки.
	if got := env.invStock(env.item, env.main); got != "0/0" {
		t.Errorf("stock after unposting = %s", got)
	}
	if env.batchCount() != batches || env.queryInt(`SELECT count(*) FROM ledger_trans`) != lines {
		t.Error("the batch or its lines were not deleted")
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, rated) {
		t.Errorf("rates = %v, want %v (the rate stays)", got, rated)
	}
	if env.queryInt(`SELECT count(*) FROM invent_journal WHERE ledger_batch_id IS NOT NULL`) != 0 || env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("link or marker left")
	}
	// Не разнесенный журнал: нарушение, ничего не меняется.
	before := env.invDump()
	if _, vs, err := env.svc.UnpostInventJournal(env.ctx, j.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.invent_not_posted"}}) {
		t.Errorf("unpost again: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by a rejected unposting")
	}
	// Журнал снова меняется, разносится и удаляется после отмены.
	in.Note = "again"
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || len(vs) > 0 {
		t.Fatalf("update after unpost: %v, %v", vs, err)
	}
	again := env.postJ(j.ID)
	if env.batchOf(again.BatchID).Notes != "№"+itoa(int64(again.ID))+" again" || env.moved(b0, "ASSET2") != 1000 {
		t.Error("repeated posting failed")
	}
	env.unpostJ(j.ID)
	if vs, err := env.svc.DeleteInventJournal(env.ctx, j.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete after unpost: %v, %v", vs, err)
	}
}

// Товар уже списан: отмена разноски - нарушение error.stock_unpost_insufficient, ничего не меняется.
func TestUnpostInventJournalStockSpent(t *testing.T) {
	env := newJournalEnv(t)
	j := env.postJ(env.newJ(env.in(env.ln(5, 1500))).ID)
	if err := env.exec(`UPDATE item_stocks SET qty = 1, amount = 300 WHERE item_id = ?`, int64(env.item)); err != nil {
		t.Fatal(err)
	}
	before := env.invDump()
	_, vs, err := env.svc.UnpostInventJournal(env.ctx, j.ID)
	if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines", ledger.KeyStockUnpostInsufficient}}) {
		t.Fatalf("unpost: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by a rejected unposting")
	}
	if got := env.queryInt(`SELECT count(*) FROM invent_journal WHERE ledger_batch_id = ?`, int64(j.BatchID)); got != 1 {
		t.Error("the journal lost its link")
	}
}

// Операции главной книги invent_income не меняются обычным API: ни сохранением, ни снятием проведения, ни
// удалением; и не создаются обычным сохранением.
func TestInventBatchIsReadonlyForBatchAPI(t *testing.T) {
	env := newJournalEnv(t)
	j := env.postJ(env.newJ(env.in(env.ln(2, 1000))).ID)
	before := env.invDump()
	pair := [][2]string{{"id", "error.batch_auto_readonly"}}
	_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: j.BatchID, Notes: "hack"})
	if err != nil || !reflect.DeepEqual(pairsOf(vs), pair) || vs[0].Params["operation_id"] != "invent_income" {
		t.Errorf("save: %v, %v", vs, err)
	}
	if _, vs, err = env.svc.UnpostBatch(env.ctx, j.BatchID); err != nil || !reflect.DeepEqual(pairsOf(vs), pair) {
		t.Errorf("unpost: %v, %v", vs, err)
	}
	if vs, err = env.svc.DeleteBatch(env.ctx, j.BatchID); err != nil || !reflect.DeepEqual(pairsOf(vs), pair) {
		t.Errorf("delete: %v, %v", vs, err)
	}
	_, vs, err = env.svc.SaveBatch(env.ctx, ledger.BatchInput{OperationID: ledger.InventIncome,
		Lines: []ledger.BatchLineInput{{AccountID: env.usd, Amount: 1}}})
	if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"operation_id", "error.batch_operation_auto"}}) || vs[0].Params["id"] != "invent_income" {
		t.Errorf("save with the automatic type: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by rejected calls")
	}
	ops, err := env.svc.ListOperations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range ops {
		found = found || (o.ID == ledger.InventIncome && o.IsAuto && o.Label == "Inventory receipt")
	}
	if !found {
		t.Errorf("operations = %+v", ops)
	}
}

// Справочники и счета, на которые ссылается журнал, нельзя удалить (нарушения, а не ошибки внешних ключей),
// а признаки использования их учитывают.
func TestInventReferencesBlockDeletes(t *testing.T) {
	env := newJournalEnv(t)
	cp := env.newCounterparty("SUP")
	in := env.in(env.ln(2, 1000))
	in.CounterpartyID = cp
	j := env.newJ(in)

	// Контрагент.
	cps, err := env.svc.ListCounterparties(env.ctx)
	if err != nil || len(cps) != 1 || !cps[0].HasOperations {
		t.Errorf("counterparties = %+v, err = %v", cps, err)
	}
	if vs, derr := env.svc.DeleteCounterparty(env.ctx, cp); derr != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", ledger.KeyCounterpartyHasOperations}}) {
		t.Errorf("delete counterparty: %v, %v", vs, derr)
	}
	// Место хранения.
	locs, err := env.svc.ListLocations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	used := false
	for _, l := range locs {
		used = used || (l.ID == ledger.LocationID(env.loc) && l.HasOperations)
	}
	if !used {
		t.Errorf("locations = %+v", locs)
	}
	if vs, derr := env.svc.DeleteLocation(env.ctx, ledger.LocationID(env.loc)); derr != nil || len(vs) != 1 || vs[0].Key != ledger.KeyLocationHasOperations {
		t.Errorf("delete location: %v, %v", vs, derr)
	}
	// Номенклатура: признак, удаление, единица измерения, тип "услуга".
	items, err := env.svc.ListItems(env.ctx, ledger.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var item ledger.Item
	for _, it := range items {
		if it.ID == env.item {
			item = it
		}
	}
	if !item.HasOperations {
		t.Errorf("item = %+v", item)
	}
	if vs, derr := env.svc.DeleteItem(env.ctx, env.item); derr != nil || len(vs) != 1 || vs[0].Key != ledger.KeyItemHasOperations {
		t.Errorf("delete item: %v, %v", vs, derr)
	}
	upd := ledger.ItemInput{Group: item.Group.ID, Name: item.Name, Type: item.Type.ID, Unit: env.unitByCode("kg")}
	if _, vs, uerr := env.svc.UpdateItem(env.ctx, env.item, upd); uerr != nil || len(vs) != 1 || vs[0].Key != ledger.KeyItemUnitLocked {
		t.Errorf("change unit: %v, %v", vs, uerr)
	}
	upd.Unit, upd.Type = item.Unit.ID, ledger.ItemTypeService
	before := env.invDump()
	if _, vs, uerr := env.svc.UpdateItem(env.ctx, env.item, upd); uerr != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"item_type_id", ledger.KeyItemHasOperations}}) {
		t.Errorf("make a service: %v, %v", vs, uerr)
	}
	if env.invDump() != before {
		t.Error("database changed by rejected updates")
	}
	// Парный счет: признак, удаление, валюта, вид "торговый" (счет склада журнал не хранит).
	accs, err := env.svc.ListAccounts(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	for _, a := range accs {
		flags[a.FullCode] = a.HasOperations
	}
	if !flags["ASSET"] || flags["EUROS"] {
		t.Errorf("account flags = %v", flags)
	}
	for _, id := range []ledger.AccountID{env.usd} {
		if vs, derr := env.svc.DeleteAccount(env.ctx, id, 0); derr != nil || !slicesContainsKey(vs, ledger.KeyAccountDeleteTargetRequired) {
			t.Errorf("delete account %d: %v, %v", id, vs, derr)
		}
		in := env.input(env.queryStr(`SELECT full_code FROM ledger_accounts WHERE id = ?`, int64(id)))
		in.Currency = "EUR"
		if vs := env.updateRejected(id, in); !slicesContainsKey(vs, ledger.KeyAccountCurrencyLocked) {
			t.Errorf("change currency of %d: %v", id, vs)
		}
		in.Currency, in.Kind = "USD", ledger.KindTrading
		if vs := env.updateRejected(id, in); len(vs) == 0 || vs[0].Field != ledger.FieldAccountKind {
			t.Errorf("make %d trading: %v", id, vs)
		}
	}
	// После удаления журнала (и снятия счета склада) все снова можно.
	if vs, derr := env.svc.DeleteInventJournal(env.ctx, j.ID); derr != nil || len(vs) > 0 {
		t.Fatal(vs, derr)
	}
	env.bindLocation(env.main, 0)
	for name, f := range map[string]func() ([]ledger.Violation, error){
		"counterparty":  func() ([]ledger.Violation, error) { return env.svc.DeleteCounterparty(env.ctx, cp) },
		"location":      func() ([]ledger.Violation, error) { return env.svc.DeleteLocation(env.ctx, ledger.LocationID(env.loc)) },
		"item":          func() ([]ledger.Violation, error) { return env.svc.DeleteItem(env.ctx, env.item) },
		"header":        func() ([]ledger.Violation, error) { return env.svc.DeleteAccount(env.ctx, env.usd, 0) },
		"stock account": func() ([]ledger.Violation, error) { return env.svc.DeleteAccount(env.ctx, env.usd2, 0) },
	} {
		if vs, derr := f(); derr != nil || len(vs) > 0 {
			t.Errorf("delete %s after the journal is gone: %v, %v", name, vs, derr)
		}
	}
}

func slicesContainsKey(vs []ledger.Violation, key string) bool {
	for _, v := range vs {
		if v.Key == key {
			return true
		}
	}
	return false
}

// Счет, заданный счетом по умолчанию контрагента, не становится торговым: нарушение вместо ошибки триггера.
func TestAccountKindReferencedByDefaults(t *testing.T) {
	env := newInventEnv(t)
	acc := env.createOK(ledger.AccountInput{Code: "REF", Name: "Ref", Currency: "EUR", Kind: ledger.KindAssets})
	cp := env.createCounterparty(ledger.CounterpartyInput{Code: "CP", Name: "CP", IncomeAccount: acc.ID})
	in := env.input("REF")
	in.Kind = ledger.KindTrading
	if vs := env.updateRejected(acc.ID, in); !reflect.DeepEqual(pairsOf(vs), [][2]string{{ledger.FieldAccountKind, ledger.KeyAccountKindReferenced}}) {
		t.Errorf("counterparty reference: %v", vs)
	}
	env.updateCounterparty(cp.ID, ledger.CounterpartyInput{Code: "CP", Name: "CP"})
	// Без ссылок вид меняется (торгового счета EUR еще нет).
	if got := env.updateOK(acc.ID, in); got.Kind != ledger.KindTrading {
		t.Errorf("no references: %+v", got)
	}
}

// Новые нарушения переведены на все языки и содержат свои параметры.
func TestInventServiceViolationTexts(t *testing.T) {
	keys := map[string]string{
		ledger.KeyInventDateInvalid: "", ledger.KeyInventOperationUnknown: "{id}", ledger.KeyInventCounterpartyUnknown: "{id}",
		ledger.KeyInventLocationRequired: "", ledger.KeyInventLocationUnknown: "{id}", ledger.KeyInventAccountUnknown: "{id}",
		ledger.KeyInventAccountInvalid: "", ledger.KeyInventItemUnknown: "{id}", ledger.KeyInventItemService: "",
		ledger.KeyInventPosted: "", ledger.KeyInventAlreadyPosted: "", ledger.KeyInventNotPosted: "",
		ledger.KeyInventLinesRequired: "", ledger.KeyInventPairAccountRequired: "", ledger.KeyInventCurrencyUnknown: "",
		ledger.KeyInventQtyInvalid: "", ledger.KeyInventAmountInvalid: "", ledger.KeyInventCurrenciesTooMany: "{currencies}",
		ledger.KeyInventAmountSumRequired: "", ledger.KeyInventAccountsSame: "", ledger.KeyInventTradingAccountMissing: "{currency_id}",
		ledger.KeyAccountKindReferenced: "", ledger.KeyLocationAccountRequired: "{location}",
	}
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		for key, param := range keys {
			if got := i18n.T(lang, key); got == key || !strings.Contains(got, param) {
				t.Errorf("%s %s = %q", lang, key, got)
			}
		}
	}
}

// Down миграции 00020 убирает таблицы и столбцы журнала и допускает повторное применение.
func TestMigration20DownAndUp(t *testing.T) {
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
	if _, err = p.UpTo(env.ctx, 20); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 19); err != nil {
		t.Fatal(err)
	}
	left := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE 'invent_%' OR name LIKE '%income_account%'
	  OR name LIKE '%default_account%' OR name LIKE 'counterparty_income%'`)
	cols := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('counterparty') WHERE name = 'income_account_id'`) +
		queryInt(t, db, `SELECT count(*) FROM pragma_table_info('item_group') WHERE name = 'default_ledger_account_id'`)
	if left != 0 || cols != 0 {
		t.Errorf("objects left after Down: %d, columns: %d", left, cols)
	}
	if _, err = p.UpTo(env.ctx, 20); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('invent_operation') WHERE name = 'sign_mode' AND "notnull" = 1`); n != 1 {
		t.Errorf("invent_operation.sign_mode after Up again: %d", n)
	}
}
