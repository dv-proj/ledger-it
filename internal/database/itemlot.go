package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// lotStockSource - остаток партий: строка на партию с суммой количества по всем складам или (при подстановке
// lotStockLocation) по одному складу; сумма и валюта - только если у всех складов партии есть счета в одной валюте
// (иначе сумма 0 и валюты нет).
const lotStockSource = `(SELECT st.item_lot_id,
	        sum(st.qty) AS qty,
	        CASE WHEN count(DISTINCT a.currency_id) = 1 AND count(a.currency_id) = count(*) THEN sum(st.amount) ELSE 0 END AS amount,
	        CASE WHEN count(DISTINCT a.currency_id) = 1 AND count(a.currency_id) = count(*) THEN min(a.currency_id) END AS currency_id
	   FROM item_stocks st
	   JOIN location l ON l.id = st.location_id
	   LEFT JOIN ledger_accounts a ON a.id = l.account_id
	  WHERE st.item_lot_id <> 0 %s
	  GROUP BY st.item_lot_id)`

// lotStockLocation - условие lotStockSource: остаток только на складе (аргумент - id склада).
const lotStockLocation = `AND st.location_id = +?`

// ListItemLots возвращает партии FIFO по фильтру (номенклатура, типы операций-источников) в порядке очереди FIFO: по
// дате партии (дате операции-источника), затем id (при f.NewestFirst - в обратном порядке); у партии - операция-
// источник и остаток по всем складам или (f.Location <> 0) только на складе f.Location.
func (s *Service) ListItemLots(ctx context.Context, f ledger.ItemLotFilter) ([]ledger.ItemLot, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	return listItemLots(ctx, db, f)
}

// listItemLots - ListItemLots в запросе q (БД или транзакция).
func listItemLots(ctx context.Context, q rowsQueryer, f ledger.ItemLotFilter) ([]ledger.ItemLot, error) {
	var (
		cond string
		args []any
	)
	stockCond := ""
	if f.Location != 0 {
		stockCond = lotStockLocation
		args = append(args, int64(f.Location))
	}
	if f.Lot != 0 {
		cond += ` AND il.id = +?`
		args = append(args, int64(f.Lot))
	}
	if len(f.Items) > 0 {
		cond += ` AND il.item_id IN (` + placeholders(len(f.Items)) + `)`
		for _, id := range f.Items {
			args = append(args, int64(id))
		}
	}
	order := `b.date_time, il.id`
	if f.NewestFirst {
		order = `b.date_time DESC, il.id DESC`
	}
	opsCond, opsArgs := batchOperationsCond(f.Operations)
	cond += opsCond
	args = append(args, opsArgs...)
	//nolint:gosec // условия - только заполнители ? (значения - аргументы), порядок - константа
	rows, err := q.QueryContext(ctx, `SELECT il.id, i.id, ifnull(i.sku, ''), i.name, g.full_code,
	        u.id, u.code, u.name, u.denom, b.date_time,
	        b.id, b.date_time, b.notes, b.posted, o.id, o.label, o.is_auto,
	        ifnull(s.qty, 0), ifnull(s.amount, 0), c.id, c.denom, c.symbol
	  FROM item_lot il
	  JOIN item i ON i.id = il.item_id
	  JOIN item_group g ON g.id = i.item_group_id
	  JOIN unit u ON u.id = i.unit_id
	  JOIN ledger_batch b ON b.id = il.ledger_batch_id
	  JOIN ledger_operation o ON o.id = b.ledger_operation_id
	  LEFT JOIN `+fmt.Sprintf(lotStockSource, stockCond)+` s ON s.item_lot_id = il.id
	  LEFT JOIN currency c ON c.id = s.currency_id
	 WHERE 1 = 1`+cond+`
	 ORDER BY `+order, args...)
	if err != nil {
		return nil, fmt.Errorf("list item lots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.ItemLot
	for rows.Next() {
		var (
			l             ledger.ItemLot
			curID, symbol sql.NullString
			denom         sql.NullInt64
		)
		if err = rows.Scan(&l.ID, &l.Item.ID, &l.Item.SKU, &l.Item.Name, &l.Item.GroupFullCode,
			&l.Unit.ID, &l.Unit.Code, &l.Unit.Name, &l.Unit.Denom, &l.DateTime,
			&l.Batch, &l.BatchDateTime, &l.BatchNotes, &l.Posted, &l.Operation.ID, &l.Operation.Label, &l.Operation.IsAuto,
			&l.Qty, &l.Amount, &curID, &denom, &symbol); err != nil {
			return nil, fmt.Errorf("scan item lot: %w", err)
		}
		l.Currency = ledger.StockCurrency{ID: ledger.CurrencyID(curID.String), Denom: ledger.Denom(denom.Int64),
			Symbol: symbol.String}
		res = append(res, l)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list item lots: %w", err)
	}
	return res, nil
}

// ListItemLotEntries возвращает проводки партии (ledger_trans.item_lot_id = lot) с их операциями: по дате операции,
// затем id операции и id проводки. Неизвестная партия - пустой список.
func (s *Service) ListItemLotEntries(ctx context.Context, lot ledger.LotID) ([]ledger.ItemLotEntry, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT t.id, b.id, b.date_time, o.id, o.label, o.is_auto,
	        a.id, a.full_code, a.name, c.id, c.denom, c.symbol, loc.id, loc.code, loc.name, t.qty, t.amount, t.note
	  FROM ledger_trans t
	  JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  JOIN ledger_operation o ON o.id = b.ledger_operation_id
	  LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	  LEFT JOIN currency c ON c.id = t.currency_id
	  LEFT JOIN location loc ON loc.id = t.location_id
	 WHERE t.item_lot_id = +?
	 ORDER BY b.date_time, b.id, t.id`, int64(lot))
	if err != nil {
		return nil, fmt.Errorf("list item lot entries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.ItemLotEntry
	for rows.Next() {
		var (
			e                               ledger.ItemLotEntry
			accID, denom, locID             sql.NullInt64
			accCode, accName, curID, symbol sql.NullString
			locCode, locName                sql.NullString
		)
		if err = rows.Scan(&e.ID, &e.Batch, &e.BatchDateTime, &e.Operation.ID, &e.Operation.Label, &e.Operation.IsAuto,
			&accID, &accCode, &accName, &curID, &denom, &symbol, &locID, &locCode, &locName, &e.Qty, &e.Amount,
			&e.Note); err != nil {
			return nil, fmt.Errorf("scan item lot entry: %w", err)
		}
		e.Account = ledger.StockAccount{ID: ledger.AccountID(accID.Int64), FullCode: accCode.String, Name: accName.String}
		e.Currency = ledger.StockCurrency{ID: ledger.CurrencyID(curID.String), Denom: ledger.Denom(denom.Int64),
			Symbol: symbol.String}
		e.Location = ledger.LocationRef{ID: ledger.LocationID(locID.Int64), Code: locCode.String, Name: locName.String}
		res = append(res, e)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list item lot entries: %w", err)
	}
	return res, nil
}

// CreateItemLot явно создает партию номенклатуры item для ручной операции batch (только строку item_lot: проводок не
// создает и не меняет). Нарушения: операции нет, она проведена или не ручная (не general: партии документов создают сами
// документы), номенклатуры нет, она услуга или ее действующий способ оценки не FIFO. Возвращает созданную партию с
// остатком (пустым).
func (s *Service) CreateItemLot(ctx context.Context, batch ledger.BatchID, item ledger.ItemID) (ledger.ItemLot, []ledger.Violation, error) {
	return inTx(ctx, s, "item lot create", func(tx *sql.Tx) (ledger.ItemLot, []ledger.Violation, error) {
		if vs, err := createLotViolations(ctx, tx, batch, item); err != nil || len(vs) > 0 {
			return ledger.ItemLot{}, vs, err
		}
		id, err := createLot(ctx, tx, item, batch)
		if err != nil {
			return ledger.ItemLot{}, nil, err
		}
		list, err := listItemLots(ctx, tx, ledger.ItemLotFilter{Lot: id})
		if err != nil || len(list) != 1 {
			return ledger.ItemLot{}, nil, errors.Join(err, fmt.Errorf("read created item lot %d", id))
		}
		return list[0], nil, nil
	})
}

// createLotViolations проверяет, что партию номенклатуры item можно создать для операции batch (см. CreateItemLot).
func createLotViolations(ctx context.Context, q queryer, batch ledger.BatchID, item ledger.ItemID) ([]ledger.Violation, error) {
	h, err := readBatchHeader(ctx, q, batch)
	switch {
	case errors.Is(err, ErrBatchNotFound):
		return []ledger.Violation{ledger.ItemLotBatchUnknown(batch)}, nil
	case err != nil:
		return nil, err
	case h.Posted:
		return []ledger.Violation{ledger.ItemLotBatchPosted(ledger.FieldItemLotBatch, batch)}, nil
	case h.Operation != ledger.General:
		return []ledger.Violation{ledger.ItemLotBatchNotGeneral(ledger.FieldItemLotBatch, batch)}, nil
	}
	var (
		name     string
		itemType ledger.ItemTypeID
	)
	err = q.QueryRowContext(ctx, `SELECT name, item_type_id FROM item WHERE id = +?`, int64(item)).Scan(&name, &itemType)
	if errors.Is(err, sql.ErrNoRows) {
		return []ledger.Violation{ledger.ItemLotItemUnknown(item)}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read item %d: %w", item, err)
	}
	if itemType != ledger.ItemTypeItem {
		return []ledger.Violation{ledger.ItemLotItemService(name)}, nil
	}
	methods, err := itemCostMethods(ctx, q, []ledger.ItemID{item})
	if err != nil {
		return nil, err
	}
	if methods[item] != ledger.CostFIFO {
		return []ledger.Violation{ledger.ItemLotItemNotFIFO(name)}, nil
	}
	return nil, nil
}

// DeleteItemLot удаляет партию lot, если ее операция-источник не проведена и ни одна строка (ни своей операции, ни
// чужой) на партию не ссылается. Нарушения: партии нет, операция проведена, партия используется (error.item_lot_used с
// номером операции строки).
func (s *Service) DeleteItemLot(ctx context.Context, lot ledger.LotID) ([]ledger.Violation, error) {
	return inTxVs(ctx, s, "item lot delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
		var batch int64
		var posted int64
		err := tx.QueryRowContext(ctx, `SELECT l.ledger_batch_id, b.posted FROM item_lot l
		  JOIN ledger_batch b ON b.id = l.ledger_batch_id WHERE l.id = +?`, int64(lot)).Scan(&batch, &posted)
		if errors.Is(err, sql.ErrNoRows) {
			return []ledger.Violation{ledger.ItemLotNotFound(lot)}, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read item lot %d: %w", lot, err)
		}
		if posted == 1 {
			return []ledger.Violation{ledger.ItemLotBatchPosted(ledger.FieldItemLotID, ledger.BatchID(batch))}, nil
		}
		var user int64
		err = tx.QueryRowContext(ctx, `SELECT t.ledger_batch_id FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
		  WHERE t.item_lot_id = +? ORDER BY b.date_time, b.id LIMIT 1`, int64(lot)).Scan(&user)
		if err == nil {
			return []ledger.Violation{ledger.ItemLotUsed(lot, ledger.BatchID(user))}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("read users of item lot %d: %w", lot, err)
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM item_lot WHERE id = ?`, int64(lot)); err != nil {
			return nil, fmt.Errorf("delete item lot %d: %w", lot, err)
		}
		return nil, nil
	})
}
