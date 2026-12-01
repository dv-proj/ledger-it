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

// prepareFIFOLines - шаг проведения операции id (заголовок h) для проводок FIFO-номенклатуры, после проверок
// ledger.PlanPosting и до применения остатков. Возвращает проводки, которые надо применить (после дробления - заново
// прочитанные):
//   - у ручной операции (general) строки без партии дробятся по партиям (splitGeneralFIFO): расход - по FIFO с
//     введенной суммой, переоценка - пропорционально количеству;
//   - проверяется хронология FIFO (fifoChronology);
//   - приходные строки (qty > 0) без партии получают новую партию (item_lot: номенклатура, эта операция, дата операции);
//     строка расхода «сразу в расход», зеркальная приходу той же операции (закупка, поставка по договору), получает
//     партию этого прихода. Остальные строки FIFO должны прийти с партией, подготовленной документом (fifoAllocator):
//     иначе это ошибка программы, а не нарушение.
//
// Строки средней с партией - тоже ошибка программы.
func prepareFIFOLines(ctx context.Context, tx *sql.Tx, id ledger.BatchID, h batchHeader,
	lines []ledger.PostingLine) ([]ledger.PostingLine, []ledger.Violation, error) {
	fifo, err := fifoItemSet(ctx, tx, lines)
	if err != nil {
		return nil, nil, err
	}
	for _, l := range lines {
		if l.Lot != 0 && !fifoLine(l, fifo) {
			return nil, nil, fmt.Errorf("line %d of batch %d has lot %d but is not a FIFO stock line", l.Index, id, l.Lot)
		}
	}
	if len(fifo) == 0 {
		return lines, nil, nil
	}
	if h.Operation == ledger.General {
		changed, vs, serr := splitGeneralFIFO(ctx, tx, lines, fifo)
		if serr != nil || len(vs) > 0 {
			return nil, vs, serr
		}
		if changed {
			if lines, err = readPostingLines(ctx, tx, id); err != nil {
				return nil, nil, err
			}
		}
	}
	mirrors := mirroredOutflows(lines, fifo)
	if vs, cerr := fifoChronology(ctx, tx, h.DateTime, lines, fifo, mirrors); cerr != nil || len(vs) > 0 {
		return nil, vs, cerr
	}
	if err = assignLots(ctx, tx, id, h.DateTime, lines, fifo, mirrors); err != nil {
		return nil, nil, err
	}
	return lines, nil, nil
}

// mirroredOutflows находит строки расхода FIFO без партии, зеркальные приходу без партии той же операции (тот же
// ключ, количество и сумма с обратным знаком): номер строки расхода -> номер строки прихода. Каждый приход
// используется один раз.
func mirroredOutflows(lines []ledger.PostingLine, fifo map[ledger.ItemID]bool) map[int]int {
	res := map[int]int{}
	used := map[int]bool{}
	for i, out := range lines {
		if !fifoLine(out, fifo) || out.Lot != 0 || out.Qty >= 0 {
			continue
		}
		for j, in := range lines {
			if used[j] || !fifoLine(in, fifo) || in.Lot != 0 || in.Qty <= 0 || stockKey(in) != stockKey(out) ||
				in.Qty != -out.Qty || in.Amount != -out.Amount {
				continue
			}
			res[i], used[j] = j, true
			break
		}
	}
	return res
}

// fifoChronology проверяет хронологию FIFO операции с датой dateTime по каждому затронутому ключу
// (ledger.FIFOBackdatedLimit по истории readFIFOKeyHistory). Пары «приход и зеркальный расход» (mirrors) других партий
// не касаются и не проверяются. Нарушение - error.stock_fifo_backdated.
func fifoChronology(ctx context.Context, q dbReader, dateTime int64, lines []ledger.PostingLine,
	fifo map[ledger.ItemID]bool, mirrors map[int]int) ([]ledger.Violation, error) {
	skip := map[int]bool{}
	for out, in := range mirrors {
		skip[out], skip[in] = true, true
	}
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

// assignLots назначает партии строкам FIFO без партии операции id с датой dateTime (см. prepareFIFOLines) в БД и в
// lines.
func assignLots(ctx context.Context, tx *sql.Tx, id ledger.BatchID, dateTime int64, lines []ledger.PostingLine,
	fifo map[ledger.ItemID]bool, mirrors map[int]int) error {
	for i, l := range lines {
		if !fifoLine(l, fifo) || l.Lot != 0 || l.Qty <= 0 {
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO item_lot (item_id, ledger_batch_id, lot_date_time) VALUES (?, ?, ?)`,
			int64(l.Item), int64(id), dateTime)
		if err != nil {
			return fmt.Errorf("create lot of item %d for batch %d: %w", l.Item, id, err)
		}
		lot, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("get lot id: %w", err)
		}
		if err = setLineLot(ctx, tx, l.ID, ledger.LotID(lot)); err != nil {
			return err
		}
		lines[i].Lot = ledger.LotID(lot)
	}
	for i, l := range lines {
		if !fifoLine(l, fifo) || l.Lot != 0 || fifoNoop(l) {
			continue
		}
		in, ok := mirrors[i]
		if !ok {
			return fmt.Errorf("FIFO line %d of batch %d (qty %d) has no lot: documents must split it by lots", l.Index, id, l.Qty)
		}
		if err := setLineLot(ctx, tx, l.ID, lines[in].Lot); err != nil {
			return err
		}
		lines[i].Lot = lines[in].Lot
	}
	return nil
}

// setLineLot записывает партию проводки.
func setLineLot(ctx context.Context, tx *sql.Tx, line int64, lot ledger.LotID) error {
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_trans SET item_lot_id = ? WHERE id = ?`, int64(lot), line); err != nil {
		return fmt.Errorf("set lot %d of line %d: %w", lot, line, err)
	}
	return nil
}

// generalSplit - строка ручной операции и ее части по партиям.
type generalSplit struct {
	line  ledger.PostingLine
	parts []ledger.LotPart
	// negate - части хранят модули (расход): у строк количество и сумма с обратным знаком.
	negate bool
}

// splitGeneralFIFO дробит строки FIFO без партии ручной операции по партиям: расход (qty < 0) - по FIFO с
// введенной суммой, распределенной пропорционально количеству (остаток округления - последней части), переоценка
// (qty = 0, сумма не 0) - пропорционально количеству партий (остаток - последней партии). Части получают счет,
// набор аналитик, склад, номенклатуру и примечание исходной строки: первая часть заменяет строку, остальные
// добавляются в конец операции. Приходы и парные строки пользователя не меняются. Возвращает, были ли изменения, и
// нарушения (нехватка остатка, партия ниже нуля, нет партий для переоценки) - тогда БД не меняется.
func splitGeneralFIFO(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine,
	fifo map[ledger.ItemID]bool) (bool, []ledger.Violation, error) {
	alloc := newFIFOAllocator(tx)
	var (
		splits []generalSplit
		vs     []ledger.Violation
	)
	for _, l := range lines {
		if !fifoLine(l, fifo) || l.Lot != 0 || l.Qty > 0 || fifoNoop(l) {
			continue
		}
		s := generalSplit{line: l, negate: l.Qty < 0}
		var (
			lvs []ledger.Violation
			err error
		)
		if s.negate {
			amount, nerr := ledger.NegateAmount(l.Amount)
			if nerr != nil {
				return false, nil, nerr
			}
			s.parts, lvs, err = alloc.expenseWithAmount(ctx, stockKey(l), -l.Qty, amount)
		} else {
			s.parts, lvs, err = alloc.revaluation(ctx, stockKey(l), l.Amount)
		}
		if err != nil {
			return false, nil, err
		}
		vs = append(vs, lvs...)
		splits = append(splits, s)
	}
	if len(vs) > 0 || len(splits) == 0 {
		return false, vs, nil
	}
	for _, s := range splits {
		if err := writeLotParts(ctx, tx, s); err != nil {
			return false, nil, err
		}
	}
	return true, nil, nil
}

// writeLotParts записывает части строки s: первая заменяет количество, сумму и партию строки, остальные - копии
// строки с другими количеством, суммой и партией.
func writeLotParts(ctx context.Context, tx *sql.Tx, s generalSplit) error {
	for i, p := range s.parts {
		qty, amount := p.Qty, p.Amount
		if s.negate {
			qty, amount = -p.Qty, -p.Amount
		}
		var err error
		if i == 0 {
			_, err = tx.ExecContext(ctx, `UPDATE ledger_trans SET qty = ?, amount = ?, item_lot_id = ? WHERE id = ?`,
				int64(qty), int64(amount), int64(p.Lot), s.line.ID)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount, analytic_set_id,
			    currency_id, location_id, item_id, qty, note, item_lot_id)
			  SELECT ledger_batch_id, ledger_account_id, ?, analytic_set_id, currency_id, location_id, item_id, ?, note, ?
			  FROM ledger_trans WHERE id = ?`, int64(amount), int64(qty), int64(p.Lot), s.line.ID)
		}
		if err != nil {
			return fmt.Errorf("write lot part %d of line %d: %w", i, s.line.ID, err)
		}
	}
	return nil
}

// fifoUnpostViolations проверяет, можно ли снять проведение операции id с датой dateTime по ее строкам с партиями:
//   - партии, созданные операцией, не должны использоваться строками других операций (отмена прихода);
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
	if vs, err := ownLotsUsedViolations(ctx, q, id); err != nil || len(vs) > 0 {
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

// ownLotsUsedViolations возвращает нарушение, если на партии, созданные операцией id, ссылаются строки других
// операций (самая ранняя из них - в нарушении).
func ownLotsUsedViolations(ctx context.Context, q queryer, id ledger.BatchID) ([]ledger.Violation, error) {
	var k ledger.StockKey
	var user int64
	err := q.QueryRowContext(ctx, `SELECT t.item_id, t.location_id, t.ledger_batch_id FROM ledger_trans t
	  JOIN item_lot l ON l.id = t.item_lot_id
	  JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  WHERE l.ledger_batch_id = +? AND t.ledger_batch_id <> +?
	  ORDER BY b.date_time, b.id LIMIT 1`, int64(id), int64(id)).Scan(&k.Item, &k.Location, &user)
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

// releaseFIFOLots завершает снятие проведения операции id (после отмены остатков и снятия признака): у ее строк
// сбрасывается партия (при повторном проведении партии назначаются заново), а партии, созданные ею, удаляются. Если на
// партию все же ссылаются строки другой операции, отказ внешнего ключа превращается в нарушение
// error.stock_fifo_unpost_used. Операция без строк FIFO не меняется.
func releaseFIFOLots(ctx context.Context, tx *sql.Tx, id ledger.BatchID, lines []ledger.PostingLine) ([]ledger.Violation, error) {
	if !slices.ContainsFunc(lines, func(l ledger.PostingLine) bool { return l.Lot != 0 }) {
		return nil, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_trans SET item_lot_id = NULL WHERE ledger_batch_id = ? AND item_lot_id IS NOT NULL`,
		int64(id)); err != nil {
		return nil, fmt.Errorf("release lots of batch %d lines: %w", id, err)
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM item_lot WHERE ledger_batch_id = ?`, int64(id))
	if err == nil {
		return nil, nil
	}
	if !isForeignKeyError(err) {
		return nil, fmt.Errorf("delete lots of batch %d: %w", id, err)
	}
	vs, verr := ownLotsUsedViolations(ctx, tx, id)
	if verr != nil || len(vs) > 0 {
		return vs, verr
	}
	return nil, fmt.Errorf("delete lots of batch %d: %w", id, err)
}
