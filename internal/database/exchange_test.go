package database

import (
	"database/sql"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// exchangeEnv - БД проведения: касса (CHF), расчеты (JPY) и расчетный счет (USD) с торговыми счетами CHF, JPY и USD.
// Примеры обменов из тестовых данных удаляются (разнесенные сначала отменяются): тесты задают обмены сами.
func exchangeEnv(t *testing.T) *testEnv {
	t.Helper()
	env := postEnv(t)
	list, err := env.svc.ListExchanges(env.ctx, ledger.ExchangeFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.Posted {
			env.unpostEx(x.ID)
		}
		if vs, derr := env.svc.DeleteExchange(env.ctx, x.ID); derr != nil || len(vs) > 0 {
			t.Fatalf("delete test exchange %d: violations = %+v, err = %v", x.ID, vs, derr)
		}
	}
	return env
}

// exIn возвращает значения обмена: отдать 110.00 USD с расчетного счета, получить 100.00 CHF в кассу.
func (e *testEnv) exIn() ledger.ExchangeInput {
	e.t.Helper()
	return ledger.ExchangeInput{DateTime: postDT, Note: "to Zurich", FromAccountID: e.accountID(cChecking), FromAmount: 11000,
		ToAccountID: e.accountID(cCash), ToAmount: 10000}
}

// newEx создает обмен и проверяет отсутствие нарушений и ошибки.
func (e *testEnv) newEx(in ledger.ExchangeInput) ledger.Exchange {
	e.t.Helper()
	x, vs, err := e.svc.CreateExchange(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create exchange: violations = %+v, err = %v", vs, err)
	}
	return x
}

// postEx разносит обмен и проверяет отсутствие нарушений и ошибки.
func (e *testEnv) postEx(id ledger.ExchangeID) ledger.Exchange {
	e.t.Helper()
	x, vs, err := e.svc.PostExchange(e.ctx, id)
	if err != nil || len(vs) > 0 || !x.Posted || x.BatchID == 0 {
		e.t.Fatalf("post exchange %d: exchange = %+v, violations = %+v, err = %v", id, x, vs, err)
	}
	return x
}

// unpostEx отменяет разноску и проверяет отсутствие нарушений и ошибки.
func (e *testEnv) unpostEx(id ledger.ExchangeID) ledger.Exchange {
	e.t.Helper()
	x, vs, err := e.svc.UnpostExchange(e.ctx, id)
	if err != nil || len(vs) > 0 || x.Posted || x.BatchID != 0 {
		e.t.Fatalf("unpost exchange %d: exchange = %+v, violations = %+v, err = %v", id, x, vs, err)
	}
	return x
}

// exDump дополняет dump обменами и признаком обхода: по нему проверяется полный откат разноски.
func (e *testEnv) exDump() string {
	e.t.Helper()
	return e.dump() + "#" + e.queryStr(`SELECT ifnull(group_concat(id || '|' || ifnull(ledger_batch_id, 'N') || '|' ||
	  from_amount || '|' || to_amount, ';'), '') FROM exchange_table`) + "#" + itoa(e.queryInt(`SELECT count(*) FROM ledger_auto_bypass`))
}

// batchOf возвращает операцию главной книги с проводками.
func (e *testEnv) batchOf(id ledger.BatchID) ledger.Batch {
	e.t.Helper()
	list, err := e.svc.ListBatches(e.ctx, ledger.BatchFilter{})
	if err != nil {
		e.t.Fatal(err)
	}
	return findBatch(e.t, list, id)
}

// setCounterpartyOf задает счету с полным кодом fullCode контрагента по умолчанию и признак "вести по контрагентам".
func (e *testEnv) setCounterpartyOf(fullCode string, def ledger.CounterpartyID, required any) {
	e.t.Helper()
	if err := e.exec(`UPDATE ledger_accounts SET default_counterparty_id = ?, counterparty_required = ? WHERE full_code = ?`,
		nullableID(int64(def)), required, fullCode); err != nil {
		e.t.Fatal(err)
	}
}

// newCounterparty создает контрагента верхнего уровня.
func (e *testEnv) newCounterparty(code string) ledger.CounterpartyID {
	e.t.Helper()
	return e.createCounterparty(ledger.CounterpartyInput{Code: ledger.CounterpartyCode(code), Name: "Name " + code}).ID
}

// lineCounterparties возвращает контрагентов проводок операции (0 - без контрагента).
func lineCounterparties(b ledger.Batch) []ledger.CounterpartyID {
	res := make([]ledger.CounterpartyID, len(b.Lines))
	for i, l := range b.Lines {
		res[i] = l.Counterparty.ID
	}
	return res
}

// createV17 создает БД схемы предыдущей версии (до обмена валюты) с общей операцией (проведенной) и счетом.
func (e *testEnv) createV17(name string) Path {
	e.t.Helper()
	path := e.path(name)
	db, err := openSQL(e.ctx, string(path))
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	p, err := newProvider(db)
	if err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA application_id = "+itoa(ApplicationID))
	if _, err = p.UpTo(e.ctx, 17); err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA user_version = 17")
	mustExecDB(e.t, e, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(e.t, e, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'ru_RU', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_operation (id, label, sort_order) VALUES ('general', 'Общая', 100)`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_batch (id, date_time, ledger_operation_id, posted) VALUES (1, 20260101000000, 'general', 0)`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (1, 700)`)
	mustExecDB(e.t, e, db, `UPDATE ledger_batch SET posted = 1 WHERE id = 1`)
	return path
}

func TestMigration18OnExistingDatabase(t *testing.T) {
	env := newTestEnv(t)
	path := env.createV17("old.ledgerit")
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	// Существующая операция "general" остается обычной, новый тип добавлен как автоматический, на языке БД.
	if got := env.queryStr(`SELECT group_concat(id || '=' || label || '=' || is_auto || '=' || sort_order, ';')
	  FROM (SELECT * FROM ledger_operation ORDER BY sort_order)`); got !=
		"general=Общая=0=100;currency_exchange=Обмен валюты=1=200;invent_income=Поступление товаров=1=300;invent_transfer=Перемещение товаров=1=400;invent_correction=Корректировка остатков товаров=1=500;invent_writeoff=Списание товаров=1=600;purch=Закупка=1=700;sales=Продажа=1=800;contract_work_payout=Выплата по трудовому договору=1=900;contract_deposit_topup=Пополнение вклада=1=1000;contract_deposit_withdraw=Снятие с вклада=1=1100;contract_deposit_interest=Начисление процентов по вкладу=1=1200;contract_other_payment=Прочий платеж по договору=1=1300;contract_loan_drawdown=Получение кредита=1=1400;contract_loan_payment=Платеж по кредиту=1=1500;account_movement=Движение по счету=1=1600;period_close=Закрытие периода=1=1700;contract_vendor_delivery=Поставка по договору=1=1800;contract_vendor_payment=Платеж поставщику=1=1900;contract_vendor_refund=Возврат средств от поставщика=1=2000" {
		t.Errorf("operations = %q", got)
	}
	ops, err := env.svc.ListOperations(env.ctx)
	if err != nil || len(ops) != 20 || ops[0].IsAuto || !ops[1].IsAuto || !ops[2].IsAuto || !ops[3].IsAuto || !ops[4].IsAuto || !ops[5].IsAuto ||
		!ops[6].IsAuto || !ops[7].IsAuto || !ops[8].IsAuto {
		t.Errorf("operations = %+v, err = %v", ops, err)
	}
	// Старые данные не затронуты.
	if got := env.queryStr(`SELECT b.posted || '/' || t.amount FROM ledger_batch b JOIN ledger_trans t ON t.ledger_batch_id = b.id`); got != "1/700" {
		t.Errorf("old batch = %q", got)
	}
	if env.queryInt(`SELECT count(*) FROM exchange_table`) != 0 || env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("new tables must be empty")
	}
	// Повторное открытие ничего не дублирует и не меняет.
	if err = env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if env.queryInt(`SELECT count(*) FROM ledger_operation`) != 20 || env.queryInt(`SELECT is_auto FROM ledger_operation WHERE id = 'general'`) != 0 {
		t.Error("operations changed on reopen")
	}
}

// Строка автоматического типа, созданная до приведения is_auto, получает значение типа при открытии БД.
func TestOpenSetsIsAutoOfExistingOperation(t *testing.T) {
	env := newTestEnv(t)
	path := env.create("a.ledgerit", env.params(), Options{})
	if err := env.exec(`UPDATE ledger_operation SET is_auto = 0`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT group_concat(id || '=' || is_auto) FROM (SELECT * FROM ledger_operation ORDER BY sort_order)`); got !=
		"general=0,currency_exchange=1,invent_income=1,invent_transfer=1,invent_correction=1,invent_writeoff=1,purch=1,sales=1,contract_work_payout=1,contract_deposit_topup=1,contract_deposit_withdraw=1,contract_deposit_interest=1,contract_other_payment=1,contract_loan_drawdown=1,contract_loan_payment=1,account_movement=1,period_close=1,contract_vendor_delivery=1,contract_vendor_payment=1,contract_vendor_refund=1" {
		t.Errorf("is_auto = %q", got)
	}
}

func TestExchangeSchema(t *testing.T) {
	env := exchangeEnv(t)
	for _, table := range []string{"exchange_table", "ledger_auto_bypass"} {
		if env.queryInt(`SELECT strict FROM pragma_table_list WHERE name = ?`, table) != 1 {
			t.Errorf("%s is not STRICT", table)
		}
	}
	// У каждого внешнего ключа первый столбец индекса совпадает со столбцом ключа.
	missing := env.queryStr(`SELECT ifnull(group_concat(f."from"), '') FROM pragma_foreign_key_list('exchange_table') f
	  WHERE NOT EXISTS (SELECT 1 FROM pragma_index_list('exchange_table') il, pragma_index_info(il.name) ii
	                     WHERE ii.seqno = 0 AND ii.name = f."from")`)
	if missing != "" {
		t.Errorf("foreign key columns without an index: %s", missing)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_index_list('exchange_table') WHERE name = 'exchange_table_ledger_batch_id_uidx'
	  AND "unique" = 1 AND partial = 1`); got != 1 {
		t.Error("partial unique index of ledger_batch_id is missing")
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_foreign_key_list('exchange_table') WHERE on_update = 'RESTRICT' AND on_delete = 'RESTRICT'`); got != 4 {
		t.Errorf("RESTRICT foreign keys = %d, want 4", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_table_info('ledger_operation') WHERE name = 'is_auto' AND "notnull" = 1 AND dflt_value = '0'`); got != 1 {
		t.Error("ledger_operation.is_auto is missing")
	}
	// Значения по умолчанию.
	cash, check := env.accountID(cCash), env.accountID(cChecking)
	if err := env.exec(`INSERT INTO exchange_table (from_account_id, from_amount, to_account_id, to_amount) VALUES (?, 1, ?, 1)`,
		int64(check), int64(cash)); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT length(date_time) || '|' || note || '|' || ifnull(ledger_batch_id, 'N') || '|' || ifnull(counterparty_id, 'N')
	  FROM exchange_table`); got != "14||N|N" {
		t.Errorf("defaults = %q", got)
	}
}

func TestExchangeConstraints(t *testing.T) {
	env := exchangeEnv(t)
	cash, check, recv := itoa(int64(env.accountID(cCash))), itoa(int64(env.accountID(cChecking))), itoa(int64(env.accountID(cReceivables)))
	virtual := itoa(int64(env.accountID(cAssets)))
	trading := itoa(int64(env.accountID(cTradingOf("CHF"))))
	ins := func(from, fa, to, ta string) string {
		return `INSERT INTO exchange_table (from_account_id, from_amount, to_account_id, to_amount) VALUES (` + from + `, ` + fa + `, ` + to + `, ` + ta + `)`
	}
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE full_code = ` + q(cAssets)); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, sql, want string
	}{
		{"zero from amount", ins(check, "0", cash, "1"), "CHECK"},
		{"negative to amount", ins(check, "1", cash, "-1"), "CHECK"},
		{"text amount", ins(check, "'x'", cash, "1"), "cannot store"},
		{"same account", ins(check, "1", check, "1"), "different currencies"},
		{"unknown from account", ins("99999", "1", cash, "1"), "FOREIGN KEY"},
		{"unknown to account", ins(check, "1", "99999", "1"), "FOREIGN KEY"},
		{"virtual from account", ins(virtual, "1", cash, "1"), "virtual or trading"},
		{"virtual to account", ins(recv, "1", virtual, "1"), "virtual or trading"},
		{"trading from account", ins(trading, "1", check, "1"), "virtual or trading"},
		{"trading to account", ins(check, "1", trading, "1"), "virtual or trading"},
		{"same currency", ins(check, "1", env.freshUSD(), "1"), "different currencies"},
		{"unknown counterparty", `INSERT INTO exchange_table (counterparty_id, from_account_id, from_amount, to_account_id, to_amount)
		  VALUES (999, ` + check + `, 1, ` + cash + `, 1)`, "FOREIGN KEY"},
		{"unknown batch", `INSERT INTO exchange_table (ledger_batch_id, from_account_id, from_amount, to_account_id, to_amount)
		  VALUES (999, ` + check + `, 1, ` + cash + `, 1)`, "posted exchange"},
		{"text date", `INSERT INTO exchange_table (date_time, from_account_id, from_amount, to_account_id, to_amount)
		  VALUES ('x', ` + check + `, 1, ` + cash + `, 1)`, "cannot store"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := env.exec(tt.sql); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	// Правка счетов существующего обмена проверяется теми же триггерами.
	if err := env.exec(ins(check, "1", cash, "1")); err != nil {
		t.Fatal(err)
	}
	for name, upd := range map[string]string{
		"update to virtual": `UPDATE exchange_table SET to_account_id = ` + virtual,
		"update to trading": `UPDATE exchange_table SET from_account_id = ` + trading,
		"update same ccy":   `UPDATE exchange_table SET to_account_id = ` + env.freshUSD(),
		"update same":       `UPDATE exchange_table SET to_account_id = from_account_id`,
		"update zero":       `UPDATE exchange_table SET to_amount = 0`,
	} {
		if err := env.exec(upd); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	// Допустимая правка: другая пара счетов в разных валютах.
	if err := env.exec(`UPDATE exchange_table SET to_account_id = ` + recv); err != nil {
		t.Errorf("valid update: %v", err)
	}
}

// freshUSD создает счет в USD (кроме расчетного) и возвращает его id как строку.
func (e *testEnv) freshUSD() string {
	e.t.Helper()
	code := ledger.AccountCode("F" + itoa(e.queryInt(`SELECT count(*) FROM ledger_accounts`)))
	a := e.createOK(ledger.AccountInput{Code: code, Name: "Fresh USD", Currency: "USD", Kind: ledger.KindAssets})
	return itoa(int64(a.ID))
}

func TestExchangeListFieldsFilterAndOrder(t *testing.T) {
	env := exchangeEnv(t)
	cp := env.newCounterparty("CP1")
	a := env.exIn()
	a.DateTime, a.CounterpartyID = 20260301000000, cp
	b := env.exIn()
	b.DateTime = 20260302000000
	c := env.exIn()
	c.DateTime = 20260302000000
	xa, xb, xc := env.newEx(a), env.newEx(b), env.newEx(c)
	all, err := env.svc.ListExchanges(env.ctx, ledger.ExchangeFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if got := []ledger.ExchangeID{all[0].ID, all[1].ID, all[2].ID}; !reflect.DeepEqual(got, []ledger.ExchangeID{xc.ID, xb.ID, xa.ID}) {
		t.Errorf("order = %v", got)
	}
	x := all[2]
	want := ledger.Exchange{ID: xa.ID, DateTime: 20260301000000, Note: "to Zurich", FromAmount: 11000, ToAmount: 10000,
		Counterparty: ledger.CounterpartyRef{ID: cp, FullCode: "CP1", Name: "Name CP1"},
		FromAccount: ledger.ExchangeAccountRef{ID: env.accountID(cChecking), FullCode: cChecking, Name: x.FromAccount.Name,
			Currency: ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}},
		ToAccount: ledger.ExchangeAccountRef{ID: env.accountID(cCash), FullCode: cCash, Name: x.ToAccount.Name,
			Currency: x.ToAccount.Currency}}
	if !reflect.DeepEqual(x, want) || x.ToAccount.Currency.ID != "CHF" || x.ToAccount.Currency.Denom != 100 || x.Posted || x.BatchID != 0 {
		t.Errorf("exchange = %+v\nwant %+v", x, want)
	}
	if x.FromAccount.Name == "" || x.ToAccount.Name == "" {
		t.Error("account names are empty")
	}
	if all[0].Counterparty.ID != 0 {
		t.Errorf("counterparty = %+v, want none", all[0].Counterparty)
	}
	for _, tt := range []struct {
		from, to int64
		want     int
	}{{20260302000000, 0, 2}, {0, 20260301235959, 1}, {20260301000000, 20260301000000, 1}, {20260303000000, 0, 0}} {
		list, lerr := env.svc.ListExchanges(env.ctx, ledger.ExchangeFilter{DateFrom: tt.from, DateTo: tt.to})
		if lerr != nil || len(list) != tt.want {
			t.Errorf("filter %+v: %d exchanges, err = %v, want %d", tt, len(list), lerr, tt.want)
		}
	}
	if _, err = New().ListExchanges(env.ctx, ledger.ExchangeFilter{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("no database: err = %v", err)
	}
}

func TestExchangeSaveViolations(t *testing.T) {
	env := exchangeEnv(t)
	good := env.newEx(env.exIn())
	virtual := env.accountID(cAssets)
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(virtual)); err != nil {
		t.Fatal(err)
	}
	trading := env.accountID(cTradingOf("CHF"))
	usd2 := ledger.AccountID(env.queryInt(`SELECT id FROM ledger_accounts WHERE full_code = ?`, cSavings))
	chk := env.accountID(cChecking)
	mod := func(f func(in *ledger.ExchangeInput)) ledger.ExchangeInput {
		in := env.exIn()
		f(&in)
		return in
	}
	tests := []struct {
		name string
		in   ledger.ExchangeInput
		want [][2]string
	}{
		{"bad date", mod(func(in *ledger.ExchangeInput) { in.DateTime = 20261340000000 }), [][2]string{{"date_time", "error.exchange_date_invalid"}}},
		{"no accounts", mod(func(in *ledger.ExchangeInput) { in.FromAccountID, in.ToAccountID = 0, 0 }),
			[][2]string{{"from_account_id", "error.exchange_account_required"}, {"to_account_id", "error.exchange_account_required"}}},
		{"same accounts", mod(func(in *ledger.ExchangeInput) { in.ToAccountID = in.FromAccountID }),
			[][2]string{{"to_account_id", "error.exchange_accounts_same"}}},
		{"unknown accounts", mod(func(in *ledger.ExchangeInput) { in.FromAccountID, in.ToAccountID = 9998, 9999 }),
			[][2]string{{"from_account_id", "error.exchange_account_unknown"}, {"to_account_id", "error.exchange_account_unknown"}}},
		{"virtual and trading", mod(func(in *ledger.ExchangeInput) { in.FromAccountID, in.ToAccountID = virtual, trading }),
			[][2]string{{"from_account_id", "error.exchange_account_invalid"}, {"to_account_id", "error.exchange_account_invalid"}}},
		{"same currency", mod(func(in *ledger.ExchangeInput) { in.ToAccountID = usd2 }),
			[][2]string{{"to_account_id", "error.exchange_same_currency"}}},
		{"amounts", mod(func(in *ledger.ExchangeInput) { in.FromAmount, in.ToAmount = 0, -5 }),
			[][2]string{{"from_amount", "error.exchange_amount_invalid"}, {"to_amount", "error.exchange_amount_invalid"}}},
		{"unknown counterparty", mod(func(in *ledger.ExchangeInput) { in.CounterpartyID = 777 }),
			[][2]string{{"counterparty_id", "error.exchange_counterparty_unknown"}}},
		{"all at once", ledger.ExchangeInput{DateTime: 1, FromAccountID: chk, ToAccountID: chk, CounterpartyID: 777},
			[][2]string{{"date_time", "error.exchange_date_invalid"}, {"to_account_id", "error.exchange_accounts_same"},
				{"from_amount", "error.exchange_amount_invalid"}, {"to_amount", "error.exchange_amount_invalid"},
				{"counterparty_id", "error.exchange_counterparty_unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.exDump()
			x, vs, err := env.svc.CreateExchange(env.ctx, tt.in)
			if err != nil || x.ID != 0 || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("create: exchange = %+v, violations = %v, err = %v, want %v", x, violationPairs(vs), err, tt.want)
			}
			x, vs, err = env.svc.UpdateExchange(env.ctx, good.ID, tt.in)
			if err != nil || x.ID != 0 || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("update: exchange = %+v, violations = %v, err = %v, want %v", x, violationPairs(vs), err, tt.want)
			}
			if after := env.exDump(); after != before {
				t.Errorf("database changed after rejected save:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
	// Параметры нарушений.
	_, vs, _ := env.svc.CreateExchange(env.ctx, mod(func(in *ledger.ExchangeInput) { in.ToAccountID = usd2 }))
	if len(vs) != 1 || vs[0].Params["currency_id"] != "USD" {
		t.Errorf("same currency violation = %+v", vs)
	}
}

func TestExchangeCreateUpdateDelete(t *testing.T) {
	env := exchangeEnv(t)
	fixNow(t, now())
	in := env.exIn()
	in.DateTime = 0
	x := env.newEx(in)
	if x.DateTime != FormatDateTime(now()) || x.Posted {
		t.Errorf("exchange = %+v, want the current moment and not posted", x)
	}
	cp := env.newCounterparty("K")
	upd := env.exIn()
	upd.Note, upd.CounterpartyID, upd.FromAmount, upd.ToAccountID, upd.ToAmount = "changed", cp, 5, env.accountID(cReceivables), 7
	got, vs, err := env.svc.UpdateExchange(env.ctx, x.ID, upd)
	if err != nil || len(vs) > 0 || got.ID != x.ID || got.Note != "changed" || got.Counterparty.ID != cp || got.FromAmount != 5 ||
		got.ToAccount.Currency.ID != "JPY" || got.ToAmount != 7 || got.DateTime != postDT {
		t.Errorf("updated = %+v, violations = %v, err = %v", got, vs, err)
	}
	if _, _, err = env.svc.UpdateExchange(env.ctx, 999, upd); !errors.Is(err, ErrExchangeNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
	if _, _, err = env.svc.UpdateExchange(env.ctx, 0, upd); !errors.Is(err, ErrExchangeNotFound) {
		t.Errorf("update id 0: err = %v", err)
	}
	if _, err = env.svc.DeleteExchange(env.ctx, 999); !errors.Is(err, ErrExchangeNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
	if vs, err = env.svc.DeleteExchange(env.ctx, x.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: %v, %v", vs, err)
	}
	if env.queryInt(`SELECT count(*) FROM exchange_table`) != 0 {
		t.Error("exchange was not deleted")
	}
	// Без открытой БД.
	empty := New()
	if _, _, err = empty.CreateExchange(env.ctx, in); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("create without database: %v", err)
	}
	if _, _, err = empty.PostExchange(env.ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("post without database: %v", err)
	}
	if _, _, err = empty.UnpostExchange(env.ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("unpost without database: %v", err)
	}
	if _, err = empty.DeleteExchange(env.ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("delete without database: %v", err)
	}
}

func TestPostExchange(t *testing.T) {
	env := exchangeEnv(t)
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()
	x := env.postEx(env.newEx(env.exIn()).ID)
	if env.batchCount() != batches+1 {
		t.Errorf("batches = %d, want %d", env.batchCount(), batches+1)
	}
	b := env.batchOf(x.BatchID)
	if b.DateTime != postDT || b.Notes != "№"+itoa(int64(x.ID))+" to Zurich" || b.Operation.ID != ledger.CurrencyExchange || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	want := []string{cChecking + ": -11000", cTradingOf("USD") + ": 11000", cCash + ": 10000", cTradingOf("CHF") + ": -10000"}
	if got := lineCodes(b); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	if !b.Lines[1].AccountIsTrading || !b.Lines[3].AccountIsTrading || b.Lines[0].AccountIsTrading || b.Lines[2].AccountIsTrading {
		t.Error("trading flags of lines are wrong")
	}
	for code, want := range map[string]int64{cChecking: -11000, cCash: 10000, cTradingOf("CHF"): -10000, cTradingOf("USD"): 11000} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 CHF/USD 10/11"}) {
		t.Errorf("new rates = %v", got)
	}
	// Связь обмена с операцией и список.
	if env.queryInt(`SELECT ledger_batch_id FROM exchange_table WHERE id = ?`, int64(x.ID)) != int64(x.BatchID) {
		t.Error("exchange is not linked to the batch")
	}
	list, err := env.svc.ListExchanges(env.ctx, ledger.ExchangeFilter{})
	if err != nil || len(list) != 1 || !list[0].Posted || list[0].BatchID != x.BatchID {
		t.Errorf("list = %+v, err = %v", list, err)
	}
	if env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("the bypass marker leaked")
	}
	// Повторная разноска и изменение разнесенного.
	before := env.exDump()
	if _, vs, err := env.svc.PostExchange(env.ctx, x.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.exchange_already_posted"}}) {
		t.Errorf("repeat post: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdateExchange(env.ctx, x.ID, env.exIn()); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.exchange_posted"}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteExchange(env.ctx, x.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.exchange_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
	if env.exDump() != before {
		t.Error("database changed by rejected operations")
	}
	if _, _, err = env.svc.PostExchange(env.ctx, 999); !errors.Is(err, ErrExchangeNotFound) {
		t.Errorf("post unknown: err = %v", err)
	}
	if _, _, err = env.svc.UnpostExchange(env.ctx, 999); !errors.Is(err, ErrExchangeNotFound) {
		t.Errorf("unpost unknown: err = %v", err)
	}
}

func TestPostExchangeCounterparties(t *testing.T) {
	env := exchangeEnv(t)
	fromDef, toDef, opCP := env.newCounterparty("FROM"), env.newCounterparty("TO"), env.newCounterparty("OP")
	// Контрагент по умолчанию счета "отдаю" - от предка (счет не задает свой), у счета "получаю" - собственный.
	env.setCounterpartyOf(cBank, fromDef, nil)
	env.setCounterpartyOf(cCash, toDef, nil)
	// Торговые счета с контрагентом по умолчанию его не получают.
	env.setCounterpartyOf(cTradingOf("USD"), fromDef, nil)
	env.setCounterpartyOf(cTradingOf("CHF"), toDef, nil)

	// Контрагент обмена старше контрагента по умолчанию счета "получаю"; у счета "отдаю" - всегда по умолчанию.
	in := env.exIn()
	in.CounterpartyID = opCP
	b := env.batchOf(env.postEx(env.newEx(in).ID).BatchID)
	if got, want := lineCounterparties(b), []ledger.CounterpartyID{fromDef, 0, opCP, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
	// Без контрагента обмена - контрагент по умолчанию счета "получаю".
	b = env.batchOf(env.postEx(env.newEx(env.exIn()).ID).BatchID)
	if got, want := lineCounterparties(b), []ledger.CounterpartyID{fromDef, 0, toDef, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
	// Контрагент обмена не подставляется в проводку счета "отдаю" и в торговые проводки.
	env.setCounterpartyOf(cCash, 0, nil)
	b = env.batchOf(env.postEx(env.newEx(in).ID).BatchID)
	if got, want := lineCounterparties(b), []ledger.CounterpartyID{fromDef, 0, opCP, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
	// Нет контрагентов вовсе.
	env.setCounterpartyOf(cBank, 0, nil)
	b = env.batchOf(env.postEx(env.newEx(env.exIn()).ID).BatchID)
	if got, want := lineCounterparties(b), []ledger.CounterpartyID{0, 0, 0, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
}

func TestPostExchangeViolations(t *testing.T) {
	check := func(t *testing.T, env *testEnv, id ledger.ExchangeID, want [][2]string) []ledger.Violation {
		t.Helper()
		before := env.exDump()
		x, vs, err := env.svc.PostExchange(env.ctx, id)
		if err != nil || x.ID != 0 || !reflect.DeepEqual(violationPairs(vs), want) {
			t.Fatalf("exchange = %+v, violations = %v, err = %v, want %v", x, violationPairs(vs), err, want)
		}
		if after := env.exDump(); after != before {
			t.Errorf("database changed after a rejected posting:\nbefore %s\nafter  %s", before, after)
		}
		return vs
	}
	t.Run("from account requires a counterparty", func(t *testing.T) {
		env := exchangeEnv(t)
		id := env.newEx(env.exIn()).ID
		env.setCounterpartyOf(cChecking, 0, 1)
		vs := check(t, env, id, [][2]string{{"lines[0].counterparty_id", "error.batch_counterparty_required"}})
		if vs[0].Params["exchange_field"] != "from_account_id" {
			t.Errorf("params = %v", vs[0].Params)
		}
	})
	t.Run("to account requires a counterparty", func(t *testing.T) {
		env := exchangeEnv(t)
		id := env.newEx(env.exIn()).ID
		env.setCounterpartyOf(cCash, 0, 1)
		vs := check(t, env, id, [][2]string{{"lines[2].counterparty_id", "error.batch_counterparty_required"}})
		if vs[0].Params["exchange_field"] != "counterparty_id" {
			t.Errorf("params = %v", vs[0].Params)
		}
		// Контрагент обмена исправляет нарушение; контрагент по умолчанию тоже.
		in := env.exIn()
		in.CounterpartyID = env.newCounterparty("OP")
		if _, vs, err := env.svc.UpdateExchange(env.ctx, id, in); err != nil || len(vs) > 0 {
			t.Fatal(vs, err)
		}
		env.postEx(id)
	})
	t.Run("default counterparty satisfies a required flag", func(t *testing.T) {
		env := exchangeEnv(t)
		env.setCounterpartyOf(cChecking, env.newCounterparty("D"), 1)
		env.setCounterpartyOf(cCash, env.newCounterparty("E"), 1)
		env.postEx(env.newEx(env.exIn()).ID)
	})
	t.Run("missing trading accounts", func(t *testing.T) {
		env := exchangeEnv(t)
		id := env.newEx(env.exIn()).ID
		if err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'assets' WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = 'CHF'`); err != nil {
			t.Fatal(err)
		}
		vs := check(t, env, id, [][2]string{{"to_account_id", "error.exchange_trading_account_missing"}})
		if vs[0].Params["currency_id"] != "CHF" {
			t.Errorf("params = %v", vs[0].Params)
		}
		if err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'assets' WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = 'USD'`); err != nil {
			t.Fatal(err)
		}
		check(t, env, id, [][2]string{{"from_account_id", "error.exchange_trading_account_missing"},
			{"to_account_id", "error.exchange_trading_account_missing"}})
	})
	t.Run("not posted batch is not left on an overflow", func(t *testing.T) {
		env := exchangeEnv(t)
		id := env.newEx(env.exIn()).ID
		if err := env.exec(`UPDATE ledger_accounts SET balance = ? WHERE full_code = `+q(cCash), int64(math.MaxInt64)); err != nil {
			t.Fatal(err)
		}
		rates, before := env.rates(), env.exDump()
		x, vs, err := env.svc.PostExchange(env.ctx, id)
		if !errors.Is(err, ledger.ErrAmountOverflow) || len(vs) != 0 || x.ID != 0 {
			t.Fatalf("exchange = %+v, violations = %v, err = %v, want an overflow", x, vs, err)
		}
		if after := env.exDump(); after != before {
			t.Errorf("database changed after a failed posting:\nbefore %s\nafter  %s", before, after)
		}
		if got := env.ratesSince(rates); len(got) != 0 {
			t.Errorf("new rates = %v", got)
		}
		// Операция не осталась и ее можно создать и после сбоя: триггеры снова защищают, признака обхода нет.
		if err = env.exec(`INSERT INTO ledger_batch (ledger_operation_id) VALUES ('currency_exchange')`); err == nil {
			t.Error("bypass leaked after a failed posting")
		}
	})
}

func TestUnpostExchange(t *testing.T) {
	env := exchangeEnv(t)
	b0, rates, batches, lines := env.snapshot(), env.rates(), env.batchCount(), env.queryInt(`SELECT count(*) FROM ledger_trans`)
	x := env.postEx(env.newEx(env.exIn()).ID)
	rated := env.ratesSince(rates)
	if len(rated) != 1 {
		t.Fatalf("rates = %v", rated)
	}
	un := env.unpostEx(x.ID)
	if un.ID != x.ID || un.Note != "to Zurich" || un.FromAmount != 11000 {
		t.Errorf("unposted = %+v", un)
	}
	for code, bal := range b0 {
		if got := env.balance(code); got != bal {
			t.Errorf("balance of %s = %d, want %d", code, got, bal)
		}
	}
	if env.batchCount() != batches || env.queryInt(`SELECT count(*) FROM ledger_trans`) != lines {
		t.Error("the batch or its lines were not deleted")
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, rated) {
		t.Errorf("rates = %v, want %v (the rate stays, as after UnpostBatch)", got, rated)
	}
	if env.queryInt(`SELECT count(*) FROM exchange_table WHERE ledger_batch_id IS NOT NULL`) != 0 || env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("link or marker left")
	}
	// Не разнесенный обмен: нарушение; обмен снова меняется, удаляется и разносится.
	before := env.exDump()
	if _, vs, err := env.svc.UnpostExchange(env.ctx, x.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.exchange_not_posted"}}) {
		t.Errorf("unpost again: %v, %v", vs, err)
	}
	if env.exDump() != before {
		t.Error("database changed by a rejected unposting")
	}
	upd := env.exIn()
	upd.Note = "again"
	if _, vs, err := env.svc.UpdateExchange(env.ctx, x.ID, upd); err != nil || len(vs) > 0 {
		t.Errorf("update after unpost: %v, %v", vs, err)
	}
	again := env.postEx(x.ID)
	if again.BatchID == 0 || env.moved(b0, cCash) != 10000 || env.batchOf(again.BatchID).Notes != "№"+itoa(int64(again.ID))+" again" {
		t.Error("repeated posting failed")
	}
	env.unpostEx(x.ID)
	if vs, err := env.svc.DeleteExchange(env.ctx, x.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete after unpost: %v, %v", vs, err)
	}
}

// Обмены разной направленности: счет с большим кодом валюты в роли "отдаю", и валюта с минимальной единицей, отличной от 100.
func TestPostExchangeReverseDirection(t *testing.T) {
	env := exchangeEnv(t)
	b0 := env.snapshot()
	in := env.exIn()
	in.FromAccountID, in.FromAmount, in.ToAccountID, in.ToAmount = env.accountID(cCash), 10000, env.accountID(cChecking), 11000
	b := env.batchOf(env.postEx(env.newEx(in).ID).BatchID)
	want := []string{cCash + ": -10000", cTradingOf("CHF") + ": 10000", cChecking + ": 11000", cTradingOf("USD") + ": -11000"}
	if got := lineCodes(b); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	if env.moved(b0, cCash) != -10000 || env.moved(b0, cChecking) != 11000 {
		t.Error("balances moved wrongly")
	}
}

// Автоматическая операция: через обычный API не меняется, не теряет проведения и не удаляется; создать операцию
// такого типа обычным сохранением нельзя.
func TestAutoBatchNormalAPIIsReadonly(t *testing.T) {
	env := exchangeEnv(t)
	x := env.postEx(env.newEx(env.exIn()).ID)
	before := env.exDump()
	pair := [][2]string{{"id", "error.batch_auto_readonly"}}
	_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: x.BatchID, Notes: "hack"})
	if err != nil || !reflect.DeepEqual(violationPairs(vs), pair) || vs[0].Params["id"] != itoa(int64(x.BatchID)) {
		t.Errorf("save: %v, %v", vs, err)
	}
	_, vs, err = env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: x.BatchID, OperationID: ledger.General,
		Lines: []ledger.BatchLineInput{{AccountID: env.accountID(cCash), Amount: 1}}})
	if err != nil || !reflect.DeepEqual(violationPairs(vs), pair) {
		t.Errorf("save lines: %v, %v", vs, err)
	}
	if _, vs, err = env.svc.UnpostBatch(env.ctx, x.BatchID); err != nil || !reflect.DeepEqual(violationPairs(vs), pair) {
		t.Errorf("unpost: %v, %v", vs, err)
	}
	if vs, err = env.svc.DeleteBatch(env.ctx, x.BatchID); err != nil || !reflect.DeepEqual(violationPairs(vs), pair) {
		t.Errorf("delete: %v, %v", vs, err)
	}
	// Повторное проведение уже проведенной операции - обычное нарушение.
	if _, vs, err = env.svc.PostBatch(env.ctx, x.BatchID); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyBatchAlreadyPosted {
		t.Errorf("post: %v, %v", vs, err)
	}
	if env.exDump() != before {
		t.Error("database changed by rejected calls")
	}
	// Операцию автоматического типа обычным сохранением не создать, а тип обычной операции не сделать автоматическим.
	for _, id := range []ledger.BatchID{0, env.newBatch(env.line(cCash, 1))} {
		_, vs, err = env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: id, OperationID: ledger.CurrencyExchange,
			Lines: []ledger.BatchLineInput{{AccountID: env.accountID(cCash), Amount: 1}}})
		if err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"operation_id", "error.batch_operation_auto"}}) ||
			vs[0].Params["id"] != "currency_exchange" {
			t.Errorf("save with an automatic type (id %d): %v, %v", id, vs, err)
		}
	}
}

func TestAutoBatchDatabaseTriggers(t *testing.T) {
	env := exchangeEnv(t)
	x := env.postEx(env.newEx(env.exIn()).ID)
	id, line := itoa(int64(x.BatchID)), itoa(env.queryInt(`SELECT min(id) FROM ledger_trans WHERE ledger_batch_id = ?`, int64(x.BatchID)))
	plain := env.newBatch(env.line(cCash, 1))
	for name, sql := range map[string]string{
		"unpost":            `UPDATE ledger_batch SET posted = 0 WHERE id = ` + id,
		"notes":             `UPDATE ledger_batch SET notes = 'x' WHERE id = ` + id,
		"date":              `UPDATE ledger_batch SET date_time = 20260101000000 WHERE id = ` + id,
		"operation":         `UPDATE ledger_batch SET ledger_operation_id = 'general' WHERE id = ` + id,
		"delete":            `DELETE FROM ledger_batch WHERE id = ` + id,
		"insert header":     `INSERT INTO ledger_batch (ledger_operation_id) VALUES ('currency_exchange')`,
		"plain to auto":     `UPDATE ledger_batch SET ledger_operation_id = 'currency_exchange' WHERE id = ` + itoa(int64(plain)),
		"insert line":       `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (` + id + `, 1)`,
		"update line":       `UPDATE ledger_trans SET amount = 5 WHERE id = ` + line,
		"move line to auto": `UPDATE ledger_trans SET ledger_batch_id = ` + id + ` WHERE ledger_batch_id = ` + itoa(int64(plain)),
		"delete line":       `DELETE FROM ledger_trans WHERE id = ` + line,
		"delete lines":      `DELETE FROM ledger_trans WHERE ledger_batch_id = ` + id,
	} {
		if err := env.exec(sql); err == nil || !strings.Contains(err.Error(), "automatic operation") && !strings.Contains(err.Error(), "posted batch") {
			t.Errorf("%s: err = %v, want the automatic operation trigger", name, err)
		}
	}
	// Черновая автоматическая операция (создать ее можно только под обходом) защищена так же, а не только
	// триггерами проведенных операций.
	var draft int64
	cashID := env.accountID(cCash)
	env.inTx(func(tx *sql.Tx) {
		if err := withAutoBypass(env.ctx, tx, func() error {
			var werr error
			in := ledger.BatchInput{DateTime: postDT, OperationID: ledger.CurrencyExchange,
				Lines: []ledger.BatchLineInput{{AccountID: cashID, Amount: 1}}}
			var bid ledger.BatchID
			bid, werr = writeBatch(env.ctx, tx, in, in.StoredLines())
			draft = int64(bid)
			return werr
		}); err != nil {
			t.Fatal(err)
		}
	})
	d := itoa(draft)
	for name, sql := range map[string]string{
		"draft notes":       `UPDATE ledger_batch SET notes = 'x' WHERE id = ` + d,
		"draft date":        `UPDATE ledger_batch SET date_time = 20260101000000 WHERE id = ` + d,
		"draft operation":   `UPDATE ledger_batch SET ledger_operation_id = 'general' WHERE id = ` + d,
		"draft delete":      `DELETE FROM ledger_batch WHERE id = ` + d,
		"draft insert line": `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (` + d + `, 1)`,
		"draft update line": `UPDATE ledger_trans SET amount = 5 WHERE ledger_batch_id = ` + d,
		"draft delete line": `DELETE FROM ledger_trans WHERE ledger_batch_id = ` + d,
	} {
		if err := env.exec(sql); err == nil || !strings.Contains(err.Error(), "automatic operation") {
			t.Errorf("%s: err = %v, want the automatic operation trigger", name, err)
		}
	}
	// Без признака автоматической операции правила не меняются: обычную операцию можно править, проводить и удалять.
	if err := env.exec(`UPDATE ledger_batch SET notes = 'x' WHERE id = ?`, int64(plain)); err != nil {
		t.Errorf("update plain batch: %v", err)
	}
	if got := env.queryInt(`SELECT posted FROM ledger_batch WHERE id = ` + id); got != 1 {
		t.Error("the automatic batch lost its posting")
	}
	// Проведение (0 -> 1) автоматической операции допустимо без обхода: на нем строится штатный путь PostBatch.
	if err := env.exec(`UPDATE ledger_batch SET posted = 1 WHERE id = ?`, int64(plain)); err != nil {
		t.Errorf("post plain batch: %v", err)
	}
}

// Обход защиты действует только внутри withAutoBypass: до и после него (в той же транзакции) снятие проведения
// автоматической операции отклоняется.
func TestBypassIsScopedToTransaction(t *testing.T) {
	env := exchangeEnv(t)
	x := env.postEx(env.newEx(env.exIn()).ID)
	posted := func() int64 { return env.queryInt(`SELECT posted FROM ledger_batch WHERE id = ?`, int64(x.BatchID)) }
	unpost := func(tx *sql.Tx) error {
		_, err := tx.ExecContext(env.ctx, `UPDATE ledger_batch SET posted = 0 WHERE id = ?`, int64(x.BatchID))
		return err
	}
	repost := func(tx *sql.Tx) error {
		_, err := tx.ExecContext(env.ctx, `UPDATE ledger_batch SET posted = 1 WHERE id = ?`, int64(x.BatchID))
		return err
	}
	tx, err := env.svc.DB().BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = unpost(tx); err == nil {
		t.Fatal("unposting outside of the bypass must fail")
	}
	// Внутри обхода снятие проведения проходит, после fn - снова нет (признак снят в той же транзакции).
	if err = withAutoBypass(env.ctx, tx, func() error { return unpost(tx) }); err != nil {
		t.Fatalf("unposting inside the bypass: %v", err)
	}
	if err = repost(tx); err != nil {
		t.Fatalf("posting is always allowed: %v", err)
	}
	if err = unpost(tx); err == nil {
		t.Error("unposting after the bypass must fail")
	}
	// Ошибка fn тоже снимает признак.
	boom := errors.New("boom")
	if err = withAutoBypass(env.ctx, tx, func() error { return boom }); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
	var n int64
	if err = tx.QueryRowContext(env.ctx, `SELECT count(*) FROM ledger_auto_bypass`).Scan(&n); err != nil || n != 0 {
		t.Errorf("marker rows = %d, err = %v", n, err)
	}
	// Правка внутри обхода откатывается вместе с транзакцией, признак не переживает откат.
	if err = withAutoBypass(env.ctx, tx, func() error {
		if uerr := unpost(tx); uerr != nil {
			return uerr
		}
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := posted(); got != 1 {
		t.Errorf("posted = %d, want 1 after the rollback", got)
	}
	if env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("the marker survived the rollback")
	}
	if err = env.exec(`UPDATE ledger_batch SET posted = 0 WHERE id = ?`, int64(x.BatchID)); err == nil {
		t.Error("triggers must protect the batch again after the transaction")
	}
}

// Признак обхода не переживает фиксацию: отложенный внешний ключ отклоняет COMMIT, пока строка есть.
func TestBypassMarkerCannotBeCommitted(t *testing.T) {
	env := exchangeEnv(t)
	tx, err := env.svc.DB().BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(env.ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(env.ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err == nil {
		t.Error("a second marker must be rejected")
	}
	if err = tx.Commit(); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Fatalf("commit with a marker: err = %v, want a foreign key failure", err)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`); got != 0 {
		t.Errorf("marker rows = %d after the failed commit", got)
	}
	// Подключение не осталось в незавершенной транзакции, признак снимается и отдельной строкой, и удалением.
	if err = env.exec(`INSERT INTO ledger_auto_bypass (id) VALUES (2)`); err == nil {
		t.Error("only id = 1 is allowed")
	}
	env.inTx(func(tx *sql.Tx) {
		if _, err = tx.ExecContext(env.ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(env.ctx, `DELETE FROM ledger_auto_bypass`); err != nil {
			t.Fatal(err)
		}
	})
}

func TestExchangeRowProtectionTriggers(t *testing.T) {
	env := exchangeEnv(t)
	x := env.postEx(env.newEx(env.exIn()).ID)
	id := itoa(int64(x.ID))
	for name, sql := range map[string]string{
		"note":          `UPDATE exchange_table SET note = 'x' WHERE id = ` + id,
		"amount":        `UPDATE exchange_table SET from_amount = 5 WHERE id = ` + id,
		"date":          `UPDATE exchange_table SET date_time = 20260101000000 WHERE id = ` + id,
		"counterparty":  `UPDATE exchange_table SET counterparty_id = (SELECT min(id) FROM counterparty) WHERE id = ` + id,
		"account":       `UPDATE exchange_table SET to_account_id = ` + itoa(int64(env.accountID(cReceivables))) + ` WHERE id = ` + id,
		"unlink":        `UPDATE exchange_table SET ledger_batch_id = NULL WHERE id = ` + id,
		"relink":        `UPDATE exchange_table SET ledger_batch_id = 1 WHERE id = ` + id,
		"delete":        `DELETE FROM exchange_table WHERE id = ` + id,
		"insert posted": `INSERT INTO exchange_table (ledger_batch_id, from_account_id, from_amount, to_account_id, to_amount) VALUES (1, 1, 1, 2, 1)`,
	} {
		if err := env.exec(sql); err == nil {
			t.Errorf("%s: expected a trigger error", name)
		}
	}
	// Простановка и снятие ledger_batch_id возможны только под признаком обхода и ни с чем другим одновременно.
	un := env.unpostEx(x.ID)
	tx, err := env.svc.DB().BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(env.ctx, `UPDATE exchange_table SET ledger_batch_id = 1 WHERE id = ?`, int64(un.ID)); err == nil {
		t.Error("linking without the bypass must fail")
	}
	err = withAutoBypass(env.ctx, tx, func() error {
		if _, e := tx.ExecContext(env.ctx, `UPDATE exchange_table SET ledger_batch_id = 1, note = 'x' WHERE id = ?`, int64(un.ID)); e == nil {
			t.Error("linking together with another change must fail")
		}
		if _, e := tx.ExecContext(env.ctx, `UPDATE exchange_table SET ledger_batch_id = 1 WHERE id = ?`, int64(un.ID)); e != nil {
			t.Errorf("linking under the bypass: %v", e)
		}
		if _, e := tx.ExecContext(env.ctx, `UPDATE exchange_table SET ledger_batch_id = 2 WHERE id = ?`, int64(un.ID)); e == nil {
			t.Error("relinking to another batch must fail")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Счет с обменом: валюту, вид и признак виртуальности менять нельзя, удалить счет и контрагента нельзя.
func TestExchangeLocksAccountsAndCounterparties(t *testing.T) {
	env := exchangeEnv(t)
	a := env.createOK(ledger.AccountInput{Code: "XA", Name: "XA", Currency: "USD", Kind: ledger.KindAssets})
	b := env.createOK(ledger.AccountInput{Code: "XB", Name: "XB", Currency: "EUR", Kind: ledger.KindAssets})
	cp := env.newCounterparty("XCP")
	x := env.newEx(ledger.ExchangeInput{DateTime: postDT, FromAccountID: a.ID, FromAmount: 1, ToAccountID: b.ID, ToAmount: 2, CounterpartyID: cp})
	flags := map[ledger.AccountID]bool{}
	for _, acc := range env.accounts() {
		flags[acc.ID] = acc.HasOperations
	}
	if !flags[a.ID] || !flags[b.ID] {
		t.Error("accounts of an exchange must report operations")
	}
	if list, err := env.svc.ListCounterparties(env.ctx); err != nil || !func() bool {
		for _, c := range list {
			if c.ID == cp {
				return c.HasOperations
			}
		}
		return false
	}() {
		t.Errorf("the counterparty of an exchange must report operations: %v", err)
	}
	// Go: валюта, вид, удаление.
	in := ledger.AccountInput{Code: "XA", Name: "XA", Currency: "GBP", Kind: ledger.KindAssets}
	if _, vs, err := env.svc.UpdateAccount(env.ctx, a.ID, in); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"currency_id", ledger.KeyAccountCurrencyLocked}}) {
		t.Errorf("change currency: %v, %v", vs, err)
	}
	in.Currency, in.Kind = "USD", ledger.KindTrading
	if _, vs, err := env.svc.UpdateAccount(env.ctx, a.ID, in); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"kind_id", ledger.KeyAccountKindMismatch}}) {
		t.Errorf("change kind: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteAccount(env.ctx, a.ID, 0); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"target_account_id", ledger.KeyAccountDeleteTargetRequired}}) {
		t.Errorf("delete account: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteCounterparty(env.ctx, cp); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.counterparty_has_exchange"}}) {
		t.Errorf("delete counterparty: %v, %v", vs, err)
	}
	// БД: те же защиты без кода приложения.
	for name, sql := range map[string]string{
		"currency":       `UPDATE ledger_accounts SET currency_id = 'GBP' WHERE id = ` + itoa(int64(a.ID)),
		"kind":           `UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ` + itoa(int64(a.ID)),
		"virtual":        `UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ` + itoa(int64(b.ID)),
		"delete account": `DELETE FROM ledger_accounts WHERE id = ` + itoa(int64(b.ID)),
		"delete cp":      `DELETE FROM counterparty WHERE id = ` + itoa(int64(cp)),
	} {
		if err := env.exec(sql); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	// Безвредные правки счета (название, та же валюта) проходят.
	in = ledger.AccountInput{Code: "XA", Name: "XA renamed", Currency: "USD", Kind: ledger.KindAssets}
	if _, vs, err := env.svc.UpdateAccount(env.ctx, a.ID, in); err != nil || len(vs) > 0 {
		t.Errorf("rename: %v, %v", vs, err)
	}
	// После удаления обмена ограничения снимаются.
	if vs, err := env.svc.DeleteExchange(env.ctx, x.ID); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	in.Currency = "GBP"
	if _, vs, err := env.svc.UpdateAccount(env.ctx, a.ID, in); err != nil || len(vs) > 0 {
		t.Errorf("change currency after delete: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteCounterparty(env.ctx, cp); err != nil || len(vs) > 0 {
		t.Errorf("delete counterparty after delete: %v, %v", vs, err)
	}
}

func TestListOperationsIsAuto(t *testing.T) {
	env := exchangeEnv(t)
	ops, err := env.svc.ListOperations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []ledger.Operation{{ID: ledger.General, Label: "General operation"},
		{ID: ledger.CurrencyExchange, Label: "Currency exchange", IsAuto: true},
		{ID: ledger.InventIncome, Label: "Inventory receipt", IsAuto: true},
		{ID: ledger.InventTransfer, Label: "Inventory transfer", IsAuto: true},
		{ID: ledger.InventCorrection, Label: "Inventory correction", IsAuto: true},
		{ID: ledger.InventWriteoff, Label: "Inventory writeoff", IsAuto: true},
		{ID: ledger.Purch, Label: "Purchase", IsAuto: true},
		{ID: ledger.Sales, Label: "Sale", IsAuto: true},
		{ID: ledger.ContractWorkPayout, Label: "Employment contract payout", IsAuto: true},
		{ID: ledger.ContractDepositTopup, Label: "Deposit top-up", IsAuto: true},
		{ID: ledger.ContractDepositWithdraw, Label: "Deposit withdrawal", IsAuto: true},
		{ID: ledger.ContractDepositInterest, Label: "Deposit interest accrual", IsAuto: true},
		{ID: ledger.ContractOtherPayment, Label: "Other contract payment", IsAuto: true},
		{ID: ledger.ContractLoanDrawdown, Label: "Loan drawdown", IsAuto: true},
		{ID: ledger.ContractLoanPayment, Label: "Loan payment", IsAuto: true},
		{ID: ledger.AccountMovement, Label: "Account movement", IsAuto: true},
		{ID: ledger.PeriodClosing, Label: "Period close", IsAuto: true},
		{ID: ledger.ContractVendorDelivery, Label: "Vendor delivery", IsAuto: true},
		{ID: ledger.ContractVendorPayment, Label: "Vendor payment", IsAuto: true},
		{ID: ledger.ContractVendorRefund, Label: "Vendor refund", IsAuto: true}}
	if !reflect.DeepEqual(ops, want) {
		t.Errorf("operations = %+v, want %+v", ops, want)
	}
	x := env.postEx(env.newEx(env.exIn()).ID)
	if b := env.batchOf(x.BatchID); !b.Operation.IsAuto || b.Operation.ID != ledger.CurrencyExchange {
		t.Errorf("batch operation = %+v", b.Operation)
	}
	if b := env.batchOf(env.newBatch(env.line(cCash, 1))); b.Operation.IsAuto {
		t.Errorf("general batch is automatic: %+v", b.Operation)
	}
}

// Каждый тип операции приложения имеет обработчик проведения, а правила типа выбирает дескриптор.
func TestEveryOperationHasPostingHandler(t *testing.T) {
	for _, o := range ledger.Operations() {
		if _, ok := postingHandlers[o]; !ok {
			t.Errorf("operation %s has no posting handler", o)
		}
	}
}
