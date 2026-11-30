package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// analyticValueSelect - запрос столбцов значения аналитики; порядок столбцов - как в scanAnalyticValueRow.
const analyticValueSelect = `SELECT id, analytic_id, lft, rgt, level, code, full_code, name FROM analytic_value`

// scanAnalyticValueRow читает столбцы analyticValueSelect.
func scanAnalyticValueRow(scan func(...any) error, r *ledger.AnalyticValueRow) error {
	return scan(&r.ID, &r.Analytic, &r.Lft, &r.Rgt, &r.Level, &r.Code, &r.FullCode, &r.Name)
}

// ListAnalyticValues возвращает значения аналитики analytic (0 - всех аналитик) в порядке обхода дерева (по lft)
// с родителем и признаком "есть потомки".
func (s *Service) ListAnalyticValues(ctx context.Context, analytic ledger.AnalyticID) ([]ledger.AnalyticValue, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	query, args := analyticValueSelect+` ORDER BY lft`, []any(nil)
	if analytic != 0 {
		query, args = analyticValueSelect+` WHERE analytic_id = ? ORDER BY lft`, []any{int64(analytic)}
	}
	var list []ledger.AnalyticValueRow
	err := scanRows(ctx, db, query, args, func(scan func(...any) error) error {
		var r ledger.AnalyticValueRow
		if err := scanAnalyticValueRow(scan, &r); err != nil {
			return err
		}
		list = append(list, r)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list analytic values: %w", err)
	}
	return ledger.BuildAnalyticValueTree(list), nil
}

// analyticValueNode - положение значения в дереве и сведения, нужные для проверок изменения.
type analyticValueNode struct {
	ID       ledger.AnalyticValueID
	Analytic ledger.AnalyticID
	Lft, Rgt int64
	Level    int64
	Code     ledger.AnalyticValueCode
	FullCode string
	// Parent - ближайший предок; 0 у значения верхнего уровня.
	Parent ledger.AnalyticValueID
}

// bounds возвращает положение значения во вложенных множествах.
func (n analyticValueNode) bounds() treeBounds {
	return treeBounds{ID: int64(n.ID), Lft: n.Lft, Rgt: n.Rgt, Level: n.Level}
}

// readAnalyticValueNode читает значение вместе с родителем; found = false, если его нет.
func readAnalyticValueNode(ctx context.Context, q queryer,
	id ledger.AnalyticValueID) (n analyticValueNode, found bool, err error) {
	n.ID = id
	err = q.QueryRowContext(ctx, `SELECT analytic_id, lft, rgt, level, code, full_code FROM analytic_value WHERE id = ?`,
		int64(id)).Scan(&n.Analytic, &n.Lft, &n.Rgt, &n.Level, &n.Code, &n.FullCode)
	if errors.Is(err, sql.ErrNoRows) {
		return analyticValueNode{}, false, nil
	}
	if err != nil {
		return analyticValueNode{}, false, fmt.Errorf("read analytic value %d: %w", id, err)
	}
	parent, err := parentIDIn(ctx, q, tableAnalyticValues, n.Lft, n.Rgt)
	if err != nil {
		return analyticValueNode{}, false, err
	}
	n.Parent = ledger.AnalyticValueID(parent)
	return n, true, nil
}

// readAnalyticValue читает значение в виде элемента списка.
func readAnalyticValue(ctx context.Context, q queryer, id ledger.AnalyticValueID) (ledger.AnalyticValue, error) {
	var v ledger.AnalyticValue
	if err := scanAnalyticValueRow(q.QueryRowContext(ctx, analyticValueSelect+` WHERE id = ?`, int64(id)).Scan,
		&v.AnalyticValueRow); err != nil {
		return ledger.AnalyticValue{}, fmt.Errorf("read analytic value %d: %w", id, err)
	}
	parent, err := parentIDIn(ctx, q, tableAnalyticValues, v.Lft, v.Rgt)
	if err != nil {
		return ledger.AnalyticValue{}, err
	}
	v.ParentID, v.HasChildren = ledger.AnalyticValueID(parent), v.Rgt-v.Lft > 1
	return v, nil
}

// CreateAnalyticValue добавляет значение последним потомком in.Parent (0 - последним значением верхнего уровня)
// в одной транзакции. При любом нарушении возвращает все найденные и ничего не сохраняет.
func (s *Service) CreateAnalyticValue(ctx context.Context,
	in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error) {
	return s.saveAnalyticValue(ctx, 0, in)
}

// UpdateAnalyticValue изменяет код, название и родителя значения (с переносом поддерева в пределах аналитики)
// в одной транзакции; правила - в writeAnalyticValue. Неизвестный id - нарушение (поле "id").
func (s *Service) UpdateAnalyticValue(ctx context.Context, id ledger.AnalyticValueID,
	in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.AnalyticValue{}, []ledger.Violation{ledger.AnalyticValueUnknown(ledger.FieldAnalyticID, id)}, nil
	}
	return s.saveAnalyticValue(ctx, id, in)
}

// saveAnalyticValue создает (id == 0) или изменяет значение в одной транзакции и читает результат.
func (s *Service) saveAnalyticValue(ctx context.Context, id ledger.AnalyticValueID,
	in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error) {
	return inTx(ctx, s, "analytic value save", func(tx *sql.Tx) (ledger.AnalyticValue, []ledger.Violation, error) {
		saved, vs, err := writeAnalyticValue(ctx, tx, id, in)
		if err != nil || len(vs) > 0 {
			return ledger.AnalyticValue{}, vs, err
		}
		v, err := readAnalyticValue(ctx, tx, saved)
		return v, nil, err
	})
}

// analyticValueFullCode возвращает полный код потомка parent с сегментом code (нулевой parent - верхний уровень
// аналитики analytic).
func analyticValueFullCode(analytic ledger.AnalyticCode, parent analyticValueNode, code ledger.AnalyticValueCode) string {
	if parent.ID == 0 {
		return ledger.AnalyticValueFullCode(analytic, code)
	}
	return parent.FullCode + ledger.FullCodeSeparator + string(code)
}

// writeAnalyticValue проверяет и записывает значение в транзакции tx. Проверки: существующее значение (при
// изменении), аналитика существует и не меняется, сегмент кода, название, родитель существует, принадлежит той же
// аналитике и не лежит в поддереве изменяемого, уникальность полных кодов (у изменяемого - всего поддерева,
// оно пересчитывается при смене кода или родителя). При нарушениях ничего не записывает.
func writeAnalyticValue(ctx context.Context, tx *sql.Tx, id ledger.AnalyticValueID,
	in ledger.AnalyticValueInput) (ledger.AnalyticValueID, []ledger.Violation, error) {
	var cur analyticValueNode
	if id != 0 {
		n, found, err := readAnalyticValueNode(ctx, tx, id)
		if err != nil {
			return 0, nil, err
		}
		if !found {
			return 0, []ledger.Violation{ledger.AnalyticValueUnknown(ledger.FieldAnalyticID, id)}, nil
		}
		cur = n
	}
	vs := ledger.AnalyticValueInputViolations(in)
	in.Name = strings.TrimSpace(in.Name)
	analytic, analyticOK, avs, err := checkValueAnalytic(ctx, tx, cur, in)
	if err != nil {
		return 0, nil, err
	}
	parent, parentOK, pvs, err := checkValueParent(ctx, tx, cur, in)
	if err != nil {
		return 0, nil, err
	}
	vs = append(append(vs, avs...), pvs...)
	var renames []subtreeNode
	if analyticOK && parentOK && in.Code.Validate() == nil {
		var dupVs []ledger.Violation
		if renames, dupVs, err = analyticValueRenames(ctx, tx, cur, in, analyticValueFullCode(analytic.Code, parent, in.Code)); err != nil {
			return 0, nil, err
		}
		vs = append(vs, dupVs...)
	}
	if len(vs) > 0 {
		return 0, vs, nil
	}
	if id == 0 {
		return insertAnalyticValue(ctx, tx, in, analyticValueFullCode(analytic.Code, parent, in.Code))
	}
	return id, nil, updateAnalyticValue(ctx, tx, cur, in, parent, renames)
}

// checkValueAnalytic проверяет аналитику значения: она существует, а у изменяемого значения (cur.ID != 0) не
// меняется. ok - аналитика годится для дальнейших проверок.
func checkValueAnalytic(ctx context.Context, tx *sql.Tx, cur analyticValueNode,
	in ledger.AnalyticValueInput) (a ledger.Analytic, ok bool, vs []ledger.Violation, err error) {
	if cur.ID != 0 && in.Analytic != cur.Analytic {
		return ledger.Analytic{}, false, []ledger.Violation{ledger.AnalyticValueAnalyticChange(cur.ID)}, nil
	}
	if a, ok, err = readAnalytic(ctx, tx, in.Analytic); err != nil || ok {
		return a, ok, nil, err
	}
	return ledger.Analytic{}, false, []ledger.Violation{ledger.AnalyticUnknown(ledger.FieldAnalyticValueAnalytic, in.Analytic)}, nil
}

// checkValueParent проверяет родителя значения: он существует, принадлежит той же аналитике и не лежит в поддереве
// изменяемого значения cur. Нулевой родитель (верхний уровень) годится всегда; ok - родитель годится.
func checkValueParent(ctx context.Context, tx *sql.Tx, cur analyticValueNode,
	in ledger.AnalyticValueInput) (analyticValueNode, bool, []ledger.Violation, error) {
	if in.Parent == 0 {
		return analyticValueNode{}, true, nil, nil
	}
	p, found, err := readAnalyticValueNode(ctx, tx, in.Parent)
	switch {
	case err != nil:
		return analyticValueNode{}, false, nil, err
	case !found:
		return analyticValueNode{}, false, []ledger.Violation{ledger.AnalyticValueParentUnknown(in.Parent)}, nil
	case p.Analytic != in.Analytic:
		return analyticValueNode{}, false, []ledger.Violation{ledger.AnalyticValueParentOtherAnalytic(in.Parent, in.Analytic)}, nil
	case cur.ID != 0 && p.Lft >= cur.Lft && p.Rgt <= cur.Rgt:
		return analyticValueNode{}, false, []ledger.Violation{ledger.AnalyticValueParentCycle(cur.ID, in.Parent)}, nil
	}
	return p, true, nil, nil
}

// analyticValueRenames возвращает новые полные коды поддерева cur с новым полным кодом корня newRoot (у
// создаваемого, cur.ID == 0, - пустой список) и нарушения: новый полный код не должен совпадать с кодом значения
// вне поддерева. Без смены кода и родителя у изменяемого возвращает пустой результат.
func analyticValueRenames(ctx context.Context, tx *sql.Tx, cur analyticValueNode, in ledger.AnalyticValueInput,
	newRoot string) ([]subtreeNode, []ledger.Violation, error) {
	if cur.ID == 0 {
		taken, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM analytic_value WHERE full_code = ?)`, newRoot)
		if err != nil || !taken {
			return nil, nil, err
		}
		return nil, []ledger.Violation{ledger.AnalyticValueCodeDuplicate(ledger.FieldAnalyticValueCode, newRoot)}, nil
	}
	changedCode := in.Code != cur.Code
	if !changedCode && in.Parent == cur.Parent {
		return nil, nil, nil
	}
	field := ledger.FieldAnalyticValueParent
	if changedCode {
		field = ledger.FieldAnalyticValueCode
	}
	subtree, err := readSubtreeOf(ctx, tx, tableAnalyticValues, cur.Lft, cur.Rgt)
	if err != nil {
		return nil, nil, err
	}
	var vs []ledger.Violation
	for i, n := range subtree {
		subtree[i].FullCode = newRoot + strings.TrimPrefix(n.FullCode, cur.FullCode)
		var taken bool
		if taken, err = exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM analytic_value WHERE full_code = ?
		  AND NOT (lft >= ? AND rgt <= ?))`, subtree[i].FullCode, cur.Lft, cur.Rgt); err != nil {
			return nil, nil, err
		}
		if taken {
			vs = append(vs, ledger.AnalyticValueCodeDuplicate(field, subtree[i].FullCode))
		}
	}
	return subtree, vs, nil
}

// insertAnalyticValue вставляет значение с полным кодом fullCode последним потомком in.Parent во вложенные
// множества и возвращает его id.
func insertAnalyticValue(ctx context.Context, tx *sql.Tx, in ledger.AnalyticValueInput,
	fullCode string) (ledger.AnalyticValueID, []ledger.Violation, error) {
	sl, err := readSlot(ctx, tx, tableAnalyticValues, int64(in.Parent))
	if err != nil {
		return 0, nil, fmt.Errorf("read slot of analytic value under %d: %w", in.Parent, err)
	}
	if err = shiftForInsert(ctx, tx, tableAnalyticValues, int64(in.Parent), sl); err != nil {
		return 0, nil, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO analytic_value (analytic_id, lft, rgt, level, code, full_code, name)
	  VALUES (?, ?, ?, ?, ?, ?, ?)`,
		int64(in.Analytic), sl.Lft, sl.Lft+1, sl.ParentLevel+1, string(in.Code), fullCode, in.Name)
	if err != nil {
		return 0, nil, fmt.Errorf("insert analytic value %q: %w", fullCode, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, nil, fmt.Errorf("get analytic value id: %w", err)
	}
	if err = sortChildrenByCode(ctx, tx, tableAnalyticValues, int64(in.Parent)); err != nil {
		return 0, nil, err
	}
	return ledger.AnalyticValueID(id), nil, nil
}

// updateAnalyticValue записывает изменение проверенного значения cur: код, название, перенос поддерева под нового
// родителя parent и новые полные коды поддерева renames.
func updateAnalyticValue(ctx context.Context, tx *sql.Tx, cur analyticValueNode, in ledger.AnalyticValueInput,
	parent analyticValueNode, renames []subtreeNode) error {
	if _, err := tx.ExecContext(ctx, `UPDATE analytic_value SET code = ?, name = ? WHERE id = ?`,
		string(in.Code), in.Name, int64(cur.ID)); err != nil {
		return fmt.Errorf("update analytic value %d: %w", cur.ID, err)
	}
	if in.Parent != cur.Parent {
		if err := moveNested(ctx, tx, tableAnalyticValues, cur.bounds(), parent.bounds()); err != nil {
			return err
		}
	}
	for _, n := range renames {
		if _, err := tx.ExecContext(ctx, `UPDATE analytic_value SET full_code = ? WHERE id = ?`, n.FullCode,
			n.ID); err != nil {
			return fmt.Errorf("update full code of analytic value %d: %w", n.ID, err)
		}
	}
	return sortChildrenByCode(ctx, tx, tableAnalyticValues, int64(in.Parent))
}

// DeleteAnalyticValue удаляет значение без потомков вместе с наборами, в которые оно входит (каскад БД), и
// закрывает дыру в нумерации вложенных множеств в одной транзакции. Иначе возвращает нарушения (поле "id"): нет
// значения, есть потомки, используется набор со значением (в документах, проводках или настройках счетов).
func (s *Service) DeleteAnalyticValue(ctx context.Context, id ledger.AnalyticValueID) ([]ledger.Violation, error) {
	return inTxVs(ctx, s, "analytic value delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, found, err := readAnalyticValueNode(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if !found {
			return []ledger.Violation{ledger.AnalyticValueUnknown(ledger.FieldAnalyticID, id)}, nil
		}
		if cur.Rgt-cur.Lft > 1 {
			return []ledger.Violation{ledger.AnalyticValueHasChildren(id)}, nil
		}
		used, err := analyticValueInUse(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if used {
			return []ledger.Violation{ledger.AnalyticValueInUse(id)}, nil
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM analytic_value WHERE id = ?`, int64(id)); err != nil {
			return nil, fmt.Errorf("delete analytic value %d: %w", id, err)
		}
		if err = closeGapAfterDelete(ctx, tx, tableAnalyticValues, cur.Rgt); err != nil {
			return nil, fmt.Errorf("delete analytic value %d: %w", id, err)
		}
		return nil, nil
	})
}
