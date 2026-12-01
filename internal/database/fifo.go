package database

import (
	"context"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// fifoAllocator строит части по партиям FIFO для строк одной операции: расход, расход с заданной суммой (ручная
// операция), переоценку и перемещение. Остатки партий ключа (номенклатура, склад) читаются из item_stocks при первом
// обращении и дальше ведутся в памяти: каждая построенная часть сразу уменьшает (переоценка - меняет, перемещение -
// переносит на получателя) остаток, поэтому несколько строк одной операции по одному ключу берут партии по очереди.
// БД аллокатор не меняет: строки с партиями (ledger.LotLines) записывает документ, остатки меняет проведение
// (applyLineStocks). Хронологию FIFO проверяет проведение (prepareFIFOLines), а не аллокатор.
type fifoAllocator struct {
	q      dbReader
	stocks map[ledger.StockKey][]ledger.LotStock
}

// newFIFOAllocator создает аллокатор над транзакцией q (обычно транзакция разноски).
func newFIFOAllocator(q dbReader) *fifoAllocator {
	return &fifoAllocator{q: q, stocks: map[ledger.StockKey][]ledger.LotStock{}}
}

// lots возвращает текущие остатки партий ключа k в порядке FIFO (дата партии, id).
func (a *fifoAllocator) lots(ctx context.Context, k ledger.StockKey) ([]ledger.LotStock, error) {
	if s, ok := a.stocks[k]; ok {
		return s, nil
	}
	var res []ledger.LotStock
	err := scanRows(ctx, a.q, `SELECT s.item_lot_id, l.lot_date_time, s.qty, s.amount FROM item_stocks s
	  JOIN item_lot l ON l.id = s.item_lot_id
	  WHERE s.item_id = +? AND s.location_id = +? AND s.item_lot_id <> 0
	  ORDER BY l.lot_date_time, l.id`, []any{int64(k.Item), int64(k.Location)}, func(scan func(...any) error) error {
		var s ledger.LotStock
		if err := scan(&s.Lot, &s.DateTime, &s.Qty, &s.Amount); err != nil {
			return err
		}
		res = append(res, s)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read lots of item %d in location %d: %w", k.Item, k.Location, err)
	}
	a.stocks[k] = res
	return res, nil
}

// expense снимает количество qty (> 0) с партий ключа k по FIFO (ledger.AllocateLots): части с модулями количества
// и суммы (себестоимость). Строки расхода документа - ledger.LotLines(base, parts, true). Не хватает остатка -
// нарушение error.stock_insufficient.
func (a *fifoAllocator) expense(ctx context.Context, k ledger.StockKey, qty ledger.Quantity) ([]ledger.LotPart, []ledger.Violation, error) {
	return a.take(ctx, k, func(s []ledger.LotStock) ([]ledger.LotPart, ledger.LotFault, error) {
		return ledger.AllocateLots(s, qty)
	})
}

// expenseWithAmount - расход ручной операции: количество qty (> 0) снимается по FIFO, а сумма amount (модуль,
// введенная пользователем) раскладывается по частям пропорционально количеству (ledger.AllocateLotsWithAmount).
func (a *fifoAllocator) expenseWithAmount(ctx context.Context, k ledger.StockKey, qty ledger.Quantity,
	amount ledger.Amount) ([]ledger.LotPart, []ledger.Violation, error) {
	return a.take(ctx, k, func(s []ledger.LotStock) ([]ledger.LotPart, ledger.LotFault, error) {
		return ledger.AllocateLotsWithAmount(s, qty, amount)
	})
}

// revaluation раскладывает сумму переоценки amount (со знаком) по партиям ключа k пропорционально количеству
// (ledger.SpreadRevaluation): части с Qty = 0 и долей суммы со знаком. Строки документа - ledger.LotLines(base,
// parts, false). Нет партий с остатком - error.stock_fifo_no_lots, партия ушла бы ниже нуля -
// error.stock_insufficient.
func (a *fifoAllocator) revaluation(ctx context.Context, k ledger.StockKey,
	amount ledger.Amount) ([]ledger.LotPart, []ledger.Violation, error) {
	stocks, err := a.lots(ctx, k)
	if err != nil {
		return nil, nil, err
	}
	parts, fault, err := ledger.SpreadRevaluation(stocks, amount)
	if err != nil {
		return nil, nil, err
	}
	if vs, verr := a.faultViolations(ctx, fault, k); verr != nil || len(vs) > 0 {
		return nil, vs, verr
	}
	a.apply(k, parts, false)
	return parts, nil, nil
}

// transfer снимает количество qty (> 0) с партий склада-источника k по FIFO и переносит их на склад to с теми же
// партиями и суммами частей. Строки документа на каждую часть - пара: ledger.LotLines(источник, parts, true) и
// ledger.LotLines(получатель, parts, false). Склады со счетами в разных валютах - нарушение
// error.stock_fifo_transfer_currency; не хватает остатка - error.stock_insufficient.
func (a *fifoAllocator) transfer(ctx context.Context, k ledger.StockKey, to ledger.LocationID,
	qty ledger.Quantity) ([]ledger.LotPart, []ledger.Violation, error) {
	vs, err := fifoTransferCurrencyViolations(ctx, a.q, k, to)
	if err != nil || len(vs) > 0 {
		return nil, vs, err
	}
	dst := ledger.StockKey{Item: k.Item, Location: to}
	if _, err = a.lots(ctx, dst); err != nil {
		return nil, nil, err
	}
	parts, vs, err := a.expense(ctx, k, qty)
	if err != nil || len(vs) > 0 {
		return nil, vs, err
	}
	a.apply(dst, parts, true)
	return parts, nil, nil
}

// take строит части расхода функцией alloc по остаткам ключа k и снимает их с остатков в памяти.
func (a *fifoAllocator) take(ctx context.Context, k ledger.StockKey,
	alloc func([]ledger.LotStock) ([]ledger.LotPart, ledger.LotFault, error)) ([]ledger.LotPart, []ledger.Violation, error) {
	stocks, err := a.lots(ctx, k)
	if err != nil {
		return nil, nil, err
	}
	parts, fault, err := alloc(stocks)
	if err != nil {
		return nil, nil, err
	}
	if vs, verr := a.faultViolations(ctx, fault, k); verr != nil || len(vs) > 0 {
		return nil, vs, verr
	}
	neg := make([]ledger.LotPart, len(parts))
	for i, p := range parts {
		neg[i] = ledger.LotPart{Lot: p.Lot, DateTime: p.DateTime, Qty: -p.Qty, Amount: -p.Amount}
	}
	a.apply(k, neg, false)
	return parts, nil, nil
}

// apply прибавляет части к остаткам ключа k в памяти; партия, которой нет, добавляется (add - приход перемещения).
// Партии с нулевым остатком остаются в списке: AllocateLots их пропускает.
func (a *fifoAllocator) apply(k ledger.StockKey, parts []ledger.LotPart, add bool) {
	stocks := a.stocks[k]
	for _, p := range parts {
		found := false
		for i := range stocks {
			if stocks[i].Lot == p.Lot {
				stocks[i].Qty += p.Qty
				stocks[i].Amount += p.Amount
				found = true
				break
			}
		}
		if !found && add {
			stocks = append(stocks, ledger.LotStock(p))
		}
	}
	ledger.SortLots(stocks)
	a.stocks[k] = stocks
}

// faultViolations превращает причину отказа fault по ключу k в нарушение с названиями.
func (a *fifoAllocator) faultViolations(ctx context.Context, fault ledger.LotFault, k ledger.StockKey) ([]ledger.Violation, error) {
	if fault == ledger.LotFaultNone {
		return nil, nil
	}
	names, err := stockNames(ctx, a.q, k)
	if err != nil {
		return nil, err
	}
	v, _ := ledger.LotFaultViolation(fault, k, names)
	return []ledger.Violation{v}, nil
}

// fifoTransferCurrencyViolations проверяет, что счета склада-источника k и склада to в одной валюте: перенос
// FIFO-номенклатуры между складами с разной валютой счета - нарушение error.stock_fifo_transfer_currency.
func fifoTransferCurrencyViolations(ctx context.Context, q queryer, k ledger.StockKey, to ledger.LocationID) ([]ledger.Violation, error) {
	var item, from, toCode, fromCur, toCur string
	err := q.QueryRowContext(ctx, `SELECT i.name, lf.code, lt.code, ifnull(af.currency_id, ''), ifnull(at.currency_id, '')
	  FROM item i
	  JOIN location lf ON lf.id = +?
	  JOIN location lt ON lt.id = +?
	  LEFT JOIN ledger_accounts af ON af.id = lf.account_id
	  LEFT JOIN ledger_accounts at ON at.id = lt.account_id
	  WHERE i.id = +?`, int64(k.Location), int64(to), int64(k.Item)).
		Scan(&item, &from, &toCode, &fromCur, &toCur)
	if err != nil {
		return nil, fmt.Errorf("read currencies of transfer %d -> %d: %w", k.Location, to, err)
	}
	if fromCur == toCur {
		return nil, nil
	}
	return []ledger.Violation{ledger.StockFIFOTransferCurrency(item, from, toCode)}, nil
}
