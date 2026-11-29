package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

func TestListLocationsByCode(t *testing.T) {
	env := itemEnv(t)
	for _, in := range []ledger.LocationInput{{Code: "B", Name: "Warehouse B"}, {Code: "A", Name: "Warehouse A"}} {
		if _, vs, err := env.svc.CreateLocation(env.ctx, in); err != nil || len(vs) > 0 {
			t.Fatalf("create %+v: %v, %v", in, vs, err)
		}
	}
	list, err := env.svc.ListLocations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, l := range list {
		codes = append(codes, l.Code)
	}
	if want := []string{"A", "B", "MAIN"}; !reflect.DeepEqual(codes, want) {
		t.Errorf("codes = %v, want %v", codes, want)
	}
}

func TestCreateUpdateLocation(t *testing.T) {
	env := itemEnv(t)
	l, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "  Warehouse  "})
	if err != nil || len(vs) > 0 || l.ID == 0 || l.Code != "WH" || l.Name != "Warehouse" || l.HasStocks {
		t.Fatalf("create: %+v, %v, %v", l, vs, err)
	}
	l, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Warehouse 2"})
	if err != nil || len(vs) > 0 || l.Code != "WH2" || l.Name != "Warehouse 2" {
		t.Fatalf("update: %+v, %v, %v", l, vs, err)
	}
	// Сохранение без изменений не конфликтует само с собой.
	if _, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Warehouse 2"}); err != nil || len(vs) > 0 {
		t.Errorf("update without changes: %v, %v", vs, err)
	}
	if _, _, err = env.svc.UpdateLocation(env.ctx, 999, ledger.LocationInput{Code: "X", Name: "x"}); !errors.Is(err, ErrLocationNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
	if _, _, err = env.svc.UpdateLocation(env.ctx, 0, ledger.LocationInput{Code: "X", Name: "x"}); !errors.Is(err, ErrLocationNotFound) {
		t.Errorf("update id 0: err = %v", err)
	}
}

func TestLocationViolations(t *testing.T) {
	env := itemEnv(t)
	tests := []struct {
		name string
		in   ledger.LocationInput
		want [][2]string
	}{
		{"empty code", ledger.LocationInput{Code: "", Name: "n"}, [][2]string{{"code", "error.location_code_invalid"}}},
		{"code with separator", ledger.LocationInput{Code: "A~B", Name: "n"}, [][2]string{{"code", "error.location_code_invalid"}}},
		{"code with edge spaces", ledger.LocationInput{Code: " A", Name: "n"}, [][2]string{{"code", "error.location_code_invalid"}}},
		{"empty name", ledger.LocationInput{Code: "X", Name: " "}, [][2]string{{"name", "error.location_name_required"}}},
		{"duplicate code", ledger.LocationInput{Code: "MAIN", Name: "n"}, [][2]string{{"code", "error.location_code_duplicate"}}},
		{"duplicate name", ledger.LocationInput{Code: "X", Name: "Main"}, [][2]string{{"name", "error.location_name_duplicate"}}},
		{"all at once", ledger.LocationInput{Code: "MAIN", Name: "Main"},
			[][2]string{{"code", "error.location_code_duplicate"}, {"name", "error.location_name_duplicate"}}},
		{"invalid code and empty name", ledger.LocationInput{}, [][2]string{{"code", "error.location_code_invalid"},
			{"name", "error.location_name_required"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.queryInt(`SELECT count(*) FROM location`)
			_, vs, err := env.svc.CreateLocation(env.ctx, tt.in)
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("violations = %v, err = %v, want %v", violationPairs(vs), err, tt.want)
			}
			if env.queryInt(`SELECT count(*) FROM location`) != before {
				t.Error("a rejected location must not be saved")
			}
		})
	}
	// Изменение: нарушения те же, ничего не меняется.
	l, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse"})
	_, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "MAIN", Name: "Main"})
	if err != nil || len(vs) != 2 {
		t.Fatalf("update violations = %v, err = %v", vs, err)
	}
	if got := env.queryStr(`SELECT code || '/' || name FROM location WHERE id = ?`, int64(l.ID)); got != "WH/Warehouse" {
		t.Errorf("location after a rejected update = %q", got)
	}
}

func TestDeleteLocation(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	it := env.goods(g.ID, "Pen")
	used, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "USED", Name: "Used"})
	free, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "FREE", Name: "Free"})
	if err := env.putStock(it.ID, used.ID, "USD", 0, 0); err != nil { // даже нулевая строка остатка
		t.Fatal(err)
	}
	if list, _ := env.svc.ListLocations(env.ctx); !hasStocksOf(list, "USED") || hasStocksOf(list, "FREE") {
		t.Errorf("has_stocks flags are wrong: %+v", list)
	}
	vs, err := env.svc.DeleteLocation(env.ctx, used.ID)
	if err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.location_has_stocks"}}) {
		t.Errorf("delete used: %v, %v", vs, err)
	}
	if vs, err = env.svc.DeleteLocation(env.ctx, free.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete free: %v, %v", vs, err)
	}
	if _, err = env.svc.DeleteLocation(env.ctx, free.ID); !errors.Is(err, ErrLocationNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
}

func hasStocksOf(list []ledger.Location, code string) bool {
	for _, l := range list {
		if l.Code == code {
			return l.HasStocks
		}
	}
	return false
}

// locationEnv - БД с тестовым планом счетов и номенклатурой для проверок счета склада.
func locationEnv(t *testing.T) (*testEnv, ledger.Item) {
	t.Helper()
	env := batchEnv(t)
	return env, env.goods(env.createGroup("G").ID, "Pen")
}

func TestCreateUpdateLocationAccount(t *testing.T) {
	env, _ := locationEnv(t)
	goods, materials := env.accountID(cGoods), env.accountID(cMaterials)
	l, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: goods})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: %v, %v", vs, err)
	}
	if l.Account.ID != goods || l.Account.FullCode != cGoods || l.Account.Name == "" || l.Currency.ID != "USD" ||
		l.Currency.Denom != 100 {
		t.Errorf("created location = %+v", l)
	}
	// Без остатков счет меняется и снимается.
	if l, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse",
		Account: materials}); err != nil || len(vs) > 0 || l.Account.ID != materials {
		t.Errorf("change account: %+v, %v, %v", l, vs, err)
	}
	if l, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse"}); err != nil ||
		len(vs) > 0 || l.Account.ID != 0 || l.Currency.ID != "" {
		t.Errorf("clear account: %+v, %v, %v", l, vs, err)
	}
	// Несколько складов на одном счете.
	if _, vs, err = env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH3", Name: "Warehouse 3",
		Account: goods}); err != nil || len(vs) > 0 {
		t.Errorf("second location on the same account: %v, %v", vs, err)
	}
	// Список возвращает счет и валюту.
	list, err := env.svc.ListLocations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.Code == "WH3" && (x.Account.ID != goods || x.Currency.ID != "USD") {
			t.Errorf("listed location = %+v", x)
		}
	}
}

func TestLocationAccountViolations(t *testing.T) {
	env, _ := locationEnv(t)
	virtual, trading := env.virtualAccount("QVIRT", ledger.KindAssets), env.accountID(cTradingOf("USD"))
	tests := []struct {
		name    string
		account ledger.AccountID
		want    [][2]string
		id      ledger.AccountID
	}{
		{"unknown", 99999, [][2]string{{"account_id", ledger.KeyLocationAccountUnknown}}, 99999},
		{"virtual", virtual, [][2]string{{"account_id", ledger.KeyLocationAccountInvalid}}, virtual},
		{"trading", trading, [][2]string{{"account_id", ledger.KeyLocationAccountInvalid}}, trading},
		{"group of trading accounts", env.accountID(cTrading), [][2]string{{"account_id", ledger.KeyLocationAccountInvalid}},
			env.accountID(cTrading)},
	}
	l, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse"})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.queryInt(`SELECT count(*) FROM location`)
			_, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "X", Name: "x", Account: tt.account})
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) || vs[0].Params["id"] != itoa(int64(tt.id)) {
				t.Errorf("create: %v, %v, want %v", vs, err, tt.want)
			}
			if env.queryInt(`SELECT count(*) FROM location`) != before {
				t.Error("a rejected location must not be saved")
			}
			_, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: tt.account})
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("update: %v, %v, want %v", vs, err, tt.want)
			}
			if got := env.queryInt(`SELECT ifnull(account_id, 0) FROM location WHERE id = ?`, int64(l.ID)); got != 0 {
				t.Errorf("account after a rejected update = %d", got)
			}
		})
	}
	// Триггеры БД повторяют запрет виртуального и торгового счета.
	for name, id := range map[string]ledger.AccountID{"virtual": virtual, "trading": trading} {
		if err := env.exec(`INSERT INTO location (code, name, account_id) VALUES ('RAW', 'Raw', ?)`, int64(id)); err == nil ||
			!strings.Contains(err.Error(), "virtual or trading account as a location account") {
			t.Errorf("raw insert with a %s account: err = %v", name, err)
		}
		if err := env.exec(`UPDATE location SET account_id = ? WHERE id = ?`, int64(id), int64(l.ID)); err == nil ||
			!strings.Contains(err.Error(), "virtual or trading account as a location account") {
			t.Errorf("raw update to a %s account: err = %v", name, err)
		}
	}
}

// Пока у склада есть остатки (даже нулевая строка), его счет не меняется и не снимается - ни через приложение, ни
// прямым UPDATE; остальные поля менять можно.
func TestLocationAccountLockedByStock(t *testing.T) {
	env, pen := locationEnv(t)
	goods, materials := env.accountID(cGoods), env.accountID(cMaterials)
	l, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: goods})
	if err := env.putStock(pen.ID, l.ID, "USD", 0, 0); err != nil {
		t.Fatal(err)
	}
	for name, acc := range map[string]ledger.AccountID{"change": materials, "clear": 0} {
		_, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: acc})
		if err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"account_id", ledger.KeyLocationAccountLocked}}) {
			t.Errorf("%s: %v, %v", name, vs, err)
		}
	}
	if got, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Renamed",
		Account: goods}); err != nil || len(vs) > 0 || got.Name != "Renamed" || got.Account.ID != goods {
		t.Errorf("rename with stock: %+v, %v, %v", got, vs, err)
	}
	for _, acc := range []any{int64(materials), nil} {
		if err := env.exec(`UPDATE location SET account_id = ? WHERE id = ?`, acc, int64(l.ID)); err == nil ||
			!strings.Contains(err.Error(), "location with stock") {
			t.Errorf("raw update to %v: err = %v", acc, err)
		}
	}
	if got := env.queryInt(`SELECT account_id FROM location WHERE id = ?`, int64(l.ID)); got != int64(goods) {
		t.Errorf("account = %d, want %d", got, goods)
	}
	// Без остатков счет снова меняется.
	if err := env.exec(`DELETE FROM item_stocks WHERE location_id = ?`, int64(l.ID)); err != nil {
		t.Fatal(err)
	}
	if _, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Renamed",
		Account: materials}); err != nil || len(vs) > 0 {
		t.Errorf("change without stock: %v, %v", vs, err)
	}
}

// createV27 создает БД схемы 27 (до счета склада) с остатком, группой со счетом учета по умолчанию, закупкой, продажей
// и складскими журналами со счетами строк.
func (e *testEnv) createV27(name string) Path {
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
	if _, err = p.UpTo(e.ctx, 27); err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA user_version = 27")
	for _, q := range []string{
		`INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`,
		`INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator, date_format, time_format,
		  decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'en_US', ':', 'YYYY.MM.DD', 'hh:mm:ss', ',')`,
		`INSERT INTO account_kind (id, name, sort_order) VALUES ('assets', 'Assets', 10), ('expenses', 'Expenses', 50)`,
		`INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id)
		  VALUES (1, 1, 2, 0, 'G', 'G', 'Goods', 'USD', 0, 'assets'), (2, 3, 4, 0, 'E', 'E', 'Expenses', 'USD', 0, 'expenses'),
		  (3, 5, 6, 0, 'C', 'C', 'Cash', 'USD', 0, 'assets')`,
		`INSERT INTO item_type (id, label, sort_order) VALUES ('item', 'item', 10), ('service', 'service', 20)`,
		`INSERT INTO invent_operation (id, label, sort_order, sign_mode) VALUES ('income', 'Income', 10, 'positive'),
		  ('writeoff', 'Write-off', 20, 'negative'), ('transfer', 'Transfer', 30, 'positive'), ('correction', 'Correction', 40, 'signed')`,
		`INSERT INTO unit (id, code, name, denom) VALUES (1, 'pcs', 'pcs', 1)`,
		`INSERT INTO location (id, code, name) VALUES (1, 'MAIN', 'Main'), (2, 'WH', 'Warehouse')`,
		`INSERT INTO item_group (id, lft, rgt, level, code, full_code, name, default_ledger_account_id, expense_account_id)
		  VALUES (1, 1, 2, 0, 'G', 'G', 'Goods', 1, 2)`,
		`INSERT INTO item (id, item_group_id, name, item_type_id, unit_id) VALUES (1, 1, 'Pen', 'item', 1)`,
		`INSERT INTO item_stocks (item_id, location_id, ledger_account_id, currency_id, qty, amount) VALUES (1, 1, 1, 'USD', 5, 500)`,
		`INSERT INTO purch_table (id, date_time, location_id, account_id, currency_id, amount_sum) VALUES (1, 20260105100000, 1, 3, 'USD', 700)`,
		`INSERT INTO purch_line (purch_table_id, item_id, qty, amount, ledger_account_id, currency_id) VALUES (1, 1, 5, 700, 1, 'USD')`,
		`INSERT INTO sales_table (id, date_time, location_id, account_id, currency_id, amount_sum) VALUES (1, 20260106100000, 1, 3, 'USD', 300)`,
		`INSERT INTO sales_line (sales_table_id, item_id, qty, amount, cost, stock_account_id, stock_currency_id, ledger_account_id,
		  currency_id) VALUES (1, 1, 1, 300, 100, 1, 'USD', 2, 'USD')`,
		`INSERT INTO invent_journal (id, date_time, invent_operation_id, to_location_id, from_account_id, from_currency_id,
		  to_account_id, to_currency_id, amount_sum) VALUES (1, 20260107100000, 'income', 1, 2, 'USD', 1, 'USD', 100)`,
		`INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount, ledger_account_id, currency_id) VALUES (1, 1, 1, 100, 1, 'USD')`,
		`INSERT INTO invent_journal (id, date_time, invent_operation_id, from_location_id, from_account_id, from_currency_id,
		  to_account_id, to_currency_id, amount_sum) VALUES (2, 20260108100000, 'writeoff', 1, 1, 'USD', 2, 'USD', -100)`,
		`INSERT INTO invent_journal (id, date_time, invent_operation_id, from_location_id, to_location_id, from_account_id,
		  from_currency_id, to_account_id, to_currency_id) VALUES (3, 20260109100000, 'transfer', 1, 2, 1, 'USD', 1, 'USD')`,
	} {
		mustExecDB(e.t, e, db, q)
	}
	return path
}

// Миграция 28 на БД с данными: остатки отбрасываются (новый ключ - номенклатура и склад), у складов нет счета, счета
// строк документов и счет учета по умолчанию группы удаляются, строки и шапки документов сохраняются; сумма склада
// закупки и продажи равна сумме документа; валюта журнала поступления - валюта прежних счетов, неиспользуемые счета
// журналов обнуляются. Down возвращает прежние столбцы и триггеры, повторный Up проходит.
func TestMigration28OnExistingData(t *testing.T) {
	env := newTestEnv(t)
	path := env.createV27("old.ledgerit")
	// Столбцы сравниваются без порядка: Down добавляет удаленные столбцы в конец таблицы.
	columns := `SELECT group_concat(x, ',') FROM (SELECT m.name || '.' || c.name AS x FROM sqlite_master m,
	  pragma_table_info(m.name) c WHERE m.type = 'table' AND m.name IN ('location', 'item_stocks', 'item_group', 'purch_table',
	  'purch_line', 'sales_table', 'sales_line', 'invent_journal', 'invent_trans') ORDER BY 1)`
	triggers := `SELECT group_concat(name, ',') FROM (SELECT name FROM sqlite_master WHERE type = 'trigger' ORDER BY name)`
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	var columnsBefore, triggersBefore string
	if err = db.QueryRowContext(env.ctx, columns).Scan(&columnsBefore); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(env.ctx, triggers).Scan(&triggersBefore); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	for name, tt := range map[string]struct{ q, want string }{
		"locations":      {`SELECT group_concat(code || '/' || ifnull(account_id, 'N'), ',') FROM (SELECT * FROM location ORDER BY id)`, "MAIN/N,WH/N"},
		"stock columns":  {`SELECT group_concat(name, ',') FROM pragma_table_info('item_stocks')`, "item_id,location_id,qty,amount"},
		"stocks":         {`SELECT count(*) FROM item_stocks`, "0"},
		"group":          {`SELECT full_code || '/' || ifnull(expense_account_id, 'N') FROM item_group`, "G/2"},
		"group columns":  {`SELECT count(*) FROM pragma_table_info('item_group') WHERE name = 'default_ledger_account_id'`, "0"},
		"purchase":       {`SELECT account_id || '/' || amount_sum || '/' || location_amount FROM purch_table`, "3/700/700"},
		"purchase lines": {`SELECT item_id || '/' || qty || '/' || amount || '/' || expensed FROM purch_line`, "1/5/700/0"},
		"purchase line columns": {`SELECT count(*) FROM pragma_table_info('purch_line') WHERE name IN ('ledger_account_id', 'currency_id')`,
			"0"},
		"sale":       {`SELECT account_id || '/' || amount_sum || '/' || location_amount FROM sales_table`, "3/300/300"},
		"sale lines": {`SELECT item_id || '/' || qty || '/' || amount || '/' || cost FROM sales_line`, "1/1/300/100"},
		"sale line columns": {`SELECT count(*) FROM pragma_table_info('sales_line') WHERE name IN ('ledger_account_id', 'currency_id',
		  'stock_account_id', 'stock_currency_id')`, "0"},
		"journals": {`SELECT group_concat(id || ':' || ifnull(currency_id, 'N') || '/' || ifnull(from_account_id, 'N') || '/' ||
		  ifnull(to_account_id, 'N') || '/' || amount_sum, ',') FROM (SELECT * FROM invent_journal ORDER BY id)`,
			"1:USD/2/N/100,2:N/N/2/-100,3:N/N/N/0"},
		"journal lines": {`SELECT item_id || '/' || qty || '/' || amount FROM invent_trans`, "1/1/100"},
		"journal line columns": {`SELECT count(*) FROM pragma_table_info('invent_trans') WHERE name IN ('ledger_account_id', 'currency_id')`,
			"0"},
		"new triggers": {`SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name IN ('location_account_insert',
		  'location_account_update', 'location_account_locked')`, "3"},
	} {
		if got := env.queryStr(tt.q); got != tt.want {
			t.Errorf("%s = %q, want %q", name, got, tt.want)
		}
	}
	// Новые правила работают на перенесенной БД: виртуальный счет группы допустим, торговый счет склада - нет.
	if err = env.exec(`INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, balance,
	  account_kind_id, is_virtual) VALUES (4, 7, 8, 0, 'V', 'V', 'Total', 'USD', 0, 'expenses', 1)`); err != nil {
		t.Fatal(err)
	}
	if err = env.exec(`UPDATE item_group SET expense_account_id = 4 WHERE id = 1`); err != nil {
		t.Errorf("virtual group expense account: %v", err)
	}
	if err = env.exec(`UPDATE location SET account_id = 1 WHERE id = 1`); err != nil {
		t.Errorf("bind a location to an account: %v", err)
	}
	if err = env.exec(`INSERT INTO item_stocks (item_id, location_id, qty, amount) VALUES (1, 1, 1, 10)`); err != nil {
		t.Fatal(err)
	}
	if err = env.exec(`UPDATE location SET account_id = 3 WHERE id = 1`); err == nil || !strings.Contains(err.Error(), "location with stock") {
		t.Errorf("change the account of a location with stock: err = %v", err)
	}
	if err = env.svc.Close(); err != nil {
		t.Fatal(err)
	}

	// Down до 27 и снова Up.
	if db, err = openSQL(env.ctx, string(path)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 27); err != nil {
		t.Fatalf("down: %v", err)
	}
	var columnsAfter, triggersAfter string
	if err = db.QueryRowContext(env.ctx, columns).Scan(&columnsAfter); err != nil || columnsAfter != columnsBefore {
		t.Errorf("columns after Down = %q, %v, want %q", columnsAfter, err, columnsBefore)
	}
	if err = db.QueryRowContext(env.ctx, triggers).Scan(&triggersAfter); err != nil || triggersAfter != triggersBefore {
		t.Errorf("triggers after Down = %q, %v, want %q", triggersAfter, err, triggersBefore)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM purch_line`); got != 1 {
		t.Errorf("purchase lines after Down = %d, want 1", got)
	}
	if _, err = p.UpTo(env.ctx, 28); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
