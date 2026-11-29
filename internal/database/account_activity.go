package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountActivityFrom и accountActivityWhere - источник и условие отбора проводок отчета «Движение по счету»
// (ledger_trans t, ledger_batch b, счет проводки a с валютой c, счет отчета fa): счет отчета или, если подчиненные
// не исключены, любой его потомок (вложенные множества); только проведенные операции, если непроведенные не
// включены. Проводки без счета не проходят внутреннее соединение. Аргументы - accountActivityScopeArgs.
const (
	accountActivityFrom = `FROM ledger_trans t
	JOIN ledger_batch b ON b.id = t.ledger_batch_id
	JOIN ledger_accounts a ON a.id = t.ledger_account_id
	JOIN ledger_accounts fa ON fa.id = ?
	JOIN currency c ON c.id = a.currency_id`
	accountActivityWhere = `WHERE (a.id = fa.id OR (? = 0 AND a.lft > fa.lft AND a.rgt < fa.rgt))
	  AND (? = 0 OR b.posted = (? = 1))`
)

// accountActivityScopeArgs возвращает аргументы accountActivityFrom и accountActivityWhere.
func accountActivityScopeArgs(f ledger.AccountActivityFilter) []any {
	return []any{int64(f.Account), f.ExcludeSubaccounts, int(f.Posted), int(f.Posted)}
}

// GetAccountActivity строит отчет «Движение по счету». Счет не задан или его нет в БД - нарушение поля счета
// (отчет пуст).
func (s *Service) GetAccountActivity(ctx context.Context, f ledger.AccountActivityFilter) (ledger.AccountActivityReport,
	[]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.AccountActivityReport{}, nil, ErrNoDatabase
	}
	if vs := f.Violations(); len(vs) > 0 {
		return ledger.AccountActivityReport{}, vs, nil
	}
	var res ledger.AccountActivityReport
	err := db.QueryRowContext(ctx, `SELECT id, full_code, name FROM ledger_accounts WHERE id = ?`, int64(f.Account)).
		Scan(&res.Account.ID, &res.Account.FullCode, &res.Account.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.AccountActivityReport{}, []ledger.Violation{ledger.AccountActivityAccountNotFound(f.Account)}, nil
	}
	if err != nil {
		return ledger.AccountActivityReport{}, nil, fmt.Errorf("read account activity account: %w", err)
	}
	if res.Lines, err = readAccountActivityLines(ctx, db, f); err != nil {
		return ledger.AccountActivityReport{}, nil, err
	}
	opening, err := readAccountActivityOpening(ctx, db, f)
	if err != nil {
		return ledger.AccountActivityReport{}, nil, err
	}
	if res.Totals, err = ledger.AccountActivityTotals(opening, res.Lines); err != nil {
		return ledger.AccountActivityReport{}, nil, err
	}
	return res, nil, nil
}

// readAccountActivityLines читает проводки отчета за период по date_time, затем batch_id, затем trans_id.
func readAccountActivityLines(ctx context.Context, q rowsQueryer, f ledger.AccountActivityFilter) ([]ledger.AccountActivityLine, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.id, b.id, b.date_time, o.id, o.label, o.is_auto, b.posted, b.notes,
	        a.id, a.full_code, a.name, c.id, COALESCE(c.symbol, ''), c.name, c.denom, t.amount,
	        t.counterparty_id, cp.full_code, cp.name,
	        t.location_id, loc.code, loc.name, t.item_id, itm.sku, itm.name, ig.full_code, ity.id, ity.label,
	        un.id, un.code, un.name, un.denom, t.qty, t.note
	`+accountActivityFrom+`
	JOIN ledger_operation o ON o.id = b.ledger_operation_id
	LEFT JOIN counterparty cp ON cp.id = t.counterparty_id
	LEFT JOIN location loc ON loc.id = t.location_id
	LEFT JOIN item itm ON itm.id = t.item_id
	LEFT JOIN item_group ig ON ig.id = itm.item_group_id
	LEFT JOIN item_type ity ON ity.id = itm.item_type_id
	LEFT JOIN unit un ON un.id = itm.unit_id
	`+accountActivityWhere+`
	  AND (? = 0 OR b.date_time >= ?) AND (? = 0 OR b.date_time <= ?)
	ORDER BY b.date_time, b.id, t.id`,
		append(accountActivityScopeArgs(f), f.DateFrom, f.DateFrom, f.DateTo, f.DateTo)...)
	if err != nil {
		return nil, fmt.Errorf("list account activity: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.AccountActivityLine
	for rows.Next() {
		var (
			l                  ledger.AccountActivityLine
			posted             int64
			counterparty       sql.NullInt64
			cpFullCode, cpName sql.NullString
			ref                stockRefColumns
		)
		if err = rows.Scan(&l.TransID, &l.BatchID, &l.DateTime, &l.Operation.ID, &l.Operation.Label, &l.Operation.IsAuto,
			&posted, &l.BatchNotes, &l.Account.ID, &l.Account.FullCode, &l.Account.Name, &l.Currency.ID, &l.Currency.Symbol, &l.Currency.Name,
			&l.Currency.Denom,
			&l.Amount, &counterparty, &cpFullCode, &cpName, &ref.location, &ref.locCode, &ref.locName, &ref.item, &ref.sku,
			&ref.itemName, &ref.group, &ref.typeID, &ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom,
			&l.Qty, &l.Note); err != nil {
			return nil, fmt.Errorf("scan account activity line: %w", err)
		}
		l.Posted = posted == 1
		l.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(counterparty.Int64),
			FullCode: cpFullCode.String, Name: cpName.String}
		l.Location, l.Item = ref.locationRef(), ref.lineItem()
		res = append(res, l)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list account activity: %w", err)
	}
	return res, nil
}

// readAccountActivityOpening читает входящие остатки отчета по валютам: суммы проводок до date_from; при
// date_from = 0 остатков нет.
func readAccountActivityOpening(ctx context.Context, q rowsQueryer,
	f ledger.AccountActivityFilter) ([]ledger.AccountActivityBalance, error) {
	if f.DateFrom == 0 {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT c.id, COALESCE(c.symbol, ''), c.name, c.denom, SUM(t.amount)
	`+accountActivityFrom+`
	`+accountActivityWhere+` AND b.date_time < ?
	GROUP BY c.id`, append(accountActivityScopeArgs(f), f.DateFrom)...)
	if err != nil {
		return nil, fmt.Errorf("read account activity opening: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.AccountActivityBalance
	for rows.Next() {
		var b ledger.AccountActivityBalance
		if err = rows.Scan(&b.Currency.ID, &b.Currency.Symbol, &b.Currency.Name, &b.Currency.Denom, &b.Amount); err != nil {
			return nil, fmt.Errorf("scan account activity opening: %w", err)
		}
		res = append(res, b)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read account activity opening: %w", err)
	}
	return res, nil
}
