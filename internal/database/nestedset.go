package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// Таблицы-деревья на вложенных множествах: у всех есть столбцы id, lft, rgt, level, code, full_code.
const (
	tableAccounts       = "ledger_accounts"
	tableItemGroups     = "item_group"
	tableAnalyticValues = "analytic_value"
)

// nestedTables - все таблицы-деревья на вложенных множествах; порядок узлов в каждой поддерживают
// sortChildrenByCode (после правки) и sortByCode (при создании и открытии БД).
var nestedTables = []string{tableAccounts, tableItemGroups, tableAnalyticValues}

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

// sortNode - узел дерева при пересортировке: старые и новые границы, код и индексы потомков.
type sortNode struct {
	id, lft, rgt   int64
	newLft, newRgt int64
	code           string
	children       []int
}

// sortByCode упорядочивает все дерево таблицы table: перенумеровывает lft и rgt так, чтобы потомки каждого
// узла (и корни) шли по возрастанию code (сравнение как у SQLite BINARY, при равных кодах - по id). Уровни,
// коды и состав поддеревьев не меняются; записываются только строки с изменившимися границами. Вызывается
// при создании и открытии БД; после правки одного узла достаточно sortChildrenByCode.
func sortByCode(ctx context.Context, tx *sql.Tx, table string) error {
	nodes, roots, err := readSortTree(ctx, tx, table)
	if err != nil {
		return err
	}
	byCode := func(a, b int) int {
		return cmp.Or(cmp.Compare(nodes[a].code, nodes[b].code), cmp.Compare(nodes[a].id, nodes[b].id))
	}
	next := int64(1)
	var number func(i int)
	number = func(i int) {
		nodes[i].newLft = next
		next++
		slices.SortFunc(nodes[i].children, byCode)
		for _, c := range nodes[i].children {
			number(c)
		}
		nodes[i].newRgt = next
		next++
	}
	slices.SortFunc(roots, byCode)
	for _, r := range roots {
		number(r)
	}
	for _, n := range nodes {
		if n.newLft == n.lft && n.newRgt == n.rgt {
			continue
		}
		//nolint:gosec // table - одна из констант этого файла
		if _, err = tx.ExecContext(ctx, `UPDATE `+table+` SET lft = ?, rgt = ? WHERE id = ?`,
			n.newLft, n.newRgt, n.id); err != nil {
			return fmt.Errorf("renumber node %d of %s: %w", n.id, table, err)
		}
	}
	return nil
}

// sortTrees упорядочивает по коду все таблицы-деревья в одной транзакции (при создании и открытии БД).
func sortTrees(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin sorting trees: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	for _, t := range nestedTables {
		if err = sortByCode(ctx, tx, t); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit sorting trees: %w", err)
	}
	return nil
}

// readSortTree читает узлы таблицы table в порядке lft и связывает их с потомками; возвращает узлы и
// индексы корней.
func readSortTree(ctx context.Context, tx *sql.Tx, table string) ([]sortNode, []int, error) {
	//nolint:gosec // table - одна из констант этого файла
	rows, err := tx.QueryContext(ctx, `SELECT id, lft, rgt, code FROM `+table+` ORDER BY lft`)
	if err != nil {
		return nil, nil, fmt.Errorf("read tree of %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	var nodes []sortNode
	var roots, stack []int
	for rows.Next() {
		var n sortNode
		if err = rows.Scan(&n.id, &n.lft, &n.rgt, &n.code); err != nil {
			return nil, nil, fmt.Errorf("scan tree of %s: %w", table, err)
		}
		i := len(nodes)
		nodes = append(nodes, n)
		// Стек - цепочка предков текущего узла в порядке lft.
		for len(stack) > 0 && nodes[stack[len(stack)-1]].rgt < n.lft {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, i)
		} else {
			p := stack[len(stack)-1]
			nodes[p].children = append(nodes[p].children, i)
		}
		stack = append(stack, i)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("read tree of %s: %w", table, err)
	}
	return nodes, roots, nil
}

// sortChildrenByCode - единый способ поддержать порядок после вставки, переноса или смены кода узла:
// упорядочивает по code (как sortByCode) только прямых потомков узла parent таблицы table (0 - корни), то есть
// группу, в которую попал узел. Поддеревья потомков сдвигаются целиком внутри границ родителя, их внутренний
// порядок и все строки вне родителя не меняются. Вызывается в той же транзакции после правки.
func sortChildrenByCode(ctx context.Context, tx *sql.Tx, table string, parent int64) error {
	query, args := `SELECT id, lft, rgt, code FROM `+table+` WHERE level = 0 ORDER BY lft`, []any(nil)
	if parent != 0 {
		query = `SELECT c.id, c.lft, c.rgt, c.code FROM ` + table + ` p JOIN ` + table + ` c
		  ON c.lft > p.lft AND c.rgt < p.rgt AND c.level = p.level + 1 WHERE p.id = +? ORDER BY c.lft`
		args = []any{parent}
	}
	var kids []sortNode
	//nolint:gosec // table - одна из констант этого файла
	err := scanRows(ctx, tx, query, args, func(scan func(...any) error) error {
		var n sortNode
		if err := scan(&n.id, &n.lft, &n.rgt, &n.code); err != nil {
			return err
		}
		kids = append(kids, n)
		return nil
	})
	if err != nil {
		return fmt.Errorf("read children of %d in %s: %w", parent, table, err)
	}
	if len(kids) < 2 {
		return nil
	}
	sorted := slices.SortedStableFunc(slices.Values(kids), func(a, b sortNode) int {
		return cmp.Or(cmp.Compare(a.code, b.code), cmp.Compare(a.id, b.id))
	})
	// Поддеревья встают подряд с левой границы первого потомка; сдвинутые сначала выносятся за moveOffset,
	// чтобы старые и новые диапазоны не пересекались, затем возвращаются.
	next, moved := kids[0].lft, false
	for _, n := range sorted {
		if delta := next - n.lft; delta != 0 {
			//nolint:gosec // table - одна из констант этого файла
			if _, err = tx.ExecContext(ctx, `UPDATE `+table+` SET lft = lft + ?, rgt = rgt + ? WHERE lft >= ? AND rgt <= ?`,
				moveOffset+delta, moveOffset+delta, n.lft, n.rgt); err != nil {
				return fmt.Errorf("move node %d of %s: %w", n.id, table, err)
			}
			moved = true
		}
		next += n.rgt - n.lft + 1
	}
	if !moved {
		return nil
	}
	//nolint:gosec // table - одна из констант этого файла
	if _, err = tx.ExecContext(ctx, `UPDATE `+table+` SET lft = lft - ?, rgt = rgt - ? WHERE lft >= ?`,
		moveOffset, moveOffset, moveOffset); err != nil {
		return fmt.Errorf("place sorted children of %d in %s: %w", parent, table, err)
	}
	return nil
}
