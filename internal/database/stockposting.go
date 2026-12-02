package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Остатки номенклатуры (item_stocks) меняет триггер БД ledger_batch_posted_stock при смене признака проведения
// операции (setPosted): итоги проводок-ТМЦ по (номенклатура, место, партия) прибавляются к строкам остатков, при снятии
// проведения - вычитаются. Недопустимый итог и переполнение триггер отклоняет ошибкой с ключом остатка;
// stockTriggerViolations превращает ее в нарушение операции. Стоимость списания средней вводит пользователь или
// документ, средняя стоимость здесь не вычисляется.

// stockTriggerRe разбирает текст ошибки триггера ledger_batch_posted_stock: вид отказа, номенклатура и место.
var stockTriggerRe = regexp.MustCompile(`item stock (overflow|insufficient): item (\d+), location (\d+)`)

// stockTriggerViolations превращает отказ триггера остатков номенклатуры в нарушение: переполнение -
// error.stock_overflow, недопустимый остаток - error.stock_insufficient (при revert, снятии проведения, -
// error.stock_unpost_insufficient). Для другой ошибки возвращает (nil, nil).
func stockTriggerViolations(ctx context.Context, q queryer, err error, revert bool) ([]ledger.Violation, error) {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return nil, nil
	}
	m := stockTriggerRe.FindStringSubmatch(se.Error())
	if m == nil {
		return nil, nil
	}
	item, ierr := strconv.ParseInt(m[2], 10, 64)
	loc, lerr := strconv.ParseInt(m[3], 10, 64)
	if ierr != nil || lerr != nil {
		return nil, fmt.Errorf("parse stock trigger error %q: %w", se.Error(), errors.Join(ierr, lerr))
	}
	k := ledger.StockKey{Item: ledger.ItemID(item), Location: ledger.LocationID(loc)}
	names, err := stockNames(ctx, q, k)
	if err != nil {
		return nil, err
	}
	switch {
	case m[1] == "overflow":
		return []ledger.Violation{ledger.StockOverflow(k, names)}, nil
	case revert:
		return []ledger.Violation{ledger.StockUnpostInsufficient(k, names)}, nil
	default:
		return []ledger.Violation{ledger.StockInsufficient(k, names)}, nil
	}
}

// withStockBypass выполняет fn при действующем обходе защиты остатков номенклатуры (item_stocks_bypass, строка
// 'manual'): fn пишет item_stocks сам, триггер проведения остатки не меняет. Вызывать только из кода, который ведет
// остатки сам (пересчет остатков).
func withStockBypass(ctx context.Context, tx *sql.Tx, fn func() error) error {
	return withBypassRow(ctx, tx, "item_stocks_bypass", "item stock", fn)
}

// isCheckError сообщает, что ошибка - нарушение ограничения CHECK SQLite (по расширенному коду результата).
func isCheckError(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_CHECK
}

// stockNames читает название номенклатуры и код места хранения для текста нарушения (места нет - пустой код).
func stockNames(ctx context.Context, q queryer, k ledger.StockKey) (ledger.StockNames, error) {
	var n ledger.StockNames
	if err := q.QueryRowContext(ctx, `SELECT i.name, ifnull(l.code, '') FROM item i LEFT JOIN location l ON l.id = ? WHERE i.id = ?`,
		int64(k.Location), int64(k.Item)).Scan(&n.Item, &n.Location); err != nil {
		return ledger.StockNames{}, fmt.Errorf("read names of stock %d/%d: %w", k.Item, k.Location, err)
	}
	return n, nil
}
