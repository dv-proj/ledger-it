package database

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// latestSchemaVersion - номер последней миграции схемы.
const latestSchemaVersion = 28

// itemEnv создает БД на английском языке с одной группой "GOODS", местом хранения MAIN (из начальных данных) и
// возвращает окружение; номенклатура и остатки добавляются тестами.
func itemEnv(t *testing.T) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	return env
}

// createGroup создает группу номенклатуры верхнего уровня.
func (e *testEnv) createGroup(code string) ledger.ItemGroup {
	e.t.Helper()
	g, vs, err := e.svc.CreateItemGroup(e.ctx, ledger.ItemGroupInput{Code: ledger.ItemGroupCode(code), Name: code})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create item group %s: %v, %v", code, vs, err)
	}
	return g
}

// unitByCode возвращает id единицы измерения по коду.
func (e *testEnv) unitByCode(code string) ledger.UnitID {
	e.t.Helper()
	return ledger.UnitID(e.queryInt(`SELECT id FROM unit WHERE code = ?`, code))
}

// mainLocation возвращает id места хранения по умолчанию.
func (e *testEnv) mainLocation() ledger.LocationID {
	e.t.Helper()
	return ledger.LocationID(e.queryInt(`SELECT id FROM location WHERE code = 'MAIN'`))
}

// createItem создает номенклатуру и проверяет отсутствие нарушений.
func (e *testEnv) createItem(in ledger.ItemInput) ledger.Item {
	e.t.Helper()
	it, vs, err := e.svc.CreateItem(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create item %+v: %v, %v", in, vs, err)
	}
	return it
}

// goods создает группу, обычную номенклатуру в штуках и возвращает ее.
func (e *testEnv) goods(group ledger.ItemGroupID, name string) ledger.Item {
	e.t.Helper()
	return e.createItem(ledger.ItemInput{Group: group, Name: name, Type: ledger.ItemTypeItem, Unit: e.unitByCode("pcs")})
}

// stockAccount возвращает обычный счет остатков в валюте cur (создает при первом обращении): остатки тестов,
// которым счет безразличен, лежат на нем.
func (e *testEnv) stockAccount(cur string) ledger.AccountID {
	e.t.Helper()
	code := "ST" + cur
	if id := e.queryInt(`SELECT ifnull((SELECT id FROM ledger_accounts WHERE full_code = ?), 0)`, code); id != 0 {
		return ledger.AccountID(id)
	}
	return e.createOK(ledger.AccountInput{Code: ledger.AccountCode(code), Name: "Stock " + cur,
		Currency: ledger.CurrencyID(cur), Kind: ledger.KindAssets}).ID
}

// putStock добавляет остаток напрямую в БД (API остатков только читает). Склад без счета сначала привязывается к
// счету остатков валюты cur; склад со счетом другой валюты - ошибка теста.
func (e *testEnv) putStock(item ledger.ItemID, loc ledger.LocationID, cur string, qty, amount int64) error {
	e.t.Helper()
	locCur := e.queryStr(`SELECT ifnull((SELECT a.currency_id FROM location l JOIN ledger_accounts a ON a.id = l.account_id
	  WHERE l.id = ?), '')`, int64(loc))
	switch locCur {
	case "":
		if err := e.exec(`UPDATE location SET account_id = ? WHERE id = ?`, int64(e.stockAccount(cur)), int64(loc)); err != nil {
			return err
		}
	case cur:
	default:
		e.t.Fatalf("location %d holds stock in %s, not in %s", loc, locCur, cur)
	}
	return e.exec(`INSERT INTO item_stocks (item_id, location_id, qty, amount) VALUES (?, ?, ?, ?)`,
		int64(item), int64(loc), qty, amount)
}

// virtualAccount создает счет итога (виртуальный, не торговый) вида kind в USD.
func (e *testEnv) virtualAccount(code string, kind ledger.KindID) ledger.AccountID {
	e.t.Helper()
	id := e.createOK(ledger.AccountInput{Code: ledger.AccountCode(code), Name: "Total " + code, Currency: "USD", Kind: kind}).ID
	if err := e.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(id)); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestItemSeedsOnCreate(t *testing.T) {
	for _, tt := range []struct {
		lang      string
		location  string
		units     string
		itemTypes string
	}{
		{"en_US", "Main", "h=h/100,kg=kg/1000,l=l/1000,pcs=pcs/1", "item=item,service=service"},
		{"ru_RU", "Основной", "h=час/100,kg=кг/1000,l=л/1000,pcs=шт/1", "item=номенклатура,service=услуга"},
	} {
		t.Run(tt.lang, func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			p.Language = i18n.Lang(tt.lang)
			env.create("a.ledgerit", p, Options{})
			if got := env.queryStr(`SELECT name FROM location WHERE code = 'MAIN'`); got != tt.location {
				t.Errorf("location name = %q, want %q", got, tt.location)
			}
			if got := env.queryInt(`SELECT count(*) FROM location`); got != 1 {
				t.Errorf("locations = %d, want 1", got)
			}
			if got := env.queryStr(`SELECT group_concat(code || '=' || name || '/' || denom) FROM (SELECT * FROM unit ORDER BY code)`); got != tt.units {
				t.Errorf("units = %q, want %q", got, tt.units)
			}
			if got := env.queryStr(`SELECT group_concat(id || '=' || label) FROM (SELECT * FROM item_type ORDER BY sort_order)`); got != tt.itemTypes {
				t.Errorf("item types = %q, want %q", got, tt.itemTypes)
			}
		})
	}
}

func TestListItemTypes(t *testing.T) {
	env := itemEnv(t)
	got, err := env.svc.ListItemTypes(env.ctx)
	want := []ledger.ItemType{{ID: "item", Label: "item"}, {ID: "service", Label: "service"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("item types = %v, err = %v, want %v", got, err, want)
	}
	if err = env.exec(`UPDATE item_type SET sort_order = 500 WHERE id = 'item'`); err != nil {
		t.Fatal(err)
	}
	if got, err = env.svc.ListItemTypes(env.ctx); err != nil || got[0].ID != "service" {
		t.Errorf("item types after reorder = %v, err = %v", got, err)
	}
}

// Повторное открытие БД не дублирует начальные данные и возвращает удаленные значения перечисления, но не
// воскрешает удаленные пользователем места хранения и единицы.
func TestItemSeedsOnReopenAreIdempotent(t *testing.T) {
	env := itemEnv(t)
	if err := env.exec(`DELETE FROM unit WHERE code = 'kg'`); err != nil {
		t.Fatal(err)
	}
	if err := env.exec(`DELETE FROM item_type WHERE id = 'service'`); err != nil {
		t.Fatal(err)
	}
	if err := env.exec(`DELETE FROM location`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := env.svc.Close(); err != nil {
			t.Fatal(err)
		}
		if err := env.svc.Open(env.ctx, env.path("a.ledgerit"), Options{}); err != nil {
			t.Fatal(err)
		}
		if got := env.queryInt(`SELECT count(*) FROM item_type`); got != 2 {
			t.Errorf("item types = %d, want 2", got)
		}
		if got := env.queryInt(`SELECT count(*) FROM unit`); got != 3 {
			t.Errorf("units = %d, want 3 (deleted unit must stay deleted)", got)
		}
		if got := env.queryInt(`SELECT count(*) FROM location`); got != 0 {
			t.Errorf("locations = %d, want 0", got)
		}
	}
}

// createV15 создает БД схемы предыдущей версии (без номенклатуры) с настройками на русском языке.
func (e *testEnv) createV15(name string) Path {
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
	if _, err = p.UpTo(e.ctx, 15); err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA user_version = 15")
	mustExecDB(e.t, e, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('RUB', 'р', 'Рубль', 100)`)
	mustExecDB(e.t, e, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'RUB', 'ru_RU', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	return path
}

func TestOpenPreviousSchemaAddsItems(t *testing.T) {
	env := newTestEnv(t)
	path := env.createV15("old.ledgerit")
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(`SELECT group_concat(id || '=' || label) FROM (SELECT * FROM item_type ORDER BY sort_order)`); got !=
		"item=номенклатура,service=услуга" {
		t.Errorf("item types = %q", got)
	}
	if got := env.queryStr(`SELECT group_concat(code || '=' || name) FROM (SELECT * FROM unit ORDER BY code)`); got !=
		"h=час,kg=кг,l=л,pcs=шт" {
		t.Errorf("units = %q", got)
	}
	if got := env.queryStr(`SELECT code || '=' || name FROM location`); got != "MAIN=Основной" {
		t.Errorf("location = %q", got)
	}
	// Повторное открытие ничего не дублирует.
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if env.queryInt(`SELECT count(*) FROM unit`) != 4 || env.queryInt(`SELECT count(*) FROM location`) != 1 ||
		env.queryInt(`SELECT count(*) FROM item_type`) != 2 {
		t.Error("seeds were duplicated on reopen")
	}
}

// Открытие пустого файла не добавляет начальные данные (настроек, а значит и языка, нет).
func TestOpenEmptyFileHasNoItemSeeds(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("empty.ledgerit")
	if err := os.WriteFile(string(path), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt(`SELECT (SELECT count(*) FROM unit) + (SELECT count(*) FROM location) + (SELECT count(*) FROM item_type)`); got != 0 {
		t.Errorf("seed rows = %d, want 0", got)
	}
}

func TestItemTablesAreStrictWithForeignKeyIndexes(t *testing.T) {
	env := itemEnv(t)
	for _, table := range []string{"location", "item_group", "item_type", "unit", "item", "item_stocks"} {
		if env.queryInt(`SELECT strict FROM pragma_table_list WHERE name = ?`, table) != 1 {
			t.Errorf("table %s is not STRICT", table)
		}
	}
	// У каждого внешнего ключа первый столбец индекса совпадает со столбцом ключа.
	for _, table := range []string{"item", "item_stocks"} {
		missing := env.queryStr(`SELECT ifnull(group_concat(f."from"), '') FROM pragma_foreign_key_list(?) f
		  WHERE NOT EXISTS (SELECT 1 FROM pragma_index_list(?) il, pragma_index_info(il.name) ii
		                     WHERE ii.seqno = 0 AND ii.name = f."from")`, table, table)
		if missing != "" {
			t.Errorf("%s: foreign key columns without an index: %s", table, missing)
		}
	}
}

func TestItemSchemaChecks(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	it := env.goods(g.ID, "Pen")
	loc := env.mainLocation()
	tests := []struct {
		name string
		q    string
		args []any
		want string
	}{
		{"location empty code", `INSERT INTO location (code, name) VALUES ('', 'x')`, nil, "CHECK"},
		{"location code with separator", `INSERT INTO location (code, name) VALUES ('A~B', 'x')`, nil, "CHECK"},
		{"location empty name", `INSERT INTO location (code, name) VALUES ('X', '')`, nil, "CHECK"},
		{"location duplicate code", `INSERT INTO location (code, name) VALUES ('MAIN', 'x')`, nil, "UNIQUE"},
		{"location duplicate name", `INSERT INTO location (code, name) VALUES ('X', 'Main')`, nil, "UNIQUE"},
		{"unit zero denom", `INSERT INTO unit (code, name, denom) VALUES ('x', 'x', 0)`, nil, "CHECK"},
		{"unit empty code", `INSERT INTO unit (code, name, denom) VALUES ('', 'x', 1)`, nil, "CHECK"},
		{"unit duplicate code", `INSERT INTO unit (code, name, denom) VALUES ('pcs', 'x', 1)`, nil, "UNIQUE"},
		{"item empty sku", `INSERT INTO item (item_group_id, sku, name, item_type_id, unit_id) VALUES (?, '', 'x', 'item', 1)`,
			[]any{int64(g.ID)}, "CHECK"},
		{"item empty name", `INSERT INTO item (item_group_id, name, item_type_id, unit_id) VALUES (?, '', 'item', 1)`,
			[]any{int64(g.ID)}, "CHECK"},
		{"item duplicate name in group", `INSERT INTO item (item_group_id, name, item_type_id, unit_id) VALUES (?, 'Pen', 'item', 1)`,
			[]any{int64(g.ID)}, "UNIQUE"},
		{"item unknown group", `INSERT INTO item (item_group_id, name, item_type_id, unit_id) VALUES (999, 'x', 'item', 1)`, nil, "FOREIGN KEY"},
		{"item unknown type", `INSERT INTO item (item_group_id, name, item_type_id, unit_id) VALUES (?, 'x', 'other', 1)`,
			[]any{int64(g.ID)}, "FOREIGN KEY"},
		{"item unknown unit", `INSERT INTO item (item_group_id, name, item_type_id, unit_id) VALUES (?, 'x', 'item', 999)`,
			[]any{int64(g.ID)}, "FOREIGN KEY"},
		{"stock negative qty", `INSERT INTO item_stocks VALUES (?, ?, -1, 0)`, []any{int64(it.ID), int64(loc)}, "CHECK"},
		{"stock negative amount", `INSERT INTO item_stocks VALUES (?, ?, 1, -1)`, []any{int64(it.ID), int64(loc)}, "CHECK"},
		{"stock amount without qty", `INSERT INTO item_stocks VALUES (?, ?, 0, 5)`, []any{int64(it.ID), int64(loc)}, "CHECK"},
		{"stock unknown location", `INSERT INTO item_stocks VALUES (?, 999, 1, 1)`, []any{int64(it.ID)}, "FOREIGN KEY"},
		{"stock unknown item", `INSERT INTO item_stocks VALUES (999, ?, 1, 1)`, []any{int64(loc)}, "FOREIGN KEY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := env.exec(tt.q, tt.args...); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %s", err, tt.want)
			}
		})
	}
	// Допустимые значения принимаются, дубль первичного ключа - нет.
	if err := env.putStock(it.ID, loc, "USD", 0, 0); err != nil {
		t.Errorf("zero stock: %v", err)
	}
	if err := env.putStock(it.ID, loc, "USD", 1, 1); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Errorf("duplicate stock key: err = %v", err)
	}
}

func TestItemStocksTriggers(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	loc := env.mainLocation()
	svc := env.createItem(ledger.ItemInput{Group: g.ID, Name: "Repair", Type: ledger.ItemTypeService, Unit: env.unitByCode("h")})
	goods := env.goods(g.ID, "Pen")
	if err := env.putStock(svc.ID, loc, "USD", 1, 1); err == nil || !strings.Contains(err.Error(), "stock of a service") {
		t.Errorf("insert for a service: err = %v", err)
	}
	if err := env.putStock(goods.ID, loc, "USD", 5, 50); err != nil {
		t.Fatal(err)
	}
	if err := env.exec(`UPDATE item_stocks SET item_id = ?`, int64(svc.ID)); err == nil || !strings.Contains(err.Error(), "stock of a service") {
		t.Errorf("move stock to a service: err = %v", err)
	}
	if err := env.exec(`UPDATE item SET item_type_id = 'service' WHERE id = ?`, int64(goods.ID)); err == nil ||
		!strings.Contains(err.Error(), "with stock a service") {
		t.Errorf("make an item with stock a service: err = %v", err)
	}
	// Без остатков тип менять можно.
	if err := env.exec(`DELETE FROM item_stocks`); err != nil {
		t.Fatal(err)
	}
	if err := env.exec(`UPDATE item SET item_type_id = 'service' WHERE id = ?`, int64(goods.ID)); err != nil {
		t.Errorf("make an item without stock a service: %v", err)
	}
}

func TestItemForeignKeysRestrictDeletes(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	loc := env.mainLocation()
	it := env.goods(g.ID, "Pen")
	if err := env.putStock(it.ID, loc, "EUR", 1, 1); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DELETE FROM item WHERE id = ` + itoa(int64(it.ID)),
		`DELETE FROM location WHERE id = ` + itoa(int64(loc)),
		`DELETE FROM unit WHERE code = 'pcs'`,
		`DELETE FROM item_group WHERE id = ` + itoa(int64(g.ID)),
		`DELETE FROM item_type WHERE id = 'item'`,
	} {
		if err := env.exec(q); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
			t.Errorf("%s: err = %v, want FOREIGN KEY", q, err)
		}
	}
}

func TestItemNoDatabase(t *testing.T) {
	svc, ctx := New(), context.Background()
	check := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, ErrNoDatabase) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	_, err := svc.ListLocations(ctx)
	check("ListLocations", err)
	_, _, err = svc.CreateLocation(ctx, ledger.LocationInput{})
	check("CreateLocation", err)
	_, _, err = svc.UpdateLocation(ctx, 1, ledger.LocationInput{})
	check("UpdateLocation", err)
	_, err = svc.DeleteLocation(ctx, 1)
	check("DeleteLocation", err)
	_, err = svc.ListUnits(ctx)
	check("ListUnits", err)
	_, _, err = svc.CreateUnit(ctx, ledger.UnitInput{})
	check("CreateUnit", err)
	_, _, err = svc.UpdateUnit(ctx, 1, ledger.UnitInput{})
	check("UpdateUnit", err)
	_, err = svc.DeleteUnit(ctx, 1)
	check("DeleteUnit", err)
	_, err = svc.ListItemGroups(ctx)
	check("ListItemGroups", err)
	_, _, err = svc.CreateItemGroup(ctx, ledger.ItemGroupInput{})
	check("CreateItemGroup", err)
	_, _, err = svc.UpdateItemGroup(ctx, 1, ledger.ItemGroupInput{})
	check("UpdateItemGroup", err)
	_, err = svc.DeleteItemGroup(ctx, 1)
	check("DeleteItemGroup", err)
	_, err = svc.ListItems(ctx, ledger.ItemFilter{})
	check("ListItems", err)
	_, err = svc.ListItemTypes(ctx)
	check("ListItemTypes", err)
	_, _, err = svc.CreateItem(ctx, ledger.ItemInput{})
	check("CreateItem", err)
	_, _, err = svc.UpdateItem(ctx, 1, ledger.ItemInput{})
	check("UpdateItem", err)
	_, err = svc.DeleteItem(ctx, 1)
	check("DeleteItem", err)
	_, err = svc.ListItemStocks(ctx, ledger.ItemStockFilter{})
	check("ListItemStocks", err)
}

// Счета расходов, дохода и себестоимости группы могут быть виртуальными (счет итога с субсчетами валют), но не
// торговыми; триггеры БД повторяют запрет торгового счета, в том числе при смене вида счета группы.
func TestItemGroupAccountsVirtualAllowedTradingNot(t *testing.T) {
	env := batchEnv(t)
	virtual, trading := env.virtualAccount("QVIRT", ledger.KindExpenses), env.accountID(cTradingOf("USD"))
	food := env.createOK(ledger.AccountInput{Code: "QEXP", Name: "Q expenses", Currency: "USD", Kind: ledger.KindExpenses}).ID
	g, vs, err := env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "V", Name: "Virtual", ExpenseAccount: virtual,
		IncomeAccount: virtual, CostAccount: virtual})
	if err != nil || len(vs) > 0 || g.ExpenseAccount.ID != virtual || g.IncomeAccount.ID != virtual || g.CostAccount.ID != virtual {
		t.Fatalf("virtual accounts: %+v, %v, %v", g, vs, err)
	}
	_, vs, err = env.svc.CreateItemGroup(env.ctx, ledger.ItemGroupInput{Code: "T", Name: "Trading", ExpenseAccount: trading,
		IncomeAccount: trading, CostAccount: trading})
	want := [][2]string{{"expense_account_id", ledger.KeyItemGroupExpenseAccountInvalid},
		{"income_account_id", ledger.KeyItemGroupIncomeAccountInvalid}, {"cost_account_id", ledger.KeyItemGroupCostAccountInvalid}}
	if err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("trading accounts: %v, %v, want %v", violationPairs(vs), err, want)
	}
	for _, col := range []string{"expense_account_id", "income_account_id", "cost_account_id"} {
		if err = env.exec(`UPDATE item_group SET `+col+` = ? WHERE id = ?`, int64(trading), int64(g.ID)); err == nil ||
			!strings.Contains(err.Error(), "trading account") {
			t.Errorf("raw update of %s to a trading account: err = %v", col, err)
		}
	}
	// Обычный счет группы не становится торговым.
	if _, vs, err = env.svc.UpdateItemGroup(env.ctx, g.ID, ledger.ItemGroupInput{Code: "V", Name: "Virtual",
		ExpenseAccount: food}); err != nil || len(vs) > 0 {
		t.Fatalf("update: %v, %v", vs, err)
	}
	if err = env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ?`, int64(food)); err == nil ||
		!strings.Contains(err.Error(), "item group account") {
		t.Errorf("make a group account trading: err = %v", err)
	}
}
