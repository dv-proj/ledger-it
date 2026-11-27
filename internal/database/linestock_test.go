package database

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// createV16 создает БД схемы предыдущей версии (до номенклатуры в проводках) с одной непроведенной и одной
// проведенной операцией, в каждой по строке.
func (e *testEnv) createV16(name string) Path {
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
	if _, err = p.UpTo(e.ctx, 16); err != nil {
		e.t.Fatal(err)
	}
	mustExecDB(e.t, e, db, "PRAGMA user_version = 16")
	mustExecDB(e.t, e, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(e.t, e, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'en_US', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(e.t, e, db, `INSERT INTO location (code, name) VALUES ('MAIN', 'Main')`)
	mustExecDB(e.t, e, db, `INSERT INTO unit (code, name, denom) VALUES ('pcs', 'pcs', 1)`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_operation (id, label, sort_order) VALUES ('general', 'General', 100)`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_batch (id, date_time, ledger_operation_id, posted) VALUES (1, 20260101000000, 'general', 0)`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (1, 700)`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_batch (id, date_time, ledger_operation_id, posted) VALUES (2, 20260102000000, 'general', 0)`)
	mustExecDB(e.t, e, db, `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (2, 900)`)
	mustExecDB(e.t, e, db, `UPDATE ledger_batch SET posted = 1 WHERE id = 2`)
	return path
}

func TestMigration17AddsLineStockColumns(t *testing.T) {
	env := newTestEnv(t)
	path := env.createV16("old.ledgerit")
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	cols := env.queryStr(`SELECT group_concat(name || ':' || "notnull" || ':' || ifnull(dflt_value, ''), ',')
	  FROM pragma_table_info('ledger_trans') WHERE name IN ('location_id', 'item_id', 'qty')`)
	if cols != "location_id:0:,item_id:0:,qty:1:0" {
		t.Errorf("columns = %q", cols)
	}
	// Существующие строки: места и номенклатуры нет, количество 0.
	if got := env.queryStr(`SELECT group_concat(ifnull(location_id, 'N') || '/' || ifnull(item_id, 'N') || '/' || qty || '/' || amount)
	  FROM ledger_trans`); got != "N/N/0/700,N/N/0/900" {
		t.Errorf("old lines = %q", got)
	}
	// Внешние ключи и индексы новых столбцов.
	if got := env.queryInt(`SELECT count(*) FROM pragma_foreign_key_list('ledger_trans') WHERE "from" IN ('location_id', 'item_id')
	  AND on_update = 'RESTRICT' AND on_delete = 'RESTRICT'`); got != 2 {
		t.Errorf("foreign keys = %d, want 2", got)
	}
	for _, idx := range []string{"ledger_trans_location_id_idx", "ledger_trans_item_id_idx"} {
		if env.queryInt(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx) != 1 {
			t.Errorf("index %s is missing", idx)
		}
	}
	// Внешний ключ работает: неизвестное место хранения и номенклатура отклоняются.
	if err := env.exec(`INSERT INTO ledger_trans (ledger_batch_id, amount, location_id) VALUES (1, 1, 9999)`); err == nil {
		t.Error("unknown location_id must violate the foreign key")
	}
	if err := env.exec(`INSERT INTO ledger_trans (ledger_batch_id, amount, item_id) VALUES (1, 1, 9999)`); err == nil {
		t.Error("unknown item_id must violate the foreign key")
	}
	// Триггеры проведенной операции действуют и на новые столбцы.
	g := env.createGroup("G")
	it := env.goods(g.ID, "Pen")
	for _, q := range []string{
		`UPDATE ledger_trans SET qty = 5 WHERE ledger_batch_id = 2`,
		`UPDATE ledger_trans SET item_id = ? WHERE ledger_batch_id = 2`,
		`INSERT INTO ledger_trans (ledger_batch_id, amount, item_id, qty) VALUES (2, 1, ?, 1)`,
		`DELETE FROM ledger_trans WHERE ledger_batch_id = 2`,
	} {
		var err error
		if strings.Contains(q, "?") {
			err = env.exec(q, int64(it.ID))
		} else {
			err = env.exec(q)
		}
		if err == nil || !strings.Contains(err.Error(), "posted batch") {
			t.Errorf("%s: err = %v, want the posted batch trigger", q, err)
		}
	}
	// Непроведенную строку менять можно.
	if err := env.exec(`UPDATE ledger_trans SET item_id = ?, location_id = ?, qty = 3 WHERE ledger_batch_id = 1`,
		int64(it.ID), int64(env.mainLocation())); err != nil {
		t.Errorf("update draft line: %v", err)
	}
}

func TestLineStockColumnsOnNewDatabase(t *testing.T) {
	env := batchEnv(t)
	if got := env.queryInt(`SELECT count(*) FROM pragma_table_info('ledger_trans') WHERE name IN ('location_id', 'item_id', 'qty')`); got != 3 {
		t.Errorf("new columns = %d, want 3", got)
	}
}

// stockEnv - БД с тестовым планом счетов, группой номенклатуры и двумя местами хранения.
type stockEnv struct {
	*testEnv
	group ledger.ItemGroup
	main  ledger.LocationID
	other ledger.LocationID
	pen   ledger.Item
}

func newStockEnv(t *testing.T) *stockEnv {
	t.Helper()
	env := batchEnv(t)
	e := &stockEnv{testEnv: env, group: env.createGroup("G"), main: env.mainLocation()}
	loc, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH2", Name: "Warehouse 2"})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create location: %v, %v", vs, err)
	}
	e.other = loc.ID
	e.pen = env.goods(e.group.ID, "Pen")
	return e
}

// stockLine создает проводку по счету fullCode с номенклатурой, местом хранения и количеством.
func (e *testEnv) stockLine(fullCode string, amount ledger.Amount, item ledger.ItemID, loc ledger.LocationID,
	qty ledger.Quantity) ledger.BatchLineInput {
	l := e.line(fullCode, amount)
	l.ItemID, l.LocationID, l.Qty = item, loc, qty
	return l
}

// stockRow возвращает остаток в виде "qty/amount" или "none", если строки нет.
func (e *testEnv) stockRow(item ledger.ItemID, loc ledger.LocationID, cur string) string {
	e.t.Helper()
	s := e.queryStr(`SELECT ifnull((SELECT qty || '/' || amount FROM item_stocks
	  WHERE item_id = ? AND location_id = ? AND currency_id = ?), 'none')`, int64(item), int64(loc), cur)
	return s
}

// stocksDump возвращает все остатки одной строкой: по ней проверяется, что отклоненная операция ничего не меняет.
func (e *testEnv) stocksDump() string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull(group_concat(item_id || '|' || location_id || '|' || ledger_account_id || '|' || currency_id || '|' || qty || '|' || amount, ';'), '')
	  FROM (SELECT * FROM item_stocks ORDER BY item_id, location_id, ledger_account_id)`)
}

// postRejected проводит операцию, ожидая нарушения, и проверяет, что остатки и операции не изменились.
func (e *testEnv) postRejected(id ledger.BatchID) []ledger.Violation {
	e.t.Helper()
	stocks := e.stocksDump()
	vs := e.postViolations(id) // проверяет, что остальные таблицы не изменились
	if got := e.stocksDump(); got != stocks {
		e.t.Errorf("stocks changed after rejected posting:\nbefore %s\nafter  %s", stocks, got)
	}
	return vs
}

func TestSaveBatchStoresItemLocationQty(t *testing.T) {
	env := newStockEnv(t)
	kg := env.createItem(ledger.ItemInput{Group: env.group.ID, Name: "Sugar", SKU: "S-1", Type: ledger.ItemTypeItem,
		Unit: env.unitByCode("kg")})
	b := env.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: []ledger.BatchLineInput{
		env.stockLine(cFood, 1500, kg.ID, env.main, 2500), env.line(cChecking, -1500)}})
	l := b.Lines[0]
	if l.Qty != 2500 || l.Location.ID != env.main || l.Location.Code != "MAIN" || l.Location.Name != "Main" {
		t.Errorf("line = %+v", l)
	}
	want := ledger.LineItem{ID: kg.ID, SKU: "S-1", Name: "Sugar", GroupFullCode: "G",
		Type: ledger.ItemType{ID: ledger.ItemTypeItem, Label: "item"},
		Unit: ledger.UnitRef{ID: env.unitByCode("kg"), Code: "kg", Name: "kg", Denom: 1000}}
	if l.Item != want {
		t.Errorf("item = %+v, want %+v", l.Item, want)
	}
	if got := b.Lines[1]; got.Item.ID != 0 || got.Location.ID != 0 || got.Qty != 0 {
		t.Errorf("line without stock data = %+v", got)
	}
	// Те же данные приходят из списка.
	list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if got := findBatch(t, list, b.ID).Lines[0]; got != l {
		t.Errorf("listed line = %+v, want %+v", got, l)
	}
	// Замена строк при повторном сохранении.
	b2 := env.saveBatch(ledger.BatchInput{ID: b.ID, DateTime: postDT, Lines: []ledger.BatchLineInput{env.line(cFood, 5)}})
	if len(b2.Lines) != 1 || b2.Lines[0].Item.ID != 0 || b2.Lines[0].Qty != 0 {
		t.Errorf("replaced lines = %+v", b2.Lines)
	}
}

func TestSaveBatchKeepsDraftLinesWithStockData(t *testing.T) {
	env := newStockEnv(t)
	// Черновая строка без счета и суммы, но с номенклатурой или количеством, сохраняется; пустая отбрасывается.
	b := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{
		{ItemID: env.pen.ID}, {LocationID: env.main}, {Qty: 3}, {}}})
	if len(b.Lines) != 3 || b.Lines[0].Item.ID != env.pen.ID || b.Lines[1].Location.ID != env.main || b.Lines[2].Qty != 3 {
		t.Errorf("lines = %+v", b.Lines)
	}
}

func TestSaveBatchStockReferenceViolations(t *testing.T) {
	env := newStockEnv(t)
	total := env.batchCount()
	tests := []struct {
		name  string
		lines []ledger.BatchLineInput
		want  [][2]string
	}{
		{"unknown item", []ledger.BatchLineInput{{AccountID: env.accountID(cFood), Amount: 1, ItemID: 9999}},
			[][2]string{{"lines[0].item_id", "error.line_item_unknown"}}},
		{"unknown location", []ledger.BatchLineInput{{LocationID: 9999}},
			[][2]string{{"lines[0].location_id", "error.line_location_unknown"}}},
		{"negative ids are unknown", []ledger.BatchLineInput{{}, {ItemID: -1, LocationID: -1}},
			[][2]string{{"lines[1].item_id", "error.line_item_unknown"}, {"lines[1].location_id", "error.line_location_unknown"}}},
		{"known ids are fine, incomplete data too", []ledger.BatchLineInput{{LocationID: env.main}, {ItemID: env.pen.ID, Qty: -5}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{Lines: tt.lines})
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == nil {
				if len(vs) != 0 || b.ID == 0 {
					t.Errorf("batch = %+v, violations = %v, want saved", b, vs)
				}
				return
			}
			if !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("violations = %v, want %v", violationKeys(vs), tt.want)
			}
		})
	}
	_, vs, _ := env.svc.SaveBatch(env.ctx, ledger.BatchInput{Lines: []ledger.BatchLineInput{{ItemID: 9999}, {LocationID: 8888}}})
	if vs[0].Params["id"] != "9999" || vs[1].Params["id"] != "8888" {
		t.Errorf("params = %v, %v", vs[0].Params, vs[1].Params)
	}
	// Нарушение ссылок ничего не сохраняет.
	if got := env.batchCount(); got != total+1 {
		t.Errorf("batches = %d, want %d (only the valid draft)", got, total+1)
	}
}

func TestPostStockLineViolations(t *testing.T) {
	env := newStockEnv(t)
	svc := env.createItem(ledger.ItemInput{Group: env.group.ID, Name: "Delivery", Type: ledger.ItemTypeService,
		Unit: env.unitByCode("h")})
	pen, main := env.pen.ID, env.main
	pair := func(l ledger.BatchLineInput) []ledger.BatchLineInput {
		// Вторая строка уравновешивает сумму первой и не несет номенклатуры.
		return []ledger.BatchLineInput{l, env.line(cChecking, -l.Amount)}
	}
	tests := []struct {
		name  string
		lines []ledger.BatchLineInput
		want  [][2]string
	}{
		{"goods without location", pair(env.stockLine(cFood, 100, pen, 0, 1)),
			[][2]string{{"lines[0].location_id", "error.line_stock_incomplete"}}},
		{"location without item", pair(env.stockLine(cFood, 100, 0, main, 0)),
			[][2]string{{"lines[0].item_id", "error.line_stock_incomplete"}}},
		{"qty without item", pair(env.stockLine(cFood, 100, 0, 0, 1)),
			[][2]string{{"lines[0].qty", "error.line_qty_without_item"}}},
		{"location and qty without item", pair(env.stockLine(cFood, 100, 0, main, 1)),
			[][2]string{{"lines[0].qty", "error.line_qty_without_item"}, {"lines[0].item_id", "error.line_stock_incomplete"}}},
		{"positive qty, negative amount", pair(env.stockLine(cFood, -100, pen, main, 1)),
			[][2]string{{"lines[0].qty", "error.line_qty_sign"}}},
		{"negative qty, positive amount", pair(env.stockLine(cFood, 100, pen, main, -1)),
			[][2]string{{"lines[0].qty", "error.line_qty_sign"}}},
		{"sign of a service qty is checked too", pair(env.stockLine(cFood, 100, svc.ID, 0, -1)),
			[][2]string{{"lines[0].qty", "error.line_qty_sign"}}},
		{"everything at once", []ledger.BatchLineInput{env.stockLine(cFood, 100, pen, 0, -1), env.stockLine(cChecking, -100, 0, main, 2),
			env.stockLine(cSalary, 0, 0, 0, 1)}, [][2]string{
			{"lines[0].location_id", "error.line_stock_incomplete"}, {"lines[0].qty", "error.line_qty_sign"},
			{"lines[1].qty", "error.line_qty_without_item"}, {"lines[1].item_id", "error.line_stock_incomplete"},
			{"lines[2].qty", "error.line_qty_without_item"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vs := env.postRejected(env.newBatch(tt.lines...))
			if !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("violations = %v, want %v", violationKeys(vs), tt.want)
			}
		})
	}
}

func TestPostCreatesStockRow(t *testing.T) {
	env := newStockEnv(t)
	b0 := env.snapshot()
	id := env.newBatch(env.stockLine(cFood, 1000, env.pen.ID, env.main, 10), env.line(cChecking, -1000))
	b := env.post(id)
	if env.stockRow(env.pen.ID, env.main, "USD") != "10/1000" {
		t.Errorf("stock = %s", env.stockRow(env.pen.ID, env.main, "USD"))
	}
	if env.stockRow(env.pen.ID, env.other, "USD") != "none" {
		t.Error("other location must not get a row")
	}
	if env.moved(b0, cFood) != 1000 || env.moved(b0, cChecking) != -1000 {
		t.Error("account balances must change as usual")
	}
	if len(b.Lines) != 2 || b.Lines[0].Qty != 10 || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	// Второе движение прибавляется к строке.
	env.post(env.newBatch(env.stockLine(cFood, 500, env.pen.ID, env.main, 5), env.line(cChecking, -500)))
	if got := env.stockRow(env.pen.ID, env.main, "USD"); got != "15/1500" {
		t.Errorf("stock = %s, want 15/1500", got)
	}
	// Другое место - другая строка.
	env.post(env.newBatch(env.stockLine(cFood, 70, env.pen.ID, env.other, 7), env.line(cChecking, -70)))
	if got := env.stockRow(env.pen.ID, env.other, "USD"); got != "7/70" {
		t.Errorf("stock = %s, want 7/70", got)
	}
}

func TestPostUnpostRestoresStock(t *testing.T) {
	env := newStockEnv(t)
	b0 := env.snapshot()
	id := env.newBatch(env.stockLine(cFood, 1000, env.pen.ID, env.main, 10), env.line(cChecking, -1000))
	env.post(id)
	env.unpost(id)
	// Строка остатка остается с нулями.
	if got := env.stockRow(env.pen.ID, env.main, "USD"); got != "0/0" {
		t.Errorf("stock after unpost = %s, want 0/0", got)
	}
	if env.moved(b0, cFood) != 0 || env.moved(b0, cChecking) != 0 {
		t.Error("account balances must be restored")
	}
	// Повторное проведение работает над той же строкой.
	env.post(id)
	if got := env.stockRow(env.pen.ID, env.main, "USD"); got != "10/1000" {
		t.Errorf("stock after repost = %s", got)
	}
	// Списание из остатка и его откат.
	out := env.newBatch(env.stockLine(cFood, -400, env.pen.ID, env.main, -4), env.line(cChecking, 400))
	env.post(out)
	if got := env.stockRow(env.pen.ID, env.main, "USD"); got != "6/600" {
		t.Errorf("stock after write-off = %s, want 6/600", got)
	}
	env.unpost(out)
	if got := env.stockRow(env.pen.ID, env.main, "USD"); got != "10/1000" {
		t.Errorf("stock after write-off unpost = %s, want 10/1000", got)
	}
}

func TestPostAggregatesStockLines(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	// Приход 10 и списание 4 одной номенклатуры в одном месте в одной операции: по отдельности списание
	// к пустому остатку не применилось бы, итог - 6 шт. на 600.
	id := env.newBatch(env.stockLine(cFood, 1000, pen, main, 10), env.stockLine(cFood, -400, pen, main, -4),
		env.line(cChecking, -600))
	env.post(id)
	if got := env.stockRow(pen, main, "USD"); got != "6/600" {
		t.Errorf("stock = %s, want 6/600", got)
	}
	env.unpost(id)
	if got := env.stockRow(pen, main, "USD"); got != "0/0" {
		t.Errorf("stock after unpost = %s, want 0/0", got)
	}
	// Итог по ключу равен нулю - строка остатка не создается; другое место считается отдельно.
	net := env.newBatch(env.stockLine(cFood, 300, pen, env.other, 3), env.stockLine(cFood, -300, pen, env.other, -3),
		env.stockLine(cFood, 50, pen, main, 1), env.line(cChecking, -50))
	env.post(net)
	if got := env.stockRow(pen, env.other, "USD"); got != "none" {
		t.Errorf("netted stock = %s, want none", got)
	}
	if got := env.stockRow(pen, main, "USD"); got != "1/50" {
		t.Errorf("stock = %s, want 1/50", got)
	}
	// Списание из остатка, затем приход в той же операции: порядок строк не важен.
	env.post(env.newBatch(env.stockLine(cFood, -20, pen, main, -1), env.stockLine(cFood, 90, pen, main, 3),
		env.line(cChecking, -70)))
	if got := env.stockRow(pen, main, "USD"); got != "3/120" {
		t.Errorf("stock = %s, want 3/120", got)
	}
}

func TestPostRevaluationAndNonStockLines(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	env.post(env.newBatch(env.stockLine(cFood, 1000, pen, main, 10), env.line(cChecking, -1000)))
	// Переоценка: количество 0, сумма меняет стоимость остатка.
	env.post(env.newBatch(env.stockLine(cFood, 250, pen, main, 0), env.line(cChecking, -250)))
	if got := env.stockRow(pen, main, "USD"); got != "10/1250" {
		t.Errorf("stock after revaluation up = %s, want 10/1250", got)
	}
	env.post(env.newBatch(env.stockLine(cFood, -50, pen, main, 0), env.line(cChecking, 50)))
	if got := env.stockRow(pen, main, "USD"); got != "10/1200" {
		t.Errorf("stock after revaluation down = %s, want 10/1200", got)
	}
	// Строка без номенклатуры остатков не касается.
	before := env.stocksDump()
	env.post(env.newBatch(env.line(cFood, 5), env.line(cChecking, -5)))
	if env.stocksDump() != before {
		t.Error("a line without an item must not change stocks")
	}
}

func TestPostServiceItemDoesNotTouchStock(t *testing.T) {
	env := newStockEnv(t)
	svc := env.createItem(ledger.ItemInput{Group: env.group.ID, Name: "Delivery", Type: ledger.ItemTypeService,
		Unit: env.unitByCode("h")})
	// Услуга с местом хранения и без него, с количеством и без; остатки тестовых журналов не меняются.
	base := env.queryInt(`SELECT count(*) FROM item_stocks`)
	id := env.newBatch(env.stockLine(cFood, 300, svc.ID, env.main, 3), env.stockLine(cFood, 200, svc.ID, 0, 2),
		env.stockLine(cFood, 100, svc.ID, 0, 0), env.line(cChecking, -600))
	b := env.post(id)
	if got := env.queryInt(`SELECT count(*) FROM item_stocks`); got != base {
		t.Errorf("stock rows = %d, want %d", got, base)
	}
	if b.Lines[0].Item.Type.ID != ledger.ItemTypeService || b.Lines[0].Location.ID != env.main || b.Lines[1].Qty != 2 {
		t.Errorf("lines = %+v", b.Lines)
	}
	env.unpost(id)
	if got := env.queryInt(`SELECT count(*) FROM item_stocks`); got != base {
		t.Errorf("stock rows after unpost = %d, want %d", got, base)
	}
}

func TestPostStockInsufficient(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	env.post(env.newBatch(env.stockLine(cFood, 1000, pen, main, 10), env.line(cChecking, -1000)))
	tests := []struct {
		name  string
		stock string // остаток после проведения прихода и до пробной операции
		line  ledger.BatchLineInput
	}{
		{"write-off to an empty place (insert path)", "none", env.stockLine(cFood, -100, pen, env.other, -1)},
		{"qty below zero (update path)", "10/1000", env.stockLine(cFood, -1100, pen, main, -11)},
		{"amount below zero", "10/1000", env.stockLine(cFood, -1001, pen, main, -1)},
		{"all qty written off but amount left", "10/1000", env.stockLine(cFood, -900, pen, main, -10)},
		{"revaluation below zero with qty unchanged", "10/1000", env.stockLine(cFood, -1001, pen, main, 0)},
		{"amount without qty on an empty place", "none", env.stockLine(cFood, 100, pen, env.other, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := env.newBatch(tt.line, env.line(cChecking, -tt.line.Amount))
			vs := env.postRejected(id)
			if len(vs) != 1 || vs[0].Key != "error.stock_insufficient" || vs[0].Field != "lines" {
				t.Fatalf("violations = %+v", vs)
			}
			p := vs[0].Params
			if p["item"] != "Pen" || p["currency"] != "USD" || p["item_id"] != itoa(int64(pen)) ||
				p["location_id"] != itoa(int64(tt.line.LocationID)) || p["location"] == "" || p["account"] != cFood ||
				p["account_id"] != itoa(int64(env.accountID(cFood))) {
				t.Errorf("params = %v", p)
			}
			if got := env.queryInt(`SELECT posted FROM ledger_batch WHERE id = ?`, int64(id)); got != 0 {
				t.Error("batch must stay unposted")
			}
		})
	}
	if got := env.stockRow(pen, main, "USD"); got != "10/1000" {
		t.Errorf("stock = %s, want 10/1000", got)
	}
}

// Ни одно нарушение остатка не должно приходить сырой технической ошибкой.
func TestPostStockInsufficientIsNotATechnicalError(t *testing.T) {
	env := newStockEnv(t)
	id := env.newBatch(env.stockLine(cFood, -100, env.pen.ID, env.main, -1), env.line(cChecking, 100))
	_, vs, err := env.svc.PostBatch(env.ctx, id)
	if err != nil || len(vs) != 1 {
		t.Fatalf("violations = %v, err = %v", vs, err)
	}
	if vs[0].Message == "" || strings.Contains(vs[0].Message, "constraint") {
		t.Errorf("message = %q", vs[0].Message)
	}
}

func TestUnpostStockInsufficient(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	in := env.newBatch(env.stockLine(cFood, 1000, pen, main, 10), env.line(cChecking, -1000))
	env.post(in)
	out := env.newBatch(env.stockLine(cFood, -600, pen, main, -6), env.line(cChecking, 600))
	env.post(out)
	// Приход нельзя отменить: 6 из 10 уже списаны, остаток стал бы отрицательным.
	stocks, dump := env.stocksDump(), env.dump()
	_, vs, err := env.svc.UnpostBatch(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Key != "error.stock_unpost_insufficient" || vs[0].Field != "lines" ||
		vs[0].Params["item"] != "Pen" || vs[0].Params["location"] != "MAIN" || vs[0].Params["currency"] != "USD" ||
		vs[0].Params["account"] != cFood || vs[0].Params["account_id"] != itoa(int64(env.accountID(cFood))) {
		t.Fatalf("violations = %+v", vs)
	}
	if env.stocksDump() != stocks || env.dump() != dump {
		t.Error("rejected unpost must change nothing")
	}
	if env.queryInt(`SELECT posted FROM ledger_batch WHERE id = ?`, int64(in)) != 1 {
		t.Error("batch must stay posted")
	}
	// Списание отменяется всегда, после него отменяется и приход.
	env.unpost(out)
	env.unpost(in)
	if got := env.stockRow(pen, main, "USD"); got != "0/0" {
		t.Errorf("stock = %s, want 0/0", got)
	}
	// Стоимость прихода уже списана переоценкой (количество не менялось): отмена прихода сделала бы стоимость
	// отрицательной при нулевом количестве.
	env.post(in)
	env.post(env.newBatch(env.stockLine(cFood, -900, pen, main, 0), env.line(cChecking, 900)))
	_, vs, err = env.svc.UnpostBatch(env.ctx, in)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.stock_unpost_insufficient" {
		t.Errorf("violations = %v, err = %v", vs, err)
	}
}

// Переполнение количества или стоимости остатка - нарушение error.stock_overflow, а не техническая ошибка; БД не
// меняется. Остаток у предела задается прямо в таблице: проводками его не набрать без переполнения остатков счетов.
func TestPostStockOverflow(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	env.post(env.newBatch(env.stockLine(cFood, 1000, pen, main, 10), env.line(cChecking, -1000)))
	setStock := func(qty, amount int64) {
		t.Helper()
		if err := env.exec(`UPDATE item_stocks SET qty = ?, amount = ? WHERE item_id = ? AND location_id = ?`,
			qty, amount, int64(pen), int64(main)); err != nil {
			t.Fatal(err)
		}
	}
	checkOverflow := func(vs []ledger.Violation) {
		t.Helper()
		if len(vs) != 1 || vs[0].Key != ledger.KeyStockOverflow || vs[0].Field != "lines" ||
			vs[0].Params["item"] != "Pen" || vs[0].Params["location"] != "MAIN" || vs[0].Params["account"] != cFood ||
			vs[0].Params["currency"] != "USD" || strings.Contains(vs[0].Message, "constraint") {
			t.Fatalf("violations = %+v", vs)
		}
	}
	tests := []struct {
		name        string
		qty, amount int64
		line        ledger.BatchLineInput
	}{
		{"qty", math.MaxInt64 - 5, 1000, env.stockLine(cFood, 100, pen, main, 10)},
		{"amount", 10, math.MaxInt64 - 5, env.stockLine(cFood, 100, pen, main, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setStock(tt.qty, tt.amount)
			id := env.newBatch(tt.line, env.line(cChecking, -tt.line.Amount))
			checkOverflow(env.postRejected(id))
			if got, want := env.stockRow(pen, main, "USD"), fmt.Sprintf("%d/%d", tt.qty, tt.amount); got != want {
				t.Errorf("stock = %s, want %s", got, want)
			}
			if env.queryInt(`SELECT posted FROM ledger_batch WHERE id = ?`, int64(id)) != 0 {
				t.Error("batch must stay unposted")
			}
		})
	}
	// Снятие проведения списания возвращает остаток - и переполняет его.
	setStock(10, 1000)
	out := env.newBatch(env.stockLine(cFood, -100, pen, main, -1), env.line(cChecking, 100))
	env.post(out)
	setStock(math.MaxInt64, 900)
	stocks, dump := env.stocksDump(), env.dump()
	_, vs, err := env.svc.UnpostBatch(env.ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	checkOverflow(vs)
	if env.stocksDump() != stocks || env.dump() != dump {
		t.Error("rejected unpost must change nothing")
	}
	if env.queryInt(`SELECT posted FROM ledger_batch WHERE id = ?`, int64(out)) != 1 {
		t.Error("batch must stay posted")
	}
}

func TestPostStockDifferentCurrencies(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	env.setAccount(cCash, "CHF", 0)
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"CHF"}); err != nil {
			t.Fatal(err)
		}
	})
	env.post(env.newBatch(env.stockLine(cFood, 1000, pen, main, 10), env.line(cChecking, -1000)))
	// Покупка 100.00 CHF за 110.00 USD: товар в строке по счету в CHF - отдельная строка остатка по валюте CHF.
	id := env.newBatch(env.line(cChecking, -11000), env.line(cTradingOf("USD"), 11000),
		env.stockLine(cCash, 10000, pen, main, 4), env.line(cTradingOf("CHF"), -10000))
	env.post(id)
	if got := env.stockRow(pen, main, "USD"); got != "10/1000" {
		t.Errorf("USD stock = %s, want 10/1000", got)
	}
	if got := env.stockRow(pen, main, "CHF"); got != "4/10000" {
		t.Errorf("CHF stock = %s, want 4/10000", got)
	}
	env.unpost(id)
	if got := env.stockRow(pen, main, "CHF"); got != "0/0" {
		t.Errorf("CHF stock after unpost = %s, want 0/0", got)
	}
}

func TestStockDeletionAndEditRules(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	svc := env.createItem(ledger.ItemInput{Group: env.group.ID, Name: "Delivery", Type: ledger.ItemTypeService,
		Unit: env.unitByCode("h")})
	flags := func() (item, other bool, loc, locOther bool) {
		items, err := env.svc.ListItems(env.ctx, ledger.ItemFilter{})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if it.ID == pen {
				item = it.HasOperations
			}
			if it.ID == svc.ID {
				other = it.HasOperations
			}
		}
		locs, err := env.svc.ListLocations(env.ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range locs {
			if l.ID == main {
				loc = l.HasOperations
			}
			if l.ID == env.other {
				locOther = l.HasOperations
			}
		}
		return item, other, loc, locOther
	}
	// Место хранения по умолчанию уже использовано тестовыми складскими журналами.
	if a, b, c, d := flags(); a || b || !c || d {
		t.Errorf("flags before = %v %v %v %v", a, b, c, d)
	}
	// Черновая строка уже связывает справочники.
	draft := env.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: []ledger.BatchLineInput{
		env.stockLine(cFood, 1000, pen, main, 10), env.line(cChecking, -1000)}})
	if a, b, c, d := flags(); !a || b || !c || d {
		t.Errorf("flags with a draft = %v %v %v %v, want true false true false", a, b, c, d)
	}
	vs, err := env.svc.DeleteItem(env.ctx, pen)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.item_has_operations" || vs[0].Field != "id" {
		t.Errorf("delete item: %v, %v", vs, err)
	}
	vs, err = env.svc.DeleteLocation(env.ctx, main)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.location_has_operations" || vs[0].Field != "id" {
		t.Errorf("delete location: %v, %v", vs, err)
	}
	// Единицу менять нельзя даже при черновой строке; в услугу можно превратить (проведенных строк нет).
	in := ledger.ItemInput{Group: env.group.ID, Name: "Pen", Type: ledger.ItemTypeItem, Unit: env.unitByCode("kg")}
	_, vs, err = env.svc.UpdateItem(env.ctx, pen, in)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.item_unit_locked" || vs[0].Field != "unit_id" {
		t.Errorf("change unit: %v, %v", vs, err)
	}
	in.Unit = env.unitByCode("pcs")
	in.Name = "Pen 2" // другие поля менять можно
	if _, vs, err = env.svc.UpdateItem(env.ctx, pen, in); err != nil || len(vs) != 0 {
		t.Errorf("rename: %v, %v", vs, err)
	}
	// После проведения: остаток есть, в услугу превратить нельзя.
	env.post(draft.ID)
	in.Type = ledger.ItemTypeService
	_, vs, err = env.svc.UpdateItem(env.ctx, pen, in)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.item_has_stocks" || vs[0].Field != "item_type_id" {
		t.Errorf("make service: %v, %v", vs, err)
	}
	// Снятие проведения оставляет нулевой остаток: превращению в услугу по-прежнему мешает остаток-строка и
	// проведенных строк уже нет; номенклатуру с остатком нельзя ни удалить, ни сменить тип.
	env.unpost(draft.ID)
	if _, vs, err = env.svc.UpdateItem(env.ctx, pen, in); err != nil || len(vs) != 1 || vs[0].Key != "error.item_has_stocks" {
		t.Errorf("make service with zero stock row: %v, %v", vs, err)
	}
	// Удаление черновой операции освобождает справочники от проводок.
	if _, derr := env.svc.DeleteBatch(env.ctx, draft.ID); derr != nil {
		t.Fatal(derr)
	}
	if a, _, c, _ := flags(); a || !c {
		t.Errorf("flags after delete = %v %v", a, c)
	}
	if vs, err = env.svc.DeleteLocation(env.ctx, env.other); err != nil || len(vs) != 0 {
		t.Errorf("delete unused location: %v, %v", vs, err)
	}
	// Услуга без остатков удаляется, если нет проводок; иначе - нарушение.
	b := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{env.stockLine(cFood, 1, svc.ID, 0, 1)}})
	if vs, err = env.svc.DeleteItem(env.ctx, svc.ID); err != nil || len(vs) != 1 || vs[0].Key != "error.item_has_operations" {
		t.Errorf("delete service in a line: %v, %v", vs, err)
	}
	if _, derr := env.svc.DeleteBatch(env.ctx, b.ID); derr != nil {
		t.Fatal(derr)
	}
	if vs, err = env.svc.DeleteItem(env.ctx, svc.ID); err != nil || len(vs) != 0 {
		t.Errorf("delete service: %v, %v", vs, err)
	}
}

func TestMakeServiceBlockedByPostedLinesWithoutStockRows(t *testing.T) {
	env := newStockEnv(t)
	// Проведенная строка есть, а строки остатка нет (убрана в обход приложения): запрет все равно действует.
	env.post(env.newBatch(env.stockLine(cFood, 100, env.pen.ID, env.main, 1), env.line(cChecking, -100)))
	if err := env.exec(`DELETE FROM item_stocks`); err != nil {
		t.Fatal(err)
	}
	in := ledger.ItemInput{Group: env.group.ID, Name: "Pen", Type: ledger.ItemTypeService, Unit: env.unitByCode("pcs")}
	_, vs, err := env.svc.UpdateItem(env.ctx, env.pen.ID, in)
	if err != nil || len(vs) != 1 || vs[0].Key != "error.item_has_stocks" {
		t.Errorf("violations = %v, err = %v", vs, err)
	}
}

func TestItemInUseByDraftCanBecomeService(t *testing.T) {
	env := newStockEnv(t)
	env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{env.stockLine(cFood, 1, env.pen.ID, env.main, 1)}})
	in := ledger.ItemInput{Group: env.group.ID, Name: "Pen", Type: ledger.ItemTypeService, Unit: env.unitByCode("pcs")}
	if it, vs, err := env.svc.UpdateItem(env.ctx, env.pen.ID, in); err != nil || len(vs) != 0 || it.Type.ID != ledger.ItemTypeService {
		t.Errorf("item = %+v, violations = %v, err = %v", it, vs, err)
	}
}

func TestLineForeignKeysRestrictDeletion(t *testing.T) {
	env := newStockEnv(t)
	env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{env.stockLine(cFood, 1, env.pen.ID, env.other, 1)}})
	for _, q := range []string{`DELETE FROM item WHERE id = ?`, `DELETE FROM location WHERE id = ?`} {
		id := int64(env.pen.ID)
		if strings.Contains(q, "location") {
			id = int64(env.other)
		}
		if err := env.exec(q, id); err == nil || !isConstraintError(err) {
			t.Errorf("%s: err = %v, want a constraint error", q, err)
		}
	}
}

func TestStockCheckErrorDetection(t *testing.T) {
	env := newStockEnv(t)
	// Нарушение CHECK узнается по коду результата SQLite, а не по тексту ошибки.
	err := env.putStock(env.pen.ID, env.main, "USD", 0, 5)
	if err == nil || !isCheckError(err) {
		t.Errorf("check violation: isCheckError(%v) = false", err)
	}
	err = env.putStock(env.pen.ID, env.main, "USD", 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	err = env.putStock(env.pen.ID, env.main, "USD", 1, 5) // повтор первичного ключа
	if err == nil || isCheckError(err) {
		t.Errorf("unique violation must not be a check error: %v", err)
	}
	if isCheckError(errors.New("plain")) || isCheckError(fmt.Errorf("wrapped: %w", errors.New("x"))) {
		t.Error("foreign errors must not be check errors")
	}
}

// Остатки одного (товар, место) на разных счетах - отдельные строки: ключ включает счет, средняя цена
// (amount / qty) берется из строки своего счета.
func TestPostStockSeparateRowsPerAccount(t *testing.T) {
	env := newStockEnv(t)
	pen, main := env.pen.ID, env.main
	accFood, accChecking := env.accountID(cFood), env.accountID(cChecking)
	stockOn := func(account ledger.AccountID) string {
		return env.queryStr(`SELECT ifnull((SELECT qty || '/' || amount || '/' || currency_id FROM item_stocks
		  WHERE item_id = ? AND location_id = ? AND ledger_account_id = ?), 'none')`, int64(pen), int64(main), int64(account))
	}
	// Одна операция: приход на два счета (в обеих строках остатка своя цена единицы).
	base := env.queryInt(`SELECT count(*) FROM item_stocks`)
	b0 := env.snapshot()
	id := env.newBatch(env.stockLine(cFood, 1000, pen, main, 10), env.stockLine(cChecking, 600, pen, main, 2),
		env.line(cSalary, -1600))
	env.post(id)
	if got := env.queryInt(`SELECT count(*) FROM item_stocks`); got != base+2 {
		t.Fatalf("stock rows = %d, want %d", got, base+2)
	}
	if got := stockOn(accFood); got != "10/1000/USD" {
		t.Errorf("stock on food = %s, want 10/1000/USD", got)
	}
	if got := stockOn(accChecking); got != "2/600/USD" {
		t.Errorf("stock on checking = %s, want 2/600/USD", got)
	}
	// Списание со счета не трогает остаток другого счета.
	out := env.newBatch(env.stockLine(cFood, -500, pen, main, -5), env.line(cSalary, 500))
	env.post(out)
	if stockOn(accFood) != "5/500/USD" || stockOn(accChecking) != "2/600/USD" {
		t.Errorf("after write-off: food %s, checking %s", stockOn(accFood), stockOn(accChecking))
	}
	// Остатка на другом счете недостаточно, даже если на первом он есть.
	more := env.newBatch(env.stockLine(cChecking, -900, pen, main, -3), env.line(cSalary, 900))
	vs := env.postRejected(more)
	if len(vs) != 1 || vs[0].Key != "error.stock_insufficient" || vs[0].Params["account"] != cChecking ||
		vs[0].Params["account_id"] != itoa(int64(accChecking)) {
		t.Fatalf("violations = %+v", vs)
	}
	// Снятие проведения возвращает остатки обоих счетов.
	env.unpost(out)
	env.unpost(id)
	if stockOn(accFood) != "0/0/USD" || stockOn(accChecking) != "0/0/USD" {
		t.Errorf("after unpost: food %s, checking %s", stockOn(accFood), stockOn(accChecking))
	}
	if env.moved(b0, cFood) != 0 || env.moved(b0, cChecking) != 0 {
		t.Error("account balances must be restored")
	}
}

// Проводка по ТМЦ на торговом счете - нарушение при проведении, а не техническая ошибка БД.
func TestPostStockOnTradingAccount(t *testing.T) {
	env := newStockEnv(t)
	base := env.queryInt(`SELECT count(*) FROM item_stocks`) // остатки тестовых складских журналов
	id := env.newBatch(env.stockLine(cTradingOf("USD"), 100, env.pen.ID, env.main, 1), env.line(cChecking, -100))
	vs := env.postRejected(id)
	found := false
	for _, v := range vs {
		if v.Key == "error.line_stock_account_invalid" && v.Field == "lines[0].account_id" &&
			v.Params["id"] == itoa(int64(env.accountID(cTradingOf("USD")))) {
			found = true
		}
	}
	if !found {
		t.Errorf("violations = %v, want error.line_stock_account_invalid at lines[0].account_id", violationKeys(vs))
	}
	if got := env.queryInt(`SELECT count(*) FROM item_stocks`); got != base {
		t.Errorf("stock rows = %d, want %d", got, base)
	}
	// Услуга на торговом счете допустима: остатков она не создает.
	svc := env.createItem(ledger.ItemInput{Group: env.group.ID, Name: "Delivery", Type: ledger.ItemTypeService,
		Unit: env.unitByCode("h")})
	env.post(env.newBatch(env.stockLine(cTradingOf("USD"), 100, svc.ID, 0, 0), env.line(cChecking, -100)))
	if got := env.queryInt(`SELECT count(*) FROM item_stocks`); got != base {
		t.Errorf("stock rows after a service line = %d, want %d", got, base)
	}
}
