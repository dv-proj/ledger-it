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
// стоимости сначала складываются по (номенклатура, место хранения, счет), затем каждый итог прибавляется к строке
// остатка (addStock; строка создается при первом движении). При revert (снятие проведения) итоги вычитаются. Ключи с
// нулевыми итогами пропускаются. Сложение с остатком идет в Go с проверкой переполнения: переполнение - нарушение
// error.stock_overflow. Допустимость остатка (не отрицательные количество и сумма, нет суммы без количества)
// гарантируют ограничения CHECK таблицы: их нарушение превращается в нарушение операции (post -
// error.stock_insufficient, unpost - error.stock_unpost_insufficient), транзакцию откатывает вызывающий. Стоимость
// списания вводит пользователь, средняя стоимость не вычисляется.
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
		overflow := errors.Is(err, ledger.ErrQuantityOverflow) || errors.Is(err, ledger.ErrAmountOverflow)
		if !overflow && !isCheckError(err) {
			return nil, fmt.Errorf("update stock of item %d in location %d on account %d: %w", d.Item, d.Location, d.Account, err)
		}
		names, nerr := stockNames(ctx, tx, d.StockKey)
		if nerr != nil {
			return nil, nerr
		}
		switch {
		case overflow:
			return []ledger.Violation{ledger.StockOverflow(d.StockKey, names)}, nil
		case revert:
			return []ledger.Violation{ledger.StockUnpostInsufficient(d.StockKey, names)}, nil
		default:
			return []ledger.Violation{ledger.StockInsufficient(d.StockKey, names)}, nil
		}
	}
	return nil, nil
}

// addStock прибавляет изменение к строке остатка, а если строки нет - создает ее. Текущий остаток читается и
// складывается с изменением в Go (ledger.AddQuantities, ledger.AddAmounts): при переполнении возвращается ошибка
// ledger.ErrQuantityOverflow или ledger.ErrAmountOverflow, строка не меняется. Отрицательный итог (и отрицательное
// изменение для отсутствующей строки) отклоняет CHECK таблицы - остатка не хватает.
func addStock(ctx context.Context, tx *sql.Tx, d ledger.StockDelta) error {
	var qty, amount int64
	err := tx.QueryRowContext(ctx, `SELECT qty, amount FROM item_stocks
	  WHERE item_id = ? AND location_id = ? AND ledger_account_id = ?`,
		int64(d.Item), int64(d.Location), int64(d.Account)).Scan(&qty, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, `INSERT INTO item_stocks (item_id, location_id, ledger_account_id, currency_id, qty, amount)
		  VALUES (?, ?, ?, ?, ?, ?)`, int64(d.Item), int64(d.Location), int64(d.Account), string(d.Currency), int64(d.Qty), int64(d.Amount))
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
	_, err = tx.ExecContext(ctx, `UPDATE item_stocks SET qty = ?, amount = ?
	  WHERE item_id = ? AND location_id = ? AND ledger_account_id = ?`,
		int64(newQty), int64(newAmount), int64(d.Item), int64(d.Location), int64(d.Account))
	return err
}

// isCheckError сообщает, что ошибка - нарушение ограничения CHECK SQLite (по расширенному коду результата).
func isCheckError(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_CHECK
}

// stockNames читает название номенклатуры, код места хранения и полный код счета для текста нарушения.
func stockNames(ctx context.Context, q queryer, k ledger.StockKey) (ledger.StockNames, error) {
	var n ledger.StockNames
	if err := q.QueryRowContext(ctx, `SELECT i.name, l.code, a.full_code FROM item i, location l, ledger_accounts a
	  WHERE i.id = ? AND l.id = ? AND a.id = ?`, int64(k.Item), int64(k.Location), int64(k.Account)).
		Scan(&n.Item, &n.Location, &n.Account); err != nil {
		return ledger.StockNames{}, fmt.Errorf("read names of stock %d/%d/%d: %w", k.Item, k.Location, k.Account, err)
	}
	return n, nil
}
