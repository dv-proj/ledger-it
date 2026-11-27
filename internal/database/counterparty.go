package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrCounterpartyNotFound - контрагента с заданным id нет.
var ErrCounterpartyNotFound = errors.New("counterparty not found")

// counterpartySelect - запрос столбцов контрагента; порядок столбцов - как в scanCounterpartyRow.
var counterpartySelect = `SELECT c.id, c.lft, c.rgt, c.level, c.code, c.full_code, c.name,
	        (EXISTS (SELECT 1 FROM ledger_trans t WHERE t.counterparty_id = c.id)
	         OR EXISTS (SELECT 1 FROM exchange_table x WHERE x.counterparty_id = c.id)
	         OR EXISTS (SELECT 1 FROM invent_journal j WHERE j.counterparty_id = c.id)
	         OR EXISTS (SELECT 1 FROM purch_table pd WHERE pd.counterparty_id = c.id)
	         OR EXISTS (SELECT 1 FROM sales_table sd WHERE sd.counterparty_id = c.id)
	         OR EXISTS (SELECT 1 FROM contract_table ct WHERE ct.counterparty_id = c.id)
	         OR EXISTS (SELECT 1 FROM contract_trans cl WHERE cl.counterparty_id = c.id)
	         OR EXISTS (SELECT 1 FROM account_movement_trans am WHERE am.counterparty_id = c.id)),
	        ia.id, ia.full_code, ia.name, ea.id, ea.full_code, ea.name,
	        wa.id, wa.full_code, wa.name, we.id, we.full_code, we.name
	FROM counterparty c
	LEFT JOIN ledger_accounts ia ON ia.id = c.income_account_id
	LEFT JOIN ledger_accounts ea ON ea.id = ` + effectiveIncomeAccountID + `
	LEFT JOIN ledger_accounts wa ON wa.id = c.writeoff_account_id
	LEFT JOIN ledger_accounts we ON we.id = ` + effectiveWriteoffAccountID

// scanCounterpartyRow читает столбцы counterpartySelect.
func scanCounterpartyRow(sc scanner, r *ledger.CounterpartyRow) error {
	return scanWithAccountRefs(sc, []any{&r.ID, &r.Lft, &r.Rgt, &r.Level, &r.Code, &r.FullCode, &r.Name, &r.HasOperations},
		&r.IncomeAccount, &r.IncomeAccountEffective, &r.WriteoffAccount, &r.WriteoffAccountEffective)
}

// ListCounterparties возвращает всех контрагентов в порядке обхода дерева (по lft) с родителем, признаками
// "есть потомки" и "есть проводки" (в том числе в черновиках) и полным кодом.
func (s *Service) ListCounterparties(ctx context.Context) ([]ledger.Counterparty, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, counterpartySelect+` ORDER BY c.lft`)
	if err != nil {
		return nil, fmt.Errorf("list counterparties: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var list []ledger.CounterpartyRow
	for rows.Next() {
		var r ledger.CounterpartyRow
		if err = scanCounterpartyRow(rows, &r); err != nil {
			return nil, fmt.Errorf("scan counterparty: %w", err)
		}
		list = append(list, r)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list counterparties: %w", err)
	}
	return ledger.BuildCounterpartyTree(list), nil
}

// counterpartyNode - положение контрагента в дереве и сведения, нужные для проверок изменения.
type counterpartyNode struct {
	ID       ledger.CounterpartyID
	Lft, Rgt int64
	Level    int64
	Code     ledger.CounterpartyCode
	FullCode string
	// Parent - ближайший предок; 0 у контрагента верхнего уровня.
	Parent ledger.CounterpartyID
}

// bounds возвращает положение контрагента во вложенных множествах.
func (n counterpartyNode) bounds() treeBounds {
	return treeBounds{ID: int64(n.ID), Lft: n.Lft, Rgt: n.Rgt, Level: n.Level}
}

// readCounterpartyNode читает контрагента вместе с родителем; неизвестный id - ErrCounterpartyNotFound.
func readCounterpartyNode(ctx context.Context, q queryer, id ledger.CounterpartyID) (counterpartyNode, error) {
	n := counterpartyNode{ID: id}
	err := q.QueryRowContext(ctx, `SELECT lft, rgt, level, code, full_code FROM counterparty WHERE id = ?`, int64(id)).
		Scan(&n.Lft, &n.Rgt, &n.Level, &n.Code, &n.FullCode)
	if errors.Is(err, sql.ErrNoRows) {
		return counterpartyNode{}, fmt.Errorf("%w: id %d", ErrCounterpartyNotFound, id)
	}
	if err != nil {
		return counterpartyNode{}, fmt.Errorf("read counterparty %d: %w", id, err)
	}
	parent, err := parentIDIn(ctx, q, tableCounterparties, n.Lft, n.Rgt)
	if err != nil {
		return counterpartyNode{}, err
	}
	n.Parent = ledger.CounterpartyID(parent)
	return n, nil
}

// readCounterparty читает контрагента в виде элемента списка.
func readCounterparty(ctx context.Context, q queryer, id ledger.CounterpartyID) (ledger.Counterparty, error) {
	var c ledger.Counterparty
	if err := scanCounterpartyRow(q.QueryRowContext(ctx, counterpartySelect+` WHERE c.id = ?`, int64(id)),
		&c.CounterpartyRow); err != nil {
		return ledger.Counterparty{}, fmt.Errorf("read counterparty %d: %w", id, err)
	}
	parent, err := parentIDIn(ctx, q, tableCounterparties, c.Lft, c.Rgt)
	if err != nil {
		return ledger.Counterparty{}, err
	}
	c.ParentID, c.HasChildren = ledger.CounterpartyID(parent), c.Rgt-c.Lft > 1
	return c, nil
}

// CreateCounterparty добавляет контрагента последним потомком in.Parent (0 - последним контрагентом верхнего
// уровня) в одной транзакции. При любом нарушении возвращает все найденные и ничего не сохраняет.
func (s *Service) CreateCounterparty(ctx context.Context,
	in ledger.CounterpartyInput) (ledger.Counterparty, []ledger.Violation, error) {
	return s.saveCounterparty(ctx, 0, in)
}

// UpdateCounterparty изменяет код, название, счет источника поступлений и родителя контрагента (с переносом поддерева) в одной транзакции;
// правила - в writeCounterparty. Неизвестный id - ErrCounterpartyNotFound. При нарушениях возвращает их,
// ничего не меняя.
func (s *Service) UpdateCounterparty(ctx context.Context, id ledger.CounterpartyID,
	in ledger.CounterpartyInput) (ledger.Counterparty, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Counterparty{}, nil, fmt.Errorf("%w: id %d", ErrCounterpartyNotFound, id)
	}
	return s.saveCounterparty(ctx, id, in)
}

// saveCounterparty создает (id == 0) или изменяет контрагента в одной транзакции и читает результат.
func (s *Service) saveCounterparty(ctx context.Context, id ledger.CounterpartyID,
	in ledger.CounterpartyInput) (ledger.Counterparty, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.Counterparty{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Counterparty{}, nil, fmt.Errorf("begin counterparty save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := writeCounterparty(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.Counterparty{}, vs, err
	}
	c, err := readCounterparty(ctx, tx, saved)
	if err != nil {
		return ledger.Counterparty{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Counterparty{}, nil, fmt.Errorf("commit counterparty save: %w", err)
	}
	return c, nil, nil
}

// counterpartyFullCode возвращает полный код потомка parent с сегментом code (parent нулевой - верхний уровень).
func counterpartyFullCode(parent counterpartyNode, code ledger.CounterpartyCode) string {
	if parent.ID == 0 {
		return string(code)
	}
	return parent.FullCode + ledger.FullCodeSeparator + string(code)
}

// writeCounterparty проверяет и записывает контрагента в транзакции tx. Проверки: сегмент кода, название,
// существующий родитель, перенос не в себя и не в потомка, уникальность полных кодов (у изменяемого - всего
// поддерева, оно пересчитывается при смене кода или родителя). При нарушениях ничего не записывает.
func writeCounterparty(ctx context.Context, tx *sql.Tx, id ledger.CounterpartyID,
	in ledger.CounterpartyInput) (ledger.CounterpartyID, []ledger.Violation, error) {
	var cur counterpartyNode
	if id != 0 {
		var err error
		if cur, err = readCounterpartyNode(ctx, tx, id); err != nil {
			return 0, nil, err
		}
	}
	vs := ledger.CounterpartyInputViolations(in)
	in.Name = strings.TrimSpace(in.Name)
	known, plain, err := plainAccount(ctx, tx, in.IncomeAccount)
	if err != nil {
		return 0, nil, err
	}
	switch {
	case !known:
		vs = append(vs, ledger.CounterpartyIncomeAccountUnknown(in.IncomeAccount))
	case !plain:
		vs = append(vs, ledger.CounterpartyIncomeAccountInvalid(in.IncomeAccount))
	}
	if known, plain, err = plainAccount(ctx, tx, in.WriteoffAccount); err != nil {
		return 0, nil, err
	}
	switch {
	case !known:
		vs = append(vs, ledger.CounterpartyWriteoffAccountUnknown(in.WriteoffAccount))
	case !plain:
		vs = append(vs, ledger.CounterpartyWriteoffAccountInvalid(in.WriteoffAccount))
	}
	var parent counterpartyNode // нулевое значение - контрагент верхнего уровня
	if in.Parent != 0 {
		switch parent, err = readCounterpartyNode(ctx, tx, in.Parent); {
		case errors.Is(err, ErrCounterpartyNotFound):
			vs = append(vs, ledger.CounterpartyParentUnknown(in.Parent))
		case err != nil:
			return 0, nil, err
		case id != 0 && parent.Lft >= cur.Lft && parent.Rgt <= cur.Rgt:
			vs = append(vs, ledger.CounterpartyParentCycle(id, in.Parent))
		}
	}
	parentOK := !hasKey(vs, ledger.KeyCounterpartyParentUnknown, ledger.KeyCounterpartyParentCycle)
	var renames []subtreeNode
	if parentOK && in.Code.Validate() == nil {
		var dupVs []ledger.Violation
		if renames, dupVs, err = counterpartyRenames(ctx, tx, cur, in, parent); err != nil {
			return 0, nil, err
		}
		vs = append(vs, dupVs...)
	}
	if len(vs) > 0 {
		return 0, vs, nil
	}
	if id == 0 {
		var newID ledger.CounterpartyID
		newID, err = insertCounterparty(ctx, tx, in)
		return newID, nil, err
	}
	return id, nil, updateCounterparty(ctx, tx, cur, in, parent, renames)
}

// counterpartyRenames возвращает новые полные коды поддерева cur (у создаваемого, cur.ID == 0, - один код
// нового узла) и нарушения: новый полный код не должен совпадать с кодом контрагента вне поддерева. Без
// смены кода и родителя у изменяемого возвращает пустой результат.
func counterpartyRenames(ctx context.Context, tx *sql.Tx, cur counterpartyNode, in ledger.CounterpartyInput,
	parent counterpartyNode) ([]subtreeNode, []ledger.Violation, error) {
	newRoot := counterpartyFullCode(parent, in.Code)
	if cur.ID == 0 {
		taken, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE full_code = ?)`, newRoot)
		if err != nil || !taken {
			return nil, nil, err
		}
		return nil, []ledger.Violation{ledger.CounterpartyCodeDuplicate(ledger.FieldCounterpartyCode, newRoot)}, nil
	}
	changedCode := in.Code != cur.Code
	if !changedCode && in.Parent == cur.Parent {
		return nil, nil, nil
	}
	field := ledger.FieldCounterpartyParent
	if changedCode {
		field = ledger.FieldCounterpartyCode
	}
	subtree, err := readSubtreeOf(ctx, tx, tableCounterparties, cur.Lft, cur.Rgt)
	if err != nil {
		return nil, nil, err
	}
	var vs []ledger.Violation
	for i, n := range subtree {
		subtree[i].FullCode = newRoot + strings.TrimPrefix(n.FullCode, cur.FullCode)
		var taken bool
		if taken, err = exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE full_code = ?
		  AND NOT (lft >= ? AND rgt <= ?))`, subtree[i].FullCode, cur.Lft, cur.Rgt); err != nil {
			return nil, nil, err
		}
		if taken {
			vs = append(vs, ledger.CounterpartyCodeDuplicate(field, subtree[i].FullCode))
		}
	}
	return subtree, vs, nil
}

// insertCounterparty вставляет контрагента последним потомком in.Parent во вложенные множества (как
// insertChildAccount) и возвращает его id.
func insertCounterparty(ctx context.Context, tx *sql.Tx, in ledger.CounterpartyInput) (ledger.CounterpartyID, error) {
	sl, err := readSlot(ctx, tx, tableCounterparties, int64(in.Parent))
	if err != nil {
		return 0, fmt.Errorf("read slot of counterparty under %d: %w", in.Parent, err)
	}
	if err = shiftForInsert(ctx, tx, tableCounterparties, int64(in.Parent), sl); err != nil {
		return 0, err
	}
	fullCode := string(in.Code)
	if in.Parent != 0 {
		fullCode = sl.ParentFullCode + ledger.FullCodeSeparator + string(in.Code)
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO counterparty (lft, rgt, level, code, full_code, name, income_account_id, writeoff_account_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sl.Lft, sl.Lft+1, sl.ParentLevel+1, string(in.Code), fullCode, in.Name, nullableID(int64(in.IncomeAccount)),
		nullableID(int64(in.WriteoffAccount)))
	if err != nil {
		return 0, fmt.Errorf("insert counterparty %q: %w", fullCode, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get counterparty id: %w", err)
	}
	return ledger.CounterpartyID(id), nil
}

// updateCounterparty записывает изменение проверенного контрагента cur: код, название, перенос поддерева под
// нового родителя parent и новые полные коды поддерева renames.
func updateCounterparty(ctx context.Context, tx *sql.Tx, cur counterpartyNode, in ledger.CounterpartyInput,
	parent counterpartyNode, renames []subtreeNode) error {
	if _, err := tx.ExecContext(ctx, `UPDATE counterparty SET code = ?, name = ?, income_account_id = ?, writeoff_account_id = ? WHERE id = ?`,
		string(in.Code), in.Name, nullableID(int64(in.IncomeAccount)), nullableID(int64(in.WriteoffAccount)), int64(cur.ID)); err != nil {
		return fmt.Errorf("update counterparty %d: %w", cur.ID, err)
	}
	if in.Parent != cur.Parent {
		if err := moveNested(ctx, tx, tableCounterparties, cur.bounds(), parent.bounds()); err != nil {
			return err
		}
	}
	for _, n := range renames {
		if _, err := tx.ExecContext(ctx, `UPDATE counterparty SET full_code = ? WHERE id = ?`, n.FullCode,
			n.ID); err != nil {
			return fmt.Errorf("update full code of counterparty %d: %w", n.ID, err)
		}
	}
	return nil
}

// DeleteCounterparty удаляет контрагента без потомков и без проводок (в том числе в черновиках) и закрывает
// дыру в нумерации вложенных множеств в одной транзакции. Иначе возвращает нарушения (поле "id") и ничего
// не меняет. Неизвестный id - ErrCounterpartyNotFound.
func (s *Service) DeleteCounterparty(ctx context.Context, id ledger.CounterpartyID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin counterparty delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := readCounterpartyNode(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	var vs []ledger.Violation
	if cur.Rgt-cur.Lft > 1 {
		vs = append(vs, ledger.CounterpartyHasChildren(id))
	}
	used, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM ledger_trans WHERE counterparty_id = ?)
	  OR EXISTS (SELECT 1 FROM invent_journal WHERE counterparty_id = ?)
	  OR EXISTS (SELECT 1 FROM purch_table WHERE counterparty_id = ?)
	  OR EXISTS (SELECT 1 FROM sales_table WHERE counterparty_id = ?)
	  OR EXISTS (SELECT 1 FROM contract_table WHERE counterparty_id = ?)
	  OR EXISTS (SELECT 1 FROM contract_trans WHERE counterparty_id = ?)
	  OR EXISTS (SELECT 1 FROM account_movement_trans WHERE counterparty_id = ?)`, int64(id), int64(id), int64(id), int64(id),
		int64(id), int64(id), int64(id))
	if err != nil {
		return nil, err
	}
	if used {
		vs = append(vs, ledger.CounterpartyHasOperations(id))
	}
	inExchange, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM exchange_table WHERE counterparty_id = ?)`, int64(id))
	if err != nil {
		return nil, err
	}
	if inExchange {
		vs = append(vs, ledger.CounterpartyHasExchange(id))
	}
	var accFull string
	switch err = tx.QueryRowContext(ctx, `SELECT full_code FROM ledger_accounts WHERE default_counterparty_id = ?
	  ORDER BY lft LIMIT 1`, int64(id)).Scan(&accFull); {
	case err == nil:
		vs = append(vs, ledger.CounterpartyDefaultOfAccount(id, accFull))
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("check default counterparty %d: %w", id, err)
	}
	var salaryName string
	switch err = tx.QueryRowContext(ctx, `SELECT name FROM contract_salary_account WHERE counterparty_id = ?
	  ORDER BY id LIMIT 1`, int64(id)).Scan(&salaryName); {
	case err == nil:
		vs = append(vs, ledger.CounterpartyDefaultOfSalaryAccount(id, salaryName))
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("check salary account counterparty %d: %w", id, err)
	}
	if len(vs) > 0 {
		return vs, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM counterparty WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete counterparty %d: %w", id, err)
	}
	if err = closeGapAfterDelete(ctx, tx, tableCounterparties, cur.Rgt); err != nil {
		return nil, fmt.Errorf("delete counterparty %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit counterparty delete: %w", err)
	}
	return nil, nil
}
