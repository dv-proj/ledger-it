package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// planBatchLots проверяет и дополняет партии строк lines при записи (ledger.PlanLineLots): читает сведения о партиях
// строк и определяет строки, меняющие остатки FIFO-номенклатуры (ТМЦ с действующим способом FIFO, склад и счет).
// mode - что делать со строками без партии (ledger.LotCreation).
func planBatchLots(ctx context.Context, q dbReader, lines []ledger.IndexedLine,
	mode ledger.LotCreation) (ledger.LotPlan, []ledger.Violation, error) {
	fifoStock, err := fifoStockLines(ctx, q, lines)
	if err != nil {
		return ledger.LotPlan{}, nil, err
	}
	var lots []ledger.LotID
	for _, l := range lines {
		if l.LotID != 0 {
			lots = append(lots, l.LotID)
		}
	}
	infos, err := readLotInfos(ctx, q, lots)
	if err != nil {
		return ledger.LotPlan{}, nil, err
	}
	plan, vs := ledger.PlanLineLots(lines, fifoStock, infos, mode)
	return plan, vs, nil
}

// fifoStockLines возвращает признаки строк, меняющих остатки FIFO-номенклатуры: ТМЦ (не услуга) с действующим
// способом FIFO, склад и счет заданы.
func fifoStockLines(ctx context.Context, q dbReader, lines []ledger.IndexedLine) ([]bool, error) {
	res := make([]bool, len(lines))
	stockable := map[ledger.ItemID]bool{}
	var candidates []ledger.ItemID
	for _, l := range lines {
		if l.ItemID == 0 || l.LocationID == 0 || l.AccountID == 0 {
			continue
		}
		if _, done := stockable[l.ItemID]; done {
			continue
		}
		var itemType ledger.ItemTypeID
		err := q.QueryRowContext(ctx, `SELECT item_type_id FROM item WHERE id = ?`, int64(l.ItemID)).Scan(&itemType)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("read type of item %d: %w", l.ItemID, err)
		}
		stockable[l.ItemID] = err == nil && itemType == ledger.ItemTypeItem
		if stockable[l.ItemID] {
			candidates = append(candidates, l.ItemID)
		}
	}
	if len(candidates) == 0 {
		return res, nil
	}
	methods, err := itemCostMethods(ctx, q, candidates)
	if err != nil {
		return nil, err
	}
	for i, l := range lines {
		res[i] = l.LocationID != 0 && l.AccountID != 0 && stockable[l.ItemID] && methods[l.ItemID] == ledger.CostFIFO
	}
	return res, nil
}

// applyLotPlan выполняет план партий операции id (заголовок уже записан): строкам plan.New создаются новые партии
// этой операции (createLot), зеркальные расходы получают партию своего прихода. Возвращает строки с партиями.
func applyLotPlan(ctx context.Context, tx *sql.Tx, id ledger.BatchID, plan ledger.LotPlan) ([]ledger.IndexedLine, error) {
	lines := plan.Lines
	for _, i := range plan.New {
		lot, err := createLot(ctx, tx, lines[i].ItemID, id)
		if err != nil {
			return nil, err
		}
		lines[i].LotID = lot
	}
	for out, in := range plan.Mirror {
		lines[out].LotID = lines[in].LotID
	}
	return lines, nil
}

// createLot создает партию номенклатуры item операции batch (только строку item_lot, проводок не касается). Дата партии
// - дата операции-источника. Партии создают документы при создании своих строк, сохранение ручной операции с флагом
// create_lots (applyLotPlan) и явное действие пользователя (CreateItemLot).
func createLot(ctx context.Context, tx *sql.Tx, item ledger.ItemID, batch ledger.BatchID) (ledger.LotID, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO item_lot (item_id, ledger_batch_id) VALUES (?, ?)`,
		int64(item), int64(batch))
	if err != nil {
		return 0, fmt.Errorf("create lot of item %d for batch %d: %w", item, batch, err)
	}
	lot, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get lot id: %w", err)
	}
	return ledger.LotID(lot), nil
}

// lotsUsedByOthers возвращает нарушение error.item_lot_used, если на партию операции id ссылается строка другой
// операции (самая ранняя из них): удалить операцию вместе с ее партиями нельзя.
func lotsUsedByOthers(ctx context.Context, q queryer, id ledger.BatchID) ([]ledger.Violation, error) {
	var lot, user int64
	err := q.QueryRowContext(ctx, `SELECT l.id, t.ledger_batch_id FROM ledger_trans t
	  JOIN item_lot l ON l.id = t.item_lot_id
	  JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  WHERE l.ledger_batch_id = +? AND t.ledger_batch_id <> +?
	  ORDER BY b.date_time, b.id, l.id LIMIT 1`, int64(id), int64(id)).Scan(&lot, &user)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read users of lots of batch %d: %w", id, err)
	}
	return []ledger.Violation{ledger.ItemLotUsed(ledger.LotID(lot), ledger.BatchID(user))}, nil
}
