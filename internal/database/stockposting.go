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
// стоимости сначала складываются по (номенклатура, место хранения, валюта), затем каждый итог одной правкой
// прибавляется к строке остатка (addStock; строка создается при первом движении). При revert (снятие проведения) итоги
// вычитаются. Ключи с нулевыми итогами пропускаются. Допустимость остатка (не отрицательные количество и сумма,
// нет суммы без количества) гарантируют ограничения CHECK таблицы: их нарушение превращается в нарушение
// операции (post - error.stock_insufficient, unpost - error.stock_unpost_insufficient), транзакцию откатывает
// вызывающий. Стоимость списания вводит пользователь, средняя стоимость не вычисляется.
func applyLineStocks(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine, revert bool) ([]ledger.Violation, error) {
	deltas, err := ledger.StockDeltas(lines, revert)
	if err != nil {
		return nil, err
	}
	for _, d := range deltas {
		err = addStock(ctx, tx, d)
		if err == nil {
			continue
		}
		if !isCheckError(err) {
			return nil, fmt.Errorf("update stock of item %d in location %d (%s): %w", d.Item, d.Location, d.Currency, err)
		}
		item, location, nerr := stockNames(ctx, tx, d.StockKey)
		if nerr != nil {
			return nil, nerr
		}
		if revert {
			return []ledger.Violation{ledger.StockUnpostInsufficient(d.StockKey, item, location)}, nil
		}
		return []ledger.Violation{ledger.StockInsufficient(d.StockKey, item, location)}, nil
	}
	return nil, nil
}

// addStock прибавляет изменение к строке остатка, а если строки нет - создает ее. Одним INSERT ... ON CONFLICT
// DO UPDATE это не сделать: SQLite проверяет CHECK таблицы на вставляемой строке до разрешения конфликта, и
// отрицательное изменение (списание) отклонялось бы даже при достаточном остатке. Для отсутствующей строки
// отрицательное изменение отклоняет CHECK - остатка нет.
func addStock(ctx context.Context, tx *sql.Tx, d ledger.StockDelta) error {
	res, err := tx.ExecContext(ctx, `UPDATE item_stocks SET qty = qty + ?, amount = amount + ?
	  WHERE item_id = ? AND location_id = ? AND currency_id = ?`,
		int64(d.Qty), int64(d.Amount), int64(d.Item), int64(d.Location), string(d.Currency))
	if err != nil {
		return err
	}
	if n, nerr := res.RowsAffected(); nerr != nil || n > 0 {
		return nerr
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO item_stocks (item_id, location_id, currency_id, qty, amount)
	  VALUES (?, ?, ?, ?, ?)`, int64(d.Item), int64(d.Location), string(d.Currency), int64(d.Qty), int64(d.Amount))
	return err
}

// isCheckError сообщает, что ошибка - нарушение ограничения CHECK SQLite (по расширенному коду результата).
func isCheckError(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_CHECK
}

// stockNames читает название номенклатуры и код места хранения для текста нарушения.
func stockNames(ctx context.Context, q queryer, k ledger.StockKey) (item, location string, err error) {
	if err = q.QueryRowContext(ctx, `SELECT i.name, l.code FROM item i, location l WHERE i.id = ? AND l.id = ?`,
		int64(k.Item), int64(k.Location)).Scan(&item, &location); err != nil {
		return "", "", fmt.Errorf("read names of stock %d/%d: %w", k.Item, k.Location, err)
	}
	return item, location, nil
}
