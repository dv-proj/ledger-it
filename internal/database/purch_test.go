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

// docDT - момент тестовых закупок и продаж.
const docDT = 20260301101500

// docEnv - БД тестов закупок и продаж (валюта БД USD): склад MAIN со счетом STOCK (USD), счета шапки BANK (USD) и
// BANKE (EUR, у EUR есть торговый счет), группа DOCG со счетами расходов EXP, дохода INC и себестоимости COGS (USD),
// товар и услуга в ней, контрагент SUP.
type docEnv struct {
	*testEnv
	cp                                   ledger.CounterpartyID
	loc                                  ledger.LocationID
	stock, bank, bankEUR, exp, inc, cogs ledger.AccountID
	group                                ledger.ItemGroupID
	item, service                        ledger.ItemID
}

func newDocEnv(t *testing.T) *docEnv {
	t.Helper()
	env := &docEnv{testEnv: itemEnv(t)}
	env.stock = env.account("STOCK", "USD", ledger.KindAssets, 0)
	env.bank = env.account("BANK", "USD", ledger.KindAssets, 0)
	env.bankEUR = env.account("BANKE", "EUR", ledger.KindAssets, 0)
	env.exp = env.account("EXP", "USD", ledger.KindExpenses, 0)
	env.inc = env.account("INC", "USD", ledger.KindIncome, 0)
	env.cogs = env.account("COGS", "USD", ledger.KindExpenses, 0)
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"EUR"}); err != nil {
			t.Fatal(err)
		}
	})
	env.loc = env.mainLocation()
	env.setLocationAccount(env.loc, env.stock)
	g, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "DOCG", Name: "DOCG", ExpenseAccount: env.exp,
		IncomeAccount: env.inc, CostAccount: env.cogs})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create group: %v, %v", vs, err)
	}
	env.group = g.ID
	env.item = env.goods(g.ID, "Goods").ID
	env.service = env.createItem(ledger.ItemInput{Group: g.ID, Name: "Service", Type: ledger.ItemTypeService,
		Unit: env.unitByCode("pcs")}).ID
	env.cp = env.newCounterparty("SUP")
	return env
}

// account создает счет с полным кодом code (родитель parent, 0 - верхний уровень).
func (e *docEnv) account(code, cur string, kind ledger.KindID, parent ledger.AccountID) ledger.AccountID {
	e.t.Helper()
	in := ledger.AccountInput{Parent: parent, Code: ledger.AccountCode(code), Name: code, Currency: ledger.CurrencyID(cur)}
	if parent == 0 {
		in.Kind = kind
	}
	return e.createOK(in).ID
}

// setLocationAccount задает счет склада (0 - снять).
func (e *docEnv) setLocationAccount(id ledger.LocationID, acc ledger.AccountID) {
	e.t.Helper()
	code := e.queryStr(`SELECT code FROM location WHERE id = ?`, int64(id))
	name := e.queryStr(`SELECT name FROM location WHERE id = ?`, int64(id))
	if _, vs, err := e.svc.UpdateLocation(e.ctx, id, ledger.LocationInput{Code: code, Name: name, Account: acc}); err != nil || len(vs) > 0 {
		e.t.Fatalf("set location account: %v, %v", vs, err)
	}
}

// newLocation создает склад со счетом acc.
func (e *docEnv) newLocation(code string, acc ledger.AccountID) ledger.LocationID {
	e.t.Helper()
	l, vs, err := e.svc.CreateLocation(e.ctx, ledger.LocationInput{Code: code, Name: code, Account: acc})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create location %s: %v, %v", code, vs, err)
	}
	return l.ID
}

// currencyTotal создает виртуальный счет итога code (вид kind) с субсчетами в валютах curs (коды - коды валют).
func (e *docEnv) currencyTotal(code string, kind ledger.KindID, curs ...string) (total ledger.AccountID, subs map[string]ledger.AccountID) {
	e.t.Helper()
	total = e.account(code, "USD", kind, 0)
	subs = map[string]ledger.AccountID{}
	for _, c := range curs {
		subs[c] = e.account(c, c, kind, total)
	}
	if err := e.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(total)); err != nil {
		e.t.Fatal(err)
	}
	return total, subs
}

// setGroup задает счета группы DOCG.
func (e *docEnv) setGroup(in ledger.ItemGroupInput) {
	e.t.Helper()
	in.Code, in.Name = "DOCG", "DOCG"
	if _, vs, err := e.svc.UpdateItemGroup(e.ctx, e.group, in); err != nil || len(vs) > 0 {
		e.t.Fatalf("update group: %v, %v", vs, err)
	}
}

// in возвращает закупку: поставщик SUP, склад MAIN, счет шапки BANK (USD), переданные строки.
func (e *docEnv) in(lines ...ledger.PurchLineInput) ledger.PurchInput {
	return ledger.PurchInput{DateTime: docDT, Note: "purchase", CounterpartyID: e.cp, LocationID: e.loc, AccountID: e.bank, Lines: lines}
}

// goodsLine возвращает строку закупки товара; svcLine - услуги.
func (e *docEnv) goodsLine(qty ledger.Quantity, amount ledger.Amount) ledger.PurchLineInput {
	return ledger.PurchLineInput{ItemID: e.item, Qty: qty, Amount: amount}
}

func (e *docEnv) svcLine(qty ledger.Quantity, amount ledger.Amount) ledger.PurchLineInput {
	return ledger.PurchLineInput{ItemID: e.service, Qty: qty, Amount: amount}
}

func (e *docEnv) newP(in ledger.PurchInput) ledger.PurchTable {
	e.t.Helper()
	p, vs, err := e.svc.CreatePurchTable(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create purchase: violations = %+v, err = %v", vs, err)
	}
	return p
}

func (e *docEnv) postP(id ledger.PurchID) ledger.PurchTable {
	e.t.Helper()
	p, vs, err := e.svc.PostPurchTable(e.ctx, id)
	if err != nil || len(vs) > 0 || !p.Posted || p.BatchID == 0 {
		e.t.Fatalf("post purchase %d: %+v, violations = %+v, err = %v", id, p, vs, err)
	}
	return p
}

func (e *docEnv) unpostP(id ledger.PurchID) ledger.PurchTable {
	e.t.Helper()
	p, vs, err := e.svc.UnpostPurchTable(e.ctx, id)
	if err != nil || len(vs) > 0 || p.Posted || p.BatchID != 0 {
		e.t.Fatalf("unpost purchase %d: %+v, violations = %+v, err = %v", id, p, vs, err)
	}
	return p
}

// postPViolations разносит закупку, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *docEnv) postPViolations(id ledger.PurchID) []ledger.Violation {
	e.t.Helper()
	before := e.docDump()
	_, vs, err := e.svc.PostPurchTable(e.ctx, id)
	if err != nil {
		e.t.Fatalf("post purchase %d: %v", id, err)
	}
	if e.docDump() != before {
		e.t.Errorf("post purchase %d: the database changed", id)
	}
	return vs
}

// stockOf возвращает остаток номенклатуры на складе как "qty/amount" или "none".
func (e *docEnv) stockOf(item ledger.ItemID, loc ledger.LocationID) string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull((SELECT qty || '/' || amount FROM item_stocks WHERE item_id = ? AND location_id = ?), 'none')`,
		int64(item), int64(loc))
}

// docDump возвращает содержимое таблиц, которые меняют сохранение и разноска документов.
func (e *docEnv) docDump() string {
	e.t.Helper()
	return e.dump() + "#" + e.queryStr(`SELECT ifnull((SELECT group_concat(x, ';') FROM (SELECT d.id || '|' || ifnull(d.ledger_batch_id, 'N') ||
	  '|' || d.amount_sum || '|' || d.location_amount || '|' || ifnull(d.account_id, '') || '|' || d.note AS x FROM purch_table d ORDER BY d.id)), '') || '#' ||
	  ifnull((SELECT group_concat(x, ';') FROM (SELECT id || '|' || item_id || '|' || qty || '|' || amount || '|' || expensed AS x
	    FROM purch_line ORDER BY id)), '') || '#' ||
	  ifnull((SELECT group_concat(x, ';') FROM (SELECT d.id || '|' || ifnull(d.ledger_batch_id, 'N') || '|' || d.amount_sum || '|' ||
	    d.location_amount || '|' || ifnull(d.account_id, '') AS x FROM sales_table d ORDER BY d.id)), '') || '#' ||
	  ifnull((SELECT group_concat(x, ';') FROM (SELECT id || '|' || item_id || '|' || qty || '|' || amount || '|' || cost AS x
	    FROM sales_line ORDER BY id)), '') || '#' ||
	  ifnull((SELECT group_concat(x, ';') FROM (SELECT item_id || '|' || location_id || '|' || qty || '|' || amount AS x
	    FROM item_stocks ORDER BY item_id, location_id)), '')`)
}

// Признак строки «сразу в расход»: хранится как передан, у услуги всегда сброшен; БД не допускает 1 у услуги.
func TestPurchLineExpensedFlag(t *testing.T) {
	env := newDocEnv(t)
	svc := env.svcLine(1, 10)
	svc.Expensed = true
	goods := env.goodsLine(1, 10)
	goods.Expensed = true
	p := env.newP(env.in(goods, svc, env.goodsLine(1, 10)))
	if !p.Lines[0].Expensed || p.Lines[1].Expensed || p.Lines[2].Expensed {
		t.Errorf("saved flags = %v, %v, %v, want true, false, false", p.Lines[0].Expensed, p.Lines[1].Expensed, p.Lines[2].Expensed)
	}
	if got := env.queryStr(`SELECT group_concat(expensed) FROM (SELECT expensed FROM purch_line ORDER BY id)`); got != "1,0,0" {
		t.Errorf("stored flags = %q", got)
	}
	ins := `INSERT INTO purch_line (purch_table_id, item_id, qty, amount, expensed) VALUES (?, ?, 1, 1, ?)`
	for name, tc := range map[string]struct {
		item     ledger.ItemID
		expensed int
		part     string
	}{
		"not boolean":     {env.item, 2, "CHECK"},
		"service expense": {env.service, 1, "service"},
	} {
		if err := env.exec(ins, int64(p.ID), int64(tc.item), tc.expensed); err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.part)
		}
	}
	if err := env.exec(`UPDATE purch_line SET item_id = ? WHERE id = ?`, int64(env.service), p.Lines[0].ID); err == nil ||
		!strings.Contains(err.Error(), "service") {
		t.Errorf("expensed line to a service: %v", err)
	}
	if err := env.exec(`UPDATE item SET item_type_id = 'service' WHERE id = ?`, int64(env.item)); err == nil ||
		!strings.Contains(err.Error(), "service") {
		t.Errorf("item with expensed lines to a service: %v", err)
	}
}

// wantErr проверяет, что запрос завершился ошибкой с текстом part.
func (e *docEnv) wantErr(name, part, q string, args ...any) {
	e.t.Helper()
	if err := e.exec(q, args...); err == nil || !strings.Contains(err.Error(), part) {
		e.t.Errorf("%s: err = %v, want %q", name, err, part)
	}
}

// Схема закупок и продаж: STRICT, индексы внешних ключей, ограничения столбцов; счетов строк нет.
func TestPurchSalesSchema(t *testing.T) {
	env := newDocEnv(t)
	for _, table := range []string{"purch_table", "purch_line", "sales_table", "sales_line"} {
		if env.queryInt(`SELECT strict FROM pragma_table_list WHERE name = ?`, table) != 1 {
			t.Errorf("%s must be a STRICT table", table)
		}
	}
	for table, cols := range map[string][]string{
		"purch_table": {"counterparty_id", "location_id", "account_id", "currency_id", "ledger_batch_id", "date_time"},
		"sales_table": {"counterparty_id", "location_id", "account_id", "currency_id", "ledger_batch_id", "date_time"},
		"purch_line":  {"purch_table_id", "item_id"},
		"sales_line":  {"sales_table_id", "item_id"},
		"item_group":  {"expense_account_id", "income_account_id", "cost_account_id"},
	} {
		for _, c := range cols {
			if env.queryInt(`SELECT count(*) FROM pragma_index_list(?) l JOIN pragma_index_info(l.name) i
			  WHERE i.name = ? AND i.seqno = 0`, table, c) == 0 {
				t.Errorf("%s.%s has no index", table, c)
			}
		}
	}
	if n := env.queryInt(`SELECT count(*) FROM pragma_table_info('purch_line') WHERE name IN ('ledger_account_id', 'currency_id')`) +
		env.queryInt(`SELECT count(*) FROM pragma_table_info('sales_line') WHERE name IN ('ledger_account_id', 'currency_id',
		  'stock_account_id', 'stock_currency_id')`); n != 0 {
		t.Errorf("line account columns left: %d", n)
	}
	for _, table := range []string{"purch_table", "sales_table"} {
		if env.queryInt(`SELECT count(*) FROM pragma_index_list(?) WHERE "unique" = 1 AND partial = 1`, table) != 1 {
			t.Errorf("%s: partial unique index of ledger_batch_id is missing", table)
		}
	}
	usd, item := int64(env.bank), int64(env.item)
	for _, kind := range []string{"purch", "sales"} {
		doc, line, fk := kind+"_table", kind+"_line", kind+"_table_id"
		if err := env.exec(`INSERT INTO `+doc+` (location_id) VALUES (?)`, int64(env.loc)); err != nil {
			t.Fatal(err)
		}
		d := env.queryInt(`SELECT max(id) FROM ` + doc)
		if got := env.queryStr(`SELECT date_time > 20200101000000 AND note = '' AND amount_sum = 0 AND location_amount = 0
		  AND counterparty_id IS NULL AND account_id IS NULL AND currency_id IS NULL AND ledger_batch_id IS NULL FROM `+doc+` WHERE id = ?`, d); got != "1" {
			t.Errorf("%s defaults = %q", doc, got)
		}
		ins := `INSERT INTO ` + line + ` (` + fk + `, item_id, qty, amount`
		for name, tc := range map[string]struct{ part, q string }{
			"negative amount_sum":      {"CHECK", `UPDATE ` + doc + ` SET amount_sum = -1`},
			"negative location_amount": {"CHECK", `UPDATE ` + doc + ` SET location_amount = -1`},
			"account without cur":      {"CHECK", `UPDATE ` + doc + ` SET account_id = ` + itoa(usd)},
			"currency w/o acc":         {"CHECK", `UPDATE ` + doc + ` SET currency_id = 'USD'`},
			"wrong currency":           {"FOREIGN KEY", `UPDATE ` + doc + ` SET account_id = ` + itoa(usd) + `, currency_id = 'EUR'`},
			"unknown counterpart":      {"FOREIGN KEY", `UPDATE ` + doc + ` SET counterparty_id = 9999`},
			"unknown location":         {"FOREIGN KEY", `UPDATE ` + doc + ` SET location_id = 9999`},
			"negative qty":             {"CHECK", ins + `) VALUES (` + itoa(d) + `, ` + itoa(item) + `, -1, 0)`},
			"negative amount":          {"CHECK", ins + `) VALUES (` + itoa(d) + `, ` + itoa(item) + `, 1, -1)`},
			"unknown item":             {"FOREIGN KEY", ins + `) VALUES (` + itoa(d) + `, 9999, 1, 0)`},
			"unknown document":         {"FOREIGN KEY", ins + `) VALUES (9999, ` + itoa(item) + `, 1, 0)`},
		} {
			env.wantErr(doc+" "+name, tc.part, tc.q)
		}
		if err := env.exec(ins+`) VALUES (?, ?, 0, 0)`, d, item); err != nil {
			t.Errorf("%s: zero quantity and amount must be allowed: %v", line, err)
		}
	}
	d := env.queryInt(`SELECT max(id) FROM sales_table`)
	env.wantErr("negative cost", "CHECK", `INSERT INTO sales_line (sales_table_id, item_id, qty, cost) VALUES (?, ?, 1, -1)`, d, item)
	// Валюту счета, на который ссылается документ, менять нельзя; удалить его тоже.
	if err := env.exec(`UPDATE purch_table SET account_id = ?, currency_id = 'USD'`, usd); err != nil {
		t.Fatal(err)
	}
	env.wantErr("currency of header account", "FOREIGN KEY", `UPDATE ledger_accounts SET currency_id = 'EUR' WHERE id = ?`, usd)
	env.wantErr("delete referenced account", "FOREIGN KEY", `DELETE FROM ledger_accounts WHERE id = ?`, usd)
	// Строки удаляются вместе с документом.
	if err := env.exec(`DELETE FROM purch_table`); err != nil {
		t.Fatal(err)
	}
	if n := env.queryInt(`SELECT count(*) FROM purch_line`); n != 0 {
		t.Errorf("lines after document delete = %d, want 0", n)
	}
}

// Триггеры: виртуальные и торговые счета шапки закупок и продаж; счета группы - не торговые (виртуальные допустимы);
// счет шапки не становится виртуальным или торговым.
func TestPurchSalesAccountTriggers(t *testing.T) {
	env := newDocEnv(t)
	vt, _ := env.currencyTotal("VT", ledger.KindExpenses, "USD")
	virt := int64(vt)
	trad := env.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = 'USD'`)
	for _, kind := range []string{"purch", "sales"} {
		doc := kind + "_table"
		if err := env.exec(`INSERT INTO `+doc+` (location_id) VALUES (?)`, int64(env.loc)); err != nil {
			t.Fatal(err)
		}
		d := env.queryInt(`SELECT max(id) FROM ` + doc)
		for name, acc := range map[string]int64{"virtual": virt, "trading": trad} {
			env.wantErr(kind+" "+name+" header insert", "virtual or trading", `INSERT INTO `+doc+` (account_id, currency_id) VALUES (?, 'USD')`, acc)
			env.wantErr(kind+" "+name+" header update", "virtual or trading", `UPDATE `+doc+` SET account_id = ?, currency_id = 'USD' WHERE id = ?`, acc, d)
		}
	}
	for _, col := range []string{"expense_account_id", "income_account_id", "cost_account_id"} {
		env.wantErr(col+" trading", "trading", `UPDATE item_group SET `+col+` = ? WHERE id = ?`, trad, int64(env.group))
		if err := env.exec(`UPDATE item_group SET `+col+` = ? WHERE id = ?`, virt, int64(env.group)); err != nil {
			t.Errorf("%s: a virtual account must be allowed: %v", col, err)
		}
	}
	for name, setup := range map[string]string{
		"purch header": `UPDATE purch_table SET account_id = ?, currency_id = 'USD'`,
		"sales header": `UPDATE sales_table SET account_id = ?, currency_id = 'USD'`,
	} {
		acc := env.account("K"+strings.ReplaceAll(name, " ", ""), "USD", ledger.KindAssets, 0)
		if err := env.exec(setup, int64(acc)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		env.wantErr(name+" virtual", "virtual or trading", `UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(acc))
		env.wantErr(name+" trading", "virtual or trading", `UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ?`, int64(acc))
	}
}

// Разнесенный документ не меняется и не удаляется, его строки тоже; обходит защиту только разноска.
func TestPurchSalesPostedProtection(t *testing.T) {
	env := newDocEnv(t)
	for _, kind := range []string{"purch", "sales"} {
		doc, line, fk := kind+"_table", kind+"_line", kind+"_table_id"
		mk := func() (int64, int64) {
			if err := env.exec(`INSERT INTO ` + doc + ` DEFAULT VALUES`); err != nil {
				t.Fatal(err)
			}
			d := env.queryInt(`SELECT max(id) FROM ` + doc)
			if err := env.exec(`INSERT INTO `+line+` (`+fk+`, item_id, qty) VALUES (?, ?, 1)`, d, int64(env.item)); err != nil {
				t.Fatal(err)
			}
			return d, env.queryInt(`SELECT max(id) FROM ` + line)
		}
		j, l := mk()
		free, _ := mk()
		env.inTx(func(tx *sql.Tx) {
			err := withAutoBypass(env.ctx, tx, func() error {
				if _, err := tx.ExecContext(env.ctx, `INSERT INTO ledger_batch (ledger_operation_id) VALUES (?)`, kind); err != nil {
					return err
				}
				_, err := tx.ExecContext(env.ctx, `UPDATE `+doc+` SET ledger_batch_id = (SELECT max(id) FROM ledger_batch) WHERE id = ?`, j)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		})
		id := itoa(j)
		for name, q := range map[string]string{
			"note":            `UPDATE ` + doc + ` SET note = 'x' WHERE id = ` + id,
			"date":            `UPDATE ` + doc + ` SET date_time = 20260101000000 WHERE id = ` + id,
			"amount sum":      `UPDATE ` + doc + ` SET amount_sum = 5 WHERE id = ` + id,
			"location amount": `UPDATE ` + doc + ` SET location_amount = 5 WHERE id = ` + id,
			"unlink":          `UPDATE ` + doc + ` SET ledger_batch_id = NULL WHERE id = ` + id,
			"relink":          `UPDATE ` + doc + ` SET ledger_batch_id = ledger_batch_id + 1000 WHERE id = ` + id,
			"delete":          `DELETE FROM ` + doc + ` WHERE id = ` + id,
			"insert posted":   `INSERT INTO ` + doc + ` (ledger_batch_id) VALUES (1)`,
			"account":         `UPDATE ` + doc + ` SET account_id = ` + itoa(int64(env.bank)) + `, currency_id = 'USD' WHERE id = ` + id,
			"location":        `UPDATE ` + doc + ` SET location_id = ` + itoa(int64(env.loc)) + ` WHERE id = ` + id,
			"line insert":     `INSERT INTO ` + line + ` (` + fk + `, item_id, qty) VALUES (` + id + `, ` + itoa(int64(env.item)) + `, 1)`,
			"line update":     `UPDATE ` + line + ` SET qty = 2 WHERE id = ` + itoa(l),
			"line delete":     `DELETE FROM ` + line + ` WHERE id = ` + itoa(l),
			"line move":       `UPDATE ` + line + ` SET ` + fk + ` = ` + itoa(free) + ` WHERE id = ` + itoa(l),
			"line to posted":  `UPDATE ` + line + ` SET ` + fk + ` = ` + id + ` WHERE ` + fk + ` = ` + itoa(free),
		} {
			if err := env.exec(q); err == nil {
				t.Errorf("%s %s: expected a trigger error", kind, name)
			}
		}
		if err := env.exec(`UPDATE `+doc+` SET note = 'free' WHERE id = ?`, free); err != nil {
			t.Errorf("update of an unposted document: %v", err)
		}
		env.inTx(func(tx *sql.Tx) {
			err := withAutoBypass(env.ctx, tx, func() error {
				if _, e := tx.ExecContext(env.ctx, `UPDATE `+line+` SET qty = 2 WHERE id = ?`, l); e != nil {
					t.Errorf("line update under the bypass: %v", e)
				}
				if _, e := tx.ExecContext(env.ctx, `UPDATE `+doc+` SET ledger_batch_id = NULL, note = 'x' WHERE id = ?`, j); e == nil {
					t.Error("unlinking together with another change must fail")
				}
				if _, e := tx.ExecContext(env.ctx, `UPDATE `+doc+` SET ledger_batch_id = ledger_batch_id + 1000 WHERE id = ?`, j); e == nil {
					t.Error("relinking must fail")
				}
				if _, e := tx.ExecContext(env.ctx, `UPDATE `+doc+` SET ledger_batch_id = NULL WHERE id = ?`, j); e != nil {
					t.Errorf("unlinking under the bypass: %v", e)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
		if err := env.exec(`DELETE FROM ` + doc + ` WHERE id = ` + id); err != nil {
			t.Errorf("delete after unlinking: %v", err)
		}
	}
}

// Миграция 00022: Down убирает таблицы, столбцы группы и триггеры, восстанавливает триггер 00021 и допускает повторное применение.
func TestMigration22DownAndUp(t *testing.T) {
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
	if _, err = p.UpTo(env.ctx, 22); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 21); err != nil {
		t.Fatal(err)
	}
	left := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE 'purch\_%' ESCAPE '\' OR name LIKE 'sales\_%' ESCAPE '\'
	  OR name LIKE '%expense_account%' OR name LIKE '%cost_account%'`)
	cols := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('item_group') WHERE name IN ('expense_on_purchase', 'expense_account_id', 'income_account_id', 'cost_account_id')`)
	kind := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'invent_account_kind_update' AND sql NOT LIKE '%purch_table%'
	  AND sql LIKE '%writeoff_account_id%'`)
	if left != 0 || cols != 0 || kind != 1 {
		t.Errorf("objects left after Down: %d, columns: %d, old trigger restored: %d", left, cols, kind)
	}
	if _, err = p.UpTo(env.ctx, 22); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// Создание, чтение (счета строк вычисляются), изменение (строки заменяются целиком), список с фильтрами и удаление
// закупки; amount_sum - сумма строк, location_amount при одной валюте равна ей.
func TestPurchCreateUpdateDeleteList(t *testing.T) {
	env := newDocEnv(t)
	now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	in := env.in(env.goodsLine(2, 1000), env.svcLine(3, 500))
	in.LocationAmount = 99999 // при одной валюте не учитывается
	p := env.newP(in)
	if p.ID == 0 || p.DateTime != docDT || p.Note != "purchase" || p.Counterparty.ID != env.cp || p.Counterparty.FullCode != "SUP" ||
		p.Location.ID != env.loc || p.Account.ID != env.bank || p.Account.FullCode != "BANK" || p.Account.Currency.ID != "USD" ||
		p.Account.Currency.Denom != 100 || p.AmountSum != 1500 || p.LocationAmount != 1500 || p.LocationAccount.ID != env.stock ||
		p.LocationAccount.Currency.ID != "USD" || p.Posted || p.BatchID != 0 {
		t.Errorf("purchase = %+v", p)
	}
	if len(p.Lines) != 2 || p.Lines[0].ID >= p.Lines[1].ID || p.Lines[0].Item.ID != env.item || p.Lines[0].Item.Type.ID != ledger.ItemTypeItem ||
		p.Lines[0].Item.Unit.Code != "pcs" || p.Lines[0].Qty != 2 || p.Lines[0].Amount != 1000 || p.Lines[0].Account.ID != env.stock ||
		p.Lines[0].Expensed || p.Lines[0].ExpenseAccount.ID != 0 ||
		p.Lines[1].Item.Type.ID != ledger.ItemTypeService || p.Lines[1].Account.ID != env.exp || p.Lines[1].ExpenseAccount.ID != env.exp ||
		p.Lines[1].Qty != 3 {
		t.Errorf("lines = %+v", p.Lines)
	}
	if got := env.queryStr(`SELECT currency_id || '|' || amount_sum || '|' || location_amount FROM purch_table WHERE id = ?`, int64(p.ID)); got != "USD|1500|1500" {
		t.Errorf("stored header = %q", got)
	}

	// Шапка в EUR, склад в USD: location_amount берется из ввода.
	eurIn := env.in(env.goodsLine(1, 300))
	eurIn.AccountID, eurIn.LocationAmount = env.bankEUR, 330
	eur := env.newP(eurIn)
	if eur.AmountSum != 300 || eur.LocationAmount != 330 || eur.Account.Currency.ID != "EUR" {
		t.Errorf("two-currency purchase = %+v", eur)
	}
	// Без склада location_amount равна сумме строк.
	noLoc := env.in(env.svcLine(1, 70))
	noLoc.LocationID, noLoc.LocationAmount = 0, 5
	if got := env.newP(noLoc); got.AmountSum != 70 || got.LocationAmount != 70 || got.LocationAccount.ID != 0 {
		t.Errorf("purchase without location = %+v", got)
	}

	// Черновик без поставщика, склада, счета и строк; нулевая дата - текущий момент.
	draft := env.newP(ledger.PurchInput{})
	if draft.DateTime == 0 || draft.Account.ID != 0 || draft.Counterparty.ID != 0 || draft.Location.ID != 0 || len(draft.Lines) != 0 {
		t.Errorf("draft = %+v", draft)
	}
	if got := env.queryStr(`SELECT ifnull(currency_id, 'NULL') FROM purch_table WHERE id = ?`, int64(draft.ID)); got != "NULL" {
		t.Errorf("draft currency_id = %q", got)
	}

	// Изменение заменяет строки целиком и пересчитывает суммы.
	upd := env.in(env.goodsLine(7, 700))
	upd.Note = "changed"
	got, vs, err := env.svc.UpdatePurchTable(env.ctx, p.ID, upd)
	if err != nil || len(vs) > 0 || got.ID != p.ID || got.Note != "changed" || len(got.Lines) != 1 || got.Lines[0].Qty != 7 ||
		got.AmountSum != 700 || got.LocationAmount != 700 {
		t.Fatalf("update: %+v, %v, %v", got, vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM purch_line WHERE purch_table_id = ?`, int64(p.ID)); n != 1 {
		t.Errorf("lines left = %d", n)
	}
	if g, err := env.svc.GetPurchTable(env.ctx, p.ID); err != nil || g.ID != p.ID || len(g.Lines) != 1 {
		t.Errorf("get: %+v, %v", g, err)
	}
	if _, err = env.svc.GetPurchTable(env.ctx, 9999); !errors.Is(err, ErrPurchNotFound) {
		t.Errorf("get unknown: %v", err)
	}
	if _, _, err = env.svc.UpdatePurchTable(env.ctx, 9999, upd); !errors.Is(err, ErrPurchNotFound) {
		t.Errorf("update unknown: %v", err)
	}
	if _, err = env.svc.DeletePurchTable(env.ctx, 9999); !errors.Is(err, ErrPurchNotFound) {
		t.Errorf("delete unknown: %v", err)
	}

	// Список: порядок (дата по убыванию, затем id) и фильтры.
	other := env.in(env.goodsLine(1, 100))
	other.DateTime = 20260401000000
	late := env.postP(env.newP(other).ID)
	list := func(f ledger.PurchFilter) []ledger.PurchID {
		l, err := env.svc.ListPurchTables(env.ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]ledger.PurchID, len(l))
		for i, x := range l {
			ids[i] = x.ID
		}
		return ids
	}
	if got := list(ledger.PurchFilter{}); len(got) != 5 || got[0] != late.ID {
		t.Errorf("list = %v", got)
	}
	if got := list(ledger.PurchFilter{DateFrom: 20260401000000}); !reflect.DeepEqual(got, []ledger.PurchID{late.ID}) {
		t.Errorf("date from = %v", got)
	}
	if got := list(ledger.PurchFilter{Posted: ledger.PostedYes}); !reflect.DeepEqual(got, []ledger.PurchID{late.ID}) {
		t.Errorf("posted = %v", got)
	}
	if got := list(ledger.PurchFilter{Location: env.loc, Posted: ledger.PostedNo}); !reflect.DeepEqual(got, []ledger.PurchID{eur.ID, p.ID}) {
		t.Errorf("location = %v", got)
	}
	if got := list(ledger.PurchFilter{Counterparty: env.cp + 100}); len(got) != 0 {
		t.Errorf("unknown counterparty = %v", got)
	}

	// Удаление: черновик удаляется со строками, разнесенную удалить нельзя.
	if vs, err := env.svc.DeletePurchTable(env.ctx, p.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: %v, %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM purch_line WHERE purch_table_id = ?`, int64(p.ID)); n != 0 {
		t.Errorf("lines after delete = %d", n)
	}
	if vs, err := env.svc.DeletePurchTable(env.ctx, late.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.purch_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
}

// Нарушения структуры при сохранении: справочники, счет шапки, количества и суммы; ничего не сохраняется.
func TestPurchSaveViolations(t *testing.T) {
	env := newDocEnv(t)
	virt := ledger.AccountID(env.queryInt(`SELECT id FROM ledger_accounts WHERE is_virtual = 1 LIMIT 1`))
	trad := ledger.AccountID(env.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 LIMIT 1`))
	cases := []struct {
		name string
		mod  func(in *ledger.PurchInput)
		want [][2]string
	}{
		{"date", func(in *ledger.PurchInput) { in.DateTime = 5 }, [][2]string{{"date_time", "error.purch_date_invalid"}}},
		{"counterparty", func(in *ledger.PurchInput) { in.CounterpartyID = 9999 }, [][2]string{{"counterparty_id", "error.purch_counterparty_unknown"}}},
		{"location", func(in *ledger.PurchInput) { in.LocationID = 9999 }, [][2]string{{"location_id", "error.purch_location_unknown"}}},
		{"header unknown", func(in *ledger.PurchInput) { in.AccountID = 9999 }, [][2]string{{"account_id", "error.purch_account_unknown"}}},
		{"header virtual", func(in *ledger.PurchInput) { in.AccountID = virt }, [][2]string{{"account_id", "error.purch_account_invalid"}}},
		{"header trading", func(in *ledger.PurchInput) { in.AccountID = trad }, [][2]string{{"account_id", "error.purch_account_invalid"}}},
		{"unknown item", func(in *ledger.PurchInput) { in.Lines[0].ItemID = 9999 }, [][2]string{{"lines[0].item_id", "error.purch_item_unknown"}}},
		{"negative qty", func(in *ledger.PurchInput) { in.Lines[0].Qty = -1 }, [][2]string{{"lines[0].qty", "error.purch_qty_invalid"}}},
		{"negative amount", func(in *ledger.PurchInput) { in.Lines[0].Amount = -1 }, [][2]string{{"lines[0].amount", "error.purch_amount_invalid"}}},
		{"negative location_amount", func(in *ledger.PurchInput) { in.LocationAmount = -1 },
			[][2]string{{"location_amount", "error.purch_amount_invalid"}}},
	}
	for _, tc := range cases {
		in := env.in(env.goodsLine(1, 100))
		tc.mod(&in)
		before := env.docDump()
		_, vs, err := env.svc.CreatePurchTable(env.ctx, in)
		if err != nil || !reflect.DeepEqual(violationPairs(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, violationPairs(vs), err, tc.want)
		}
		if env.docDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
}

// Разноска закупки товара при одной валюте: проводки, остатки номенклатуры и счетов, связь с закупкой.
func TestPostPurchGoods(t *testing.T) {
	env := newDocEnv(t)
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()
	p := env.postP(env.newP(env.in(env.goodsLine(2, 1000), env.goodsLine(3, 500))).ID)
	if env.batchCount() != batches+1 || p.AmountSum != 1500 || p.LocationAmount != 1500 {
		t.Errorf("batches = %d, purchase = %+v", env.batchCount(), p)
	}
	b := env.batchOf(p.BatchID)
	if b.DateTime != docDT || b.Notes != "№"+itoa(int64(p.ID))+" purchase" || b.Operation.ID != ledger.Purch || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	if want := []string{"BANK: -1500", "STOCK: 1000", "STOCK: 500"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].Counterparty.ID != env.cp || b.Lines[0].Item.ID != 0 || b.Lines[0].Location.ID != 0 || b.Lines[0].Qty != 0 {
		t.Errorf("header line = %+v", b.Lines[0])
	}
	for i, wantQty := range map[int]ledger.Quantity{1: 2, 2: 3} {
		l := b.Lines[i]
		if l.Item.ID != env.item || l.Location.ID != env.loc || l.Qty != wantQty || l.Counterparty.ID != 0 {
			t.Errorf("line %d = %+v", i, l)
		}
	}
	if got := env.stockOf(env.item, env.loc); got != "5/1500" {
		t.Errorf("stock = %s", got)
	}
	for code, want := range map[string]int64{"BANK": -1500, "STOCK": 1500} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("rates = %v, want none", got)
	}
	if env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("the bypass marker leaked")
	}

	// Повторная разноска, изменение и удаление разнесенной закупки - нарушения, БД не меняется.
	before := env.docDump()
	if _, vs, err := env.svc.PostPurchTable(env.ctx, p.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.purch_already_posted"}}) {
		t.Errorf("repeat post: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdatePurchTable(env.ctx, p.ID, env.in()); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.purch_posted"}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeletePurchTable(env.ctx, p.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.purch_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
	if env.docDump() != before {
		t.Error("database changed by rejected operations")
	}
	// Суммы шапки, измененные в обход API при одной валюте, приводятся к сумме строк при разноске.
	stale := env.newP(env.in(env.goodsLine(1, 40)))
	if err := env.exec(`UPDATE purch_table SET amount_sum = 1, location_amount = 3 WHERE id = ?`, int64(stale.ID)); err != nil {
		t.Fatal(err)
	}
	if got := env.postP(stale.ID); got.AmountSum != 40 || got.LocationAmount != 40 {
		t.Errorf("sums after posting = %d / %d, want 40", got.AmountSum, got.LocationAmount)
	}
	// Нулевые количество и сумма разносятся: остаток не меняется.
	zero := env.postP(env.newP(env.in(env.goodsLine(0, 0))).ID)
	if got := lineCodes(env.batchOf(zero.BatchID)); !reflect.DeepEqual(got, []string{"BANK: 0", "STOCK: 0"}) {
		t.Errorf("zero lines = %v", got)
	}
}

// Отмена разноски: возвращает остатки и счета, снимает связь, удаляет операцию; если товар уже списан - нарушение.
func TestUnpostPurch(t *testing.T) {
	env := newDocEnv(t)
	b0 := env.snapshot()
	batches := env.batchCount()
	p := env.postP(env.newP(env.in(env.goodsLine(2, 1000), env.svcLine(1, 200))).ID)
	u := env.unpostP(p.ID)
	if u.Posted || len(u.Lines) != 2 || env.batchCount() != batches {
		t.Errorf("unposted = %+v, batches = %d, want %d", u, env.batchCount(), batches)
	}
	if got := env.stockOf(env.item, env.loc); got != "none" && got != "0/0" {
		t.Errorf("stock after unpost = %s", got)
	}
	for _, code := range []string{"BANK", "STOCK", "EXP"} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s = %d, want 0", code, got)
		}
	}
	// После отмены закупку можно изменить и снова разнести.
	if _, vs, err := env.svc.UpdatePurchTable(env.ctx, p.ID, env.in(env.goodsLine(1, 100))); err != nil || len(vs) > 0 {
		t.Fatalf("update after unpost: %v, %v", vs, err)
	}
	env.postP(p.ID)

	free := env.newP(env.in(env.goodsLine(1, 1)))
	if _, vs, err := env.svc.UnpostPurchTable(env.ctx, free.ID); err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.purch_not_posted"}}) {
		t.Errorf("unpost draft: %v, %v", vs, err)
	}
	if _, _, err := env.svc.PostPurchTable(env.ctx, 9999); !errors.Is(err, ErrPurchNotFound) {
		t.Errorf("post unknown: %v", err)
	}
	if _, _, err := env.svc.UnpostPurchTable(env.ctx, 9999); !errors.Is(err, ErrPurchNotFound) {
		t.Errorf("unpost unknown: %v", err)
	}

	// Товар уже списан - отмена невозможна, ничего не меняется.
	if err := env.exec(`UPDATE item_stocks SET qty = 0, amount = 0`); err != nil {
		t.Fatal(err)
	}
	before := env.docDump()
	_, vs, err := env.svc.UnpostPurchTable(env.ctx, p.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.stock_unpost_insufficient" {
		t.Errorf("unpost of used stock: %v, %v", vs, err)
	}
	if env.docDump() != before {
		t.Error("database changed by a rejected unposting")
	}
}

// Закупка услуги: проводка по счету расходов группы без склада и остатка, склад не нужен; поставщик ставится в
// проводку счета, который ведется по контрагентам.
func TestPostPurchService(t *testing.T) {
	env := newDocEnv(t)
	b0 := env.snapshot()
	in := env.in(env.svcLine(3, 500))
	in.LocationID = 0
	p := env.postP(env.newP(in).ID)
	b := env.batchOf(p.BatchID)
	if want := []string{"BANK: -500", "EXP: 500"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if l := b.Lines[1]; l.Item.ID != env.service || l.Qty != 3 || l.Location.ID != 0 || l.Counterparty.ID != 0 {
		t.Errorf("service line = %+v", l)
	}
	if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(env.service)); n != 0 {
		t.Errorf("service stock rows = %d", n)
	}
	if env.moved(b0, "EXP") != 500 || env.moved(b0, "BANK") != -500 {
		t.Error("balances not updated")
	}
	env.unpostP(p.ID)

	// Счет расходов ведется по контрагентам: поставщик ставится и в проводку услуги.
	req := env.createOK(ledger.AccountInput{Code: "SVCCP", Name: "SVCCP", Currency: "USD", Kind: ledger.KindExpenses,
		CounterpartyRequired: ledger.FlagYes})
	env.setGroup(ledger.ItemGroupInput{ExpenseAccount: req.ID, IncomeAccount: env.inc, CostAccount: env.cogs})
	p2 := env.postP(env.newP(env.in(env.svcLine(1, 70), env.goodsLine(1, 30))).ID)
	b2 := env.batchOf(p2.BatchID)
	if b2.Lines[1].Counterparty.ID != env.cp || b2.Lines[1].Location.ID != 0 || b2.Lines[2].Counterparty.ID != 0 {
		t.Errorf("counterparty placement: %+v / %+v", b2.Lines[1], b2.Lines[2])
	}
}

// Товар «сразу в расход»: поступление на счет склада и списание с него на счет расходов группы; остаток не меняется.
func TestPostPurchExpensed(t *testing.T) {
	env := newDocEnv(t)
	if d, err := env.svc.ResolvePurchDefaults(env.ctx, 0, []ledger.ItemID{env.item}); err != nil || d.Items[0].ExpenseOnPurchase {
		t.Errorf("defaults = %+v, err = %v", d, err)
	}
	env.setGroup(ledger.ItemGroupInput{ExpenseOnPurchase: ledger.ExpenseYes, ExpenseAccount: env.exp})
	if d, err := env.svc.ResolvePurchDefaults(env.ctx, 0, []ledger.ItemID{env.item, env.service}); err != nil || !d.Items[0].ExpenseOnPurchase ||
		d.Items[1].ExpenseOnPurchase {
		t.Errorf("defaults = %+v, err = %v", d, err)
	}
	b0 := env.snapshot()
	exp := env.goodsLine(4, 800)
	exp.Expensed = true
	p := env.newP(env.in(exp, env.goodsLine(1, 100)))
	if !p.Lines[0].Expensed || p.Lines[0].ExpenseAccount.ID != env.exp || p.Lines[0].Account.ID != env.stock || p.Lines[1].Expensed ||
		p.Lines[1].ExpenseAccount.ID != 0 {
		t.Errorf("lines: %+v", p.Lines)
	}
	p = env.postP(p.ID)
	b := env.batchOf(p.BatchID)
	if want := []string{"BANK: -900", "STOCK: 800", "STOCK: 100", "EXP: 800", "STOCK: -800"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if l := b.Lines[4]; l.Item.ID != env.item || l.Qty != -4 || l.Location.ID != env.loc {
		t.Errorf("stock-out line = %+v", l)
	}
	if got := env.stockOf(env.item, env.loc); got != "1/100" {
		t.Errorf("stock = %s", got)
	}
	for code, w := range map[string]int64{"BANK": -900, "STOCK": 100, "EXP": 800} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	env.unpostP(p.ID)
	for _, code := range []string{"BANK", "STOCK", "EXP"} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unpost = %d, want 0", code, got)
		}
	}
}

// Закупка в двух валютах: шапка в EUR, склад в USD. Товар проводится по счету склада долей location_amount, услуга -
// по субсчету EUR виртуального счета расходов суммой строки; небаланс закрывает пара торговых проводок; курс сохраняется,
// только если у пары нет курса не позже даты закупки.
func TestPostPurchTwoCurrencies(t *testing.T) {
	env := newDocEnv(t)
	total, subs := env.currencyTotal("EXPT", ledger.KindExpenses, "USD", "EUR")
	env.setGroup(ledger.ItemGroupInput{ExpenseAccount: total, IncomeAccount: env.inc, CostAccount: env.cogs})
	b0, rates := env.snapshot(), env.rates()
	in := env.in(env.goodsLine(2, 100), env.svcLine(1, 50), env.goodsLine(1, 30))
	in.AccountID, in.LocationAmount = env.bankEUR, 1000
	p := env.newP(in)
	if p.AmountSum != 180 || p.LocationAmount != 1000 || p.Lines[1].Account.ID != subs["EUR"] || p.Lines[1].ExpenseBase.ID != total ||
		p.Lines[0].Account.ID != env.stock {
		t.Fatalf("purchase = %+v", p)
	}
	p = env.postP(p.ID)
	b := env.batchOf(p.BatchID)
	// Доли 1000 по 100/50/30: 555, 277, 166, остаток 2 - в первую строку; услуга в EUR - суммой строки.
	want := []string{"BANKE: -180", "STOCK: 557", "EXPT~EUR: 50", "STOCK: 166", cTradingOf("EUR") + ": 130", cTradingOf("USD") + ": -723"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if got := env.stockOf(env.item, env.loc); got != "3/723" {
		t.Errorf("stock = %s", got)
	}
	for code, w := range map[string]int64{"BANKE": -180, "STOCK": 723, "EXPT~EUR": 50} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 130/723"}) {
		t.Errorf("new rates = %v", got)
	}
	env.unpostP(p.ID)
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("rates after unpost = %v, want the rate kept", got)
	}
	// Курс пары уже есть не позже даты закупки - новый не сохраняется.
	later := in
	later.DateTime = 20260302000000
	env.postP(env.newP(later).ID)
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("rates after a later purchase = %v, want one", got)
	}
	// Склад в EUR (как и шапка): одна валюта, торговых проводок нет, расходы - на субсчет EUR.
	eurStock := env.account("STOCKE", "EUR", ledger.KindAssets, 0)
	eurIn := in
	eurIn.LocationID, eurIn.LocationAmount = env.newLocation("EUWH", eurStock), 0
	pe := env.postP(env.newP(eurIn).ID)
	if got := lineCodes(env.batchOf(pe.BatchID)); !reflect.DeepEqual(got, []string{"BANKE: -180", "STOCKE: 100", "EXPT~EUR: 50", "STOCKE: 30"}) {
		t.Errorf("one-currency lines = %v", got)
	}
}

// Правила разноски: полнота документа, счет склада, подбор счетов, суммы в двух валютах; БД не меняется.
func TestPurchPostRules(t *testing.T) {
	env := newDocEnv(t)
	good := func() ledger.PurchInput { return env.in(env.goodsLine(2, 1000)) }
	noAccLoc := env.newLocation("NOACC", 0)
	cases := []struct {
		name string
		in   ledger.PurchInput
		want [][2]string
	}{
		{"no lines", env.in(), [][2]string{{"lines", "error.purch_lines_required"}}},
		{"no counterparty", func() ledger.PurchInput { in := good(); in.CounterpartyID = 0; return in }(),
			[][2]string{{"counterparty_id", "error.purch_counterparty_required"}}},
		{"no location with goods", func() ledger.PurchInput { in := good(); in.LocationID = 0; return in }(),
			[][2]string{{"location_id", "error.purch_location_required"}}},
		{"location without account", func() ledger.PurchInput { in := good(); in.LocationID = noAccLoc; return in }(),
			[][2]string{{"location_id", "error.location_account_required"}}},
		{"no header account", func() ledger.PurchInput { in := good(); in.AccountID = 0; return in }(),
			[][2]string{{"account_id", "error.purch_account_required"}}},
		{"amount without qty", env.in(env.goodsLine(0, 5)), [][2]string{{"lines[0].qty", "error.purch_qty_required"}}},
		{"location amount zero", func() ledger.PurchInput { in := good(); in.AccountID = env.bankEUR; return in }(),
			[][2]string{{"location_amount", "error.purch_location_amount_invalid"}}},
		{"location amount without sum", func() ledger.PurchInput {
			in := env.in(env.goodsLine(1, 0))
			in.AccountID, in.LocationAmount = env.bankEUR, 10
			return in
		}(), [][2]string{{"location_amount", "error.purch_location_amount_invalid"}}},
		{"same account", func() ledger.PurchInput { in := good(); in.AccountID = env.stock; return in }(),
			[][2]string{{"location_id", "error.purch_accounts_same"}}},
	}
	for _, tc := range cases {
		p := env.newP(tc.in)
		if vs := env.postPViolations(p.ID); !reflect.DeepEqual(violationPairs(vs), tc.want) {
			t.Errorf("%s: violations = %v, want %v", tc.name, violationPairs(vs), tc.want)
		}
	}
	// Нет субсчета расходов в валютах шапки и склада: полный код счета группы и валюты в параметрах.
	total, _ := env.currencyTotal("EXPT", ledger.KindExpenses, "GBP")
	env.setGroup(ledger.ItemGroupInput{ExpenseAccount: total})
	svcIn := env.in(env.svcLine(1, 10))
	svcIn.AccountID, svcIn.LocationAmount = env.bankEUR, 11
	vs := env.postPViolations(env.newP(svcIn).ID)
	if !reflect.DeepEqual(violationPairs(vs), [][2]string{{"lines[0].item_id", "error.account_currency_subaccount_missing"}}) ||
		vs[0].Params["account"] != "EXPT" || vs[0].Params["currencies"] != "EUR, USD" {
		t.Errorf("subaccount missing: %+v", vs)
	}
	// У группы нет счета расходов.
	env.setGroup(ledger.ItemGroupInput{})
	if vs := env.postPViolations(env.newP(env.in(env.svcLine(1, 10))).ID); !reflect.DeepEqual(violationPairs(vs),
		[][2]string{{"lines[0].item_id", "error.purch_expense_account_required"}}) {
		t.Errorf("no expense account: %v", violationPairs(vs))
	}
	// У валюты нет торгового счета - нарушение на поле счета шапки.
	gbp := env.account("BANKG", "GBP", ledger.KindAssets, 0)
	gbpIn := good()
	gbpIn.AccountID, gbpIn.LocationAmount = gbp, 900
	vs = env.postPViolations(env.newP(gbpIn).ID)
	if len(vs) != 1 || vs[0].Key != "error.invent_trading_account_missing" || vs[0].Field != "account_id" {
		t.Errorf("no trading account: %+v", vs)
	}
}

// Нарушения проводок получают поле закупки, которое нужно исправить (Params["purch_field"]).
func TestPurchPostViolationFields(t *testing.T) {
	env := newDocEnv(t)
	// Счет склада ведется по контрагентам, а контрагент у проводок склада не ставится: нарушение указывает на склад.
	acc := env.createOK(ledger.AccountInput{Code: "STCP", Name: "STCP", Currency: "USD", Kind: ledger.KindAssets,
		CounterpartyRequired: ledger.FlagYes})
	env.setLocationAccount(env.loc, acc.ID)
	p := env.newP(env.in(env.goodsLine(1, 10)))
	vs := env.postPViolations(p.ID)
	if len(vs) != 1 || vs[0].Key != "error.batch_counterparty_required" || vs[0].Params[ledger.ParamPurchField] != "location_id" {
		t.Errorf("violations = %+v", vs)
	}
}

// Значения по умолчанию: счет шапки - от поставщика, признак «сразу в расход» - от группы товара; при сохранении
// пустой счет шапки заменяется счетом по умолчанию.
func TestPurchDefaults(t *testing.T) {
	env := newDocEnv(t)
	if err := env.exec(`UPDATE counterparty SET income_account_id = ? WHERE id = ?`, int64(env.bank), int64(env.cp)); err != nil {
		t.Fatal(err)
	}
	d, err := env.svc.ResolvePurchDefaults(env.ctx, env.cp, []ledger.ItemID{env.item, env.service, 9999})
	if err != nil || d.Account.ID != env.bank || d.Account.Currency.ID != "USD" || len(d.Items) != 3 || d.Items[0].Item != env.item ||
		d.Items[2].Item != 9999 || d.Items[0].ExpenseOnPurchase || d.Items[2].ExpenseOnPurchase {
		t.Errorf("defaults = %+v, err = %v", d, err)
	}
	if d, err = env.svc.ResolvePurchDefaults(env.ctx, 0, nil); err != nil || d.Account.ID != 0 || len(d.Items) != 0 {
		t.Errorf("empty defaults = %+v, err = %v", d, err)
	}
	if d, err = env.svc.ResolvePurchDefaults(env.ctx, 9999, nil); err != nil || d.Account.ID != 0 {
		t.Errorf("unknown supplier defaults = %+v, err = %v", d, err)
	}
	p := env.newP(ledger.PurchInput{DateTime: docDT, CounterpartyID: env.cp, LocationID: env.loc,
		Lines: []ledger.PurchLineInput{env.goodsLine(1, 100), env.svcLine(1, 50)}})
	if p.Account.ID != env.bank || p.AmountSum != 150 {
		t.Errorf("saved defaults: header %+v, sum %d", p.Account, p.AmountSum)
	}
	env.postP(p.ID)
}

// Действующие признак «сразу в расход» и счет расходов группы наследуются от ближайшего предка с заданным значением;
// счет расходов может быть виртуальным, но не торговым.
func TestItemGroupExpenseInheritance(t *testing.T) {
	env := newDocEnv(t)
	create := func(parent ledger.ItemGroupID, code string, mode ledger.ExpenseOnPurchase, acc ledger.AccountID) ledger.ItemGroup {
		g, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Parent: parent, Code: ledger.ItemGroupCode(code), Name: code,
			ExpenseOnPurchase: mode, ExpenseAccount: acc})
		if err != nil || len(vs) > 0 {
			t.Fatalf("create %s: %v, %v", code, vs, err)
		}
		return g
	}
	other := env.account("EXP2", "USD", ledger.KindExpenses, 0)
	root := create(0, "R", ledger.ExpenseInherit, 0)
	parent := create(root.ID, "P", ledger.ExpenseYes, env.exp)
	child := create(parent.ID, "C", ledger.ExpenseInherit, 0)
	off := create(child.ID, "O", ledger.ExpenseNo, 0)
	create(off.ID, "A", ledger.ExpenseInherit, other)
	groups, err := env.svc.ListItemGroups(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ledger.ItemGroup{}
	for _, g := range groups {
		got[g.FullCode] = g
	}
	for code, w := range map[string]struct {
		eff    bool
		accEff ledger.AccountID
	}{"R": {false, 0}, "R~P": {true, env.exp}, "R~P~C": {true, env.exp}, "R~P~C~O": {false, env.exp}, "R~P~C~O~A": {false, other}} {
		if g := got[code]; g.ExpenseOnPurchaseEffective != w.eff || g.ExpenseAccountEffective.ID != w.accEff {
			t.Errorf("%s: effective %v, account %d; want %+v", code, g.ExpenseOnPurchaseEffective, g.ExpenseAccountEffective.ID, w)
		}
	}
	// Товар из потомка наследует признак и счет расходов предка.
	item := env.goods(child.ID, "Inherited").ID
	if d, err := env.svc.ResolvePurchDefaults(env.ctx, 0, []ledger.ItemID{item}); err != nil || !d.Items[0].ExpenseOnPurchase {
		t.Errorf("inherited defaults = %+v, err = %v", d, err)
	}
	p := env.newP(env.in(ledger.PurchLineInput{ItemID: item, Qty: 1, Amount: 10, Expensed: true}))
	if !p.Lines[0].Expensed || p.Lines[0].ExpenseAccount.ID != env.exp {
		t.Errorf("inherited line values: %+v", p.Lines[0])
	}
	virt, _ := env.currencyTotal("VT", ledger.KindExpenses, "USD")
	trad := ledger.AccountID(env.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 LIMIT 1`))
	for name, tc := range map[string]struct {
		in   ledger.ItemGroupInput
		want [][2]string
	}{
		"unknown": {ledger.ItemGroupInput{Code: "X1", Name: "X", ExpenseAccount: 9999}, [][2]string{{"expense_account_id", "error.item_group_expense_account_unknown"}}},
		"virtual": {ledger.ItemGroupInput{Code: "X2", Name: "X", ExpenseAccount: virt}, [][2]string{}},
		"trading": {ledger.ItemGroupInput{Code: "X3", Name: "X", ExpenseAccount: trad}, [][2]string{{"expense_account_id", "error.item_group_expense_account_invalid"}}},
		"mode":    {ledger.ItemGroupInput{Code: "X4", Name: "X", ExpenseOnPurchase: 7}, [][2]string{{"expense_on_purchase", "error.item_group_expense_on_purchase_invalid"}}},
	} {
		if _, vs, err := env.svc.CreateItemGroup(env.ctx, tc.in); err != nil || !reflect.DeepEqual(violationPairs(vs), tc.want) {
			t.Errorf("%s: %v, %v, want %v", name, violationPairs(vs), err, tc.want)
		}
	}
}

// Счета, склады, номенклатура и контрагент, использованные в закупке, помечаются как используемые.
func TestPurchMarksReferencesAsUsed(t *testing.T) {
	env := newDocEnv(t)
	env.newP(env.in(env.goodsLine(1, 10)))
	if accs := env.accounts(); !accs["BANK"].HasOperations || accs["EXP"].HasOperations {
		t.Errorf("account usage: BANK %v, EXP %v", accs["BANK"].HasOperations, accs["EXP"].HasOperations)
	}
	locs, err := env.svc.ListLocations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range locs {
		if l.ID == env.loc && !l.HasOperations {
			t.Error("location is not marked as used")
		}
	}
	if vs, err := env.svc.DeleteCounterparty(env.ctx, env.cp); err != nil || len(vs) == 0 {
		t.Errorf("delete used counterparty: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteItem(env.ctx, env.item); err == nil && len(vs) == 0 {
		t.Error("an item used in a purchase was deleted")
	}
}

// Тексты нарушений закупки и группы есть в обоих языках.
func TestPurchTexts(t *testing.T) {
	keys := []string{ledger.KeyPurchDateInvalid, ledger.KeyPurchCounterpartyUnknown, ledger.KeyPurchCounterpartyRequired,
		ledger.KeyPurchLocationUnknown, ledger.KeyPurchLocationRequired, ledger.KeyPurchAccountUnknown, ledger.KeyPurchAccountInvalid,
		ledger.KeyPurchAccountRequired, ledger.KeyPurchItemUnknown, ledger.KeyPurchPosted, ledger.KeyPurchAlreadyPosted,
		ledger.KeyPurchNotPosted, ledger.KeyPurchLinesRequired, ledger.KeyPurchQtyInvalid, ledger.KeyPurchQtyRequired,
		ledger.KeyPurchAmountInvalid, ledger.KeyPurchLocationAmountInvalid, ledger.KeyPurchCurrenciesTooMany,
		ledger.KeyPurchAccountsSame, ledger.KeyPurchExpenseAccountRequired, ledger.KeyLocationAccountRequired,
		ledger.KeyAccountCurrencySubaccountMissing, ledger.KeyItemGroupExpenseAccountUnknown,
		ledger.KeyItemGroupExpenseAccountInvalid, ledger.KeyItemGroupExpenseOnPurchaseInvalid,
		ledger.KeyItemGroupIncomeAccountUnknown, ledger.KeyItemGroupIncomeAccountInvalid, ledger.KeyItemGroupCostAccountUnknown,
		ledger.KeyItemGroupCostAccountInvalid, ledger.Purch.NameKey(), ledger.Sales.NameKey()}
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		for _, key := range keys {
			if got := i18n.T(lang, key); got == key || got == "" {
				t.Errorf("%s %s is not translated", lang, key)
			}
		}
	}
}
