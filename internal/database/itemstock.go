package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// stockSumSource - остатки по (номенклатура, место хранения): партии FIFO складываются, партии нет.
const stockSumSource = `(SELECT item_id, location_id, 0 AS item_lot_id, sum(qty) AS qty, sum(amount) AS amount
	          FROM item_stocks
	         GROUP BY item_id, location_id)`

// stockLotSource - остатки по партиям: строка item_stocks как есть (item_lot_id 0 - строка средней).
const stockLotSource = `(SELECT item_id, location_id, item_lot_id, qty, amount FROM item_stocks)`

// docBatchSQL - документы, разнесенные в операции главной книги: (ledger_batch_id, id документа) по всем таблицам
// документов со ссылкой на операцию (вид документа определяет тип операции). Строится один раз на запрос
// (MATERIALIZED) и читается только для строк с партией.
const docBatchSQL = `SELECT ledger_batch_id AS batch_id, id FROM purch_table WHERE ledger_batch_id IS NOT NULL
	UNION ALL SELECT ledger_batch_id, id FROM sales_table WHERE ledger_batch_id IS NOT NULL
	UNION ALL SELECT ledger_batch_id, id FROM invent_journal WHERE ledger_batch_id IS NOT NULL
	UNION ALL SELECT ledger_batch_id, id FROM account_movement_table WHERE ledger_batch_id IS NOT NULL
	UNION ALL SELECT ledger_batch_id, id FROM exchange_table WHERE ledger_batch_id IS NOT NULL
	UNION ALL SELECT ledger_batch_id, id FROM contract_batch WHERE ledger_batch_id IS NOT NULL
	UNION ALL SELECT ledger_batch_id, id FROM period_close`

// ListItemStocks возвращает остатки номенклатуры по фильтру: по группам (обход дерева), названию номенклатуры,
// коду места хранения, счету склада и коду валюты. Фильтр по группе включает подгруппы. Счет и валюта остатка - счет
// склада и его валюта. Без ByLots остатки партий FIFO складываются: одна строка на (номенклатура, место хранения);
// с ByLots - строка на каждую партию (по дате партии, затем id) с ее операцией-источником и документом, строка
// средней - одна, без партии.
func (s *Service) ListItemStocks(ctx context.Context, f ledger.ItemStockFilter) ([]ledger.ItemStock, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	source := stockSumSource
	if f.ByLots {
		source = stockLotSource
	}
	rows, err := db.QueryContext(ctx, `WITH doc AS MATERIALIZED (`+docBatchSQL+`)
	SELECT i.id, ifnull(i.sku, ''), i.name, g.full_code, t.id, t.label,
	        l.id, l.code, l.name, a.id, a.full_code, a.name, c.id, c.denom, c.symbol, u.id, u.code, u.name, u.denom, s.qty, s.amount,
	        s.item_lot_id, ifnull(il.lot_date_time, 0), ifnull(lb.id, 0), ifnull(op.id, ''), ifnull(op.label, ''),
	        CASE WHEN lb.id IS NULL THEN 0 ELSE ifnull((SELECT min(d.id) FROM doc d WHERE d.batch_id = lb.id), 0) END
	  FROM `+source+` s
	  JOIN item i ON i.id = s.item_id
	  JOIN item_group g ON g.id = i.item_group_id
	  JOIN item_type t ON t.id = i.item_type_id
	  JOIN unit u ON u.id = i.unit_id
	  JOIN location l ON l.id = s.location_id
	  LEFT JOIN ledger_accounts a ON a.id = l.account_id
	  LEFT JOIN currency c ON c.id = a.currency_id
	  LEFT JOIN item_lot il ON il.id = s.item_lot_id
	  LEFT JOIN ledger_batch lb ON lb.id = il.ledger_batch_id
	  LEFT JOIN ledger_operation op ON op.id = lb.ledger_operation_id
	 WHERE (? = 0 OR s.location_id = +?) AND (? = '' OR a.currency_id = +?) AND (? = 0 OR s.item_id = +?)
	   AND (? = 0 OR l.account_id = +?)
	   AND `+subgroupCond+` AND (? = 0 OR s.qty > 0)
	 ORDER BY g.lft, i.name, i.id, l.code, a.full_code, il.lot_date_time, s.item_lot_id`,
		int64(f.Location), int64(f.Location), string(f.Currency), string(f.Currency), int64(f.Item), int64(f.Item),
		int64(f.Account), int64(f.Account),
		int64(f.Group), int64(f.Group), int64(f.Group), f.HideZero)
	if err != nil {
		return nil, fmt.Errorf("list item stocks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.ItemStock
	for rows.Next() {
		var st ledger.ItemStock
		var (
			accID, denom                    sql.NullInt64
			accCode, accName, curID, symbol sql.NullString
		)
		if err = rows.Scan(&st.Item.ID, &st.Item.SKU, &st.Item.Name, &st.Item.GroupFullCode, &st.Type.ID, &st.Type.Label,
			&st.Location.ID, &st.Location.Code, &st.Location.Name, &accID, &accCode,
			&accName, &curID, &denom, &symbol,
			&st.Unit.ID, &st.Unit.Code, &st.Unit.Name, &st.Unit.Denom, &st.Qty, &st.Amount,
			&st.Lot.ID, &st.Lot.DateTime, &st.Lot.Batch, &st.Lot.Operation.ID, &st.Lot.Operation.Label,
			&st.Lot.DocID); err != nil {
			return nil, fmt.Errorf("scan item stock: %w", err)
		}
		st.Lot.Operation.IsAuto = st.Lot.Operation.ID.IsAuto()
		st.Account = ledger.StockAccount{ID: ledger.AccountID(accID.Int64), FullCode: accCode.String, Name: accName.String}
		st.Currency = ledger.StockCurrency{ID: ledger.CurrencyID(curID.String), Denom: ledger.Denom(denom.Int64),
			Symbol: symbol.String}
		if matchesSearch(f.Search, st.Item.Name, st.Item.SKU) {
			res = append(res, st)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list item stocks: %w", err)
	}
	return res, nil
}
