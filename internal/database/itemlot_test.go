package database

import (
	"database/sql"
	"strings"
	"testing"
)

// Миграция 39 на БД версии 38 с данными: остатки сохраняются строками средней (item_lot_id = 0; остатки партий FIFO
// тестовых данных Down сливает в одну строку номенклатуры и склада, поэтому сравниваются итоги), проводки и счетчик
// их id сохраняются с item_lot_id NULL, у групп номенклатуры cost_method_id NULL; триггеры и индексы восстановлены.
func TestMigrationItemLot(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	path := env.createPlain("m39.ledgerit", p, Options{})
	const stocksQ = `SELECT ifnull(group_concat(item_id || ':' || location_id || ':' || qty || ':' || amount, ','), '')
	  FROM (SELECT item_id, location_id, sum(qty) AS qty, sum(amount) AS amount FROM item_stocks
	    GROUP BY item_id, location_id ORDER BY item_id, location_id)`
	const transQ = `SELECT count(*) || ':' || ifnull(sum(id), 0) || ':' || ifnull(sum(amount), 0) || ':' || ifnull(sum(qty), 0)
	  FROM ledger_trans`
	const seqQ = `SELECT ifnull((SELECT seq FROM sqlite_sequence WHERE name = 'ledger_trans'), 0)`
	const triggersQ = `SELECT count(*) FROM sqlite_master WHERE type = 'trigger'`
	stocks := env.queryStr(stocksQ)
	if stocks == "" {
		t.Fatal("test data has no stocks")
	}
	// Счетчик id проводок обгоняет максимальный id: строка неразнесенной операции добавляется и удаляется.
	for _, q := range []string{`INSERT INTO ledger_batch (ledger_operation_id) VALUES ('general')`,
		`INSERT INTO ledger_trans (ledger_batch_id) SELECT max(id) FROM ledger_batch`,
		`DELETE FROM ledger_batch WHERE id = (SELECT max(id) FROM ledger_batch)`} {
		if err := env.exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	trans := env.queryStr(transQ)
	seq := env.queryInt(seqQ)
	if seq <= env.queryInt(`SELECT ifnull(max(id), 0) FROM ledger_trans`) {
		t.Fatal("the line sequence must be ahead of the max line id")
	}
	triggers := env.queryInt(triggersQ)
	groups := env.queryInt(`SELECT count(*) FROM item_group`)
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	prov, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = prov.DownTo(env.ctx, 38); err != nil {
		t.Fatal(err)
	}
	if queryInt(t, db, `SELECT count(*) FROM pragma_table_info('item_stocks') WHERE name = 'item_lot_id'`) != 0 {
		t.Fatal("item_stocks.item_lot_id is left after Down")
	}
	if queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'item_lot'`) != 0 {
		t.Fatal("item_lot is left after Down")
	}
	if queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'cost_method'`) != 0 {
		t.Fatal("cost_method is left after Down")
	}
	if queryInt(t, db, `SELECT count(*) FROM pragma_table_info('item_group') WHERE name = 'cost_method_id'`) != 0 {
		t.Fatal("item_group.cost_method_id is left after Down")
	}
	mustExecDB(t, env, db, "PRAGMA user_version = 38")
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(stocksQ); got != stocks {
		t.Errorf("stocks = %s, want %s", got, stocks)
	}
	if got := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_lot_id <> 0`); got != 0 {
		t.Errorf("stocks with a lot = %d, want 0", got)
	}
	if got := env.queryStr(transQ); got != trans {
		t.Errorf("lines = %s, want %s", got, trans)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE item_lot_id IS NOT NULL`); got != 0 {
		t.Errorf("lines with a lot = %d, want 0", got)
	}
	if got := env.queryInt(seqQ); got != seq {
		t.Errorf("ledger_trans sequence = %d, want %d", got, seq)
	}
	if got := env.queryInt(triggersQ); got != triggers {
		t.Errorf("triggers = %d, want %d", got, triggers)
	}
	if got := env.queryInt(`SELECT count(*) FROM item_group WHERE cost_method_id IS NULL`); got != groups {
		t.Errorf("groups without a cost method = %d, want %d", got, groups)
	}
	// Способы оценки дописываются при открытии (миграция их не заполняет).
	if got := env.queryStr(`SELECT group_concat(id, ',') FROM (SELECT id FROM cost_method ORDER BY sort_order)`); got != "average,fifo" {
		t.Errorf("cost methods = %s, want average,fifo", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_foreign_key_list('item_group') WHERE "table" = 'cost_method'`); got != 1 {
		t.Errorf("item_group foreign keys to cost_method = %d, want 1", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM pragma_foreign_key_check`); got != 0 {
		t.Errorf("foreign key violations = %d, want 0", got)
	}
	if got := env.queryInt(`PRAGMA legacy_alter_table`); got != 0 {
		t.Error("legacy_alter_table must be off after the migration")
	}
	for _, idx := range []string{"ledger_trans_item_lot_id_idx", "ledger_trans_item_id_idx", "item_stocks_location_id_idx",
		"item_lot_item_id_idx", "item_lot_ledger_batch_id_idx", "item_group_cost_method_id_idx", "cost_method_sort_order_uidx"} {
		if env.queryInt(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx) != 1 {
			t.Errorf("index %s is missing", idx)
		}
	}
}

// itemLotEnv - БД с номенклатурой a и b, неразнесенными операциями b1 и b2 и партиями: lotA и lotB созданы b1.
type itemLotEnv struct {
	*testEnv
	itemA, itemB, b1, b2, lotA, lotB int64
}

func newItemLotEnv(t *testing.T) *itemLotEnv {
	t.Helper()
	env := itemEnv(t)
	g := env.createGroup("GOODS")
	e := &itemLotEnv{testEnv: env,
		itemA: int64(env.goods(g.ID, "A").ID), itemB: int64(env.goods(g.ID, "B").ID)}
	e.b1 = e.insertID(`INSERT INTO ledger_batch (ledger_operation_id, date_time) VALUES ('general', 20260101000000)`)
	e.b2 = e.insertID(`INSERT INTO ledger_batch (ledger_operation_id, date_time) VALUES ('general', 20260102000000)`)
	e.lotA = e.insertID(`INSERT INTO item_lot (item_id, ledger_batch_id) VALUES (?, ?)`,
		e.itemA, e.b1)
	e.lotB = e.insertID(`INSERT INTO item_lot (item_id, ledger_batch_id) VALUES (?, ?)`,
		e.itemB, e.b1)
	return e
}

// insertID выполняет INSERT и возвращает id новой строки.
func (e *itemLotEnv) insertID(q string, args ...any) int64 {
	e.t.Helper()
	res, err := e.svc.DB().ExecContext(e.ctx, q, args...)
	if err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// line добавляет строку операции batch с номенклатурой item, складом MAIN и партией lot.
func (e *itemLotEnv) line(batch, item, lot, qty int64) error {
	return e.exec(`INSERT INTO ledger_trans (ledger_batch_id, location_id, item_id, qty, item_lot_id) VALUES (?, ?, ?, ?, ?)`,
		batch, int64(e.mainLocation()), item, qty, lot)
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want %q", err, want)
	}
}

// Составной внешний ключ (item_lot_id, item_id): партия другой номенклатуры и партия без номенклатуры отклоняются.
func TestItemLotLineForeignKey(t *testing.T) {
	e := newItemLotEnv(t)
	if err := e.line(e.b1, e.itemA, e.lotA, 5); err != nil {
		t.Fatalf("line with its own lot: %v", err)
	}
	wantErr(t, e.line(e.b1, e.itemA, e.lotB, 5), "FOREIGN KEY")
	wantErr(t, e.line(e.b1, e.itemA, 9999, 5), "FOREIGN KEY")
	wantErr(t, e.exec(`INSERT INTO ledger_trans (ledger_batch_id, item_lot_id) VALUES (?, ?)`, e.b1, e.lotA), "CHECK")
	wantErr(t, e.exec(`UPDATE ledger_trans SET item_id = ? WHERE item_lot_id = ?`, e.itemB, e.lotA), "FOREIGN KEY")
}

// Партия неизменна: UPDATE отклоняет триггер.
func TestItemLotNoUpdate(t *testing.T) {
	e := newItemLotEnv(t)
	wantErr(t, e.exec(`UPDATE item_lot SET item_id = ? WHERE id = ?`, e.itemB, e.lotA), "cannot update an item lot")
	wantErr(t, e.exec(`UPDATE item_lot SET ledger_batch_id = ? WHERE id = ?`, e.b2, e.lotA), "cannot update an item lot")
}

// Удаление операции-источника каскадом удаляет ее строки и партии (ON DELETE NO ACTION проверяется в конце
// оператора); если на партию ссылаются строки другой операции, удаление отклоняется и ничего не меняет.
func TestItemLotDeleteSourceBatch(t *testing.T) {
	e := newItemLotEnv(t)
	if err := e.line(e.b1, e.itemA, e.lotA, 10); err != nil {
		t.Fatal(err)
	}
	if err := e.line(e.b1, e.itemB, e.lotB, 3); err != nil {
		t.Fatal(err)
	}
	if err := e.line(e.b2, e.itemA, e.lotA, -4); err != nil {
		t.Fatal(err)
	}
	wantErr(t, e.exec(`DELETE FROM ledger_batch WHERE id = ?`, e.b1), "FOREIGN KEY")
	if got := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ?`, e.b1); got != 2 {
		t.Errorf("lines of the source batch after a rejected delete = %d, want 2", got)
	}
	if got := e.queryInt(`SELECT count(*) FROM item_lot`); got != 2 {
		t.Errorf("lots after a rejected delete = %d, want 2", got)
	}
	// Удаление партии напрямую, пока на нее ссылаются строки, тоже отклоняется.
	wantErr(t, e.exec(`DELETE FROM item_lot WHERE id = ?`, e.lotB), "FOREIGN KEY")

	if err := e.exec(`DELETE FROM ledger_batch WHERE id = ?`, e.b2); err != nil {
		t.Fatal(err)
	}
	if err := e.exec(`DELETE FROM ledger_batch WHERE id = ?`, e.b1); err != nil {
		t.Fatalf("delete the source batch: %v", err)
	}
	if got := e.queryInt(`SELECT count(*) FROM ledger_trans`); got != 0 {
		t.Errorf("lines after delete = %d, want 0", got)
	}
	if got := e.queryInt(`SELECT count(*) FROM item_lot`); got != 0 {
		t.Errorf("lots after delete = %d, want 0", got)
	}
}

// Строка проведенной операции защищена и по item_lot_id, в том числе при обходе ledger_auto_bypass.
func TestItemLotPostedLineProtected(t *testing.T) {
	e := newItemLotEnv(t)
	if err := e.line(e.b1, e.itemA, e.lotA, 10); err != nil {
		t.Fatal(err)
	}
	if err := e.exec(`UPDATE ledger_batch SET posted = 1 WHERE id = ?`, e.b1); err != nil {
		t.Fatal(err)
	}
	wantErr(t, e.exec(`UPDATE ledger_trans SET item_lot_id = NULL WHERE ledger_batch_id = ?`, e.b1), "posted batch")
	e.inTx(func(tx *sql.Tx) {
		if _, err := tx.ExecContext(e.ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err != nil {
			t.Fatal(err)
		}
		_, err := tx.ExecContext(e.ctx, `UPDATE ledger_trans SET item_lot_id = NULL WHERE ledger_batch_id = ?`, e.b1)
		wantErr(t, err, "posted batch")
		if _, err = tx.ExecContext(e.ctx, `DELETE FROM ledger_auto_bypass`); err != nil {
			t.Fatal(err)
		}
	})
}

// Остатки: ключ (item_id, location_id, item_lot_id) - у одной номенклатуры и склада может быть строка средней и строки
// партий; CHECK прежние.
func TestItemStocksLotKey(t *testing.T) {
	e := newItemLotEnv(t)
	loc := int64(e.mainLocation())
	for _, lot := range []int64{0, e.lotA} {
		if err := e.execStock(`INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES (?, ?, ?, 1, 1)`,
			e.itemA, loc, lot); err != nil {
			t.Fatalf("stock of lot %d: %v", lot, err)
		}
	}
	wantErr(t, e.execStock(`INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES (?, ?, ?, 1, 1)`,
		e.itemA, loc, e.lotA), "UNIQUE")
	wantErr(t, e.execStock(`INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES (?, ?, ?, 0, 1)`,
		e.itemA, loc, e.lotB), "CHECK")
	if err := e.execStock(`INSERT INTO item_stocks (item_id, location_id, qty, amount) VALUES (?, ?, 1, 1)`, e.itemB, loc); err != nil {
		t.Fatal(err)
	}
	if got := e.queryInt(`SELECT item_lot_id FROM item_stocks WHERE item_id = ?`, e.itemB); got != 0 {
		t.Errorf("default lot = %d, want 0", got)
	}
}
