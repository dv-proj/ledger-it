package database

import (
	"database/sql"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// execStock выполняет запрос в отдельной транзакции при обходе защиты остатков номенклатуры (прямая правка
// item_stocks; смена признака проведения при обходе остатков не меняет).
func (e *testEnv) execStock(q string, args ...any) error {
	e.t.Helper()
	tx, err := e.svc.DB().BeginTx(e.ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if err = withStockBypass(e.ctx, tx, func() error {
		_, xerr := tx.ExecContext(e.ctx, q, args...)
		return xerr
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// setPostedWithoutStocks помечает операцию проведенной напрямую в БД при обходе остатков номенклатуры: триггер
// проведения остатки не меняет (история расходится с остатками).
func (e *testEnv) setPostedWithoutStocks(id ledger.BatchID) {
	e.t.Helper()
	if err := e.execStock(`UPDATE ledger_batch SET posted = 1 WHERE id = ?`, int64(id)); err != nil {
		e.t.Fatalf("set posted without stocks: %v", err)
	}
}

// allStocks возвращает все строки item_stocks с партией одной строкой.
func (e *testEnv) allStocks() string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT item_id || '/' || location_id || '/' ||
	  item_lot_id || ':' || qty || '/' || amount AS x FROM item_stocks ORDER BY item_id, location_id, item_lot_id)`)
}

// assertStocksRecounted проверяет, что остатки номенклатуры совпадают с пересчетом по проведенной истории, строк
// партий с нулевым остатком нет и строки обхода не остались.
func (e *testEnv) assertStocksRecounted(step string) {
	e.t.Helper()
	if r := e.recountStocks(ledger.RecountCheck); len(r.Diffs) != 0 {
		e.t.Fatalf("%s: stocks differ from the posted history: %v", step, stockDiffs(r))
	}
	if n := e.queryInt(`SELECT count(*) FROM item_stocks WHERE item_lot_id <> 0 AND qty = 0 AND amount = 0`); n != 0 {
		e.t.Fatalf("%s: zero lot rows = %d", step, n)
	}
	if n := e.queryInt(`SELECT count(*) FROM item_stocks_bypass`); n != 0 {
		e.t.Fatalf("%s: stock bypass rows left = %d", step, n)
	}
}

// Остатки ведет триггер: после случайных проведений и снятий проведения (средняя и партии FIFO на двух складах, в
// том числе отклоненных из-за нехватки остатка или хронологии FIFO) и объединения счета склада остатки совпадают с
// пересчетом по проведенной истории; отклоненная операция остатков не меняет.
func TestStockTriggersFollowPostedHistory(t *testing.T) {
	env := newFIFOEnv(t)
	env.assertStocksRecounted("test data")
	wh2, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH2", Name: "Warehouse 2", Account: env.stock})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create location: %v, %v", vs, err)
	}
	locs := []ledger.LocationID{env.loc, wh2.ID}
	avg := env.goods(env.createGroup("AVG").ID, "Avg").ID
	rnd := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // воспроизводимая последовательность теста
	var posted, drafts []ledger.BatchID
	type lotAt struct {
		lot ledger.LotID
		loc ledger.LocationID
	}
	var lots []lotAt
	// byTrigger - отказы триггера остатков (а не проверок FIFO до него).
	done, rejected, byTrigger, maxLotRows := 0, 0, 0, int64(0)
	// try выполняет проведение или снятие; отклоненное действие не должно менять остатки.
	try := func(step string, act func() ([]ledger.Violation, error)) bool {
		t.Helper()
		before := env.allStocks()
		vs, err := act()
		if err != nil {
			t.Fatalf("%s: err = %v", step, err)
		}
		if len(vs) == 0 {
			done++
		} else {
			rejected++
			if k := vs[0].Key; k == ledger.KeyStockInsufficient || k == ledger.KeyStockUnpostInsufficient {
				byTrigger++
			}
			if env.allStocks() != before {
				t.Fatalf("%s: rejected operation changed stocks (%v)", step, vs)
			}
		}
		return len(vs) == 0
	}
	postFn := func(id ledger.BatchID) func() ([]ledger.Violation, error) {
		return func() ([]ledger.Violation, error) { _, vs, err := env.svc.PostBatch(env.ctx, id); return vs, err }
	}
	unpostFn := func(id ledger.BatchID) func() ([]ledger.Violation, error) {
		return func() ([]ledger.Violation, error) { _, vs, err := env.svc.UnpostBatch(env.ctx, id); return vs, err }
	}
	for i := range 150 {
		step := "step " + strconv.Itoa(i)
		switch op := rnd.IntN(10); {
		case op == 0 && len(posted) > 0:
			k := rnd.IntN(len(posted))
			if try(step, unpostFn(posted[k])) {
				drafts = append(drafts, posted[k])
				posted = append(posted[:k], posted[k+1:]...)
			}
		case op <= 2 && len(drafts) > 0:
			k := rnd.IntN(len(drafts))
			if try(step, postFn(drafts[k])) {
				posted = append(posted, drafts[k])
				drafts = append(drafts[:k], drafts[k+1:]...)
			}
		default:
			// Операция: приход в новую партию, расход из существующей партии и движения средней (приход, расход,
			// переоценка) в разных сочетаниях; сумма уравновешивается счетом BANK.
			// Даты растут: партии не позже операций, которые из них расходуют.
			dt, _ := strconv.ParseInt(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("20060102150405"), 10, 64)
			var lines []ledger.BatchLineInput
			var total ledger.Amount
			add := func(l ledger.BatchLineInput) {
				lines = append(lines, l)
				total += l.Amount
			}
			var newLotLoc ledger.LocationID
			if rnd.IntN(2) == 0 {
				newLotLoc = locs[rnd.IntN(len(locs))]
				q := ledger.Quantity(1 + rnd.IntN(10))
				add(env.stockLn(newLotLoc, q, ledger.Amount(q)*100))
			}
			if len(lots) > 0 && rnd.IntN(2) == 0 {
				l := lots[rnd.IntN(len(lots))]
				q := ledger.Quantity(1 + rnd.IntN(4))
				out := env.stockLn(l.loc, -q, -ledger.Amount(q)*100)
				out.LotID = l.lot
				add(out)
			}
			for range rnd.IntN(3) {
				q := ledger.Quantity(rnd.IntN(7) - 3)
				a := ledger.Amount(q) * 50
				if q == 0 {
					a = ledger.Amount(rnd.IntN(21) - 10)
				}
				add(ledger.BatchLineInput{AccountID: env.stock, Amount: a, ItemID: avg, LocationID: locs[rnd.IntN(len(locs))], Qty: q})
			}
			if len(lines) == 0 {
				continue
			}
			add(ledger.BatchLineInput{AccountID: env.bank, Amount: -total})
			id := env.general(dt, lines...)
			if newLotLoc != 0 {
				lot := env.newLot(env.item, id)
				lines[0].LotID = lot
				env.saveBatch(ledger.BatchInput{ID: id, DateTime: dt, Lines: lines})
				lots = append(lots, lotAt{lot: lot, loc: newLotLoc})
			}
			if rnd.IntN(4) > 0 && try(step, postFn(id)) {
				posted = append(posted, id)
			} else {
				drafts = append(drafts, id)
			}
		}
		env.assertStocksRecounted(step)
		maxLotRows = max(maxLotRows, env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_lot_id <> 0`))
	}
	if done < 30 || byTrigger == 0 || maxLotRows < 3 || len(posted) < 10 {
		t.Fatalf("weak random history: done %d, rejected %d (by the trigger %d), max lot rows %d, posted at the end %d",
			done, rejected, byTrigger, maxLotRows, len(posted))
	}
	// Объединение счета склада: проведенные проводки и склады переходят на другой счет, остатки номенклатуры не
	// меняются.
	before := env.allStocks()
	stock2 := env.account("STOCK2", "USD", ledger.KindAssets, 0)
	if vs, err = env.svc.DeleteAccount(env.ctx, env.stock, stock2); err != nil || len(vs) > 0 {
		t.Fatalf("merge stock account: violations = %+v, err = %v", vs, err)
	}
	if got := env.allStocks(); got != before {
		t.Errorf("stocks after merge:\n%s\nwant\n%s", got, before)
	}
	env.assertStocksRecounted("merge")
	// Снятие всего в обратном порядке: строки партий исчезают, строки средней остаются с нулями.
	for i := len(posted) - 1; i >= 0; i-- {
		env.unpost(posted[i])
	}
	env.assertStocksRecounted("unpost all")
	if got := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id IN (?, ?) AND (qty <> 0 OR amount <> 0 OR item_lot_id <> 0)`,
		int64(env.item), int64(avg)); got != 0 {
		t.Errorf("stock rows left after unposting everything = %d (%s)", got, env.allStocks())
	}
}

// Прямая правка item_stocks (вставка, изменение, удаление) отклоняется с id номенклатуры и места; обход для кода
// работает только внутри транзакции.
func TestStockDirectChangeRejected(t *testing.T) {
	env := newStockEnv(t)
	pen, main := int64(env.pen.ID), int64(env.main)
	want := "cannot change the stock of item " + itoa(pen) + " in location " + itoa(main) + " directly"
	if err := env.exec(`INSERT INTO item_stocks (item_id, location_id, qty, amount) VALUES (?, ?, 1, 1)`, pen, main); err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Errorf("insert: err = %v, want %q", err, want)
	}
	env.post(env.newBatch(env.stockLine(cGoods, 100, env.pen.ID, env.main, 1), env.line(cChecking, -100)))
	before := env.allStocks()
	for _, q := range []string{
		`UPDATE item_stocks SET qty = qty + 1 WHERE item_id = ? AND location_id = ?`,
		`DELETE FROM item_stocks WHERE item_id = ? AND location_id = ?`,
	} {
		if err := env.exec(q, pen, main); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", q, err, want)
		}
	}
	if env.allStocks() != before {
		t.Fatal("stocks changed")
	}
	if err := env.execStock(`UPDATE item_stocks SET qty = qty + 1 WHERE item_id = ? AND location_id = ?`, pen, main); err != nil {
		t.Fatalf("update under the bypass: %v", err)
	}
	if got := env.stockRow(env.pen.ID, env.main, "USD"); got != "2/100" {
		t.Errorf("stock under the bypass = %s, want 2/100", got)
	}
	// Строка обхода, оставленная в транзакции, не дает ее зафиксировать.
	tx, err := env.svc.DB().BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(env.ctx, `INSERT INTO item_stocks_bypass (id) VALUES ('manual')`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err == nil {
		t.Fatal("commit with a left stock bypass row must fail")
	}
}

// Нарушение сообщается по первому недопустимому ключу (по возрастанию ключа); допустимый расход партии в той же
// операции не мешает. После отказа строка обхода не остается и защита остатков действует.
func TestStockViolationKeyOrder(t *testing.T) {
	env := newFIFOEnv(t)
	in := env.receipt(fifoDay(1), 5, 500)
	lot := env.lotOf(in.ID)
	wh2, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH2", Name: "Warehouse 2", Account: env.stock})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create location: %v, %v", vs, err)
	}
	avg := env.goods(env.createGroup("AVG").ID, "Avg").ID
	// Допустимый расход партии и расход средней с пустых складов (два недопустимых ключа средней).
	out := env.stockLn(env.loc, -2, -200)
	out.LotID = lot
	id := env.general(fifoDay(2), out,
		ledger.BatchLineInput{AccountID: env.stock, Amount: -10, ItemID: avg, LocationID: wh2.ID, Qty: -1},
		ledger.BatchLineInput{AccountID: env.stock, Amount: -10, ItemID: avg, LocationID: env.loc, Qty: -1},
		ledger.BatchLineInput{AccountID: env.exp, Amount: 220})
	before := env.allStocks()
	_, vs, err = env.svc.PostBatch(env.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	firstLoc := min(env.loc, wh2.ID)
	if len(vs) != 1 || vs[0].Key != ledger.KeyStockInsufficient || vs[0].Params["item_id"] != itoa(int64(avg)) ||
		vs[0].Params["location_id"] != itoa(int64(firstLoc)) {
		t.Fatalf("violations = %+v, want insufficient stock of item %d in location %d", vs, avg, firstLoc)
	}
	if env.allStocks() != before {
		t.Error("rejected posting changed stocks")
	}
	if n := env.queryInt(`SELECT count(*) FROM item_stocks_bypass`); n != 0 {
		t.Fatalf("bypass rows = %d", n)
	}
	if err = env.exec(`DELETE FROM item_stocks`); err == nil {
		t.Fatal("direct delete must fail after a failed posting")
	}
}

// Снять или поставить счет проведенной проводки-ТМЦ нельзя даже при обходе защиты автоматических операций: это
// изменило бы ее участие в остатках.
func TestStockLineAccountCannotBeCleared(t *testing.T) {
	env := newStockEnv(t)
	b := env.post(env.newBatch(env.stockLine(cGoods, 100, env.pen.ID, env.main, 1), env.line(cChecking, -100)))
	line := b.Lines[0].ID
	env.inTx(func(tx *sql.Tx) {
		err := withAutoBypass(env.ctx, tx, func() error {
			_, xerr := tx.ExecContext(env.ctx, `UPDATE ledger_trans SET ledger_account_id = NULL, currency_id = NULL WHERE id = ?`, line)
			return xerr
		})
		if want := "cannot set or clear the account of posted stock line " + itoa(line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	})
}

// Миграция 42 на БД версии 41 с проведенными данными: остатки не меняются, после нее остатки ведут триггеры, прямая
// правка отклоняется.
func TestMigrationStockTriggers(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	path := env.create("m42.ledgerit", p, Options{})
	if env.queryInt(`SELECT count(*) FROM item_stocks WHERE qty > 0`) == 0 {
		t.Fatal("test data has no item stocks")
	}
	stocks := env.allStocks()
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
	if _, err = prov.DownTo(env.ctx, 41); err != nil {
		t.Fatal(err)
	}
	if queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name IN ('item_stocks_bypass', 'item_stocks_guard_insert',
	  'item_stocks_guard_update', 'item_stocks_guard_delete', 'ledger_batch_posted_stock', 'ledger_trans_account_stock')`) != 0 {
		t.Fatal("stock triggers are left after Down")
	}
	// Без триггеров остаток правится напрямую (как прежде код приложения): портим и восстанавливаем.
	mustExecDB(t, env, db, `UPDATE item_stocks SET qty = qty + 1`)
	mustExecDB(t, env, db, `UPDATE item_stocks SET qty = qty - 1`)
	mustExecDB(t, env, db, "PRAGMA user_version = 41")
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.allStocks(); got != stocks {
		t.Errorf("stocks = %s, want %s", got, stocks)
	}
	env.assertStocksRecounted("migrated")
	if err = env.exec(`UPDATE item_stocks SET qty = qty + 1`); err == nil {
		t.Error("direct stock update must fail after the migration")
	}
}
