package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// groupAncestorValue возвращает выражение значения столбца col группы номенклатуры с псевдонимом g: собственное
// значение либо значение ближайшего предка (по вложенным множествам) с заданным значением; иначе NULL.
func groupAncestorValue(col string) string {
	return `(SELECT p.` + col + ` FROM item_group p WHERE p.lft <= g.lft AND p.rgt >= g.rgt AND p.` + col +
		` IS NOT NULL ORDER BY p.lft DESC LIMIT 1)`
}

// effectiveExpenseAccountID - выражение id действующего счета расходов группы номенклатуры с псевдонимом g.
var effectiveExpenseAccountID = groupAncestorValue("expense_account_id")

// effectiveGroupIncomeAccountID - выражение id действующего счета дохода группы номенклатуры с псевдонимом g.
var effectiveGroupIncomeAccountID = groupAncestorValue("income_account_id")

// effectiveGroupCostAccountID - выражение id действующего счета себестоимости продаж группы номенклатуры с
// псевдонимом g.
var effectiveGroupCostAccountID = groupAncestorValue("cost_account_id")

// effectiveExpenseOnPurchase - выражение действующего признака группы номенклатуры "сразу в расход" с псевдонимом g
// (NULL, если ни у группы, ни у предков он не задан).
var effectiveExpenseOnPurchase = groupAncestorValue("expense_on_purchase")

// nullAccountRef - столбцы краткого описания счета (id, полный код, название), полученные LEFT JOIN: у
// незаданного счета все три NULL.
type nullAccountRef struct {
	id         sql.NullInt64
	code, name sql.NullString
}

// dest возвращает адреса для Scan в порядке id, полный код, название.
func (n *nullAccountRef) dest() []any { return []any{&n.id, &n.code, &n.name} }

// ref переводит прочитанные столбцы в краткое описание счета; пустое - нулевой ID.
func (n nullAccountRef) ref() ledger.AccountRef {
	return ledger.AccountRef{ID: ledger.AccountID(n.id.Int64), FullCode: n.code.String, Name: n.name.String}
}

// scanWithAccountRefs читает строку запроса: сначала dst, затем краткие описания счетов в порядке refs (например,
// собственное и действующее значение).
func scanWithAccountRefs(sc scanner, dst []any, refs ...*ledger.AccountRef) error {
	cols := make([]nullAccountRef, len(refs))
	for i := range cols {
		dst = append(dst, cols[i].dest()...)
	}
	if err := sc.Scan(dst...); err != nil {
		return err
	}
	for i, r := range refs {
		*r = cols[i].ref()
	}
	return nil
}

// plainAccount проверяет счет, заданный в справочнике как счет по умолчанию: он должен существовать (known) и быть
// обычным - не виртуальным и не торговым (plain). Нулевой id - счет не задан, проверка пройдена.
func plainAccount(ctx context.Context, q queryer, id ledger.AccountID) (known, plain bool, err error) {
	if id == 0 {
		return true, true, nil
	}
	var virtual, trading bool
	switch err = q.QueryRowContext(ctx, `SELECT is_virtual, account_kind_id = 'trading' FROM ledger_accounts WHERE id = ?`,
		int64(id)).Scan(&virtual, &trading); {
	case errors.Is(err, sql.ErrNoRows):
		return false, false, nil
	case err != nil:
		return false, false, fmt.Errorf("read account %d: %w", id, err)
	}
	return true, !virtual && !trading, nil
}

// tradingAccount сообщает, есть ли счет id (0 - не задан: known = true) и торговый ли он (вид trading).
func tradingAccount(ctx context.Context, q queryer, id ledger.AccountID) (known, trading bool, err error) {
	if id == 0 {
		return true, false, nil
	}
	switch err = q.QueryRowContext(ctx, `SELECT account_kind_id = 'trading' FROM ledger_accounts WHERE id = ?`,
		int64(id)).Scan(&trading); {
	case errors.Is(err, sql.ErrNoRows):
		return false, false, nil
	case err != nil:
		return false, false, fmt.Errorf("read account %d: %w", id, err)
	}
	return true, trading, nil
}

// accountInInvent - условие "на счет с псевдонимом a ссылается складской журнал, закупка, продажа, склад, движение по
// счету или договор": один из счетов шапки (from_account_id, to_account_id, account_id), счет склада, счет выплаты и
// строк выплат договоров и счет справочника начислений и удержаний.
const accountInInvent = `(EXISTS (SELECT 1 FROM invent_journal ij WHERE ij.from_account_id = a.id OR ij.to_account_id = a.id)
	         OR EXISTS (SELECT 1 FROM purch_table pd WHERE pd.account_id = a.id)
	         OR EXISTS (SELECT 1 FROM sales_table sd WHERE sd.account_id = a.id)
	         OR EXISTS (SELECT 1 FROM location lc WHERE lc.account_id = a.id)
	         OR EXISTS (SELECT 1 FROM contract_batch cb WHERE cb.account_id = a.id)
	         OR EXISTS (SELECT 1 FROM contract_trans ct WHERE ct.account_id = a.id)
	         OR EXISTS (SELECT 1 FROM contract_salary_account csa WHERE csa.account_id = a.id)
	         OR EXISTS (SELECT 1 FROM account_movement_table amd WHERE amd.account_id = a.id)
	         OR EXISTS (SELECT 1 FROM account_movement_trans aml WHERE aml.account_id = a.id))`
