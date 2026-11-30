package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// analyticSetSelect - запрос наборов со составом: строка на элемент состава, элементы набора идут подряд в порядке
// приоритета аналитик. Родитель значения - ближайший охватывающий узел леса (деревья разных аналитик не
// пересекаются). Условие отбора подставляется вместо %s.
const analyticSetSelect = `SELECT s.id, s.signature, i.analytic_id,
	       v.id, v.analytic_id, v.lft, v.rgt, v.level, v.code, v.full_code, v.name,
	       ifnull((SELECT p.id FROM analytic_value p WHERE p.lft < v.lft AND p.rgt > v.rgt ORDER BY p.lft DESC LIMIT 1), 0)
	FROM analytic_set s
	JOIN analytic_set_item i ON i.set_id = s.id
	JOIN analytic_table a ON a.id = i.analytic_id
	JOIN analytic_value v ON v.id = i.value_id
	WHERE %s
	ORDER BY s.id, a.sort_order, a.id`

// analyticSetCondition - условие отбора наборов "в наборе есть значение аналитики из поддерева значения":
// параметры - id значения-условия и id аналитики.
const analyticSetCondition = `EXISTS (SELECT 1 FROM analytic_set_item fi
	  JOIN analytic_value fg ON fg.id = +?
	  JOIN analytic_value fv ON fv.id = fi.value_id
	  WHERE fi.set_id = s.id AND fi.analytic_id = +? AND fv.lft >= fg.lft AND fv.rgt <= fg.rgt)`

// analyticSetCoversCond возвращает условие "набор в столбце col подходит под набор-фильтр": для каждого значения
// набора-фильтра в наборе col есть значение той же аналитики из его поддерева (сам набор-фильтр, наборы с дочерними
// значениями и наборы с дополнительными аналитиками подходят); под неизвестный набор-фильтр не подходит ничего.
// Параметры условия - id набора-фильтра дважды.
func analyticSetCoversCond(col string) string {
	return `EXISTS (SELECT 1 FROM analytic_set_item ce WHERE ce.set_id = +?) AND NOT EXISTS (SELECT 1 FROM analytic_set_item ci
	  JOIN analytic_value cg ON cg.id = ci.value_id
	  WHERE ci.set_id = +? AND NOT EXISTS (SELECT 1 FROM analytic_set_item cs
	    JOIN analytic_value cv ON cv.id = cs.value_id
	    WHERE cs.set_id = ` + col + ` AND cs.analytic_id = ci.analytic_id AND cv.lft >= cg.lft AND cv.rgt <= cg.rgt))`
}

// queryAnalyticSets читает наборы со составом, удовлетворяющие условию where с параметрами args, по id.
func queryAnalyticSets(ctx context.Context, q rowsQueryer, where string, args []any) ([]ledger.AnalyticSet, error) {
	list := []ledger.AnalyticSet{}
	err := scanRows(ctx, q, fmt.Sprintf(analyticSetSelect, where), args, func(scan func(...any) error) error {
		var (
			id        ledger.AnalyticSetID
			signature string
			item      ledger.AnalyticSetItem
		)
		v := &item.Value
		if err := scan(&id, &signature, &item.Analytic, &v.ID, &v.Analytic, &v.Lft, &v.Rgt, &v.Level, &v.Code,
			&v.FullCode, &v.Name, &v.ParentID); err != nil {
			return err
		}
		v.HasChildren = v.Rgt-v.Lft > 1
		if n := len(list); n == 0 || list[n-1].ID != id {
			list = append(list, ledger.AnalyticSet{ID: id, Signature: signature})
		}
		last := &list[len(list)-1]
		last.Items = append(last.Items, item)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list analytic sets: %w", err)
	}
	return list, nil
}

// ListAnalyticSets возвращает наборы, удовлетворяющие всем условиям фильтра (И), по id; значение-группа в условии
// включает своих потомков. Пустой фильтр - все наборы.
func (s *Service) ListAnalyticSets(ctx context.Context, f ledger.AnalyticSetFilter) ([]ledger.AnalyticSet, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	conds := []string{"1"}
	args := make([]any, 0, 2*len(f.Conditions))
	for _, c := range f.Conditions {
		conds = append(conds, analyticSetCondition)
		args = append(args, int64(c.Value), int64(c.Analytic))
	}
	return queryAnalyticSets(ctx, db, strings.Join(conds, " AND "), args)
}

// addedAnalyticSet - результат AddAnalyticSet.
type addedAnalyticSet struct {
	set     ledger.AnalyticSet
	created bool
}

// AddAnalyticSet находит набор с составом pairs (по сигнатуре) или создает его вместе с составом в одной
// транзакции; created - набор создан. Нарушения (поле "items"): пустой состав, повтор аналитики, неизвестная
// аналитика или значение, значение другой аналитики; при них ничего не сохраняется.
func (s *Service) AddAnalyticSet(ctx context.Context,
	pairs []ledger.AnalyticPair) (ledger.AnalyticSet, bool, []ledger.Violation, error) {
	res, vs, err := inTx(ctx, s, "analytic set add", func(tx *sql.Tx) (addedAnalyticSet, []ledger.Violation, error) {
		vs, err := analyticPairsViolations(ctx, tx, pairs)
		if err != nil || len(vs) > 0 {
			return addedAnalyticSet{}, vs, err
		}
		id, created, err := findOrInsertAnalyticSet(ctx, tx, pairs)
		if err != nil {
			return addedAnalyticSet{}, nil, err
		}
		sets, err := queryAnalyticSets(ctx, tx, `s.id = +?`, []any{id})
		if err != nil {
			return addedAnalyticSet{}, nil, err
		}
		if len(sets) != 1 {
			return addedAnalyticSet{}, nil, fmt.Errorf("read analytic set %d: got %d sets", id, len(sets))
		}
		return addedAnalyticSet{set: sets[0], created: created}, nil, nil
	})
	return res.set, res.created, vs, err
}

// findOrInsertAnalyticSet находит набор с составом pairs по сигнатуре или создает его; created - набор создан. Состав
// не проверяется: его проверяет вызывающий.
func findOrInsertAnalyticSet(ctx context.Context, tx *sql.Tx, pairs []ledger.AnalyticPair) (id int64, created bool, err error) {
	signature := ledger.AnalyticSignature(pairs)
	switch err = tx.QueryRowContext(ctx, `SELECT id FROM analytic_set WHERE signature = ?`, signature).Scan(&id); {
	case errors.Is(err, sql.ErrNoRows):
		id, err = insertAnalyticSet(ctx, tx, signature, pairs)
		return id, err == nil, err
	case err != nil:
		return 0, false, fmt.Errorf("find analytic set %q: %w", signature, err)
	}
	return id, false, nil
}

// lineSetKey - ключ кэша объединения наборов: base - нижний по приоритету, over - верхний.
type lineSetKey struct {
	base, over ledger.AnalyticSetID
}

// analyticSetMerger объединяет наборы аналитик в транзакции tx с кэшем прочитанных наборов, объединений и найденных
// по сигнатуре наборов.
type analyticSetMerger struct {
	tx     *sql.Tx
	sets   map[ledger.AnalyticSetID]ledger.AnalyticSet
	merged map[lineSetKey]ledger.AnalyticSetID
	found  map[string]ledger.AnalyticSetID
}

// newAnalyticSetMerger создает объединитель наборов для транзакции tx.
func newAnalyticSetMerger(tx *sql.Tx) *analyticSetMerger {
	return &analyticSetMerger{tx: tx, sets: map[ledger.AnalyticSetID]ledger.AnalyticSet{0: {}},
		merged: map[lineSetKey]ledger.AnalyticSetID{}, found: map[string]ledger.AnalyticSetID{}}
}

// read возвращает набор id со составом (0 - пустой набор).
func (m *analyticSetMerger) read(ctx context.Context, id ledger.AnalyticSetID) (ledger.AnalyticSet, error) {
	if s, ok := m.sets[id]; ok {
		return s, nil
	}
	list, err := queryAnalyticSets(ctx, m.tx, `s.id = +?`, []any{int64(id)})
	if err != nil {
		return ledger.AnalyticSet{}, err
	}
	if len(list) != 1 {
		return ledger.AnalyticSet{}, fmt.Errorf("read analytic set %d: got %d sets", id, len(list))
	}
	m.sets[id] = list[0]
	return list[0], nil
}

// merge возвращает объединение наборов base и over (ledger.MergeAnalyticSets: значения over приоритетнее);
// объединенный набор находится по сигнатуре или создается.
func (m *analyticSetMerger) merge(ctx context.Context, base, over ledger.AnalyticSetID) (ledger.AnalyticSetID, error) {
	k := lineSetKey{base: base, over: over}
	if id, ok := m.merged[k]; ok {
		return id, nil
	}
	b, err := m.read(ctx, base)
	if err != nil {
		return 0, err
	}
	o, err := m.read(ctx, over)
	if err != nil {
		return 0, err
	}
	id, pairs := ledger.MergeAnalyticSets(b, o)
	if pairs != nil {
		n, _, ferr := findOrInsertAnalyticSet(ctx, m.tx, pairs)
		if ferr != nil {
			return 0, ferr
		}
		id = ledger.AnalyticSetID(n)
	}
	m.merged[k] = id
	return id, nil
}

// find возвращает id набора с составом pairs: находит его по сигнатуре или создает (пустой состав - 0).
func (m *analyticSetMerger) find(ctx context.Context, pairs []ledger.AnalyticPair) (ledger.AnalyticSetID, error) {
	if len(pairs) == 0 {
		return 0, nil
	}
	sig := ledger.AnalyticSignature(pairs)
	if id, ok := m.found[sig]; ok {
		return id, nil
	}
	n, _, err := findOrInsertAnalyticSet(ctx, m.tx, pairs)
	if err != nil {
		return 0, err
	}
	m.found[sig] = ledger.AnalyticSetID(n)
	return ledger.AnalyticSetID(n), nil
}

// mergeLines возвращает для каждой строки документа объединение набора шапки header и собственного набора строки
// lines[i] (значения строки приоритетнее).
func (m *analyticSetMerger) mergeLines(ctx context.Context, header ledger.AnalyticSetID,
	lines []ledger.AnalyticSetID) ([]ledger.AnalyticSetID, error) {
	res := make([]ledger.AnalyticSetID, len(lines))
	for i, line := range lines {
		id, err := m.merge(ctx, header, line)
		if err != nil {
			return nil, err
		}
		res[i] = id
	}
	return res, nil
}

// mergeLineAnalyticSets возвращает для каждой строки документа объединение набора шапки header и собственного набора
// строки lines[i] (ledger.MergeAnalyticSets); объединенный набор находится по сигнатуре или создается в транзакции tx.
func mergeLineAnalyticSets(ctx context.Context, tx *sql.Tx, header ledger.AnalyticSetID,
	lines []ledger.AnalyticSetID) ([]ledger.AnalyticSetID, error) {
	return newAnalyticSetMerger(tx).mergeLines(ctx, header, lines)
}

// analyticPairsViolations проверяет состав набора: правила без БД (ledger.AnalyticSetPairsViolations), затем у
// каждой пары - аналитика и значение существуют и значение принадлежит аналитике.
func analyticPairsViolations(ctx context.Context, tx *sql.Tx, pairs []ledger.AnalyticPair) ([]ledger.Violation, error) {
	vs := ledger.AnalyticSetPairsViolations(pairs)
	for _, p := range pairs {
		_, known, err := readAnalytic(ctx, tx, p.Analytic)
		if err != nil {
			return nil, err
		}
		if !known {
			vs = append(vs, ledger.AnalyticUnknown(ledger.FieldAnalyticSetItems, p.Analytic))
		}
		var valueAnalytic ledger.AnalyticID
		switch err = tx.QueryRowContext(ctx, `SELECT analytic_id FROM analytic_value WHERE id = ?`, int64(p.Value)).
			Scan(&valueAnalytic); {
		case errors.Is(err, sql.ErrNoRows):
			vs = append(vs, ledger.AnalyticValueUnknown(ledger.FieldAnalyticSetItems, p.Value))
		case err != nil:
			return nil, fmt.Errorf("read analytic value %d: %w", p.Value, err)
		case known && valueAnalytic != p.Analytic:
			vs = append(vs, ledger.AnalyticValueOtherAnalytic(p.Value, p.Analytic))
		}
	}
	return vs, nil
}

// insertAnalyticSet создает набор с сигнатурой signature и составом pairs и возвращает его id.
func insertAnalyticSet(ctx context.Context, tx *sql.Tx, signature string, pairs []ledger.AnalyticPair) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO analytic_set (signature) VALUES (?)`, signature)
	if err != nil {
		return 0, fmt.Errorf("insert analytic set %q: %w", signature, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get analytic set id: %w", err)
	}
	for _, p := range pairs {
		if _, err = tx.ExecContext(ctx, `INSERT INTO analytic_set_item (set_id, analytic_id, value_id) VALUES (?, ?, ?)`,
			id, int64(p.Analytic), int64(p.Value)); err != nil {
			return 0, fmt.Errorf("insert item of analytic set %q: %w", signature, err)
		}
	}
	return id, nil
}
