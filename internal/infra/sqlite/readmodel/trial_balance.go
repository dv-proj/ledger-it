package readmodel

import (
	"context"
	"database/sql"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

const maxDate = 99991231

// tbLeaf — агрегаты листа ОСВ (чтение строки + свёртка в группы).
type tbLeaf struct {
	app.TrialBalanceRow
	lft, rgt  int64
	commodity int64
}

func (l tbLeaf) zero() bool {
	return l.TrialBalanceRow == app.TrialBalanceRow{AccountID: l.AccountID, FullCode: l.FullCode, DisplayCode: l.DisplayCode,
		Depth: l.Depth, IsGroup: l.IsGroup}
}

// TrialBalance — ОСВ: входящий остаток (до From), обороты периода, исходящий остаток (на To, все операции).
// Обороты счетов доходов и расходов не включают closing, если не задан IncludeClosing.
func (r Reports) TrialBalance(ctx context.Context, f app.TrialBalanceFilter, sep shared.Separator) (app.TrialBalance, error) {
	to := int64(f.To)
	if to == 0 {
		to = maxDate
	}
	incl := 0
	if f.IncludeClosing {
		incl = 1
	}
	const ok = `(:incl = 1 OR t.kind <> 'closing' OR a.type NOT IN ('income','expense'))`
	rows, err := r.DB.QueryContext(ctx, `SELECT a.id, a.full_code, a.depth, a.is_group, a.lft, a.rgt, COALESCE(a.commodity_id,0),
		COALESCE(SUM(CASE WHEN p.date < :from THEN p.qty END),0), COALESCE(SUM(CASE WHEN p.date < :from THEN p.value END),0),
		COALESCE(SUM(CASE WHEN p.date >= :from AND p.qty > 0 AND `+ok+` THEN p.qty END),0),
		COALESCE(SUM(CASE WHEN p.date >= :from AND p.value > 0 AND `+ok+` THEN p.value END),0),
		COALESCE(-SUM(CASE WHEN p.date >= :from AND p.qty < 0 AND `+ok+` THEN p.qty END),0),
		COALESCE(-SUM(CASE WHEN p.date >= :from AND p.value < 0 AND `+ok+` THEN p.value END),0),
		COALESCE(SUM(p.qty),0), COALESCE(SUM(p.value),0)
		FROM accounts a LEFT JOIN postings p ON p.account_id = a.id AND p.date <= :to LEFT JOIN transactions t ON t.id = p.txn_id
		GROUP BY a.id ORDER BY a.lft`, sql.Named("from", int64(f.From)), sql.Named("to", to), sql.Named("incl", incl))
	if err != nil {
		return app.TrialBalance{}, err
	}
	defer rows.Close()
	var all []tbLeaf
	for rows.Next() {
		var l tbLeaf
		var id, oq, ov, dq, dv, cq, cv, xq, xv int64
		var full string
		var grp bool
		if err = rows.Scan(&id, &full, &l.Depth, &grp, &l.lft, &l.rgt, &l.commodity, &oq, &ov, &dq, &dv, &cq, &cv, &xq, &xv); err != nil {
			return app.TrialBalance{}, err
		}
		fc := shared.FullCode(full)
		l.TrialBalanceRow = app.TrialBalanceRow{AccountID: shared.AccountID(id), FullCode: fc,
			DisplayCode: fc.Display(sep), Depth: l.Depth, IsGroup: grp,
			OpeningQty: shared.Quantity(oq), OpeningValue: shared.Amount(ov), DebitQty: shared.Quantity(dq), DebitValue: shared.Amount(dv),
			CreditQty: shared.Quantity(cq), CreditValue: shared.Amount(cv), ClosingQty: shared.Quantity(xq), ClosingValue: shared.Amount(xv)}
		all = append(all, l)
	}
	if err = rows.Err(); err != nil {
		return app.TrialBalance{}, err
	}
	var res app.TrialBalance
	for i, g := range all {
		if !g.IsGroup {
			res.TotalOpening += g.OpeningValue
			res.TotalDebit += g.DebitValue
			res.TotalCredit += g.CreditValue
			res.TotalClosing += g.ClosingValue
			if !g.zero() {
				res.Rows = append(res.Rows, g.TrialBalanceRow)
			}
			continue
		}
		if !f.RollupGroups {
			continue
		}
		g.rollup(all[i+1:])
		if !g.zero() {
			res.Rows = append(res.Rows, g.TrialBalanceRow)
		}
	}
	return res, nil
}

// rollup суммирует листья поддерева группы (они следуют за группой по lft); количества — только при одной commodity.
func (g *tbLeaf) rollup(rest []tbLeaf) {
	var commodity int64
	mixed := false
	for _, l := range rest {
		if l.lft > g.rgt {
			break
		}
		if l.IsGroup {
			continue
		}
		g.OpeningValue += l.OpeningValue
		g.DebitValue += l.DebitValue
		g.CreditValue += l.CreditValue
		g.ClosingValue += l.ClosingValue
		if commodity != 0 && commodity != l.commodity {
			mixed = true
		}
		commodity = l.commodity
		g.OpeningQty += l.OpeningQty
		g.DebitQty += l.DebitQty
		g.CreditQty += l.CreditQty
		g.ClosingQty += l.ClosingQty
	}
	if mixed {
		g.OpeningQty, g.DebitQty, g.CreditQty, g.ClosingQty = 0, 0, 0, 0
	}
}

// ieNode — строка отчёта о доходах и расходах с границами поддерева.
type ieNode struct {
	app.IncomeExpenseRow
	lft, rgt int64
}

// groupSum суммирует листья поддерева группы (они следуют за группой по lft до rgt).
func groupSum(rest []ieNode, rgt int64) shared.Amount {
	var sum shared.Amount
	for _, l := range rest {
		if l.lft > rgt {
			break
		}
		if !l.IsGroup {
			sum += l.Value
		}
	}
	return sum
}

// IncomeExpense — обороты (сумма value) счетов доходов и расходов за период без closing; результат = −(доходы + расходы).
func (r Reports) IncomeExpense(ctx context.Context, f app.IncomeExpenseFilter, sep shared.Separator) (app.IncomeExpense, error) {
	to := int64(f.To)
	if to == 0 {
		to = maxDate
	}
	rows, err := r.DB.QueryContext(ctx, `SELECT a.id, a.full_code, a.depth, a.is_group, a.type, a.lft, a.rgt, COALESCE(SUM(p.value),0)
		FROM accounts a LEFT JOIN postings p ON p.account_id = a.id AND p.date >= ? AND p.date <= ?
		  AND p.txn_id NOT IN (SELECT id FROM transactions WHERE kind = 'closing')
		WHERE a.type IN ('income','expense') GROUP BY a.id ORDER BY a.lft`, int64(f.From), to)
	if err != nil {
		return app.IncomeExpense{}, err
	}
	defer rows.Close()
	var all []ieNode
	for rows.Next() {
		var n ieNode
		var id, v int64
		var full, typ string
		if err = rows.Scan(&id, &full, &n.Depth, &n.IsGroup, &typ, &n.lft, &n.rgt, &v); err != nil {
			return app.IncomeExpense{}, err
		}
		fc := shared.FullCode(full)
		n.AccountID, n.FullCode, n.DisplayCode = shared.AccountID(id), fc, fc.Display(sep)
		n.Type, n.Value = shared.AccountType(typ), shared.Amount(v)
		all = append(all, n)
	}
	if err = rows.Err(); err != nil {
		return app.IncomeExpense{}, err
	}
	var res app.IncomeExpense
	for i, n := range all {
		switch {
		case !n.IsGroup && n.Type == shared.TypeIncome:
			res.TotalIncome += n.Value
		case !n.IsGroup:
			res.TotalExpense += n.Value
		case !f.RollupGroups:
			continue
		default:
			n.Value = groupSum(all[i+1:], n.rgt)
		}
		if n.Value != 0 {
			res.Rows = append(res.Rows, n.IncomeExpenseRow)
		}
	}
	res.Result = -(res.TotalIncome + res.TotalExpense)
	return res, nil
}

// ByCounterparty — обороты по контрагентам: COALESCE(postings.counterparty_id, transactions.counterparty_id); closing исключены.
func (r Reports) ByCounterparty(ctx context.Context, f app.CounterpartyFilter) ([]app.CounterpartyRow, error) {
	to := int64(f.To)
	if to == 0 {
		to = maxDate
	}
	q := `SELECT cp.id, p.account_id, COALESCE(SUM(CASE WHEN p.value > 0 THEN p.value END),0),
		COALESCE(-SUM(CASE WHEN p.value < 0 THEN p.value END),0)
		FROM postings p JOIN transactions t ON t.id = p.txn_id JOIN accounts a ON a.id = p.account_id
		JOIN counterparties cp ON cp.id = COALESCE(p.counterparty_id, t.counterparty_id)
		WHERE t.kind <> 'closing' AND p.date >= :from AND p.date <= :to`
	args := []any{sql.Named("from", int64(f.From)), sql.Named("to", to)}
	if f.CounterpartyID != 0 {
		q += " AND cp.id = :cp"
		args = append(args, sql.Named("cp", int64(f.CounterpartyID)))
	}
	if f.KindID != 0 {
		q += " AND cp.kind_id = :kind"
		args = append(args, sql.Named("kind", int64(f.KindID)))
	}
	rows, err := r.DB.QueryContext(ctx, q+" GROUP BY cp.id, p.account_id ORDER BY cp.id, a.lft", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []app.CounterpartyRow
	for rows.Next() {
		var c, a, d, cr int64
		if err = rows.Scan(&c, &a, &d, &cr); err != nil {
			return nil, err
		}
		res = append(res, app.CounterpartyRow{CounterpartyID: shared.CounterpartyID(c), AccountID: shared.AccountID(a),
			DebitValue: shared.Amount(d), CreditValue: shared.Amount(cr)})
	}
	return res, rows.Err()
}

// NetWorthLeaves — остатки листьев активов и обязательств (текущие или на дату).
func (r Reports) NetWorthLeaves(ctx context.Context, asOf shared.Date) ([]app.NetWorthLeaf, error) {
	var q string
	var args []any
	if asOf == 0 {
		q = "SELECT a.type, a.commodity_id, a.balance_qty, a.balance_value FROM accounts a " +
			"WHERE a.is_group = 0 AND a.type IN ('asset','liability') ORDER BY a.lft"
	} else {
		q = lastSnapshot + "SELECT a.type, a.commodity_id, " + balanceExpr("qty", "a.id") + ", " + balanceExpr("value", "a.id") +
			" FROM accounts a WHERE a.is_group = 0 AND a.type IN ('asset','liability') ORDER BY a.lft"
		args = append(args, sql.Named("d", int64(asOf)))
	}
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []app.NetWorthLeaf
	for rows.Next() {
		var t string
		var c, qty, v int64
		if err = rows.Scan(&t, &c, &qty, &v); err != nil {
			return nil, err
		}
		res = append(res, app.NetWorthLeaf{Type: shared.AccountType(t), CommodityID: shared.CommodityID(c),
			Qty: shared.Quantity(qty), Value: shared.Amount(v)})
	}
	return res, rows.Err()
}
