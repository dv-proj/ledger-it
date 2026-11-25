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

// purchEnv - БД инвентарных тестов с контрагентом SUP и счетами расходов EXP (для группы «сразу в расход») и SVC
// (для услуг) в USD.
type purchEnv struct {
	*inventEnv
	cp          ledger.CounterpartyID
	exp, svcAcc ledger.AccountID
}

func newPurchEnv(t *testing.T) *purchEnv {
	t.Helper()
	env := newInventEnv(t)
	acc := func(code string) ledger.AccountID {
		return env.createOK(ledger.AccountInput{Code: ledger.AccountCode(code), Name: code, Currency: "USD", Kind: ledger.KindExpenses}).ID
	}
	return &purchEnv{inventEnv: env, cp: env.newCounterparty("SUP"), exp: acc("EXP"), svcAcc: acc("SVC")}
}

// in возвращает закупку: поставщик SUP, склад MAIN, счет шапки ASSET (USD), переданные строки.
func (e *purchEnv) in(lines ...ledger.PurchLineInput) ledger.PurchInput {
	return ledger.PurchInput{DateTime: inventDT, Note: "purchase", CounterpartyID: e.cp, LocationID: ledger.LocationID(e.loc),
		AccountID: e.usd, Lines: lines}
}

// goodsLine возвращает строку с товаром env.item на счете остатка ASSET2.
func (e *purchEnv) goodsLine(qty ledger.Quantity, amount ledger.Amount) ledger.PurchLineInput {
	return ledger.PurchLineInput{ItemID: e.item, Qty: qty, Amount: amount, AccountID: e.usd2}
}

// svcLine возвращает строку с услугой env.service на счете расходов SVC.
func (e *purchEnv) svcLine(qty ledger.Quantity, amount ledger.Amount) ledger.PurchLineInput {
	return ledger.PurchLineInput{ItemID: e.service, Qty: qty, Amount: amount, AccountID: e.svcAcc}
}

func (e *purchEnv) newP(in ledger.PurchInput) ledger.PurchTable {
	e.t.Helper()
	p, vs, err := e.svc.CreatePurchTable(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create purchase: violations = %+v, err = %v", vs, err)
	}
	return p
}

func (e *purchEnv) postP(id ledger.PurchID) ledger.PurchTable {
	e.t.Helper()
	p, vs, err := e.svc.PostPurchTable(e.ctx, id)
	if err != nil || len(vs) > 0 || !p.Posted || p.BatchID == 0 {
		e.t.Fatalf("post purchase %d: %+v, violations = %+v, err = %v", id, p, vs, err)
	}
	return p
}

func (e *purchEnv) unpostP(id ledger.PurchID) ledger.PurchTable {
	e.t.Helper()
	p, vs, err := e.svc.UnpostPurchTable(e.ctx, id)
	if err != nil || len(vs) > 0 || p.Posted || p.BatchID != 0 {
		e.t.Fatalf("unpost purchase %d: %+v, violations = %+v, err = %v", id, p, vs, err)
	}
	return p
}

// groupWith создает группу «сразу в расход» со счетом расходов EXP и возвращает товар в ней.
func (e *purchEnv) expenseItem() ledger.ItemID {
	e.t.Helper()
	g := e.createGroup("EXPG")
	if _, vs, err := e.svc.UpdateItemGroup(e.ctx, g.ID, ledger.ItemGroupInput{Code: "EXPG", Name: "EXPG",
		ExpenseOnPurchase: ledger.ExpenseYes, ExpenseAccount: e.exp}); err != nil || len(vs) > 0 {
		e.t.Fatalf("update group: %v, %v", vs, err)
	}
	return e.goods(g.ID, "Consumable").ID
}

// purchDump дополняет invDump закупками.
func (e *purchEnv) purchDump() string {
	return e.invDump() + "#" + e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT d.id || '|' || ifnull(d.ledger_batch_id, 'N') || '|' ||
	  d.amount_sum || '|' || ifnull(d.account_id, '') || '|' || d.note || '|' || (SELECT count(*) FROM purch_line l WHERE l.purch_table_id = d.id) AS x
	  FROM purch_table d ORDER BY d.id)`)
}

// Признак строки «сразу в расход»: хранится как передан, у услуги всегда сброшен; БД не допускает 1 у услуги.
func TestPurchLineExpensedFlag(t *testing.T) {
	env := newPurchEnv(t)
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

// Схема закупок и продаж: STRICT, индексы внешних ключей, ограничения столбцов.
func TestPurchSalesSchema(t *testing.T) {
	env := newInventEnv(t)
	for _, table := range []string{"purch_table", "purch_line", "sales_table", "sales_line"} {
		if env.queryInt(`SELECT strict FROM pragma_table_list WHERE name = ?`, table) != 1 {
			t.Errorf("%s must be a STRICT table", table)
		}
	}
	for table, cols := range map[string][]string{
		"purch_table": {"counterparty_id", "location_id", "account_id", "currency_id", "ledger_batch_id", "date_time"},
		"sales_table": {"counterparty_id", "location_id", "account_id", "currency_id", "ledger_batch_id", "date_time"},
		"purch_line":  {"purch_table_id", "item_id", "ledger_account_id", "currency_id"},
		"sales_line":  {"sales_table_id", "item_id", "ledger_account_id", "currency_id", "stock_account_id", "stock_currency_id"},
		"item_group":  {"expense_account_id", "income_account_id", "cost_account_id"},
	} {
		for _, c := range cols {
			if env.queryInt(`SELECT count(*) FROM pragma_index_list(?) l JOIN pragma_index_info(l.name) i
			  WHERE i.name = ? AND i.seqno = 0`, table, c) == 0 {
				t.Errorf("%s.%s has no index", table, c)
			}
		}
	}
	for _, table := range []string{"purch_table", "sales_table"} {
		if env.queryInt(`SELECT count(*) FROM pragma_index_list(?) WHERE "unique" = 1 AND partial = 1`, table) != 1 {
			t.Errorf("%s: partial unique index of ledger_batch_id is missing", table)
		}
	}
	usd, eur, item := int64(env.usd), int64(env.eur), int64(env.item)
	for _, kind := range []string{"purch", "sales"} {
		doc, line, fk := kind+"_table", kind+"_line", kind+"_table_id"
		if err := env.exec(`INSERT INTO `+doc+` (location_id) VALUES (?)`, env.loc); err != nil {
			t.Fatal(err)
		}
		d := env.queryInt(`SELECT max(id) FROM ` + doc)
		if got := env.queryStr(`SELECT date_time > 20200101000000 AND note = '' AND amount_sum = 0 AND counterparty_id IS NULL
		  AND account_id IS NULL AND currency_id IS NULL AND ledger_batch_id IS NULL FROM `+doc+` WHERE id = ?`, d); got != "1" {
			t.Errorf("%s defaults = %q", doc, got)
		}
		ins := `INSERT INTO ` + line + ` (` + fk + `, item_id, qty, amount`
		for name, tc := range map[string]struct{ part, q string }{
			"negative amount_sum":  {"CHECK", `UPDATE ` + doc + ` SET amount_sum = -1`},
			"account without cur":  {"CHECK", `UPDATE ` + doc + ` SET account_id = ` + itoa(usd)},
			"currency w/o acc":     {"CHECK", `UPDATE ` + doc + ` SET currency_id = 'USD'`},
			"wrong currency":       {"FOREIGN KEY", `UPDATE ` + doc + ` SET account_id = ` + itoa(usd) + `, currency_id = 'EUR'`},
			"unknown counterpart":  {"FOREIGN KEY", `UPDATE ` + doc + ` SET counterparty_id = 9999`},
			"unknown location":     {"FOREIGN KEY", `UPDATE ` + doc + ` SET location_id = 9999`},
			"negative qty":         {"CHECK", ins + `) VALUES (` + itoa(d) + `, ` + itoa(item) + `, -1, 0)`},
			"negative amount":      {"CHECK", ins + `) VALUES (` + itoa(d) + `, ` + itoa(item) + `, 1, -1)`},
			"unknown item":         {"FOREIGN KEY", ins + `) VALUES (` + itoa(d) + `, 9999, 1, 0)`},
			"unknown document":     {"FOREIGN KEY", ins + `) VALUES (9999, ` + itoa(item) + `, 1, 0)`},
			"line wrong currency":  {"FOREIGN KEY", ins + `, ledger_account_id, currency_id) VALUES (` + itoa(d) + `, ` + itoa(item) + `, 1, 0, ` + itoa(eur) + `, 'USD')`},
			"line account w/o cur": {"CHECK", ins + `, ledger_account_id) VALUES (` + itoa(d) + `, ` + itoa(item) + `, 1, 0, ` + itoa(usd) + `)`},
		} {
			env.wantErr(doc+" "+name, tc.part, tc.q)
		}
		if err := env.exec(ins+`, ledger_account_id, currency_id) VALUES (?, ?, 0, 0, ?, 'USD')`, d, item, usd); err != nil {
			t.Errorf("%s: zero quantity and amount must be allowed: %v", line, err)
		}
	}
	// Продажа: себестоимость и счет остатка.
	d := env.queryInt(`SELECT max(id) FROM sales_table`)
	ins := `INSERT INTO sales_line (sales_table_id, item_id, qty, cost`
	env.wantErr("negative cost", "CHECK", ins+`) VALUES (?, ?, 1, -1)`, d, item)
	env.wantErr("stock account w/o currency", "CHECK", ins+`, stock_account_id) VALUES (?, ?, 1, 0, ?)`, d, item, usd)
	env.wantErr("stock currency w/o account", "CHECK", ins+`, stock_currency_id) VALUES (?, ?, 1, 0, 'USD')`, d, item)
	env.wantErr("stock wrong currency", "FOREIGN KEY", ins+`, stock_account_id, stock_currency_id) VALUES (?, ?, 1, 0, ?, 'EUR')`, d, item, usd)
	if err := env.exec(ins+`, stock_account_id, stock_currency_id) VALUES (?, ?, 1, 5, ?, 'USD')`, d, item, usd); err != nil {
		t.Errorf("valid stock account: %v", err)
	}
	// Валюту счета, на который ссылается документ или строка, менять нельзя.
	env.wantErr("currency of stock account", "FOREIGN KEY", `UPDATE ledger_accounts SET currency_id = 'EUR' WHERE id = ?`, usd)
	env.wantErr("delete referenced account", "FOREIGN KEY", `DELETE FROM ledger_accounts WHERE id = ?`, usd)
	// Столбцы группы номенклатуры.
	g := env.createGroup("G1")
	env.wantErr("expense_on_purchase 2", "CHECK", `UPDATE item_group SET expense_on_purchase = 2 WHERE id = ?`, int64(g.ID))
	for _, v := range []string{"0", "1", "NULL"} {
		if err := env.exec(`UPDATE item_group SET expense_on_purchase = `+v+` WHERE id = ?`, int64(g.ID)); err != nil {
			t.Errorf("expense_on_purchase = %s: %v", v, err)
		}
	}
	// Строки удаляются вместе с документом.
	if err := env.exec(`DELETE FROM purch_table`); err != nil {
		t.Fatal(err)
	}
	if n := env.queryInt(`SELECT count(*) FROM purch_line`); n != 0 {
		t.Errorf("lines after document delete = %d, want 0", n)
	}
}

// Триггеры: виртуальные и торговые счета в закупках, продажах и у группы; смена вида счета, на который есть ссылка.
func TestPurchSalesAccountTriggers(t *testing.T) {
	env := newInventEnv(t)
	virt, trad := env.virtualAccount(), env.tradingAccount()
	g := env.createGroup("G1")
	for _, kind := range []string{"purch", "sales"} {
		doc, line, fk := kind+"_table", kind+"_line", kind+"_table_id"
		if err := env.exec(`INSERT INTO `+doc+` (location_id) VALUES (?)`, env.loc); err != nil {
			t.Fatal(err)
		}
		d := env.queryInt(`SELECT max(id) FROM ` + doc)
		if err := env.exec(`INSERT INTO `+line+` (`+fk+`, item_id, qty) VALUES (?, ?, 1)`, d, int64(env.item)); err != nil {
			t.Fatal(err)
		}
		l := env.queryInt(`SELECT max(id) FROM ` + line)
		for name, acc := range map[string]int64{"virtual": virt, "trading": trad} {
			env.wantErr(kind+" "+name+" header insert", "virtual or trading", `INSERT INTO `+doc+` (account_id, currency_id) VALUES (?, 'USD')`, acc)
			env.wantErr(kind+" "+name+" header update", "virtual or trading", `UPDATE `+doc+` SET account_id = ?, currency_id = 'USD' WHERE id = ?`, acc, d)
			env.wantErr(kind+" "+name+" line insert", "virtual or trading", `INSERT INTO `+line+` (`+fk+`, item_id, qty, ledger_account_id, currency_id)
			  VALUES (?, ?, 1, ?, 'USD')`, d, int64(env.item), acc)
			env.wantErr(kind+" "+name+" line update", "virtual or trading", `UPDATE `+line+` SET ledger_account_id = ?, currency_id = 'USD' WHERE id = ?`, acc, l)
		}
	}
	for name, acc := range map[string]int64{"virtual": virt, "trading": trad} {
		env.wantErr(name+" stock insert", "virtual or trading", `INSERT INTO sales_line (sales_table_id, item_id, qty, stock_account_id, stock_currency_id)
		  VALUES ((SELECT max(id) FROM sales_table), ?, 1, ?, 'USD')`, int64(env.item), acc)
		env.wantErr(name+" stock update", "virtual or trading", `UPDATE sales_line SET stock_account_id = ?, stock_currency_id = 'USD'`, acc)
		env.wantErr(name+" group insert", "virtual or trading", `INSERT INTO item_group (lft, rgt, level, code, full_code, name, expense_account_id)
		  VALUES (100, 101, 0, 'X', 'X', 'X', ?)`, acc)
		env.wantErr(name+" group update", "virtual or trading", `UPDATE item_group SET expense_account_id = ? WHERE id = ?`, acc, int64(g.ID))
		env.wantErr(name+" group cost insert", "virtual or trading", `INSERT INTO item_group (lft, rgt, level, code, full_code, name, cost_account_id)
		  VALUES (100, 101, 0, 'X', 'X', 'X', ?)`, acc)
		env.wantErr(name+" group cost update", "virtual or trading", `UPDATE item_group SET cost_account_id = ? WHERE id = ?`, acc, int64(g.ID))
	}
	// Счет, указанный в документе, строке или группе, не становится виртуальным и торговым.
	for name, setup := range map[string]string{
		"purch header": `UPDATE purch_table SET account_id = ?, currency_id = 'USD'`,
		"purch line":   `UPDATE purch_line SET ledger_account_id = ?, currency_id = 'USD'`,
		"sales header": `UPDATE sales_table SET account_id = ?, currency_id = 'USD'`,
		"sales line":   `UPDATE sales_line SET ledger_account_id = ?, currency_id = 'USD'`,
		"sales stock":  `UPDATE sales_line SET stock_account_id = ?, stock_currency_id = 'USD'`,
		"group":        `UPDATE item_group SET expense_account_id = ?`,
		"group cost":   `UPDATE item_group SET cost_account_id = ?`,
	} {
		acc := env.createOK(ledger.AccountInput{Code: ledger.AccountCode("K" + strings.ReplaceAll(name, " ", "")), Name: name,
			Currency: "USD", Kind: ledger.KindAssets}).ID
		if err := env.exec(setup, int64(acc)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		env.wantErr(name+" virtual", "virtual or trading", `UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(acc))
		env.wantErr(name+" trading", "virtual or trading", `UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ?`, int64(acc))
	}
}

// Разнесенный документ не меняется и не удаляется, его строки тоже; обходит защиту только разноска.
func TestPurchSalesPostedProtection(t *testing.T) {
	env := newInventEnv(t)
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
			"note":           `UPDATE ` + doc + ` SET note = 'x' WHERE id = ` + id,
			"date":           `UPDATE ` + doc + ` SET date_time = 20260101000000 WHERE id = ` + id,
			"amount sum":     `UPDATE ` + doc + ` SET amount_sum = 5 WHERE id = ` + id,
			"unlink":         `UPDATE ` + doc + ` SET ledger_batch_id = NULL WHERE id = ` + id,
			"relink":         `UPDATE ` + doc + ` SET ledger_batch_id = ledger_batch_id + 1000 WHERE id = ` + id,
			"delete":         `DELETE FROM ` + doc + ` WHERE id = ` + id,
			"insert posted":  `INSERT INTO ` + doc + ` (ledger_batch_id) VALUES (1)`,
			"account":        `UPDATE ` + doc + ` SET account_id = ` + itoa(int64(env.usd)) + `, currency_id = 'USD' WHERE id = ` + id,
			"location":       `UPDATE ` + doc + ` SET location_id = ` + itoa(env.loc) + ` WHERE id = ` + id,
			"line insert":    `INSERT INTO ` + line + ` (` + fk + `, item_id, qty) VALUES (` + id + `, ` + itoa(int64(env.item)) + `, 1)`,
			"line update":    `UPDATE ` + line + ` SET qty = 2 WHERE id = ` + itoa(l),
			"line delete":    `DELETE FROM ` + line + ` WHERE id = ` + itoa(l),
			"line move":      `UPDATE ` + line + ` SET ` + fk + ` = ` + itoa(free) + ` WHERE id = ` + itoa(l),
			"line to posted": `UPDATE ` + line + ` SET ` + fk + ` = ` + id + ` WHERE ` + fk + ` = ` + itoa(free),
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

// Создание, чтение, изменение (строки заменяются целиком), список с фильтрами и удаление закупки.
func TestPurchCreateUpdateDeleteList(t *testing.T) {
	env := newPurchEnv(t)
	now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	in := env.in(env.goodsLine(2, 1000), env.svcLine(3, 500))
	p := env.newP(in)
	if p.ID == 0 || p.DateTime != inventDT || p.Note != "purchase" || p.Counterparty.ID != env.cp || p.Counterparty.FullCode != "SUP" ||
		p.Location.ID != ledger.LocationID(env.loc) || p.Account.ID != env.usd || p.Account.FullCode != "ASSET" ||
		p.Account.Currency.ID != "USD" || p.Account.Currency.Denom != 100 || p.AmountSum != 1500 || p.Posted || p.BatchID != 0 {
		t.Errorf("purchase = %+v", p)
	}
	if len(p.Lines) != 2 || p.Lines[0].ID >= p.Lines[1].ID || p.Lines[0].Item.ID != env.item || p.Lines[0].Item.Type.ID != ledger.ItemTypeItem ||
		p.Lines[0].Item.Unit.Code != "pcs" || p.Lines[0].Qty != 2 || p.Lines[0].Amount != 1000 || p.Lines[0].Account.ID != env.usd2 ||
		p.Lines[0].Expensed || p.Lines[0].ExpenseAccount.ID != 0 ||
		p.Lines[1].Item.Type.ID != ledger.ItemTypeService || p.Lines[1].Account.ID != env.svcAcc || p.Lines[1].Qty != 3 {
		t.Errorf("lines = %+v", p.Lines)
	}
	if got := env.queryStr(`SELECT currency_id FROM purch_table WHERE id = ?`, int64(p.ID)); got != "USD" {
		t.Errorf("header currency_id = %q", got)
	}

	// Черновик без поставщика, склада, счета и строк; нулевая дата - текущий момент.
	draft := env.newP(ledger.PurchInput{})
	if draft.DateTime == 0 || draft.Account.ID != 0 || draft.Counterparty.ID != 0 || draft.Location.ID != 0 || len(draft.Lines) != 0 {
		t.Errorf("draft = %+v", draft)
	}
	if got := env.queryStr(`SELECT ifnull(currency_id, 'NULL') FROM purch_table WHERE id = ?`, int64(draft.ID)); got != "NULL" {
		t.Errorf("draft currency_id = %q", got)
	}
	// Нулевые количества и суммы допустимы при сохранении.
	zero := env.newP(env.in(env.goodsLine(0, 0)))
	if zero.AmountSum != 0 || len(zero.Lines) != 1 {
		t.Errorf("zero purchase = %+v", zero)
	}

	// Изменение заменяет строки целиком.
	upd := env.in(env.goodsLine(7, 700))
	upd.Note = "changed"
	got, vs, err := env.svc.UpdatePurchTable(env.ctx, p.ID, upd)
	if err != nil || len(vs) > 0 || got.ID != p.ID || got.Note != "changed" || len(got.Lines) != 1 || got.Lines[0].Qty != 7 || got.AmountSum != 700 {
		t.Fatalf("update: %+v, %v, %v", got, vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM purch_line WHERE purch_table_id = ?`, int64(p.ID)); n != 1 {
		t.Errorf("lines left = %d", n)
	}
	// Чтение по id и неизвестный id.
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
	late := env.newP(other)
	env.postP(late.ID)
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
	if got := list(ledger.PurchFilter{}); !reflect.DeepEqual(got, []ledger.PurchID{late.ID, zero.ID, p.ID, draft.ID}) {
		t.Errorf("list = %v", got)
	}
	if got := list(ledger.PurchFilter{DateFrom: 20260401000000}); !reflect.DeepEqual(got, []ledger.PurchID{late.ID}) {
		t.Errorf("date from = %v", got)
	}
	if got := list(ledger.PurchFilter{DateTo: 20260331235959, Counterparty: env.cp}); !reflect.DeepEqual(got, []ledger.PurchID{zero.ID, p.ID}) {
		t.Errorf("date to + counterparty = %v", got)
	}
	if got := list(ledger.PurchFilter{Posted: ledger.PostedYes}); !reflect.DeepEqual(got, []ledger.PurchID{late.ID}) {
		t.Errorf("posted = %v", got)
	}
	if got := list(ledger.PurchFilter{Posted: ledger.PostedNo}); len(got) != 3 {
		t.Errorf("not posted = %v", got)
	}
	if got := list(ledger.PurchFilter{Location: ledger.LocationID(env.loc)}); len(got) != 3 {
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
	if vs, err := env.svc.DeletePurchTable(env.ctx, late.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.purch_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
}

// Нарушения структуры при сохранении: справочники, счета, количества и суммы; ничего не сохраняется.
func TestPurchSaveViolations(t *testing.T) {
	env := newPurchEnv(t)
	virt, trad := ledger.AccountID(env.virtualAccount()), ledger.AccountID(env.tradingAccount())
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
		{"line trading", func(in *ledger.PurchInput) { in.Lines[0].AccountID = trad }, [][2]string{{"lines[0].account_id", "error.purch_account_invalid"}}},
		{"line unknown account", func(in *ledger.PurchInput) { in.Lines[0].AccountID = 9999 }, [][2]string{{"lines[0].account_id", "error.purch_account_unknown"}}},
		{"unknown item", func(in *ledger.PurchInput) { in.Lines[0].ItemID = 9999 }, [][2]string{{"lines[0].item_id", "error.purch_item_unknown"}}},
		{"negative qty", func(in *ledger.PurchInput) { in.Lines[0].Qty = -1 }, [][2]string{{"lines[0].qty", "error.purch_qty_invalid"}}},
		{"negative amount", func(in *ledger.PurchInput) { in.Lines[0].Amount = -1 }, [][2]string{{"lines[0].amount", "error.purch_amount_invalid"}}},
		{"negative amount_sum", func(in *ledger.PurchInput) { in.AmountSum = -1 }, [][2]string{{"amount_sum", "error.purch_amount_invalid"}}},
	}
	for _, tc := range cases {
		in := env.in(env.goodsLine(1, 100))
		tc.mod(&in)
		before := env.purchDump()
		_, vs, err := env.svc.CreatePurchTable(env.ctx, in)
		if err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, pairsOf(vs), err, tc.want)
		}
		if env.purchDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
}

// Разноска закупки товара при одной валюте: проводки, остатки номенклатуры и счетов, связь с закупкой.
func TestPostPurchGoods(t *testing.T) {
	env := newPurchEnv(t)
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()
	in := env.in(env.goodsLine(2, 1000), env.goodsLine(3, 500))
	in.AmountSum = 99999 // игнорируется
	p := env.postP(env.newP(in).ID)
	if env.batchCount() != batches+1 || p.AmountSum != 1500 {
		t.Errorf("batches = %d, amount_sum = %d", env.batchCount(), p.AmountSum)
	}
	b := env.batchOf(p.BatchID)
	if b.DateTime != inventDT || b.Notes != "№"+itoa(int64(p.ID))+" purchase" || b.Operation.ID != ledger.Purch || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	if want := []string{"ASSET: -1500", "ASSET2: 1000", "ASSET2: 500"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].Counterparty.ID != env.cp || b.Lines[0].Item.ID != 0 || b.Lines[0].Location.ID != 0 || b.Lines[0].Qty != 0 {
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
	for code, want := range map[string]int64{"ASSET": -1500, "ASSET2": 1500} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("rates = %v, want none", got)
	}
	if env.queryInt(`SELECT ledger_batch_id FROM purch_table WHERE id = ?`, int64(p.ID)) != int64(p.BatchID) ||
		env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("purchase is not linked or the bypass marker leaked")
	}

	// Повторная разноска, изменение и удаление разнесенной закупки - нарушения, БД не меняется.
	before := env.purchDump()
	if _, vs, err := env.svc.PostPurchTable(env.ctx, p.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.purch_already_posted"}}) {
		t.Errorf("repeat post: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdatePurchTable(env.ctx, p.ID, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.purch_posted"}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeletePurchTable(env.ctx, p.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.purch_posted"}}) {
		t.Errorf("delete posted: %v, %v", vs, err)
	}
	if env.purchDump() != before {
		t.Error("database changed by rejected operations")
	}
	// Сумма шапки, измененная в обход API при одной валюте, приводится к сумме строк при разноске.
	stale := env.newP(env.in(env.goodsLine(1, 40)))
	if err := env.exec(`UPDATE purch_table SET amount_sum = 1 WHERE id = ?`, int64(stale.ID)); err != nil {
		t.Fatal(err)
	}
	if got := env.postP(stale.ID); got.AmountSum != 40 {
		t.Errorf("amount_sum after posting = %d, want 40", got.AmountSum)
	}
	// Нулевые количество и сумма разносятся: остаток не создается.
	zero := env.postP(env.newP(env.in(env.goodsLine(0, 0))).ID)
	if got := lineCodes(env.batchOf(zero.BatchID)); !reflect.DeepEqual(got, []string{"ASSET: 0", "ASSET2: 0"}) {
		t.Errorf("zero lines = %v", got)
	}
}

// Отмена разноски: возвращает остатки и счета, снимает связь, удаляет операцию; если товар уже списан - нарушение.
func TestUnpostPurch(t *testing.T) {
	env := newPurchEnv(t)
	b0 := env.snapshot()
	batches := env.batchCount()
	p := env.postP(env.newP(env.in(env.goodsLine(2, 1000), env.svcLine(1, 200))).ID)
	u := env.unpostP(p.ID)
	if u.Posted || len(u.Lines) != 2 || env.batchCount() != batches {
		t.Errorf("unposted = %+v, batches = %d, want %d", u, env.batchCount(), batches)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "none" && got != "0/0" {
		t.Errorf("stock after unpost = %s", got)
	}
	for _, code := range []string{"ASSET", "ASSET2", "SVC"} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s = %d, want 0", code, got)
		}
	}
	if env.queryInt(`SELECT count(*) FROM purch_table WHERE ledger_batch_id IS NOT NULL`) != 0 {
		t.Error("purchase still linked")
	}
	// После отмены закупку можно изменить, удалить и снова разнести.
	if _, vs, err := env.svc.UpdatePurchTable(env.ctx, p.ID, env.in(env.goodsLine(1, 100))); err != nil || len(vs) > 0 {
		t.Fatalf("update after unpost: %v, %v", vs, err)
	}
	env.postP(p.ID)

	// Не разнесена - нарушение.
	free := env.newP(env.in(env.goodsLine(1, 1)))
	if _, vs, err := env.svc.UnpostPurchTable(env.ctx, free.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", "error.purch_not_posted"}}) {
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
	before := env.purchDump()
	_, vs, err := env.svc.UnpostPurchTable(env.ctx, p.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.stock_unpost_insufficient" {
		t.Errorf("unpost of used stock: %v, %v", vs, err)
	}
	if env.purchDump() != before {
		t.Error("database changed by a rejected unposting")
	}
}

// Закупка услуги: проводка без склада и остатка (номенклатура и количество - из строки), склад не нужен; контрагент
// ставится в проводку счета, который ведется по контрагентам.
func TestPostPurchService(t *testing.T) {
	env := newPurchEnv(t)
	b0 := env.snapshot()
	in := env.in(env.svcLine(3, 500))
	in.LocationID = 0 // склад не нужен: только услуги
	p := env.postP(env.newP(in).ID)
	b := env.batchOf(p.BatchID)
	if want := []string{"ASSET: -500", "SVC: 500"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	l := b.Lines[1]
	if l.Item.ID != env.service || l.Qty != 3 || l.Location.ID != 0 || l.Counterparty.ID != 0 || b.Lines[0].Counterparty.ID != env.cp {
		t.Errorf("service line = %+v, header = %+v", l, b.Lines[0])
	}
	if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(env.service)); n != 0 {
		t.Errorf("service stock rows = %d", n)
	}
	if env.moved(b0, "SVC") != 500 || env.moved(b0, "ASSET") != -500 {
		t.Error("balances not updated")
	}
	env.unpostP(p.ID)

	// Счет услуги ведется по контрагентам: поставщик ставится и в проводку услуги.
	reqAcc := env.createOK(ledger.AccountInput{Code: "SVCCP", Name: "SVCCP", Currency: "USD", Kind: ledger.KindExpenses,
		CounterpartyRequired: ledger.RequirementYes})
	in2 := env.in(ledger.PurchLineInput{ItemID: env.service, Qty: 1, Amount: 70, AccountID: reqAcc.ID}, env.goodsLine(1, 30))
	p2 := env.postP(env.newP(in2).ID)
	b2 := env.batchOf(p2.BatchID)
	if b2.Lines[1].Counterparty.ID != env.cp || b2.Lines[1].Location.ID != 0 || b2.Lines[2].Counterparty.ID != 0 {
		t.Errorf("counterparty placement: %+v / %+v", b2.Lines[1], b2.Lines[2])
	}
}

// Товар группы «сразу в расход»: поступление и списание остатка на счет расходов группы; итог по остаткам нулевой.
func TestPostPurchExpenseOnPurchase(t *testing.T) {
	env := newPurchEnv(t)
	item := env.expenseItem()
	b0 := env.snapshot()
	// Начальное значение признака строки интерфейс берет из значений по умолчанию группы.
	if d, err := env.svc.ResolvePurchDefaults(env.ctx, 0, []ledger.ItemID{item, env.item}); err != nil || !d.Items[0].ExpenseOnPurchase ||
		d.Items[1].ExpenseOnPurchase {
		t.Errorf("defaults = %+v, err = %v", d, err)
	}
	in := env.in(ledger.PurchLineInput{ItemID: item, Qty: 4, Amount: 800, AccountID: env.usd2, Expensed: true}, env.goodsLine(1, 100))
	p := env.newP(in)
	if !p.Lines[0].Expensed || p.Lines[0].ExpenseAccount.ID != env.exp || p.Lines[1].Expensed {
		t.Errorf("line flags: %+v", p.Lines)
	}
	p = env.postP(p.ID)
	b := env.batchOf(p.BatchID)
	want := []string{"ASSET: -900", "ASSET2: 800", "ASSET2: 100", "EXP: 800", "ASSET2: -800"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[3].Item.ID != 0 || b.Lines[3].Qty != 0 {
		t.Errorf("expense line = %+v", b.Lines[3])
	}
	if l := b.Lines[4]; l.Item.ID != item || l.Qty != -4 || l.Location.ID != ledger.LocationID(env.loc) {
		t.Errorf("stock-out line = %+v", l)
	}
	// Остаток «в расход» не накапливается, обычного товара - да.
	if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(item)); n != 0 {
		t.Errorf("stock rows of the expensed item = %d, want 0", n)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "1/100" {
		t.Errorf("stock of the ordinary item = %s", got)
	}
	for code, w := range map[string]int64{"ASSET": -900, "ASSET2": 100, "EXP": 800} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	// Отмена возвращает всё.
	env.unpostP(p.ID)
	for _, code := range []string{"ASSET", "ASSET2", "EXP"} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unpost = %d, want 0", code, got)
		}
	}
	// Группа «в расход» без счета расходов - нарушение разноски.
	if err := env.exec(`UPDATE item_group SET expense_account_id = NULL WHERE full_code = 'EXPG'`); err != nil {
		t.Fatal(err)
	}
	bad := env.newP(ledger.PurchInput{DateTime: inventDT, CounterpartyID: env.cp, LocationID: ledger.LocationID(env.loc), AccountID: env.usd,
		Lines: []ledger.PurchLineInput{{ItemID: item, Qty: 1, Amount: 10, AccountID: env.usd2, Expensed: true}}})
	_, vs, err := env.svc.PostPurchTable(env.ctx, bad.ID)
	if err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines[0].item_id", "error.purch_expense_account_required"}}) {
		t.Errorf("no expense account: %v, %v", pairsOf(vs), err)
	}
}

// Закупка с счетом шапки в другой валюте: пара торговых проводок и курс.
func TestPostPurchForeignHeader(t *testing.T) {
	env := newPurchEnv(t)
	env.ensureEUR()
	b0, rates := env.snapshot(), env.rates()
	in := env.in(env.goodsLine(2, 1000))
	in.AccountID, in.AmountSum = env.eur, 900 // 900 EUR за 1000 USD
	p := env.postP(env.newP(in).ID)
	if p.AmountSum != 900 || p.Account.Currency.ID != "EUR" {
		t.Errorf("purchase = %+v", p)
	}
	b := env.batchOf(p.BatchID)
	want := []string{"EUROS: -900", "ASSET2: 1000", cTradingOf("EUR") + ": 900", cTradingOf("USD") + ": -1000"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if !b.Lines[2].AccountIsTrading || !b.Lines[3].AccountIsTrading || b.Lines[2].Counterparty.ID != 0 {
		t.Errorf("trading lines = %+v / %+v", b.Lines[2], b.Lines[3])
	}
	for code, w := range map[string]int64{"EUROS": -900, "ASSET2": 1000, cTradingOf("EUR"): 900, cTradingOf("USD"): -1000, "ASSET": 0} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 9/10"}) {
		t.Errorf("new rates = %v", got)
	}
	env.unpostP(p.ID)
	for _, code := range []string{"EUROS", "ASSET2", cTradingOf("EUR"), cTradingOf("USD")} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unpost = %d", code, got)
		}
	}
	// Без суммы шапки при разных валютах разноска невозможна; с нулевыми суммами строк - можно.
	noSum := env.newP(func() ledger.PurchInput { i := env.in(env.goodsLine(2, 1000)); i.AccountID = env.eur; return i }())
	if _, vs, err := env.svc.PostPurchTable(env.ctx, noSum.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"amount_sum", "error.purch_amount_sum_required"}}) {
		t.Errorf("no amount_sum: %v, %v", pairsOf(vs), err)
	}
	zeroIn := env.in(env.goodsLine(1, 0))
	zeroIn.AccountID = env.eur
	env.postP(env.newP(zeroIn).ID)
}

// Правила разноски: полнота документа и валюты.
func TestPurchPostRules(t *testing.T) {
	env := newPurchEnv(t)
	noAcc := env.createGroup("NOACC")
	noAccItem := env.goods(noAcc.ID, "NoAccount") // у группы нет счета по умолчанию
	good := func() ledger.PurchInput { return env.in(env.goodsLine(2, 1000)) }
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
		{"no header account", func() ledger.PurchInput { in := good(); in.AccountID = 0; return in }(),
			[][2]string{{"account_id", "error.purch_account_required"}}},
		{"no line account", env.in(ledger.PurchLineInput{ItemID: noAccItem.ID, Qty: 1, Amount: 100}),
			[][2]string{{"lines[0].account_id", "error.purch_line_account_required"}}},
		{"mixed currencies", env.in(env.goodsLine(1, 100), ledger.PurchLineInput{ItemID: env.item, Qty: 1, Amount: 100, AccountID: env.eur}),
			[][2]string{{"lines", "error.purch_lines_currency_mixed"}}},
		{"amount_sum required", func() ledger.PurchInput { in := good(); in.AccountID = env.eur; return in }(),
			[][2]string{{"amount_sum", "error.purch_amount_sum_required"}}},
		{"same account", func() ledger.PurchInput { in := good(); in.Lines[0].AccountID = env.usd; return in }(),
			[][2]string{{"lines[0].account_id", "error.purch_accounts_same"}}},
		{"amount without qty", env.in(env.goodsLine(0, 5)), [][2]string{{"lines[0].qty", "error.purch_qty_required"}}},
		{"several at once", env.in(ledger.PurchLineInput{ItemID: noAccItem.ID, Qty: 1, Amount: 5}, ledger.PurchLineInput{ItemID: noAccItem.ID, Qty: 2, Amount: 5}),
			[][2]string{{"lines[0].account_id", "error.purch_line_account_required"}, {"lines[1].account_id", "error.purch_line_account_required"}}},
	}
	for _, tc := range cases {
		p := env.newP(tc.in)
		before := env.purchDump()
		_, vs, err := env.svc.PostPurchTable(env.ctx, p.ID)
		if err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, pairsOf(vs), err, tc.want)
		}
		if env.purchDump() != before {
			t.Errorf("%s: the database changed", tc.name)
		}
	}
	// У EUR нет торгового счета (его создают при необходимости, см. ensureTradingAccounts) - нарушение.
	in := good()
	in.AccountID, in.AmountSum = env.eur, 900
	p := env.newP(in)
	_, vs, err := env.svc.PostPurchTable(env.ctx, p.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.invent_trading_account_missing" || vs[0].Field != "account_id" {
		t.Errorf("no trading account: %v, %v", vs, err)
	}
}

// Нарушения проводок получают поле закупки, которое нужно исправить (Params["purch_field"]).
func TestPurchPostViolationFields(t *testing.T) {
	env := newPurchEnv(t)
	// Счет остатка ведется по контрагентам, а контрагент у проводок остатка не ставится: нарушение указывает на счет строки.
	acc := env.createOK(ledger.AccountInput{Code: "STCP", Name: "STCP", Currency: "USD", Kind: ledger.KindAssets,
		CounterpartyRequired: ledger.RequirementYes})
	p := env.newP(env.in(ledger.PurchLineInput{ItemID: env.item, Qty: 1, Amount: 10, AccountID: acc.ID}))
	_, vs, err := env.svc.PostPurchTable(env.ctx, p.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.batch_counterparty_required" || vs[0].Params[ledger.ParamPurchField] != "lines[0].account_id" {
		t.Errorf("violations = %+v, err = %v", vs, err)
	}
}

// Значения по умолчанию: счет шапки - от поставщика, счет строки - от группы (товар - счет учета, услуга - счет расходов).
func TestPurchDefaults(t *testing.T) {
	env := newPurchEnv(t)
	if err := env.exec(`UPDATE counterparty SET income_account_id = ? WHERE id = ?`, int64(env.usd), int64(env.cp)); err != nil {
		t.Fatal(err)
	}
	g := env.createGroup("DEF")
	if _, vs, err := env.svc.UpdateItemGroup(env.ctx, g.ID, ledger.ItemGroupInput{Code: "DEF", Name: "DEF", DefaultAccount: env.usd2,
		ExpenseAccount: env.svcAcc}); err != nil || len(vs) > 0 {
		t.Fatalf("update group: %v, %v", vs, err)
	}
	goods := env.goods(g.ID, "G").ID
	service := env.createItem(ledger.ItemInput{Group: g.ID, Name: "S", Type: ledger.ItemTypeService, Unit: env.unitByCode("pcs")}).ID
	d, err := env.svc.ResolvePurchDefaults(env.ctx, env.cp, []ledger.ItemID{goods, service, 9999})
	if err != nil || d.Account.ID != env.usd || len(d.Items) != 3 || d.Items[0].Item != goods || d.Items[0].Account.ID != env.usd2 ||
		d.Items[1].Account.ID != env.svcAcc || d.Items[2].Account.ID != 0 {
		t.Errorf("defaults = %+v, err = %v", d, err)
	}
	if d, err = env.svc.ResolvePurchDefaults(env.ctx, 0, nil); err != nil || d.Account.ID != 0 || len(d.Items) != 0 {
		t.Errorf("empty defaults = %+v, err = %v", d, err)
	}
	// При сохранении пустые счета заменяются значениями по умолчанию.
	p := env.newP(ledger.PurchInput{DateTime: inventDT, CounterpartyID: env.cp, LocationID: ledger.LocationID(env.loc),
		Lines: []ledger.PurchLineInput{{ItemID: goods, Qty: 1, Amount: 100}, {ItemID: service, Qty: 1, Amount: 50}}})
	if p.Account.ID != env.usd || p.Lines[0].Account.ID != env.usd2 || p.Lines[1].Account.ID != env.svcAcc || p.AmountSum != 150 {
		t.Errorf("saved defaults: header %+v, lines %+v, sum %d", p.Account, p.Lines, p.AmountSum)
	}
	env.postP(p.ID)
}

// Действующие признак «сразу в расход» и счет расходов группы наследуются от ближайшего предка с заданным значением.
func TestItemGroupExpenseInheritance(t *testing.T) {
	env := newPurchEnv(t)
	create := func(parent ledger.ItemGroupID, code string, mode ledger.ExpenseOnPurchase, acc ledger.AccountID) ledger.ItemGroup {
		g, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Parent: parent, Code: ledger.ItemGroupCode(code), Name: code,
			ExpenseOnPurchase: mode, ExpenseAccount: acc})
		if err != nil || len(vs) > 0 {
			t.Fatalf("create %s: %v, %v", code, vs, err)
		}
		return g
	}
	root := create(0, "R", ledger.ExpenseInherit, 0)
	parent := create(root.ID, "P", ledger.ExpenseYes, env.exp)
	child := create(parent.ID, "C", ledger.ExpenseInherit, 0)
	off := create(child.ID, "O", ledger.ExpenseNo, 0)
	acc2 := create(off.ID, "A", ledger.ExpenseInherit, env.svcAcc)
	groups, err := env.svc.ListItemGroups(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ledger.ItemGroup{}
	for _, g := range groups {
		got[g.FullCode] = g
	}
	want := map[string]struct {
		own    ledger.ExpenseOnPurchase
		eff    bool
		acc    ledger.AccountID
		accEff ledger.AccountID
	}{
		"R":         {ledger.ExpenseInherit, false, 0, 0},
		"R~P":       {ledger.ExpenseYes, true, env.exp, env.exp},
		"R~P~C":     {ledger.ExpenseInherit, true, 0, env.exp},
		"R~P~C~O":   {ledger.ExpenseNo, false, 0, env.exp},
		"R~P~C~O~A": {ledger.ExpenseInherit, false, env.svcAcc, env.svcAcc},
	}
	for code, w := range want {
		g := got[code]
		if g.ID == 0 {
			t.Errorf("group %s not found in %v", code, got)
			continue
		}
		if g.ExpenseOnPurchase != w.own || g.ExpenseOnPurchaseEffective != w.eff || g.ExpenseAccount.ID != w.acc || g.ExpenseAccountEffective.ID != w.accEff {
			t.Errorf("%s: own %d, effective %v, account %d, effective account %d; want %+v", code, g.ExpenseOnPurchase,
				g.ExpenseOnPurchaseEffective, g.ExpenseAccount.ID, g.ExpenseAccountEffective.ID, w)
		}
	}
	// Признак и счет сохраняются при изменении и сбрасываются в «наследовать».
	upd, vs, err := env.svc.UpdateItemGroup(env.ctx, acc2.ID, ledger.ItemGroupInput{Parent: off.ID, Code: "A", Name: "A", ExpenseOnPurchase: ledger.ExpenseYes})
	if err != nil || len(vs) > 0 || upd.ExpenseOnPurchase != ledger.ExpenseYes || !upd.ExpenseOnPurchaseEffective || upd.ExpenseAccount.ID != 0 ||
		upd.ExpenseAccountEffective.ID != env.exp {
		t.Errorf("update: %+v, %v, %v", upd, vs, err)
	}
	// Значения по умолчанию товара из потомка наследуют «сразу в расход» у предка; признак строки хранится как
	// передан, а счет расходов берется у предка.
	item := env.goods(child.ID, "Inherited").ID
	if d, err := env.svc.ResolvePurchDefaults(env.ctx, 0, []ledger.ItemID{item}); err != nil || !d.Items[0].ExpenseOnPurchase {
		t.Errorf("inherited defaults = %+v, err = %v", d, err)
	}
	p := env.newP(env.in(ledger.PurchLineInput{ItemID: item, Qty: 1, Amount: 10, AccountID: env.usd2}))
	if p.Lines[0].Expensed || p.Lines[0].ExpenseAccount.ID != env.exp {
		t.Errorf("line without the flag: %+v", p.Lines[0])
	}
	p = env.newP(env.in(ledger.PurchLineInput{ItemID: item, Qty: 1, Amount: 10, AccountID: env.usd2, Expensed: true}))
	if !p.Lines[0].Expensed || p.Lines[0].ExpenseAccount.ID != env.exp {
		t.Errorf("inherited line values: %+v", p.Lines[0])
	}
	// Нарушения: неизвестный, виртуальный и торговый счет, недопустимый признак.
	for name, tc := range map[string]struct {
		in   ledger.ItemGroupInput
		want [][2]string
	}{
		"unknown": {ledger.ItemGroupInput{Code: "X1", Name: "X", ExpenseAccount: 9999}, [][2]string{{"expense_account_id", "error.item_group_expense_account_unknown"}}},
		"virtual": {ledger.ItemGroupInput{Code: "X2", Name: "X", ExpenseAccount: ledger.AccountID(env.virtualAccount())}, [][2]string{{"expense_account_id", "error.item_group_expense_account_invalid"}}},
		"trading": {ledger.ItemGroupInput{Code: "X3", Name: "X", ExpenseAccount: ledger.AccountID(env.tradingAccount())}, [][2]string{{"expense_account_id", "error.item_group_expense_account_invalid"}}},
		"mode":    {ledger.ItemGroupInput{Code: "X4", Name: "X", ExpenseOnPurchase: 7}, [][2]string{{"expense_on_purchase", "error.item_group_expense_on_purchase_invalid"}}},
	} {
		if _, vs, err := env.svc.CreateItemGroup(env.ctx, tc.in); err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: %v, %v, want %v", name, pairsOf(vs), err, tc.want)
		}
	}
}

// Счета, склады, номенклатура и контрагент, использованные в закупке, помечаются как используемые.
func TestPurchMarksReferencesAsUsed(t *testing.T) {
	env := newPurchEnv(t)
	env.newP(env.in(env.goodsLine(1, 10)))
	accs := env.accounts()
	if !accs["ASSET"].HasOperations || !accs["ASSET2"].HasOperations || accs["EXP"].HasOperations {
		t.Errorf("account usage: ASSET %v, ASSET2 %v, EXP %v", accs["ASSET"].HasOperations, accs["ASSET2"].HasOperations, accs["EXP"].HasOperations)
	}
	locs, err := env.svc.ListLocations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range locs {
		if l.ID == ledger.LocationID(env.loc) && !l.HasOperations {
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
		ledger.KeyPurchAccountRequired, ledger.KeyPurchLineAccountRequired, ledger.KeyPurchItemUnknown, ledger.KeyPurchPosted,
		ledger.KeyPurchAlreadyPosted, ledger.KeyPurchNotPosted, ledger.KeyPurchLinesRequired, ledger.KeyPurchQtyInvalid,
		ledger.KeyPurchQtyRequired, ledger.KeyPurchAmountInvalid, ledger.KeyPurchLinesCurrencyMixed, ledger.KeyPurchAmountSumRequired,
		ledger.KeyPurchAccountsSame, ledger.KeyPurchExpenseAccountRequired, ledger.KeyItemGroupExpenseAccountUnknown,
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
