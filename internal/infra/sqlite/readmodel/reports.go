package readmodel

import (
	"context"
	"database/sql"
	"errors"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Reports — read-модель отчётов.
type Reports struct{ DB DB }

var _ app.ReportReader = Reports{}

// Balances — остатки листьев по lft: текущие (accounts.balance_*) или на дату AsOf (снимок + проводки после него).
func (r Reports) Balances(ctx context.Context, f app.BalanceFilter, sep shared.Separator) ([]app.BalanceRow, error) {
	var q string
	var args []any
	if f.AsOf == 0 {
		q = "SELECT id, full_code, depth, commodity_id, balance_qty, balance_value FROM accounts a WHERE a.is_group = 0"
	} else {
		q = lastSnapshot + "SELECT id, full_code, depth, commodity_id, q, v FROM (SELECT a.id, a.full_code, a.depth, a.commodity_id, " +
			balanceExpr("qty", "a.id") + " AS q, " +
			balanceExpr("value", "a.id") + " AS v, a.lft FROM accounts a WHERE a.is_group = 0"
		args = append(args, sql.Named("d", int64(f.AsOf)))
	}
	if len(f.AccountIDs) > 0 {
		q += " AND a.id IN (" + placeholders(len(f.AccountIDs)) + ")"
		for _, id := range f.AccountIDs {
			args = append(args, int64(id))
		}
	}
	if len(f.Roles) > 0 {
		q += " AND a.role IN (" + placeholders(len(f.Roles)) + ")"
		for _, r := range f.Roles {
			args = append(args, string(r))
		}
	}
	switch {
	case f.AsOf != 0 && f.IncludeZero:
		q += ") ORDER BY lft"
	case f.AsOf != 0:
		q += ") WHERE q <> 0 OR v <> 0 ORDER BY lft"
	case f.IncludeZero:
		q += " ORDER BY lft"
	default:
		q += " AND (balance_qty <> 0 OR balance_value <> 0) ORDER BY lft"
	}
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []app.BalanceRow
	for rows.Next() {
		var id, c, qty, val int64
		var depth int32
		var full string
		if err = rows.Scan(&id, &full, &depth, &c, &qty, &val); err != nil {
			return nil, err
		}
		fc := shared.FullCode(full)
		res = append(res, app.BalanceRow{AccountID: shared.AccountID(id), FullCode: fc, DisplayCode: fc.Display(sep), Depth: depth,
			CommodityID: shared.CommodityID(c), Qty: shared.Quantity(qty), Value: shared.Amount(val)})
	}
	return res, rows.Err()
}

// AccountLedger — карточка счёта: входящий остаток до From, проводки периода с нарастающим итогом, исходящий остаток.
func (r Reports) AccountLedger(ctx context.Context, f app.LedgerFilter) (app.AccountLedger, error) {
	res := app.AccountLedger{AccountID: f.AccountID}
	var group bool
	err := r.DB.QueryRowContext(ctx, "SELECT is_group FROM accounts WHERE id = ?", int64(f.AccountID)).Scan(&group)
	if errors.Is(err, sql.ErrNoRows) {
		return res, shared.NotFound("account", int64(f.AccountID))
	} else if err != nil {
		return res, err
	}
	if group {
		return res, shared.Validation("account_id", "account ledger is built for a non-group account").Reason("LEDGER_LEAF_ONLY")
	}
	var oq, ov int64
	if err = r.DB.QueryRowContext(ctx, "SELECT COALESCE(SUM(qty),0), COALESCE(SUM(value),0) FROM postings WHERE account_id = ? AND date < ?",
		int64(f.AccountID), int64(f.From)).Scan(&oq, &ov); err != nil {
		return res, err
	}
	to := int64(f.To)
	if to == 0 {
		to = 99991231
	}
	rows, err := r.DB.QueryContext(ctx, `SELECT p.txn_id, p.id, p.line_no, p.date, t.operation_type,
		COALESCE(p.counterparty_id, t.counterparty_id, 0), p.qty, p.value, COALESCE(p.memo,''), COALESCE(t.description,'')
		FROM postings p JOIN transactions t ON t.id = p.txn_id
		WHERE p.account_id = ? AND p.date >= ? AND p.date <= ? ORDER BY p.date, p.txn_id, p.line_no`,
		int64(f.AccountID), int64(f.From), to)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	run := ledger.Balance{Qty: shared.Quantity(oq), Value: shared.Amount(ov)}
	res.Opening = run
	for rows.Next() {
		var txn, pid, d, cp, q, v int64
		var line int32
		var op, memo, desc string
		if err = rows.Scan(&txn, &pid, &line, &d, &op, &cp, &q, &v, &memo, &desc); err != nil {
			return res, err
		}
		if run.Qty, err = run.Qty.Add(shared.Quantity(q)); err != nil {
			return res, err
		}
		if run.Value, err = run.Value.Add(shared.Amount(v)); err != nil {
			return res, err
		}
		//nolint:gosec // значение ограничено схемой БД
		res.Rows = append(res.Rows, app.LedgerRow{TxnID: shared.TransactionID(txn), PostingID: shared.PostingID(pid), LineNo: shared.LineNo(line),
			Date: shared.Date(d), OperationType: shared.OperationType(op), CounterpartyID: shared.CounterpartyID(cp),
			Qty: shared.Quantity(q), Value: shared.Amount(v), Running: run, Memo: shared.Memo(memo), Description: shared.Description(desc)})
	}
	res.Closing = run
	return res, rows.Err()
}
