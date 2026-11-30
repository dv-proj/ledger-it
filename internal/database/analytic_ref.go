package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// analyticSetRefAgg возвращает подзапрос, склеивающий выражение expr значений набора col (столбец с id набора или
// NULL) в порядке приоритета аналитик через ledger.AnalyticSetRefSeparator; у NULL - NULL. Псевдонимы подзапроса
// уникальны, чтобы не перекрыть псевдонимы внешнего запроса.
func analyticSetRefAgg(col, expr string) string {
	return fmt.Sprintf(`(SELECT group_concat(%s, '%s' ORDER BY ras_a.sort_order, ras_a.id)
	  FROM analytic_set_item ras_i
	  JOIN analytic_table ras_a ON ras_a.id = ras_i.analytic_id
	  JOIN analytic_value ras_v ON ras_v.id = ras_i.value_id
	  WHERE ras_i.set_id = %s)`, expr, ledger.AnalyticSetRefSeparator, col)
}

// analyticSetRefCols возвращает три столбца краткого описания набора аналитик по столбцу col (см. nullAnalyticSetRef):
// id, полные коды и названия значений.
func analyticSetRefCols(col string) string {
	return col + ", " + analyticSetRefAgg(col, "ras_v.full_code") + ", " + analyticSetRefAgg(col, "ras_v.name")
}

// nullAnalyticSetRef - столбцы analyticSetRefCols: у строки без набора все NULL.
type nullAnalyticSetRef struct {
	id         sql.NullInt64
	code, name sql.NullString
}

// dest возвращает приемники столбцов для Scan.
func (n *nullAnalyticSetRef) dest() []any { return []any{&n.id, &n.code, &n.name} }

// ref возвращает краткие сведения о наборе; NULL - пустая ссылка.
func (n nullAnalyticSetRef) ref() ledger.AnalyticSetRef {
	return ledger.AnalyticSetRef{ID: ledger.AnalyticSetID(n.id.Int64), Code: n.code.String, Name: n.name.String}
}

// analyticSetExists сообщает, что набор аналитик id есть в БД.
func analyticSetExists(ctx context.Context, q queryer, id ledger.AnalyticSetID) (bool, error) {
	ok, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM analytic_set WHERE id = ?)`, int64(id))
	if err != nil {
		return false, fmt.Errorf("check analytic set %d: %w", id, err)
	}
	return ok, nil
}

// readAnalyticSetRef читает краткие сведения о наборе id; набора нет - пустая ссылка.
func readAnalyticSetRef(ctx context.Context, q queryer, id ledger.AnalyticSetID) (ledger.AnalyticSetRef, error) {
	var n nullAnalyticSetRef
	err := q.QueryRowContext(ctx, `SELECT `+analyticSetRefCols("s.id")+` FROM analytic_set s WHERE s.id = ?`,
		int64(id)).Scan(n.dest()...)
	switch {
	case err == sql.ErrNoRows:
		return ledger.AnalyticSetRef{}, nil
	case err != nil:
		return ledger.AnalyticSetRef{}, fmt.Errorf("read analytic set %d: %w", id, err)
	}
	return n.ref(), nil
}

// analyticSetColumns - столбцы со ссылкой на набор аналитик: "таблица.столбец".
var analyticSetColumns = []string{"ledger_accounts.default_analytic_set_id", "ledger_trans.analytic_set_id",
	"exchange_table.analytic_set_id", "invent_journal.analytic_set_id", "purch_table.analytic_set_id",
	"sales_table.analytic_set_id", "contract_table.analytic_set_id", "contract_trans.analytic_set_id",
	"contract_salary_account.analytic_set_id", "account_movement_trans.analytic_set_id", "purch_line.analytic_set_id",
	"invent_trans.analytic_set_id"}

// analyticSetUsed - условие "на набор i.set_id есть ссылка хотя бы в одном столбце analyticSetColumns".
var analyticSetUsed = func() string {
	conds := make([]string, len(analyticSetColumns))
	for i, c := range analyticSetColumns {
		table, col, _ := strings.Cut(c, ".")
		conds[i] = fmt.Sprintf("EXISTS (SELECT 1 FROM %s r WHERE r.%s = i.set_id)", table, col)
	}
	return "(" + strings.Join(conds, "\n\t  OR ") + ")"
}()

// analyticInUse сообщает, что используется (см. analyticSetUsed) хотя бы один набор со значением аналитики id.
func analyticInUse(ctx context.Context, q queryer, id ledger.AnalyticID) (bool, error) {
	used, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM analytic_set_item i WHERE i.analytic_id = ? AND `+
		analyticSetUsed+`)`, int64(id))
	if err != nil {
		return false, fmt.Errorf("check usage of analytic %d: %w", id, err)
	}
	return used, nil
}

// analyticValueInUse сообщает, что используется (см. analyticSetUsed) хотя бы один набор со значением id или его
// потомком.
func analyticValueInUse(ctx context.Context, q queryer, id ledger.AnalyticValueID) (bool, error) {
	used, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM analytic_value p
	  JOIN analytic_value v ON v.lft >= p.lft AND v.rgt <= p.rgt
	  JOIN analytic_set_item i ON i.value_id = v.id
	  WHERE p.id = +? AND `+analyticSetUsed+`)`, int64(id))
	if err != nil {
		return false, fmt.Errorf("check usage of analytic value %d: %w", id, err)
	}
	return used, nil
}
