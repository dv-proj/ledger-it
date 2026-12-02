package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Пересчет остатков по проведенной истории. Остатки счетов (ledger_accounts.balance) и номенклатуры (item_stocks) -
// производные данные: проведение прибавляет к ним итоги проводок, снятие проведения вычитает (триггеры БД
// ledger_batch_posted_balance и ledger_batch_posted_stock). Поэтому они
// полностью восстанавливаются из проводок проведенных операций (ledger_batch.posted = 1): сумма складывается,
// порядок операций не важен. Проводки и операции процедуры не меняют; ограничения БД (CHECK и др.) не обходятся.

// accountTotalSQL - сумма проводок проведенных операций счета, внешний запрос задает ссылку на счет через
// ledger_accounts.id.
const accountTotalSQL = `ifnull((SELECT sum(t.amount) FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
	WHERE t.ledger_account_id = ledger_accounts.id AND b.posted = 1), 0)`

// RecountAccountBalances пересчитывает остатки счетов по проведенным проводкам: остаток счета - сумма проводок
// проведенных операций по счету (0, если проводок нет). В режиме RecountFix расхождения исправляются одним UPDATE;
// в режиме RecountCheck данные не меняются. Все в одной транзакции. Переполнение суммы - ошибка, ничего не меняется.
// Исправление пишет остаток при действующем обходе защиты остатков (withBalanceBypass).
func (s *Service) RecountAccountBalances(ctx context.Context, mode ledger.RecountMode) (ledger.BalanceRecount, error) {
	res, _, err := inTx(ctx, s, "account balances recount", func(tx *sql.Tx) (ledger.BalanceRecount, []ledger.Violation, error) {
		var res ledger.BalanceRecount
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ledger_accounts`).Scan(&res.Checked); err != nil {
			return res, nil, fmt.Errorf("count accounts: %w", err)
		}
		err := scanRows(ctx, tx, `SELECT id, full_code, balance, `+accountTotalSQL+` FROM ledger_accounts
			WHERE balance <> `+accountTotalSQL+` ORDER BY id`, nil, func(scan func(...any) error) error {
			var d ledger.BalanceDiff
			if err := scan(&d.Account, &d.FullCode, &d.Was, &d.Became); err != nil {
				return err
			}
			res.Diffs = append(res.Diffs, d)
			return nil
		})
		if err != nil {
			return res, nil, fmt.Errorf("read account balance differences: %w", err)
		}
		if mode == ledger.RecountFix && len(res.Diffs) > 0 {
			if err = withBalanceBypass(ctx, tx, func() error {
				if _, uerr := tx.ExecContext(ctx, `UPDATE ledger_accounts SET balance = `+accountTotalSQL+
					` WHERE balance <> `+accountTotalSQL); uerr != nil {
					return fmt.Errorf("fix account balances: %w", uerr)
				}
				return nil
			}); err != nil {
				return res, nil, err
			}
		}
		return res, nil, nil
	})
	return res, err
}

// stockSlot - ключ строки остатка: номенклатура, место хранения и партия (0 - средняя).
type stockSlot struct {
	item     ledger.ItemID
	location ledger.LocationID
	lot      ledger.LotID
}

// stockSum - количество и стоимость строки остатка.
type stockSum struct {
	qty    ledger.Quantity
	amount ledger.Amount
}

// postedStockSQL - итоги проводок-ТМЦ проведенных операций по (номенклатура, место, партия). Условия те же, что у
// ledger.PostingLine.AffectsStock: выбраны номенклатура-ТМЦ (не услуга), место хранения и счет; партия NULL - строка
// средней (0). Нулевые итоги пропускаются, как в триггере ledger_batch_posted_stock.
const postedStockSQL = `SELECT t.item_id, t.location_id, ifnull(t.item_lot_id, 0), sum(t.qty), sum(t.amount)
	FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id JOIN item i ON i.id = t.item_id
	WHERE b.posted = 1 AND i.item_type_id = 'item' AND t.location_id IS NOT NULL AND t.ledger_account_id IS NOT NULL
	GROUP BY t.item_id, t.location_id, ifnull(t.item_lot_id, 0)
	HAVING sum(t.qty) <> 0 OR sum(t.amount) <> 0`

// readStockSums читает строки остатка по запросу query (столбцы: номенклатура, место, партия, количество, стоимость).
func readStockSums(ctx context.Context, q rowsQueryer, query string) (map[stockSlot]stockSum, error) {
	res := map[stockSlot]stockSum{}
	err := scanRows(ctx, q, query, nil, func(scan func(...any) error) error {
		var (
			k stockSlot
			v stockSum
		)
		if err := scan(&k.item, &k.location, &k.lot, &v.qty, &v.amount); err != nil {
			return err
		}
		res[k] = v
		return nil
	})
	return res, err
}

// RecountItemStocks пересчитывает остатки номенклатуры (item_stocks) по проведенным проводкам-ТМЦ: итоги количества и
// стоимости по (номенклатура, место, партия); строки без партии (item_lot_id = 0) - средняя, с партией - остатки
// партий FIFO. Остатки восстанавливаются полностью: любое движение остатка создает только проведение проводок
// с номенклатурой, местом и счетом (триггер ledger_batch_posted_stock), а партия строки хранится в
// ledger_trans.item_lot_id.
// Отсутствующая строка равна 0/0. В режиме RecountFix строка приводится к итогу: нет строки - создается, строка
// партии с нулевым итогом удаляется (как при проведении), строка средней обнуляется и остается (как при снятии
// проведения). Исправление пишет строки при действующем обходе защиты остатков (withStockBypass); ограничения CHECK
// не обходятся: если итог истории недопустим как остаток, исправление отклоняется ошибкой и ничего не меняет. Все в
// одной транзакции.
func (s *Service) RecountItemStocks(ctx context.Context, mode ledger.RecountMode) (ledger.StockRecount, error) {
	res, _, err := inTx(ctx, s, "item stocks recount", func(tx *sql.Tx) (ledger.StockRecount, []ledger.Violation, error) {
		var res ledger.StockRecount
		want, err := readStockSums(ctx, tx, postedStockSQL)
		if err != nil {
			return res, nil, fmt.Errorf("sum posted stock lines: %w", err)
		}
		have, err := readStockSums(ctx, tx, `SELECT item_id, location_id, item_lot_id, qty, amount FROM item_stocks`)
		if err != nil {
			return res, nil, fmt.Errorf("read item stocks: %w", err)
		}
		res.Checked, res.Diffs = stockDiffsOf(want, have)
		if mode == ledger.RecountFix && len(res.Diffs) > 0 {
			if err = withStockBypass(ctx, tx, func() error {
				for _, d := range res.Diffs {
					if ferr := fixStockRow(ctx, tx, d, have); ferr != nil {
						return ferr
					}
				}
				return nil
			}); err != nil {
				return res, nil, err
			}
		}
		return res, nil, nil
	})
	return res, err
}

// stockDiffsOf сравнивает итоги проведенной истории want с хранимыми строками have: возвращает число проверенных ключей
// и расхождения по возрастанию ключа (отсутствующая строка - 0/0).
func stockDiffsOf(want, have map[stockSlot]stockSum) (int, []ledger.StockDiff) {
	keys := make(map[stockSlot]struct{}, len(want)+len(have))
	for k := range want {
		keys[k] = struct{}{}
	}
	for k := range have {
		keys[k] = struct{}{}
	}
	var diffs []ledger.StockDiff
	for k := range keys {
		if w, h := want[k], have[k]; w != h {
			diffs = append(diffs, ledger.StockDiff{
				StockKey: ledger.StockKey{Item: k.item, Location: k.location}, Lot: k.lot,
				WasQty: h.qty, WasAmount: h.amount, BecameQty: w.qty, BecameAmount: w.amount})
		}
	}
	slices.SortFunc(diffs, func(x, y ledger.StockDiff) int {
		return cmp.Or(cmp.Compare(x.Item, y.Item), cmp.Compare(x.Location, y.Location), cmp.Compare(x.Lot, y.Lot))
	})
	return len(keys), diffs
}

// fixStockRow приводит строку остатка к итогу проведенной истории d.Became*; have - строки, существовавшие до пересчета.
func fixStockRow(ctx context.Context, tx *sql.Tx, d ledger.StockDiff, have map[stockSlot]stockSum) error {
	k := stockSlot{item: d.Item, location: d.Location, lot: d.Lot}
	_, exists := have[k]
	zero := d.BecameQty == 0 && d.BecameAmount == 0
	var err error
	switch {
	case zero && d.Lot != 0:
		_, err = tx.ExecContext(ctx, `DELETE FROM item_stocks WHERE item_id = ? AND location_id = ? AND item_lot_id = ?`,
			int64(d.Item), int64(d.Location), int64(d.Lot))
	case exists:
		_, err = tx.ExecContext(ctx, `UPDATE item_stocks SET qty = ?, amount = ? WHERE item_id = ? AND location_id = ? AND item_lot_id = ?`,
			int64(d.BecameQty), int64(d.BecameAmount), int64(d.Item), int64(d.Location), int64(d.Lot))
	default:
		_, err = tx.ExecContext(ctx, `INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES (?, ?, ?, ?, ?)`,
			int64(d.Item), int64(d.Location), int64(d.Lot), int64(d.BecameQty), int64(d.BecameAmount))
	}
	if err != nil {
		if isCheckError(err) {
			err = errors.Join(ErrRecountInvalidStock, err)
		}
		return fmt.Errorf("fix stock of item %d in location %d lot %d: %w", d.Item, d.Location, d.Lot, err)
	}
	return nil
}

// ErrRecountInvalidStock - итог проведенной истории недопустим как остаток (отрицательное количество или стоимость,
// стоимость без количества): исправить остаток нельзя, проводки нужно исправлять отдельно.
var ErrRecountInvalidStock = errors.New("posted history gives an invalid stock")
