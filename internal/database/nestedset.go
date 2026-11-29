package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Таблицы-деревья на вложенных множествах: у всех есть столбцы id, lft, rgt, level, code, full_code.
const (
	tableAccounts       = "ledger_accounts"
	tableCounterparties = "counterparty"
	tableItemGroups     = "item_group"
	tableAnalyticValues = "analytic_value"
)

// treeBounds - положение узла дерева на вложенных множествах.
type treeBounds struct {
	ID       int64
	Lft, Rgt int64
	Level    int64
}

// parentIDIn возвращает id ближайшего предка узла с границами [lft, rgt] в таблице table или 0 для узла
// верхнего уровня.
func parentIDIn(ctx context.Context, q queryer, table string, lft, rgt int64) (int64, error) {
	var parent int64
	//nolint:gosec // table - одна из констант этого файла
	err := q.QueryRowContext(ctx, `SELECT id FROM `+table+` WHERE lft < ? AND rgt > ? ORDER BY lft DESC LIMIT 1`,
		lft, rgt).Scan(&parent)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("read parent in %s: %w", table, err)
	}
	return parent, nil
}

// slot - место нового узла: левая граница (она же правая граница родителя до сдвига), уровень родителя
// (-1 у корня) и полный код родителя.
type slot struct {
	Lft, ParentLevel int64
	ParentFullCode   string
}

// readSlot находит место нового последнего потомка узла parent таблицы table (0 - после последнего корня).
func readSlot(ctx context.Context, tx *sql.Tx, table string, parent int64) (slot, error) {
	var s slot
	if parent == 0 {
		//nolint:gosec // table - одна из констант nestedset.go
		if err := tx.QueryRowContext(ctx, `SELECT ifnull(max(rgt), 0) + 1 FROM `+table).Scan(&s.Lft); err != nil {
			return slot{}, fmt.Errorf("read last root in %s: %w", table, err)
		}
		s.ParentLevel = -1
		return s, nil
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if err := tx.QueryRowContext(ctx, `SELECT rgt, level, full_code FROM `+table+` WHERE id = ?`, parent).
		Scan(&s.Lft, &s.ParentLevel, &s.ParentFullCode); err != nil {
		return slot{}, fmt.Errorf("read parent %d in %s: %w", parent, table, err)
	}
	return s, nil
}

// shiftForInsert освобождает два числа в нумерации под нового потомка узла parent: правые границы от
// s.Lft включительно (в том числе у самого родителя и его предков) и левые границы правее s.Lft сдвигаются
// на 2. Для корня (parent == 0) сдвигов нет.
func shiftForInsert(ctx context.Context, tx *sql.Tx, table string, parent int64, s slot) error {
	if parent == 0 {
		return nil
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET rgt = rgt + 2 WHERE rgt >= ?`, s.Lft); err != nil {
		return fmt.Errorf("shift right bounds in %s: %w", table, err)
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET lft = lft + 2 WHERE lft > ?`, s.Lft); err != nil {
		return fmt.Errorf("shift left bounds in %s: %w", table, err)
	}
	return nil
}

// closeGapAfterDelete закрывает дыру из двух чисел после удаления листа с правой границей rgt.
func closeGapAfterDelete(ctx context.Context, tx *sql.Tx, table string, rgt int64) error {
	return closeGap(ctx, tx, table, rgt, 2)
}

// closeGap закрывает дыру шириной width после удаления поддерева с правой границей rgt: границы правее rgt
// сдвигаются на width влево.
func closeGap(ctx context.Context, tx *sql.Tx, table string, rgt, width int64) error {
	//nolint:gosec // table - одна из констант nestedset.go
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET lft = lft - ? WHERE lft > ?`, width, rgt); err != nil {
		return fmt.Errorf("close gap in left bounds of %s: %w", table, err)
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET rgt = rgt - ? WHERE rgt > ?`, width, rgt); err != nil {
		return fmt.Errorf("close gap in right bounds of %s: %w", table, err)
	}
	return nil
}

// moveNested переносит поддерево cur таблицы table последним потомком parent (нулевой parent.ID - после
// последнего корня) во вложенных множествах: поддерево временно выносится за пределы нумерации, дыра
// закрывается, в новом месте открывается место шириной с поддерево и поддерево встает туда с новыми lft, rgt
// и level. Полные коды не меняются. Родитель не должен лежать в поддереве.
func moveNested(ctx context.Context, tx *sql.Tx, table string, cur, parent treeBounds) error {
	width := cur.Rgt - cur.Lft + 1
	steps := []struct {
		what  string
		query string
		args  []any
	}{
		{"detach subtree", `UPDATE ` + table + ` SET lft = lft + ?, rgt = rgt + ? WHERE lft >= ? AND rgt <= ?`,
			[]any{moveOffset, moveOffset, cur.Lft, cur.Rgt}},
		// Закрывая дыру, сначала сдвигают левые границы: иначе у узлов правее rgt станет меньше lft.
		{"close gap in left bounds", `UPDATE ` + table + ` SET lft = lft - ? WHERE lft > ? AND lft < ?`,
			[]any{width, cur.Rgt, moveOffset}},
		{"close gap in right bounds", `UPDATE ` + table + ` SET rgt = rgt - ? WHERE rgt > ? AND rgt < ?`,
			[]any{width, cur.Rgt, moveOffset}},
	}
	for _, st := range steps {
		if _, err := tx.ExecContext(ctx, st.query, st.args...); err != nil { //nolint:gosec // table - константа
			return fmt.Errorf("move node %d of %s: %s: %w", cur.ID, table, st.what, err)
		}
	}
	newLft, err := openMoveGap(ctx, tx, table, parent, width)
	if err != nil {
		return fmt.Errorf("move node %d of %s: %w", cur.ID, table, err)
	}
	newLevel := int64(0)
	if parent.ID != 0 {
		newLevel = parent.Level + 1
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if _, err = tx.ExecContext(ctx, `UPDATE `+table+` SET lft = lft - ? + ?, rgt = rgt - ? + ?, level = level + ?
	  WHERE lft >= ?`, moveOffset, newLft-cur.Lft, moveOffset, newLft-cur.Lft, newLevel-cur.Level, moveOffset); err != nil {
		return fmt.Errorf("move node %d of %s: place subtree: %w", cur.ID, table, err)
	}
	return nil
}

// openMoveGap открывает место шириной width последним потомком parent (нулевой parent.ID - после последнего
// корня) среди узлов, оставшихся в нумерации, и возвращает левую границу этого места.
func openMoveGap(ctx context.Context, tx *sql.Tx, table string, parent treeBounds, width int64) (int64, error) {
	var lft int64
	if parent.ID == 0 {
		//nolint:gosec // table - одна из констант nestedset.go
		if err := tx.QueryRowContext(ctx, `SELECT ifnull(max(rgt), 0) + 1 FROM `+table+` WHERE rgt < ?`, moveOffset).
			Scan(&lft); err != nil {
			return 0, fmt.Errorf("read last root: %w", err)
		}
		return lft, nil
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if err := tx.QueryRowContext(ctx, `SELECT rgt FROM `+table+` WHERE id = ?`, parent.ID).Scan(&lft); err != nil {
		return 0, fmt.Errorf("read parent bounds: %w", err)
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET rgt = rgt + ? WHERE rgt >= ? AND rgt < ?`,
		width, lft, moveOffset); err != nil {
		return 0, fmt.Errorf("open gap in right bounds: %w", err)
	}
	//nolint:gosec // table - одна из констант nestedset.go
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET lft = lft + ? WHERE lft > ? AND lft < ?`,
		width, lft, moveOffset); err != nil {
		return 0, fmt.Errorf("open gap in left bounds: %w", err)
	}
	return lft, nil
}

// readSubtreeOf читает узел с границами [lft, rgt] таблицы table и всех его потомков в порядке lft вместе с
// их полными кодами.
func readSubtreeOf(ctx context.Context, q rowQueryer, table string, lft, rgt int64) ([]subtreeNode, error) {
	//nolint:gosec // table - одна из констант этого файла
	rows, err := q.QueryContext(ctx, `SELECT id, full_code FROM `+table+` WHERE lft >= ? AND rgt <= ? ORDER BY lft`, lft, rgt)
	if err != nil {
		return nil, fmt.Errorf("read subtree of %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	var res []subtreeNode
	for rows.Next() {
		var n subtreeNode
		if err = rows.Scan(&n.ID, &n.FullCode); err != nil {
			return nil, fmt.Errorf("scan subtree of %s: %w", table, err)
		}
		res = append(res, n)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read subtree of %s: %w", table, err)
	}
	return res, nil
}
