package database

import (
	"database/sql"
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

// setPair задает парный счет журнала по его операции: у списания to_account_id, иначе from_account_id.
func setPair(in *ledger.InventInput, acc ledger.AccountID) {
	if in.OperationID == ledger.InventWriteoffOperation {
		in.ToAccountID = acc
	} else {
		in.FromAccountID = acc
	}
}

// in возвращает значения журнала поступления: парный счет (from_account) - USD ASSET, место (to_location) MAIN,
// переданные строки.
func (e *inventEnv) in(lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: inventDT, Note: "receipt", ToLocationID: ledger.LocationID(e.loc),
		FromAccountID: e.usd, Lines: lines}
}

// ln возвращает строку журнала с товаром env.item.
func (e *inventEnv) ln(qty ledger.Quantity, amount ledger.Amount, acc ledger.AccountID) ledger.InventLineInput {
	return ledger.InventLineInput{ItemID: e.item, Qty: qty, Amount: amount, AccountID: acc}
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

// invDump дополняет dump журналами, остатками и признаком обхода: по нему проверяется отсутствие изменений.
func (e *inventEnv) invDump() string {
	e.t.Helper()
	return e.dump() + "#" + e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT id || '|' || ifnull(ledger_batch_id, 'N') || '|' ||
	  amount_sum || '|' || ifnull(from_account_id, '') || '|' || ifnull(to_account_id, '') || '|' || note AS x FROM invent_journal ORDER BY id)`) + "#" +
		e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT id || '|' || invent_journal_id || '|' || qty || '|' ||
	  amount || '|' || ifnull(ledger_account_id, '') AS x FROM invent_trans ORDER BY id)`) + "#" + e.stocksDump() + "#" +
		itoa(e.queryInt(`SELECT count(*) FROM ledger_auto_bypass`))
}

// pairs возвращает пары "поле, ключ" нарушений.
func pairsOf(vs []ledger.Violation) [][2]string { return violationPairs(vs) }

// Создание, чтение, изменение (строки заменяются целиком), список с фильтрами и удаление журнала.
func TestInventCreateUpdateDeleteList(t *testing.T) {
	env := newInventEnv(t)
	ops, err := env.svc.ListInventOperations(env.ctx)
	if err != nil || len(ops) != 4 || ops[0].ID != ledger.InventIncomeOperation || ops[0].Label != "Receipt" ||
		ops[1].ID != ledger.InventTransferOperation || ops[1].Label != "Transfer" ||
		ops[2].ID != ledger.InventCorrectionOperation || ops[2].Label != "Correction" ||
		ops[3].ID != ledger.InventWriteoffOperation || ops[3].Label != "Writeoff" {
		t.Fatalf("operations = %+v, err = %v", ops, err)
	}
	in := env.in(env.ln(2, 1000, env.usd2), env.ln(3, 500, env.usd2))
	in.OperationID = "" // по умолчанию - income
	in.CounterpartyID = env.newCounterparty("C1")
	j := env.newJ(in)
	if j.ID == 0 || j.DateTime != inventDT || j.Note != "receipt" || j.Operation.ID != "income" || j.Operation.Label != "Receipt" ||
		j.Counterparty.ID != in.CounterpartyID || j.Counterparty.FullCode != "C1" || j.ToLocation.ID != ledger.LocationID(env.loc) ||
		j.ToLocation.Code == "" || j.FromAccount.ID != env.usd || j.FromAccount.FullCode != "ASSET" ||
		j.FromAccount.Currency.ID != "USD" || j.FromAccount.Currency.Denom != 100 || j.AmountSum != 1500 || j.Posted || j.BatchID != 0 {
		t.Errorf("journal = %+v", j)
	}
	if len(j.Lines) != 2 || j.Lines[0].ID >= j.Lines[1].ID || j.Lines[0].Item.ID != env.item || j.Lines[0].Item.Name != "Goods" ||
		j.Lines[0].Item.Unit.Code != "pcs" || j.Lines[0].Qty != 2 || j.Lines[0].Amount != 1000 || j.Lines[0].Account.ID != env.usd2 ||
		j.Lines[0].Account.FullCode != "ASSET2" || j.Lines[0].Account.Currency.ID != "USD" || j.Lines[1].Qty != 3 {
		t.Errorf("lines = %+v", j.Lines)
	}
	if got := env.queryStr(`SELECT from_currency_id FROM invent_journal WHERE id = ?`, int64(j.ID)); got != "USD" {
		t.Errorf("header currency_id = %q", got)
	}
	if got := env.queryStr(`SELECT group_concat(currency_id) FROM invent_trans`); got != "USD,USD" {
		t.Errorf("line currency_id = %q", got)
	}

	// Пустой журнал без счета шапки и без строк сохраняется как черновик; нулевая дата - текущий момент.
	now = func() time.Time { return time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	draft := env.newJ(ledger.InventInput{ToLocationID: ledger.LocationID(env.loc)})
	if draft.DateTime != 20260506070809 || draft.FromAccount.ID != 0 || draft.FromAccount.Currency.ID != "" ||
		draft.Counterparty.ID != 0 || len(draft.Lines) != 0 || draft.AmountSum != 0 {
		t.Errorf("draft = %+v", draft)
	}
	if got := env.queryStr(`SELECT ifnull(from_currency_id, 'NULL') FROM invent_journal WHERE id = ?`, int64(draft.ID)); got != "NULL" {
		t.Errorf("draft currency_id = %q", got)
	}

	// Изменение заменяет строки целиком.
	upd := env.in(env.ln(7, 700, env.usd2))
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
	other := env.in(env.ln(1, 100, env.usd2))
	other.DateTime = 20260401000000
	late := env.newJ(other)
	posted := env.postJ(late.ID)
	list, err := env.svc.ListInventJournals(env.ctx, ledger.InventFilter{})
	if err != nil || len(list) != 3 || list[0].ID != draft.ID || list[1].ID != late.ID || list[2].ID != j.ID {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if !list[1].Posted || list[1].BatchID != posted.BatchID || len(list[1].Lines) != 1 || len(list[0].Lines) != 0 {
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
		"defaults":   func() error { _, err := svc.ResolveInventDefaults(ctx, "", 0, 0, nil); return err },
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

// Счета по умолчанию: шапка - от контрагента (своего или ближайшего предка), строка - от группы номенклатуры;
// явно заданный счет сильнее; ResolveInventDefaults отдает то же без сохранения.
func TestInventDefaultsFilling(t *testing.T) {
	env := newInventEnv(t)
	parent := env.createCounterparty(ledger.CounterpartyInput{Code: "P", Name: "Parent", IncomeAccount: env.usd})
	child := env.createCounterparty(ledger.CounterpartyInput{Code: "K", Name: "Kid", Parent: parent.ID})
	none := env.newCounterparty("N")
	grp, vs, err := env.svc.UpdateItemGroup(env.ctx, ledger.ItemGroupID(env.queryInt(`SELECT id FROM item_group WHERE code = 'GOODS'`)),
		ledger.ItemGroupInput{Code: "GOODS", Name: "GOODS", DefaultAccount: env.usd2})
	if err != nil || len(vs) > 0 {
		t.Fatalf("set group default: %v, %v", vs, err)
	}
	sub := env.group(grp.ID, "SUB")
	subItem := env.goods(sub.ID, "SubGoods")
	bare := env.createGroup("BARE")
	bareItem := env.goods(bare.ID, "BareGoods")

	// Журнал: шапка и строки без счетов.
	in := ledger.InventInput{DateTime: inventDT, ToLocationID: ledger.LocationID(env.loc), CounterpartyID: child.ID,
		Lines: []ledger.InventLineInput{{ItemID: subItem.ID, Qty: 1, Amount: 10}, {ItemID: bareItem.ID, Qty: 1, Amount: 20},
			{ItemID: env.item, Qty: 1, Amount: 30, AccountID: env.eur}}}
	j := env.newJ(in)
	if j.FromAccount.ID != env.usd || j.FromAccount.Currency.ID != "USD" {
		t.Errorf("header = %+v, want the income account of the parent", j.FromAccount)
	}
	if j.Lines[0].Account.ID != env.usd2 || j.Lines[1].Account.ID != 0 || j.Lines[1].Account.Currency.ID != "" ||
		j.Lines[2].Account.ID != env.eur || j.Lines[2].Account.Currency.ID != "EUR" {
		t.Errorf("lines = %+v", j.Lines)
	}
	// Без контрагента и с контрагентом без счета - счета шапки нет; явный счет сильнее.
	for name, cp := range map[string]ledger.CounterpartyID{"none": 0, "no income": none} {
		in.CounterpartyID = cp
		if got := env.newJ(in); got.FromAccount.ID != 0 {
			t.Errorf("%s: header = %+v", name, got.FromAccount)
		}
	}
	in.CounterpartyID, in.FromAccountID = child.ID, env.eur
	if got := env.newJ(in); got.FromAccount.ID != env.eur {
		t.Errorf("explicit header = %+v", got.FromAccount)
	}
	// Изменение тоже подставляет счета.
	in.FromAccountID = 0
	upd, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in)
	if err != nil || len(vs) > 0 || upd.FromAccount.ID != env.usd || upd.Lines[0].Account.ID != env.usd2 {
		t.Errorf("update: %+v, %v, %v", upd, vs, err)
	}

	d, err := env.svc.ResolveInventDefaults(env.ctx, "", child.ID, 0, []ledger.ItemID{subItem.ID, bareItem.ID, 9999, env.item})
	if err != nil || d.PairAccount.ID != env.usd || d.PairAccount.FullCode != "ASSET" || d.PairAccount.Currency.ID != "USD" ||
		len(d.Items) != 4 || d.Items[0].Item != subItem.ID || d.Items[0].Account.ID != env.usd2 || d.Items[0].Account.Currency.ID != "USD" ||
		d.Items[1].Account.ID != 0 || d.Items[2].Item != 9999 || d.Items[2].Account.ID != 0 || d.Items[3].Account.ID != env.usd2 {
		t.Errorf("defaults = %+v, err = %v", d, err)
	}
	if d, err = env.svc.ResolveInventDefaults(env.ctx, "", 0, 0, nil); err != nil || d.PairAccount.ID != 0 || len(d.Items) != 0 {
		t.Errorf("empty defaults = %+v, err = %v", d, err)
	}
	if d, err = env.svc.ResolveInventDefaults(env.ctx, "", 9999, 0, nil); err != nil || d.PairAccount.ID != 0 {
		t.Errorf("unknown counterparty defaults = %+v, err = %v", d, err)
	}
}

// amount_sum: при одной валюте счета шапки и счетов строк - сумма строк (введенное значение не учитывается),
// иначе - введенное.
func TestInventAmountSum(t *testing.T) {
	env := newInventEnv(t)
	same := env.in(env.ln(1, 300, env.usd2), env.ln(1, 200, env.usd2))
	same.AmountSum = 12345
	if j := env.newJ(same); j.AmountSum != 500 {
		t.Errorf("same currency: amount_sum = %d, want 500", j.AmountSum)
	}
	diff := env.in(env.ln(1, 300, env.usd2))
	diff.FromAccountID, diff.AmountSum = env.eur, 250
	if j := env.newJ(diff); j.AmountSum != 250 {
		t.Errorf("different currencies: amount_sum = %d, want 250", j.AmountSum)
	}
	// Счет есть не у всех строк, нет счета шапки или счетов строк: единой валюты нет - введенное значение.
	partial := env.in(env.ln(1, 300, env.usd2), env.ln(1, 200, 0))
	partial.AmountSum = 77
	if j := env.newJ(partial); j.AmountSum != 77 {
		t.Errorf("partial: amount_sum = %d", j.AmountSum)
	}
	noHeader := env.in(env.ln(1, 300, env.usd2))
	noHeader.FromAccountID, noHeader.AmountSum = 0, 55
	if j := env.newJ(noHeader); j.AmountSum != 55 {
		t.Errorf("no header: amount_sum = %d", j.AmountSum)
	}
	// Переполнение суммы строк.
	over := env.in(env.ln(1, 1<<62, env.usd2), env.ln(1, 1<<62, env.usd2), env.ln(1, 1<<62, env.usd2))
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, over); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyInventAmountInvalid {
		t.Errorf("overflow: %v, %v", vs, err)
	}
}

// Структурные нарушения при сохранении: ничего не сохраняется.
func TestInventSaveViolations(t *testing.T) {
	env := newInventEnv(t)
	env.newCounterparty("C1")
	virtual, trading := ledger.AccountID(env.virtualAccount()), ledger.AccountID(env.tradingAccount())
	base := func() ledger.InventInput { return env.in(env.ln(1, 100, env.usd2)) }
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
		{"no location", mod(func(in *ledger.InventInput) { in.ToLocationID = 0 }), [][2]string{{"to_location_id", "error.invent_location_required"}}},
		{"unknown location", mod(func(in *ledger.InventInput) { in.ToLocationID = 9999 }), [][2]string{{"to_location_id", "error.invent_location_unknown"}}},
		{"header unknown", mod(func(in *ledger.InventInput) { in.FromAccountID = 9999 }), [][2]string{{"from_account_id", "error.invent_account_unknown"}}},
		{"header virtual", mod(func(in *ledger.InventInput) { in.FromAccountID = virtual }), [][2]string{{"from_account_id", "error.invent_account_invalid"}}},
		{"header trading", mod(func(in *ledger.InventInput) { in.FromAccountID = trading }), [][2]string{{"from_account_id", "error.invent_account_invalid"}}},
		{"line account unknown", mod(func(in *ledger.InventInput) { in.Lines[0].AccountID = 9999 }), [][2]string{{"lines[0].account_id", "error.invent_account_unknown"}}},
		{"line account virtual", mod(func(in *ledger.InventInput) { in.Lines[0].AccountID = virtual }), [][2]string{{"lines[0].account_id", "error.invent_account_invalid"}}},
		{"line account trading", mod(func(in *ledger.InventInput) { in.Lines[0].AccountID = trading }), [][2]string{{"lines[0].account_id", "error.invent_account_invalid"}}},
		{"item unknown", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = 9999 }), [][2]string{{"lines[0].item_id", "error.invent_item_unknown"}}},
		{"item service", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = env.service }), [][2]string{{"lines[0].item_id", "error.invent_item_service"}}},
		{"qty zero", mod(func(in *ledger.InventInput) { in.Lines[0].Qty = 0 }), [][2]string{{"lines[0].qty", "error.invent_qty_invalid"}}},
		{"amount negative", mod(func(in *ledger.InventInput) { in.Lines[0].Amount = -1 }), [][2]string{{"lines[0].amount", "error.invent_amount_invalid"}}},
		{"amount sum negative", mod(func(in *ledger.InventInput) { in.AmountSum = -5 }), [][2]string{{"amount_sum", "error.invent_amount_invalid"}}},
		{"all at once", mod(func(in *ledger.InventInput) {
			in.ToLocationID = 0
			in.Lines = append(in.Lines, ledger.InventLineInput{ItemID: env.service, Qty: 0, AccountID: virtual})
		}), [][2]string{{"to_location_id", "error.invent_location_required"}, {"lines[1].qty", "error.invent_qty_invalid"},
			{"lines[1].item_id", "error.invent_item_service"}, {"lines[1].account_id", "error.invent_account_invalid"}}},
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
	if err != nil || len(vs) != 4 || env.invDump() != before {
		t.Errorf("update with violations: %v, %v", vs, err)
	}
	for _, v := range vs {
		if v.Message == "" || strings.Contains(v.Message, "%!") {
			t.Errorf("bad message %q", v.Message)
		}
	}
}

// Правила разноски: каждое нарушение, одно за другим, ничего не меняет.
func TestInventPostRules(t *testing.T) {
	env := newInventEnv(t)
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"EUR"}); err != nil {
			t.Fatal(err)
		}
	})
	grp2 := env.createGroup("NOACC")
	noAcc := env.goods(grp2.ID, "NoAccount") // у группы нет счета по умолчанию
	good := func() ledger.InventInput { return env.in(env.ln(2, 1000, env.usd2)) }
	cases := []struct {
		name string
		in   ledger.InventInput
		want [][2]string
	}{
		{"no lines", ledger.InventInput{DateTime: inventDT, ToLocationID: ledger.LocationID(env.loc), FromAccountID: env.usd},
			[][2]string{{"lines", "error.invent_lines_required"}}},
		{"no header account", func() ledger.InventInput { in := good(); in.FromAccountID = 0; return in }(),
			[][2]string{{"from_account_id", "error.invent_header_account_required"}}},
		{"no line account", env.in(ledger.InventLineInput{ItemID: noAcc.ID, Qty: 1, Amount: 100}),
			[][2]string{{"lines[0].account_id", "error.invent_line_account_required"}}},
		{"mixed currencies", env.in(env.ln(1, 100, env.usd2), env.ln(1, 100, env.eur)),
			[][2]string{{"lines", "error.invent_lines_currency_mixed"}}},
		{"amount_sum required", func() ledger.InventInput { in := good(); in.FromAccountID = env.eur; return in }(),
			[][2]string{{"amount_sum", "error.invent_amount_sum_required"}}},
		{"same account", func() ledger.InventInput { in := good(); in.Lines[0].AccountID = env.usd; return in }(),
			[][2]string{{"lines[0].account_id", "error.invent_accounts_same"}}},
		{"several at once", env.in(ledger.InventLineInput{ItemID: noAcc.ID, Qty: 1, Amount: 5}, ledger.InventLineInput{ItemID: noAcc.ID, Qty: 2, Amount: 5}),
			[][2]string{{"lines[0].account_id", "error.invent_line_account_required"},
				{"lines[1].account_id", "error.invent_line_account_required"}}},
	}
	for _, tc := range cases {
		j := env.newJ(tc.in)
		before := env.invDump()
		_, vs, err := env.svc.PostInventJournal(env.ctx, j.ID)
		if err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, pairsOf(vs), err, tc.want)
		}
		if env.invDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
	if _, _, err := env.svc.PostInventJournal(env.ctx, 9999); !errors.Is(err, ErrInventJournalNotFound) {
		t.Errorf("post unknown: %v", err)
	}
	if _, _, err := env.svc.UnpostInventJournal(env.ctx, 9999); !errors.Is(err, ErrInventJournalNotFound) {
		t.Errorf("unpost unknown: %v", err)
	}
}

// Разноска при одной валюте: проводки, остатки номенклатуры и счетов, связь с журналом; без торговых проводок и курса.
func TestPostInventJournalSameCurrency(t *testing.T) {
	env := newInventEnv(t)
	cp := env.newCounterparty("SUP")
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()
	in := env.in(env.ln(2, 1000, env.usd2), env.ln(3, 500, env.usd2))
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
		if l.Item.ID != env.item || l.Location.ID != ledger.LocationID(env.loc) || l.Qty != wantQty || l.Counterparty.ID != 0 {
			t.Errorf("line %d = %+v", i, l)
		}
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock = %s", got)
	}
	if got := env.queryInt(`SELECT account FROM (SELECT ledger_account_id AS account FROM item_stocks WHERE item_id = ?)`, int64(env.item)); got != int64(env.usd2) {
		t.Errorf("stock account = %d", got)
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
	// Тот же журнал с суммой строк, измененной в обход API при одной валюте: разноска приводит amount_sum к сумме строк.
	stale := env.newJ(env.in(env.ln(1, 40, env.usd2)))
	if err := env.exec(`UPDATE invent_journal SET amount_sum = 1 WHERE id = ?`, int64(stale.ID)); err != nil {
		t.Fatal(err)
	}
	if got := env.postJ(stale.ID); got.AmountSum != 40 {
		t.Errorf("amount_sum after posting = %d, want 40", got.AmountSum)
	}
}

// Разноска при разных валютах: пара торговых проводок, курс в exchange_rates.
func TestPostInventJournalTwoCurrencies(t *testing.T) {
	env := newInventEnv(t)
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"EUR"}); err != nil {
			t.Fatal(err)
		}
	})
	b0, rates := env.snapshot(), env.rates()
	in := env.in(env.ln(2, 1000, env.usd2), env.ln(3, 500, env.usd2))
	in.FromAccountID, in.AmountSum = env.eur, 1350 // 1350 EUR за 1500 USD
	j := env.postJ(env.newJ(in).ID)
	if j.AmountSum != 1350 {
		t.Errorf("amount_sum = %d", j.AmountSum)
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
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock = %s", got)
	}
	// Курс EUR/USD по суммам 1350 и 1500 (сокращен до 9/10), на момент журнала.
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 9/10"}) {
		t.Errorf("new rates = %v", got)
	}
}

// Нарушения проводок при разноске привязываются к полям журнала; нет торгового счета валюты - нарушение.
func TestPostInventJournalViolationFields(t *testing.T) {
	env := newInventEnv(t)
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"EUR"}); err != nil {
			t.Fatal(err)
		}
	})
	require := func(code string) {
		if err := env.exec(`UPDATE ledger_accounts SET counterparty_required = 1 WHERE full_code = ?`, code); err != nil {
			t.Fatal(err)
		}
	}
	field := func(v ledger.Violation) string { return v.Params[ledger.ParamInventField] }

	// Счет шапки требует контрагента, а у журнала его нет.
	require("ASSET")
	j := env.newJ(env.in(env.ln(1, 100, env.usd2)))
	before := env.invDump()
	_, vs, err := env.svc.PostInventJournal(env.ctx, j.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyBatchCounterpartyRequired || vs[0].Field != "lines[0].counterparty_id" ||
		field(vs[0]) != "counterparty_id" {
		t.Fatalf("header counterparty: %+v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by a rejected posting")
	}
	// С контрагентом журнала разноска проходит.
	upd := env.in(env.ln(1, 100, env.usd2))
	upd.CounterpartyID = env.newCounterparty("SUP")
	if _, vs, err = env.svc.UpdateInventJournal(env.ctx, j.ID, upd); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	env.postJ(j.ID)
	env.unpostJ(j.ID)

	// Счет строки требует контрагента: нарушение проводки строки привязывается к счету строки.
	require("ASSET2")
	two := env.newJ(env.in(env.ln(1, 100, env.usd2), env.ln(1, 100, env.usd2)))
	upd.Lines = []ledger.InventLineInput{env.ln(1, 100, env.usd2), env.ln(1, 100, env.usd2)}
	if _, vs, err = env.svc.UpdateInventJournal(env.ctx, two.ID, upd); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	if _, vs, err = env.svc.PostInventJournal(env.ctx, two.ID); err != nil || len(vs) != 2 ||
		vs[0].Field != "lines[1].counterparty_id" || field(vs[0]) != "lines[0].account_id" ||
		vs[1].Field != "lines[2].counterparty_id" || field(vs[1]) != "lines[1].account_id" {
		t.Errorf("line counterparty: %+v, %v", vs, err)
	}
	for _, v := range vs {
		if v.Params[ledger.ParamInventField] == "" || v.Message == "" {
			t.Errorf("violation without a field or message: %+v", v)
		}
	}

	// Нет торговых счетов валют: нарушение по каждой валюте.
	diff := env.in(env.ln(1, 100, env.usd2))
	diff.FromAccountID, diff.AmountSum = env.eur, 90
	d := env.newJ(diff)
	for _, cur := range []string{"USD", "EUR"} {
		id := env.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = ?`, cur)
		if dvs, derr := env.svc.DeleteAccount(env.ctx, ledger.AccountID(id)); derr != nil || len(dvs) > 0 {
			t.Fatalf("delete trading account of %s: %v, %v", cur, dvs, derr)
		}
	}
	_, vs, err = env.svc.PostInventJournal(env.ctx, d.ID)
	if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"from_account_id", ledger.KeyInventTradingAccountMissing},
		{"lines", ledger.KeyInventTradingAccountMissing}}) || vs[0].Params["currency_id"] != "EUR" || vs[1].Params["currency_id"] != "USD" {
		t.Errorf("missing trading accounts: %+v, %v", vs, err)
	}
}

// Отмена разноски: остатки возвращаются, операция и проводки удалены, связь снята, курс остается; журнал снова
// меняется, удаляется и разносится.
func TestUnpostInventJournal(t *testing.T) {
	env := newInventEnv(t)
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"EUR"}); err != nil {
			t.Fatal(err)
		}
	})
	b0, rates, batches, lines := env.snapshot(), env.rates(), env.batchCount(), env.queryInt(`SELECT count(*) FROM ledger_trans`)
	in := env.in(env.ln(2, 1000, env.usd2))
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
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "0/0" {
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
	env := newInventEnv(t)
	j := env.postJ(env.newJ(env.in(env.ln(5, 1500, env.usd2))).ID)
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
	env := newInventEnv(t)
	j := env.postJ(env.newJ(env.in(env.ln(2, 1000, env.usd2))).ID)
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
	env := newInventEnv(t)
	cp := env.newCounterparty("SUP")
	in := env.in(env.ln(2, 1000, env.usd2))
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
	// Счета шапки и строки: признак, удаление, валюта, вид "торговый".
	accs, err := env.svc.ListAccounts(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	for _, a := range accs {
		flags[a.FullCode] = a.HasOperations
	}
	if !flags["ASSET"] || !flags["ASSET2"] || flags["EUROS"] {
		t.Errorf("account flags = %v", flags)
	}
	for _, id := range []ledger.AccountID{env.usd, env.usd2} {
		if vs, derr := env.svc.DeleteAccount(env.ctx, id); derr != nil || !slicesContainsKey(vs, ledger.KeyAccountHasOperations) {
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
	// После удаления журнала все снова можно.
	if vs, derr := env.svc.DeleteInventJournal(env.ctx, j.ID); derr != nil || len(vs) > 0 {
		t.Fatal(vs, derr)
	}
	for name, f := range map[string]func() ([]ledger.Violation, error){
		"counterparty": func() ([]ledger.Violation, error) { return env.svc.DeleteCounterparty(env.ctx, cp) },
		"location":     func() ([]ledger.Violation, error) { return env.svc.DeleteLocation(env.ctx, ledger.LocationID(env.loc)) },
		"item":         func() ([]ledger.Violation, error) { return env.svc.DeleteItem(env.ctx, env.item) },
		"header":       func() ([]ledger.Violation, error) { return env.svc.DeleteAccount(env.ctx, env.usd) },
		"line account": func() ([]ledger.Violation, error) { return env.svc.DeleteAccount(env.ctx, env.usd2) },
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

// Счет, заданный счетом по умолчанию контрагента или группы, не становится торговым: нарушение вместо ошибки триггера.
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
	grp := env.createGroup("G2")
	if _, vs, err := env.svc.UpdateItemGroup(env.ctx, grp.ID, ledger.ItemGroupInput{Code: "G2", Name: "G2", DefaultAccount: acc.ID}); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	if vs := env.updateRejected(acc.ID, in); !reflect.DeepEqual(pairsOf(vs), [][2]string{{ledger.FieldAccountKind, ledger.KeyAccountKindReferenced}}) {
		t.Errorf("group reference: %v", vs)
	}
	if _, vs, err := env.svc.UpdateItemGroup(env.ctx, grp.ID, ledger.ItemGroupInput{Code: "G2", Name: "G2"}); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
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
		ledger.KeyInventLinesRequired: "", ledger.KeyInventPairAccountRequired: "", ledger.KeyInventLineAccountRequired: "",
		ledger.KeyInventQtyInvalid: "", ledger.KeyInventAmountInvalid: "", ledger.KeyInventLinesCurrencyMixed: "{currencies}",
		ledger.KeyInventAmountSumRequired: "", ledger.KeyInventAccountsSame: "", ledger.KeyInventTradingAccountMissing: "{currency_id}",
		ledger.KeyAccountKindReferenced: "",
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
