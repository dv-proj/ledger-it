package readmodel

import (
	"context"
	"database/sql"
	"math"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Stock — остатки счетов запасов (с warehouse_id) по складу и товару; текущие или на дату as_of.
func (r Reports) Stock(ctx context.Context, f app.StockFilter) ([]app.StockRow, error) {
	var q string
	var args []any
	if f.AsOf == 0 {
		q = `SELECT a.id, a.warehouse_id, a.commodity_id, a.balance_qty, a.balance_value, c.scale FROM accounts a
			JOIN commodities c ON c.id = a.commodity_id WHERE a.is_group = 0 AND a.warehouse_id IS NOT NULL`
	} else {
		q = lastSnapshot + `SELECT a.id, a.warehouse_id, a.commodity_id, ` + balanceExpr("qty", "a.id") + `, ` + balanceExpr("value", "a.id") +
			`, c.scale FROM accounts a JOIN commodities c ON c.id = a.commodity_id WHERE a.is_group = 0 AND a.warehouse_id IS NOT NULL`
		args = append(args, sql.Named("d", int64(f.AsOf)))
	}
	if f.Warehouse != 0 {
		q += " AND a.warehouse_id = ?"
		args = append(args, int64(f.Warehouse))
	}
	if f.CommodityKind != "" {
		q += " AND c.kind = ?"
		args = append(args, string(f.CommodityKind))
	}
	rows, err := r.DB.QueryContext(ctx, "SELECT * FROM ("+q+") ORDER BY 2, 3", args...) //nolint:unqueryvet // обёртка над составным запросом
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []app.StockRow
	for rows.Next() {
		var acc, wh, cm, qty, val, scale int64
		if err = rows.Scan(&acc, &wh, &cm, &qty, &val, &scale); err != nil {
			return nil, err
		}
		if qty == 0 && val == 0 {
			continue
		}
		row := app.StockRow{Warehouse: shared.WarehouseID(wh), Commodity: shared.CommodityID(cm), AccountID: shared.AccountID(acc),
			Qty: shared.Quantity(qty), Value: shared.Amount(val)}
		if qty != 0 {
			if row.AvgCost, err = shared.MulDiv(row.Value, shared.Quantity(math.Pow10(int(scale))), row.Qty); err != nil {
				return nil, err
			}
		}
		res = append(res, row)
	}
	return res, rows.Err()
}

// Consumption — отрицательные проводки на счетах запасов в операциях consumption и purchase за период.
func (r Reports) Consumption(ctx context.Context, f app.ConsumptionFilter) ([]app.ConsumptionRow, error) {
	q := `SELECT a.commodity_id, a.warehouse_id, -SUM(p.qty), -SUM(p.value) FROM postings p
		JOIN accounts a ON a.id = p.account_id JOIN transactions t ON t.id = p.txn_id
		WHERE a.warehouse_id IS NOT NULL AND p.qty < 0 AND t.operation_type IN ('consumption', 'purchase')`
	var args []any
	if f.From != 0 {
		q += " AND p.date >= ?"
		args = append(args, int64(f.From))
	}
	if f.To != 0 {
		q += " AND p.date <= ?"
		args = append(args, int64(f.To))
	}
	if f.Warehouse != 0 {
		q += " AND a.warehouse_id = ?"
		args = append(args, int64(f.Warehouse))
	}
	if f.Commodity != 0 {
		q += " AND a.commodity_id = ?"
		args = append(args, int64(f.Commodity))
	}
	rows, err := r.DB.QueryContext(ctx, q+" GROUP BY a.commodity_id, a.warehouse_id ORDER BY a.warehouse_id, a.commodity_id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []app.ConsumptionRow
	for rows.Next() {
		var cm, wh, qty, val int64
		if err = rows.Scan(&cm, &wh, &qty, &val); err != nil {
			return nil, err
		}
		res = append(res, app.ConsumptionRow{Commodity: shared.CommodityID(cm), Warehouse: shared.WarehouseID(wh),
			Qty: shared.Quantity(qty), Value: shared.Amount(val)})
	}
	return res, rows.Err()
}
