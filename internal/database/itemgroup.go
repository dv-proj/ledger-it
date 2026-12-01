package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrItemGroupNotFound - группы номенклатуры с заданным id нет.
var ErrItemGroupNotFound = errors.New("item group not found")

// itemGroupSelect - запрос столбцов группы номенклатуры; порядок столбцов - как в scanItemGroupRow.
var itemGroupSelect = `SELECT g.id, g.lft, g.rgt, g.level, g.code, g.full_code, g.name,
	        EXISTS (SELECT 1 FROM item i WHERE i.item_group_id = g.id),
	        g.expense_on_purchase, ifnull(` + effectiveExpenseOnPurchase + `, 0),
	        ifnull(g.cost_method_id, ''), ` + effectiveCostMethod + `,
	        xa.id, xa.full_code, xa.name, xe.id, xe.full_code, xe.name,
	        ia.id, ia.full_code, ia.name, ie.id, ie.full_code, ie.name,
	        ca.id, ca.full_code, ca.name, ce.id, ce.full_code, ce.name
	FROM item_group g
	LEFT JOIN ledger_accounts xa ON xa.id = g.expense_account_id
	LEFT JOIN ledger_accounts xe ON xe.id = ` + effectiveExpenseAccountID + `
	LEFT JOIN ledger_accounts ia ON ia.id = g.income_account_id
	LEFT JOIN ledger_accounts ie ON ie.id = ` + effectiveGroupIncomeAccountID + `
	LEFT JOIN ledger_accounts ca ON ca.id = g.cost_account_id
	LEFT JOIN ledger_accounts ce ON ce.id = ` + effectiveGroupCostAccountID

// scanItemGroupRow читает столбцы itemGroupSelect.
func scanItemGroupRow(sc scanner, r *ledger.ItemGroupRow) error {
	var own sql.NullInt64
	var effective bool
	if err := scanWithAccountRefs(sc, []any{&r.ID, &r.Lft, &r.Rgt, &r.Level, &r.Code, &r.FullCode, &r.Name, &r.HasItems,
		&own, &effective, &r.CostMethod, &r.CostMethodEffective}, &r.ExpenseAccount, &r.ExpenseAccountEffective,
		&r.IncomeAccount, &r.IncomeAccountEffective, &r.CostAccount, &r.CostAccountEffective); err != nil {
		return err
	}
	r.ExpenseOnPurchase, r.ExpenseOnPurchaseEffective = ledger.ExpenseOnPurchaseFromDB(own.Int64, !own.Valid), effective
	return nil
}

// ListItemGroups возвращает все группы номенклатуры в порядке обхода дерева (по lft) с родителем, признаками
// "есть подгруппы" и "есть номенклатура" и полным кодом.
func (s *Service) ListItemGroups(ctx context.Context) ([]ledger.ItemGroup, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, itemGroupSelect+` ORDER BY g.lft`)
	if err != nil {
		return nil, fmt.Errorf("list item groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var list []ledger.ItemGroupRow
	for rows.Next() {
		var r ledger.ItemGroupRow
		if err = scanItemGroupRow(rows, &r); err != nil {
			return nil, fmt.Errorf("scan item group: %w", err)
		}
		list = append(list, r)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list item groups: %w", err)
	}
	return ledger.BuildItemGroupTree(list), nil
}

// itemGroupNode - положение группы в дереве и сведения, нужные для проверок изменения.
type itemGroupNode struct {
	ID       ledger.ItemGroupID
	Lft, Rgt int64
	Level    int64
	Code     ledger.ItemGroupCode
	FullCode string
	// Parent - ближайший предок; 0 у группы верхнего уровня.
	Parent ledger.ItemGroupID
	// CostMethod - собственный способ оценки; пусто - наследуется.
	CostMethod ledger.CostMethod
}

// bounds возвращает положение группы во вложенных множествах.
func (n itemGroupNode) bounds() treeBounds {
	return treeBounds{ID: int64(n.ID), Lft: n.Lft, Rgt: n.Rgt, Level: n.Level}
}

// readItemGroupNode читает группу вместе с родителем; неизвестный id - ErrItemGroupNotFound.
func readItemGroupNode(ctx context.Context, q queryer, id ledger.ItemGroupID) (itemGroupNode, error) {
	n := itemGroupNode{ID: id}
	err := q.QueryRowContext(ctx, `SELECT lft, rgt, level, code, full_code, ifnull(cost_method_id, '')
	  FROM item_group WHERE id = ?`, int64(id)).Scan(&n.Lft, &n.Rgt, &n.Level, &n.Code, &n.FullCode, &n.CostMethod)
	if errors.Is(err, sql.ErrNoRows) {
		return itemGroupNode{}, fmt.Errorf("%w: id %d", ErrItemGroupNotFound, id)
	}
	if err != nil {
		return itemGroupNode{}, fmt.Errorf("read item group %d: %w", id, err)
	}
	parent, err := parentIDIn(ctx, q, tableItemGroups, n.Lft, n.Rgt)
	if err != nil {
		return itemGroupNode{}, err
	}
	n.Parent = ledger.ItemGroupID(parent)
	return n, nil
}

// readItemGroup читает группу в виде элемента списка.
func readItemGroup(ctx context.Context, q queryer, id ledger.ItemGroupID) (ledger.ItemGroup, error) {
	var g ledger.ItemGroup
	if err := scanItemGroupRow(q.QueryRowContext(ctx, itemGroupSelect+` WHERE g.id = ?`, int64(id)), &g.ItemGroupRow); err != nil {
		return ledger.ItemGroup{}, fmt.Errorf("read item group %d: %w", id, err)
	}
	parent, err := parentIDIn(ctx, q, tableItemGroups, g.Lft, g.Rgt)
	if err != nil {
		return ledger.ItemGroup{}, err
	}
	g.ParentID, g.HasChildren = ledger.ItemGroupID(parent), g.Rgt-g.Lft > 1
	return g, nil
}

// CreateItemGroup добавляет группу последним потомком in.Parent (0 - последней группой верхнего уровня) в одной
// транзакции. При любом нарушении возвращает все найденные и ничего не сохраняет.
func (s *Service) CreateItemGroup(ctx context.Context, in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error) {
	return s.saveItemGroup(ctx, 0, in)
}

// UpdateItemGroup изменяет код, название, счет учета по умолчанию, признак "сразу в расход", счет расходов и родителя
// группы (с переносом поддерева) в одной транзакции; правила - в writeItemGroup. Неизвестный id -
// ErrItemGroupNotFound. При нарушениях возвращает их, ничего не меняя.
func (s *Service) UpdateItemGroup(ctx context.Context, id ledger.ItemGroupID,
	in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ItemGroup{}, nil, fmt.Errorf("%w: id %d", ErrItemGroupNotFound, id)
	}
	return s.saveItemGroup(ctx, id, in)
}

// saveItemGroup создает (id == 0) или изменяет группу в одной транзакции и читает результат.
func (s *Service) saveItemGroup(ctx context.Context, id ledger.ItemGroupID,
	in ledger.ItemGroupInput) (ledger.ItemGroup, []ledger.Violation, error) {
	return inTx(ctx, s, "item group save", func(tx *sql.Tx) (ledger.ItemGroup, []ledger.Violation, error) {
		saved, vs, err := writeItemGroup(ctx, tx, id, in)
		if err != nil || len(vs) > 0 {
			return ledger.ItemGroup{}, vs, err
		}
		g, err := readItemGroup(ctx, tx, saved)
		if err != nil {
			return ledger.ItemGroup{}, nil, err
		}
		return g, nil, nil
	})
}

// itemGroupFullCode возвращает полный код потомка parent с сегментом code (parent нулевой - верхний уровень).
func itemGroupFullCode(parent itemGroupNode, code ledger.ItemGroupCode) string {
	if parent.ID == 0 {
		return string(code)
	}
	return parent.FullCode + ledger.FullCodeSeparator + string(code)
}

// itemGroupAccountViolations проверяет счета группы (расходов, дохода и себестоимости): каждый, если задан, должен
// существовать и не быть торговым (виртуальный допустим - счет итога с субсчетами валют).
func itemGroupAccountViolations(ctx context.Context, q queryer, in ledger.ItemGroupInput) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	for _, c := range []struct {
		id               ledger.AccountID
		unknown, invalid func(ledger.AccountID) ledger.Violation
	}{
		{in.ExpenseAccount, ledger.ItemGroupExpenseAccountUnknown, ledger.ItemGroupExpenseAccountInvalid},
		{in.IncomeAccount, ledger.ItemGroupIncomeAccountUnknown, ledger.ItemGroupIncomeAccountInvalid},
		{in.CostAccount, ledger.ItemGroupCostAccountUnknown, ledger.ItemGroupCostAccountInvalid},
	} {
		known, trading, err := tradingAccount(ctx, q, c.id)
		if err != nil {
			return nil, err
		}
		switch {
		case !known:
			vs = append(vs, c.unknown(c.id))
		case trading:
			vs = append(vs, c.invalid(c.id))
		}
	}
	return vs, nil
}

// writeItemGroup проверяет и записывает группу в транзакции tx. Проверки: сегмент кода, название, существующий
// родитель, перенос не в себя и не в потомка, уникальность полных кодов (у изменяемой - всего поддерева, оно
// пересчитывается при смене кода или родителя). Смена способа оценки или родителя не должна менять действующий
// способ номенклатуры поддерева с остатками или проведенными строками по складам: это проверяется после записи, и
// при нарушении транзакцию нужно откатить (как делает inTx). При остальных нарушениях ничего не записывает.
func writeItemGroup(ctx context.Context, tx *sql.Tx, id ledger.ItemGroupID,
	in ledger.ItemGroupInput) (ledger.ItemGroupID, []ledger.Violation, error) {
	var cur itemGroupNode
	if id != 0 {
		var err error
		if cur, err = readItemGroupNode(ctx, tx, id); err != nil {
			return 0, nil, err
		}
	}
	vs := ledger.ItemGroupInputViolations(in)
	in.Name = strings.TrimSpace(in.Name)
	accVs, err := itemGroupAccountViolations(ctx, tx, in)
	if err != nil {
		return 0, nil, err
	}
	vs = append(vs, accVs...)
	var parent itemGroupNode // нулевое значение - группа верхнего уровня
	if in.Parent != 0 {
		switch parent, err = readItemGroupNode(ctx, tx, in.Parent); {
		case errors.Is(err, ErrItemGroupNotFound):
			vs = append(vs, ledger.ItemGroupParentUnknown(in.Parent))
		case err != nil:
			return 0, nil, err
		case id != 0 && parent.Lft >= cur.Lft && parent.Rgt <= cur.Rgt:
			vs = append(vs, ledger.ItemGroupParentCycle(id, in.Parent))
		}
	}
	parentOK := !hasKey(vs, ledger.KeyItemGroupParentUnknown, ledger.KeyItemGroupParentCycle)
	var renames []subtreeNode
	if parentOK && in.Code.Validate() == nil {
		var dupVs []ledger.Violation
		if renames, dupVs, err = itemGroupRenames(ctx, tx, cur, in, parent); err != nil {
			return 0, nil, err
		}
		vs = append(vs, dupVs...)
	}
	if len(vs) > 0 {
		return 0, vs, nil
	}
	if id == 0 {
		var newID ledger.ItemGroupID
		newID, err = insertItemGroup(ctx, tx, in)
		return newID, nil, err
	}
	return updateItemGroupChecked(ctx, tx, cur, in, parent, renames)
}

// updateItemGroupChecked записывает изменение группы cur и проверяет, что оно не сменило действующий способ оценки
// номенклатуры поддерева с остатками или проведенными строками по складам; при нарушении возвращает его (запись
// остается в транзакции, ее нужно откатить).
func updateItemGroupChecked(ctx context.Context, tx *sql.Tx, cur itemGroupNode, in ledger.ItemGroupInput,
	parent itemGroupNode, renames []subtreeNode) (ledger.ItemGroupID, []ledger.Violation, error) {
	field := ledger.FieldItemGroupCostMethod
	if in.CostMethod == cur.CostMethod {
		field = ledger.FieldItemGroupParent
	}
	var used []usedItemCost
	if in.CostMethod != cur.CostMethod || in.Parent != cur.Parent {
		var err error
		if used, err = usedItemCosts(ctx, tx, `g.lft >= ? AND g.rgt <= ?`, cur.Lft, cur.Rgt); err != nil {
			return 0, nil, err
		}
	}
	if err := updateItemGroup(ctx, tx, cur, in, parent, renames); err != nil {
		return 0, nil, err
	}
	vs, err := costMethodChangeViolations(ctx, tx, field, used)
	if err != nil || len(vs) > 0 {
		return 0, vs, err
	}
	return cur.ID, nil, nil
}

// itemGroupRenames возвращает новые полные коды поддерева cur (у создаваемой, cur.ID == 0, - один код нового
// узла) и нарушения: новый полный код не должен совпадать с кодом группы вне поддерева. Без смены кода и
// родителя у изменяемой возвращает пустой результат.
func itemGroupRenames(ctx context.Context, tx *sql.Tx, cur itemGroupNode, in ledger.ItemGroupInput,
	parent itemGroupNode) ([]subtreeNode, []ledger.Violation, error) {
	newRoot := itemGroupFullCode(parent, in.Code)
	if cur.ID == 0 {
		taken, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM item_group WHERE full_code = ?)`, newRoot)
		if err != nil || !taken {
			return nil, nil, err
		}
		return nil, []ledger.Violation{ledger.ItemGroupCodeDuplicate(ledger.FieldItemGroupCode, newRoot)}, nil
	}
	changedCode := in.Code != cur.Code
	if !changedCode && in.Parent == cur.Parent {
		return nil, nil, nil
	}
	field := ledger.FieldItemGroupParent
	if changedCode {
		field = ledger.FieldItemGroupCode
	}
	subtree, err := readSubtreeOf(ctx, tx, tableItemGroups, cur.Lft, cur.Rgt)
	if err != nil {
		return nil, nil, err
	}
	var vs []ledger.Violation
	for i, n := range subtree {
		subtree[i].FullCode = newRoot + strings.TrimPrefix(n.FullCode, cur.FullCode)
		var taken bool
		if taken, err = exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM item_group WHERE full_code = ?
		  AND NOT (lft >= ? AND rgt <= ?))`, subtree[i].FullCode, cur.Lft, cur.Rgt); err != nil {
			return nil, nil, err
		}
		if taken {
			vs = append(vs, ledger.ItemGroupCodeDuplicate(field, subtree[i].FullCode))
		}
	}
	return subtree, vs, nil
}

// insertItemGroup вставляет группу последним потомком in.Parent во вложенные множества и возвращает ее id.
func insertItemGroup(ctx context.Context, tx *sql.Tx, in ledger.ItemGroupInput) (ledger.ItemGroupID, error) {
	sl, err := readSlot(ctx, tx, tableItemGroups, int64(in.Parent))
	if err != nil {
		return 0, fmt.Errorf("read slot of item group under %d: %w", in.Parent, err)
	}
	if err = shiftForInsert(ctx, tx, tableItemGroups, int64(in.Parent), sl); err != nil {
		return 0, err
	}
	fullCode := string(in.Code)
	if in.Parent != 0 {
		fullCode = sl.ParentFullCode + ledger.FullCodeSeparator + string(in.Code)
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO item_group (lft, rgt, level, code, full_code, name,
		 expense_on_purchase, expense_account_id, income_account_id, cost_account_id, cost_method_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sl.Lft, sl.Lft+1, sl.ParentLevel+1, string(in.Code), fullCode, in.Name,
		in.ExpenseOnPurchase.DBValue(), nullableID(int64(in.ExpenseAccount)), nullableID(int64(in.IncomeAccount)),
		nullableID(int64(in.CostAccount)), in.CostMethod.DBValue())
	if err != nil {
		return 0, fmt.Errorf("insert item group %q: %w", fullCode, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get item group id: %w", err)
	}
	if err = sortChildrenByCode(ctx, tx, tableItemGroups, int64(in.Parent)); err != nil {
		return 0, err
	}
	return ledger.ItemGroupID(id), nil
}

// updateItemGroup записывает изменение проверенной группы cur: код, название, перенос поддерева под нового
// родителя parent и новые полные коды поддерева renames.
func updateItemGroup(ctx context.Context, tx *sql.Tx, cur itemGroupNode, in ledger.ItemGroupInput,
	parent itemGroupNode, renames []subtreeNode) error {
	if _, err := tx.ExecContext(ctx, `UPDATE item_group SET code = ?, name = ?,
	  expense_on_purchase = ?, expense_account_id = ?, income_account_id = ?, cost_account_id = ?, cost_method_id = ? WHERE id = ?`,
		string(in.Code), in.Name, in.ExpenseOnPurchase.DBValue(),
		nullableID(int64(in.ExpenseAccount)), nullableID(int64(in.IncomeAccount)), nullableID(int64(in.CostAccount)),
		in.CostMethod.DBValue(), int64(cur.ID)); err != nil {
		return fmt.Errorf("update item group %d: %w", cur.ID, err)
	}
	if in.Parent != cur.Parent {
		if err := moveNested(ctx, tx, tableItemGroups, cur.bounds(), parent.bounds()); err != nil {
			return err
		}
	}
	for _, n := range renames {
		if _, err := tx.ExecContext(ctx, `UPDATE item_group SET full_code = ? WHERE id = ?`, n.FullCode, n.ID); err != nil {
			return fmt.Errorf("update full code of item group %d: %w", n.ID, err)
		}
	}
	return sortChildrenByCode(ctx, tx, tableItemGroups, int64(in.Parent))
}

// DeleteItemGroup удаляет группу без подгрупп и без номенклатуры и закрывает дыру в нумерации вложенных
// множеств в одной транзакции. Иначе возвращает нарушения (поле "id") и ничего не меняет. Неизвестный id -
// ErrItemGroupNotFound.
func (s *Service) DeleteItemGroup(ctx context.Context, id ledger.ItemGroupID) ([]ledger.Violation, error) {
	return inTxVs(ctx, s, "item group delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := readItemGroupNode(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		var vs []ledger.Violation
		if cur.Rgt-cur.Lft > 1 {
			vs = append(vs, ledger.ItemGroupHasChildren(id))
		}
		used, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM item WHERE item_group_id = ?)`, int64(id))
		if err != nil {
			return nil, err
		}
		if used {
			vs = append(vs, ledger.ItemGroupHasItems(id))
		}
		if len(vs) > 0 {
			return vs, nil
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM item_group WHERE id = ?`, int64(id)); err != nil {
			return nil, fmt.Errorf("delete item group %d: %w", id, err)
		}
		if err = closeGapAfterDelete(ctx, tx, tableItemGroups, cur.Rgt); err != nil {
			return nil, fmt.Errorf("delete item group %d: %w", id, err)
		}
		return nil, nil
	})
}
