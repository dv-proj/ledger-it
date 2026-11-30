package database

import (
	"context"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// GetTrialBalance строит отчет «Оборотно-сальдовая ведомость». Нарушения (отчет пуст): начало периода позже конца;
// счет отчета задан, но его нет в БД.
func (s *Service) GetTrialBalance(ctx context.Context, f ledger.TrialBalanceFilter) (ledger.TrialBalanceReport,
	[]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.TrialBalanceReport{}, nil, ErrNoDatabase
	}
	vs := f.Violations()
	if f.Account != 0 {
		ok, err := exists(ctx, db, `SELECT EXISTS (SELECT 1 FROM ledger_accounts WHERE id = ?)`, int64(f.Account))
		if err != nil {
			return ledger.TrialBalanceReport{}, nil, fmt.Errorf("read trial balance account: %w", err)
		}
		if !ok {
			vs = append(vs, ledger.TrialBalanceAccountNotFound(f.Account))
		}
	}
	if len(vs) > 0 {
		return ledger.TrialBalanceReport{}, vs, nil
	}
	accounts, err := readTrialBalanceAccounts(ctx, db, f.Account)
	if err != nil {
		return ledger.TrialBalanceReport{}, nil, err
	}
	turnovers, err := readAccountTurnovers(ctx, db, f.Turnovers())
	if err != nil {
		return ledger.TrialBalanceReport{}, nil, err
	}
	res, err := ledger.BuildTrialBalance(f, accounts, turnovers)
	if err != nil {
		return ledger.TrialBalanceReport{}, nil, err
	}
	return res, nil, nil
}

// accountScope возвращает условие отбора счета alias по корню области root (сам счет и подчиненные; 0 - все счета,
// пустое условие) и его аргументы. Условие начинается с AND.
func accountScope(alias string, root ledger.AccountID) (string, []any) {
	if root == 0 {
		return "", nil
	}
	return `AND ` + alias + `.lft BETWEEN (SELECT lft FROM ledger_accounts WHERE id = +?)
	  AND (SELECT rgt FROM ledger_accounts WHERE id = +?)`, []any{int64(root), int64(root)}
}

// readTrialBalanceAccounts читает счета области отчета (корень root с подчиненными; 0 - все) в порядке lft.
func readTrialBalanceAccounts(ctx context.Context, q rowsQueryer, root ledger.AccountID) ([]ledger.TrialBalanceAccount, error) {
	scope, args := accountScope("a", root)
	var res []ledger.TrialBalanceAccount
	err := scanRows(ctx, q, `SELECT a.id, a.full_code, a.name, a.level, a.lft, a.rgt,
	        c.id, COALESCE(c.symbol, ''), c.name, c.denom
	FROM ledger_accounts a
	JOIN currency c ON c.id = a.currency_id
	WHERE 1 `+scope+`
	ORDER BY a.lft`, args, func(scan func(...any) error) error {
		var a ledger.TrialBalanceAccount
		if err := scan(&a.Ref.ID, &a.Ref.FullCode, &a.Ref.Name, &a.Level, &a.Lft, &a.Rgt, &a.Currency.ID, &a.Currency.Symbol,
			&a.Currency.Name, &a.Currency.Denom); err != nil {
			return err
		}
		res = append(res, a)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list trial balance accounts: %w", err)
	}
	return res, nil
}

// readAccountTurnovers сводит собственные проводки счетов области f.Account (проводки без счета не учитываются) в
// валюте счета: остаток до f.DateFrom и обороты по дебету и кредиту с f.DateFrom по f.DateTo включительно; проводки
// после f.DateTo пропускаются. С f.ByAnalytics - отдельно по каждому набору аналитик (с его кратким описанием).
func readAccountTurnovers(ctx context.Context, q rowsQueryer, f ledger.TurnoverFilter) ([]ledger.AccountTurnover, error) {
	scope, scopeArgs := accountScope("a", f.Account)
	group, cols := "t.ledger_account_id", "t.ledger_account_id AS account_id"
	if f.ByAnalytics {
		group, cols = group+", t.analytic_set_id", cols+", t.analytic_set_id AS set_id"
	}
	query := `SELECT ` + cols + `,
	        SUM(CASE WHEN b.date_time < ? THEN t.amount ELSE 0 END) AS opening,
	        SUM(CASE WHEN b.date_time >= ? AND t.amount > 0 THEN t.amount ELSE 0 END) AS debit,
	        SUM(CASE WHEN b.date_time >= ? AND t.amount < 0 THEN -t.amount ELSE 0 END) AS credit
	FROM ledger_trans t
	JOIN ledger_batch b ON b.id = t.ledger_batch_id
	JOIN ledger_accounts a ON a.id = t.ledger_account_id
	WHERE (? = 0 OR b.date_time <= ?) AND (? = 0 OR b.posted = (? = 1)) ` + scope + `
	GROUP BY ` + group
	if f.ByAnalytics {
		query = `SELECT g.account_id, ` + analyticSetRefCols("g.set_id") + `, g.opening, g.debit, g.credit
		FROM (` + query + `) g`
	}
	args := append([]any{f.DateFrom, f.DateFrom, f.DateFrom, f.DateTo, f.DateTo, int(f.Posted), int(f.Posted)}, scopeArgs...)
	var res []ledger.AccountTurnover
	err := scanRows(ctx, q, query, args, func(scan func(...any) error) error {
		var (
			t   ledger.AccountTurnover
			set nullAnalyticSetRef
		)
		dest := []any{&t.Account}
		if f.ByAnalytics {
			dest = append(dest, set.dest()...)
		}
		if err := scan(append(dest, &t.Opening, &t.Debit, &t.Credit)...); err != nil {
			return err
		}
		t.AnalyticSet = set.ref()
		res = append(res, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read account turnovers: %w", err)
	}
	return res, nil
}
