package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// applyLineStocks меняет остатки номенклатуры (item_stocks) на итоги проводок-ТМЦ операции: суммы количества и
// стоимости сначала складываются по (номенклатура, место хранения) у строк средней и по (номенклатура, место, партия)
// у строк FIFO, затем каждый итог прибавляется к строке остатка (addStock - строка средней, item_lot_id = 0; addLotStock -
// строка партии; строка создается при первом движении). При revert (снятие проведения) итоги вычитаются. Ключи с
// нулевыми итогами пропускаются. Сложение с остатком идет в Go с проверкой переполнения: переполнение - нарушение
// error.stock_overflow. Допустимость остатка (не отрицательные количество и сумма, нет суммы без количества)
// гарантируют ограничения CHECK таблицы: их нарушение превращается в нарушение операции (post -
// error.stock_insufficient, unpost - error.stock_unpost_insufficient), транзакцию откатывает вызывающий. Стоимость
// списания средней вводит пользователь или документ, средняя стоимость здесь не вычисляется.
func applyLineStocks(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine, revert bool) ([]ledger.Violation, error) {
	deltas, err := ledger.StockDeltas(lines, revert)
	if err != nil {
		return nil, err
	}
	for _, d := range deltas {
		if vs, serr := stockUpdateResult(ctx, tx, d.StockKey, addStock(ctx, tx, d), revert); serr != nil || len(vs) > 0 {
			return vs, serr
		}
	}
	lots, err := ledger.LotStockDeltas(lines, revert)
	if err != nil {
		return nil, err
	}
	for _, d := range lots {
		if vs, serr := stockUpdateResult(ctx, tx, d.StockKey, addLotStock(ctx, tx, d), revert); serr != nil || len(vs) > 0 {
			return vs, serr
		}
	}
	return nil, nil
}

// stockUpdateResult превращает ошибку правки строки остатка ключа k в нарушение: переполнение - error.stock_overflow,
// отказ CHECK - error.stock_insufficient (при revert - error.stock_unpost_insufficient); другие ошибки возвращаются.
func stockUpdateResult(ctx context.Context, q queryer, k ledger.StockKey, err error, revert bool) ([]ledger.Violation, error) {
	if err == nil {
		return nil, nil
	}
	overflow := errors.Is(err, ledger.ErrQuantityOverflow) || errors.Is(err, ledger.ErrAmountOverflow)
	if !overflow && !isCheckError(err) {
		return nil, fmt.Errorf("update stock of item %d in location %d: %w", k.Item, k.Location, err)
	}
	names, nerr := stockNames(ctx, q, k)
	if nerr != nil {
		return nil, nerr
	}
	switch {
	case overflow:
		return []ledger.Violation{ledger.StockOverflow(k, names)}, nil
	case revert:
		return []ledger.Violation{ledger.StockUnpostInsufficient(k, names)}, nil
	default:
		return []ledger.Violation{ledger.StockInsufficient(k, names)}, nil
	}
}

// addLotStock прибавляет изменение к строке остатка партии d.Lot на складе, а если строки нет - создает ее (в том
// числе при отмене расхода, обнулившего партию). Строка, ставшая 0/0, удаляется: запись item_lot остается.
// Переполнение и отказ CHECK - как у addStock.
func addLotStock(ctx context.Context, tx *sql.Tx, d ledger.LotStockDelta) error {
	var qty, amount int64
	err := tx.QueryRowContext(ctx, `SELECT qty, amount FROM item_stocks WHERE item_id = ? AND location_id = ? AND item_lot_id = ?`,
		int64(d.Item), int64(d.Location), int64(d.Lot)).Scan(&qty, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, `INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES (?, ?, ?, ?, ?)`,
			int64(d.Item), int64(d.Location), int64(d.Lot), int64(d.Qty), int64(d.Amount))
		return err
	}
	if err != nil {
		return err
	}
	newQty, err := ledger.AddQuantities(ledger.Quantity(qty), d.Qty)
	if err != nil {
		return err
	}
	newAmount, err := ledger.AddAmounts(ledger.Amount(amount), d.Amount)
	if err != nil {
		return err
	}
	if newQty == 0 && newAmount == 0 {
		_, err = tx.ExecContext(ctx, `DELETE FROM item_stocks WHERE item_id = ? AND location_id = ? AND item_lot_id = ?`,
			int64(d.Item), int64(d.Location), int64(d.Lot))
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE item_stocks SET qty = ?, amount = ? WHERE item_id = ? AND location_id = ? AND item_lot_id = ?`,
		int64(newQty), int64(newAmount), int64(d.Item), int64(d.Location), int64(d.Lot))
	return err
}

// addStock прибавляет изменение к строке остатка средней (item_lot_id = 0), а если строки нет - создает ее. Текущий
// остаток читается и складывается с изменением в Go (ledger.AddQuantities, ledger.AddAmounts): при переполнении возвращается ошибка
// ledger.ErrQuantityOverflow или ledger.ErrAmountOverflow, строка не меняется. Отрицательный итог (и отрицательное
// изменение для отсутствующей строки) отклоняет CHECK таблицы - остатка не хватает.
func addStock(ctx context.Context, tx *sql.Tx, d ledger.StockDelta) error {
	var qty, amount int64
	err := tx.QueryRowContext(ctx, `SELECT qty, amount FROM item_stocks WHERE item_id = ? AND location_id = ? AND item_lot_id = 0`,
		int64(d.Item), int64(d.Location)).Scan(&qty, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, `INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES (?, ?, 0, ?, ?)`,
			int64(d.Item), int64(d.Location), int64(d.Qty), int64(d.Amount))
		return err
	}
	if err != nil {
		return err
	}
	newQty, err := ledger.AddQuantities(ledger.Quantity(qty), d.Qty)
	if err != nil {
		return err
	}
	newAmount, err := ledger.AddAmounts(ledger.Amount(amount), d.Amount)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE item_stocks SET qty = ?, amount = ? WHERE item_id = ? AND location_id = ? AND item_lot_id = 0`,
		int64(newQty), int64(newAmount), int64(d.Item), int64(d.Location))
	return err
}

// isCheckError сообщает, что ошибка - нарушение ограничения CHECK SQLite (по расширенному коду результата).
func isCheckError(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_CHECK
}

// isForeignKeyError сообщает, что ошибка - нарушение внешнего ключа SQLite (по расширенному коду результата).
func isForeignKeyError(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY
}

// stockNames читает название номенклатуры и код места хранения для текста нарушения.
func stockNames(ctx context.Context, q queryer, k ledger.StockKey) (ledger.StockNames, error) {
	var n ledger.StockNames
	if err := q.QueryRowContext(ctx, `SELECT i.name, l.code FROM item i, location l WHERE i.id = ? AND l.id = ?`,
		int64(k.Item), int64(k.Location)).Scan(&n.Item, &n.Location); err != nil {
		return ledger.StockNames{}, fmt.Errorf("read names of stock %d/%d: %w", k.Item, k.Location, err)
	}
	return n, nil
}
