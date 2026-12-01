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

// fifoItemSet возвращает номенклатуру с действующим способом FIFO среди проводок-ТМЦ lines (ledger.PostingLine.
// AffectsStock); пусто - FIFO в операции нет.
func fifoItemSet(ctx context.Context, q queryer, lines []ledger.PostingLine) (map[ledger.ItemID]bool, error) {
	var items []ledger.ItemID
	for _, l := range lines {
		if l.AffectsStock() {
			items = append(items, l.Item)
		}
	}
	res := map[ledger.ItemID]bool{}
	if len(items) == 0 {
		return res, nil
	}
	methods, err := itemCostMethods(ctx, q, items)
	if err != nil {
		return nil, err
	}
	for id, m := range methods {
		if m == ledger.CostFIFO {
			res[id] = true
		}
	}
	return res, nil
}

// fifoLine сообщает, что проводка меняет остатки FIFO-номенклатуры (fifo - fifoItemSet).
func fifoLine(l ledger.PostingLine, fifo map[ledger.ItemID]bool) bool {
	return l.AffectsStock() && fifo[l.Item]
}

// fifoNoop сообщает, что проводка FIFO не двигает ни количество, ни стоимость: партия ей не нужна.
func fifoNoop(l ledger.PostingLine) bool { return l.Qty == 0 && l.Amount == 0 }

// stockKey возвращает ключ остатка проводки.
func stockKey(l ledger.PostingLine) ledger.StockKey {
	return ledger.StockKey{Item: l.Item, Location: l.Location}
}

// checkFIFOLines - шаг проведения операции id (заголовок h) для строк FIFO-номенклатуры, после проверок
// ledger.PlanPosting и до применения остатков. Строки не меняются: партии в них задаются до проведения (ручная
// операция - пользователь и сохранение, документ - создание строк). Проверяются партии строк и остатки партий
// (ledger.FIFOLineViolations), затем хронология FIFO (fifoChronology). Возвращает нарушения.
func checkFIFOLines(ctx context.Context, q dbReader, id ledger.BatchID, h batchHeader,
	lines []ledger.PostingLine) ([]ledger.Violation, error) {
	fifo, err := fifoItemSet(ctx, q, lines)
	if err != nil {
		return nil, err
	}
	hasLots := slices.ContainsFunc(lines, func(l ledger.PostingLine) bool { return l.Lot != 0 })
	if len(fifo) == 0 && !hasLots {
		return nil, nil
	}
	in := ledger.FIFOPostInput{Batch: id, DateTime: h.DateTime, Lines: lines, FIFO: fifo}
	if in.Stocks, in.Names, err = readFIFOLineStocks(ctx, q, lines, fifo); err != nil {
		return nil, err
	}
	var lots []ledger.LotID
	for _, l := range lines {
		if l.Lot != 0 {
			lots = append(lots, l.Lot)
		}
	}
	if in.Lots, err = readLotInfos(ctx, q, lots); err != nil {
		return nil, err
	}
	if in.DateFormat, err = readDateFormat(ctx, q); err != nil {
		return nil, err
	}
	vs, err := ledger.FIFOLineViolations(in)
	if err != nil || len(vs) > 0 {
		return vs, err
	}
	return fifoChronology(ctx, q, h.DateTime, lines, fifo, ownLotSkips(id, lines, in.Lots))
}

// readFIFOLineStocks читает текущие остатки партий строк FIFO (по номенклатуре, складу и партии; нет строки остатка -
// нулевой остаток) и названия их номенклатуры и складов.
func readFIFOLineStocks(ctx context.Context, q dbReader, lines []ledger.PostingLine,
	fifo map[ledger.ItemID]bool) (map[ledger.LotStockKey]ledger.StockBalance, map[ledger.StockKey]ledger.StockNames, error) {
	stocks := map[ledger.LotStockKey]ledger.StockBalance{}
	names := map[ledger.StockKey]ledger.StockNames{}
	for _, l := range lines {
		if !fifoLine(l, fifo) {
			continue
		}
		k := stockKey(l)
		if _, ok := names[k]; !ok {
			n, err := stockNames(ctx, q, k)
			if err != nil {
				return nil, nil, err
			}
			names[k] = n
		}
		lk := ledger.LotStockKey{StockKey: k, Lot: l.Lot}
		if _, ok := stocks[lk]; l.Lot == 0 || ok {
			continue
		}
		var s ledger.StockBalance
		err := q.QueryRowContext(ctx, `SELECT qty, amount FROM item_stocks WHERE item_id = ? AND location_id = ? AND item_lot_id = ?`,
			int64(k.Item), int64(k.Location), int64(l.Lot)).Scan(&s.Qty, &s.Amount)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, fmt.Errorf("read stock of lot %d: %w", l.Lot, err)
		}
		stocks[lk] = s
	}
	return stocks, names, nil
}

// readLotInfos читает сведения о партиях ids (номенклатура, дата операции-источника, операция-источник и ее проведение); партии, которой
// нет, в результате нет.
func readLotInfos(ctx context.Context, q dbReader, ids []ledger.LotID) (map[ledger.LotID]ledger.LotInfo, error) {
	res := map[ledger.LotID]ledger.LotInfo{}
	for _, id := range ids {
		if _, done := res[id]; done {
			continue
		}
		var info ledger.LotInfo
		var posted int64
		err := q.QueryRowContext(ctx, `SELECT l.item_id, b.date_time, l.ledger_batch_id, b.posted FROM item_lot l
		  JOIN ledger_batch b ON b.id = l.ledger_batch_id WHERE l.id = +?`, int64(id)).
			Scan(&info.Item, &info.DateTime, &info.Batch, &posted)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read item lot %d: %w", id, err)
		}
		info.Posted = posted == 1
		res[id] = info
	}
	return res, nil
}

// ownLotSkips возвращает номера строк операции id, которые не участвуют в хронологии FIFO: расход из партии, созданной
// этой же операцией (зеркальный «сразу в расход»), других партий не касается, а приход в свою партию, целиком
// израсходованный в этой же операции, ничего не оставляет на складе.
func ownLotSkips(id ledger.BatchID, lines []ledger.PostingLine, lots map[ledger.LotID]ledger.LotInfo) map[int]bool {
	type net struct {
		qty    ledger.Quantity
		amount ledger.Amount
	}
	sums := map[ledger.LotStockKey]net{}
	own := func(l ledger.PostingLine) bool { return l.Lot != 0 && lots[l.Lot].Batch == id }
	for _, l := range lines {
		if own(l) {
			k := ledger.LotStockKey{StockKey: stockKey(l), Lot: l.Lot}
			n := sums[k]
			n.qty, n.amount = n.qty+l.Qty, n.amount+l.Amount // суммы уже проверены на переполнение
			sums[k] = n
		}
	}
	skip := map[int]bool{}
	for i, l := range lines {
		if !own(l) {
			continue
		}
		n := sums[ledger.LotStockKey{StockKey: stockKey(l), Lot: l.Lot}]
		if l.Qty < 0 || (n.qty == 0 && n.amount == 0) {
			skip[i] = true
		}
	}
	return skip
}

// fifoChronology проверяет хронологию FIFO операции с датой dateTime по каждому затронутому ключу
// (ledger.FIFOBackdatedLimit по истории readFIFOKeyHistory). Строки skip (ownLotSkips) других партий не касаются и не
// проверяются. Нарушение - error.stock_fifo_backdated.
func fifoChronology(ctx context.Context, q dbReader, dateTime int64, lines []ledger.PostingLine,
	fifo map[ledger.ItemID]bool, skip map[int]bool) ([]ledger.Violation, error) {
	uses := map[ledger.StockKey]ledger.FIFOKeyUse{}
	for i, l := range lines {
		if !fifoLine(l, fifo) || fifoNoop(l) || skip[i] {
			continue
		}
		u := uses[stockKey(l)]
		if l.Qty > 0 {
			u.Receipt = true
		} else {
			u.Outflow = true
		}
		uses[stockKey(l)] = u
	}
	keys := make([]ledger.StockKey, 0, len(uses))
	for k := range uses {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y ledger.StockKey) int {
		return cmp.Or(cmp.Compare(x.Item, y.Item), cmp.Compare(x.Location, y.Location))
	})
	var vs []ledger.Violation
	for _, k := range keys {
		hist, err := readFIFOKeyHistory(ctx, q, k)
		if err != nil {
			return nil, err
		}
		limit, ok := ledger.FIFOBackdatedLimit(dateTime, uses[k], hist)
		if ok {
			continue
		}
		names, err := stockNames(ctx, q, k)
		if err != nil {
			return nil, err
		}
		format, err := readDateFormat(ctx, q)
		if err != nil {
			return nil, err
		}
		vs = append(vs, ledger.StockFIFOBackdated(k, names, limit, format))
	}
	return vs, nil
}

// readFIFOKeyHistory читает даты последних проведенных движений по ключу k (строки с партией проведенных операций).
// Расход партии, созданной той же операцией (зеркальный «сразу в расход»), выбытием не считается.
func readFIFOKeyHistory(ctx context.Context, q queryer, k ledger.StockKey) (ledger.FIFOKeyHistory, error) {
	var h ledger.FIFOKeyHistory
	err := q.QueryRowContext(ctx, `SELECT ifnull(max(b.date_time), 0),
	    ifnull(max(CASE WHEN t.qty <= 0 AND l.ledger_batch_id <> t.ledger_batch_id THEN b.date_time END), 0)
	  FROM ledger_trans t
	  JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  JOIN item_lot l ON l.id = t.item_lot_id
	  WHERE t.item_id = +? AND t.location_id = +? AND b.posted = 1`, int64(k.Item), int64(k.Location)).
		Scan(&h.LastMove, &h.LastOutflow)
	if err != nil {
		return ledger.FIFOKeyHistory{}, fmt.Errorf("read FIFO history of item %d in location %d: %w", k.Item, k.Location, err)
	}
	return h, nil
}

// fifoUnpostViolations проверяет, можно ли снять проведение операции id с датой dateTime по ее строкам с партиями
// (строки и партии при снятии не меняются, возвращаются только остатки):
//   - партии, созданные операцией, не должны использоваться строками других проведенных операций (отмена прихода);
//   - по партиям прихода перемещения и переоценки на их складе не должно быть выбытий и переоценок более поздних
//     проведенных операций (по date_time, затем id).
//
// Расход проверок не требует: количество и сумма возвращаются в остаток партии. Нарушение -
// error.stock_fifo_unpost_used с номером операции, использующей партию.
func fifoUnpostViolations(ctx context.Context, q dbReader, id ledger.BatchID, dateTime int64,
	lines []ledger.PostingLine) ([]ledger.Violation, error) {
	if !slices.ContainsFunc(lines, func(l ledger.PostingLine) bool { return l.Lot != 0 }) {
		return nil, nil
	}
	if vs, err := ownLotsUsedViolations(ctx, q, id, true); err != nil || len(vs) > 0 {
		return vs, err
	}
	own := map[ledger.LotID]bool{}
	err := scanRows(ctx, q, `SELECT id FROM item_lot WHERE ledger_batch_id = ?`, []any{int64(id)},
		func(scan func(...any) error) error {
			var lot ledger.LotID
			if err := scan(&lot); err != nil {
				return err
			}
			own[lot] = true
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("read lots of batch %d: %w", id, err)
	}
	for _, l := range lines {
		if l.Lot == 0 || l.Qty < 0 || own[l.Lot] {
			continue
		}
		var later int64
		err = q.QueryRowContext(ctx, `SELECT ifnull((SELECT b.id FROM ledger_trans t
		  JOIN ledger_batch b ON b.id = t.ledger_batch_id
		  WHERE t.item_lot_id = +? AND t.location_id = +? AND t.qty <= 0 AND b.posted = 1 AND b.id <> +?
		    AND (b.date_time > +? OR (b.date_time = +? AND b.id > +?))
		  ORDER BY b.date_time, b.id LIMIT 1), 0)`, int64(l.Lot), int64(l.Location), int64(id), dateTime, dateTime,
			int64(id)).Scan(&later)
		if err != nil {
			return nil, fmt.Errorf("read later moves of lot %d: %w", l.Lot, err)
		}
		if later != 0 {
			return fifoUsedViolation(ctx, q, stockKey(l), ledger.BatchID(later))
		}
	}
	return nil, nil
}

// ownLotsUsedViolations возвращает нарушение error.stock_fifo_unpost_used, если на партии, созданные операцией id,
// ссылаются строки других операций (при postedOnly - только проведенных; самая ранняя из них - в нарушении).
func ownLotsUsedViolations(ctx context.Context, q queryer, id ledger.BatchID, postedOnly bool) ([]ledger.Violation, error) {
	var k ledger.StockKey
	var user int64
	err := q.QueryRowContext(ctx, `SELECT ifnull(t.item_id, l.item_id), ifnull(t.location_id, 0), t.ledger_batch_id FROM ledger_trans t
	  JOIN item_lot l ON l.id = t.item_lot_id
	  JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  WHERE l.ledger_batch_id = +? AND t.ledger_batch_id <> +? AND (? = 0 OR b.posted = 1)
	  ORDER BY b.date_time, b.id LIMIT 1`, int64(id), int64(id), postedOnly).Scan(&k.Item, &k.Location, &user)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read users of lots of batch %d: %w", id, err)
	}
	return fifoUsedViolation(ctx, q, k, ledger.BatchID(user))
}

// fifoUsedViolation строит нарушение error.stock_fifo_unpost_used по ключу k и операции user.
func fifoUsedViolation(ctx context.Context, q queryer, k ledger.StockKey, user ledger.BatchID) ([]ledger.Violation, error) {
	names, err := stockNames(ctx, q, k)
	if err != nil {
		return nil, err
	}
	return []ledger.Violation{ledger.StockFIFOUnpostUsed(k, names, user)}, nil
}
