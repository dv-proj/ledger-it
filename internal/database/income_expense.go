package database

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// GetIncomeExpense строит отчет «Доходы и расходы» в валюте БД по умолчанию; пересчет - по курсам на конец местного
// дня f.DateTo (currentRates, правила ResolveRate). Нарушения параметров и нет курса (отрезков нет) - см.
// ledger.IncomeExpenseFilter.Violations и ledger.BuildIncomeExpense.
func (s *Service) GetIncomeExpense(ctx context.Context, f ledger.IncomeExpenseFilter) (ledger.IncomeExpenseReport,
	[]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.IncomeExpenseReport{}, nil, ErrNoDatabase
	}
	var base string
	if err := db.QueryRowContext(ctx, `SELECT default_currency_id FROM settings`).Scan(&base); err != nil {
		return ledger.IncomeExpenseReport{}, nil, fmt.Errorf("read default currency: %w", err)
	}
	report, err := readCurrency(ctx, db, ledger.CurrencyID(base))
	if err != nil {
		return ledger.IncomeExpenseReport{}, nil, err
	}
	if vs := f.Violations(); len(vs) > 0 {
		return ledger.IncomeExpenseReport{Currency: report}, vs, nil
	}
	periods := f.Periods()
	accounts, err := readIncomeExpenseAccounts(ctx, db)
	if err != nil {
		return ledger.IncomeExpenseReport{}, nil, err
	}
	sums, err := readIncomeExpenseSums(ctx, db, periods)
	if err != nil {
		return ledger.IncomeExpenseReport{}, nil, err
	}
	rates, err := currentRates(ctx, db, ledger.LocalDayEnd(f.DateTo, userLocation))
	if err != nil {
		return ledger.IncomeExpenseReport{}, nil, err
	}
	return ledger.BuildIncomeExpense(periods, accounts, sums, report, rates, f.DateTo)
}

// readIncomeExpenseAccounts читает счета видов income и expenses (включая виртуальные) в порядке lft.
func readIncomeExpenseAccounts(ctx context.Context, q rowsQueryer) ([]ledger.IncomeExpenseAccount, error) {
	var res []ledger.IncomeExpenseAccount
	err := scanRows(ctx, q, `SELECT a.id, a.full_code, a.name, a.level, a.lft, a.rgt, a.account_kind_id,
	        ifnull((SELECT p.id FROM ledger_accounts p WHERE p.lft < a.lft AND p.rgt > a.rgt
	                ORDER BY p.lft DESC LIMIT 1), 0),
	        c.id, COALESCE(c.symbol, ''), c.name, c.denom
	FROM ledger_accounts a
	JOIN currency c ON c.id = a.currency_id
	WHERE a.account_kind_id IN (+?, +?)
	ORDER BY a.lft`, []any{string(ledger.KindIncome), string(ledger.KindExpenses)}, func(scan func(...any) error) error {
		var a ledger.IncomeExpenseAccount
		if err := scan(&a.Ref.ID, &a.Ref.FullCode, &a.Ref.Name, &a.Level, &a.Lft, &a.Rgt, &a.Kind, &a.ParentID,
			&a.Currency.ID, &a.Currency.Symbol, &a.Currency.Name, &a.Currency.Denom); err != nil {
			return err
		}
		res = append(res, a)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list income and expense accounts: %w", err)
	}
	return res, nil
}

// readIncomeExpenseSums одним запросом сводит собственные проводки счетов видов income и expenses по отрезкам
// periods (местные даты переводятся в границы UTC) и счетам (валюта проводки равна валюте счета): только проведенные
// операции, кроме закрытия периода; проводки без счета не учитываются. Отрезок проводки - индекс в periods (границы
// передаются массивом JSON пар [начало, конец] включительно).
func readIncomeExpenseSums(ctx context.Context, q rowsQueryer, periods []ledger.DateRange) ([]ledger.IncomeExpenseSum, error) {
	if len(periods) == 0 {
		return nil, nil
	}
	bounds := make([][2]int64, len(periods))
	for i, p := range periods {
		bounds[i][0], bounds[i][1] = p.LocalBounds(userLocation)
	}
	js, err := json.Marshal(bounds)
	if err != nil {
		return nil, fmt.Errorf("encode income and expense periods: %w", err)
	}
	var res []ledger.IncomeExpenseSum
	err = scanRows(ctx, q, `SELECT CAST(p.key AS INTEGER), t.ledger_account_id, SUM(t.amount)
	FROM ledger_batch b
	JOIN json_each(?) p ON b.date_time BETWEEN json_extract(p.value, '$[0]') AND json_extract(p.value, '$[1]')
	JOIN ledger_trans t ON t.ledger_batch_id = b.id
	JOIN ledger_accounts a ON a.id = t.ledger_account_id
	WHERE b.date_time BETWEEN +? AND +? AND b.posted = 1 AND b.ledger_operation_id <> +?
	  AND a.account_kind_id IN (+?, +?)
	GROUP BY p.key, t.ledger_account_id`,
		[]any{string(js), bounds[0][0], bounds[len(bounds)-1][1], string(ledger.PeriodClosing), string(ledger.KindIncome),
			string(ledger.KindExpenses)},
		func(scan func(...any) error) error {
			var s ledger.IncomeExpenseSum
			if serr := scan(&s.Period, &s.Account, &s.Amount); serr != nil {
				return serr
			}
			res = append(res, s)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("read income and expense sums: %w", err)
	}
	return res, nil
}
