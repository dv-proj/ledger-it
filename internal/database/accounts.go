package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ListAccounts возвращает все счета в порядке обхода дерева (по lft) с родителем, признаком субсчетов
// и итогом по счету с субсчетами в валюте счета. Курсы берутся один запросом: для каждой пары валют -
// последний курс с date_time не позже текущего момента UTC.
func (s *Service) ListAccounts(ctx context.Context) ([]ledger.Account, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT a.id, a.lft, a.rgt, a.level, a.code, a.name, a.balance,
	        k.id, k.name, c.id, c.symbol, c.name, c.denom
	FROM ledger_accounts a
	JOIN ledger_kind k ON k.id = a.ledger_kind_id
	JOIN currency c ON c.id = a.currency_id
	ORDER BY a.lft`)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var list []ledger.AccountRow
	for rows.Next() {
		var r ledger.AccountRow
		var kind string
		if err = scanAccountRow(rows, &r, &kind); err != nil {
			return nil, fmt.Errorf("scan account: %w", err)
		}
		r.Kind = ledger.KindID(kind)
		list = append(list, r)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	rates, err := s.currentRates(ctx, FormatDateTime(now()))
	if err != nil {
		return nil, err
	}
	res, err := ledger.BuildAccountTree(list, rates)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	return res, nil
}

// scanAccountRow читает столбцы запроса ListAccounts; вид возвращается в kind.
func scanAccountRow(sc scanner, r *ledger.AccountRow, kind *string) error {
	var symbol sql.NullString
	if err := sc.Scan(&r.ID, &r.Lft, &r.Rgt, &r.Level, &r.Code, &r.Name, &r.Balance,
		kind, &r.KindName, &r.Currency.ID, &symbol, &r.Currency.Name, &r.Currency.Denom); err != nil {
		return err
	}
	r.Currency.Symbol = symbol.String
	return nil
}

// currentRates читает для каждой пары валют последний курс с date_time не позже at (YYYYMMDDhhmmss UTC).
func (s *Service) currentRates(ctx context.Context, at int64) (ledger.RateBook, error) {
	db := s.DB()
	if db == nil {
		return ledger.RateBook{}, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT r.date_time, r.from_currency_id, r.to_currency_id, r.from_amount, r.to_amount
	FROM exchange_rates r
	WHERE r.date_time = (SELECT max(m.date_time) FROM exchange_rates m
	                     WHERE m.from_currency_id = r.from_currency_id AND m.to_currency_id = r.to_currency_id
	                       AND m.date_time <= ?)`, at)
	if err != nil {
		return ledger.RateBook{}, fmt.Errorf("list current rates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var rates []ledger.ExchangeRate
	for rows.Next() {
		var r ledger.ExchangeRate
		if err = rows.Scan(&r.DateTime, &r.From.ID, &r.To.ID, &r.FromAmount, &r.ToAmount); err != nil {
			return ledger.RateBook{}, fmt.Errorf("scan current rate: %w", err)
		}
		rates = append(rates, r)
	}
	if err = rows.Err(); err != nil {
		return ledger.RateBook{}, fmt.Errorf("list current rates: %w", err)
	}
	return ledger.NewRateBook(rates), nil
}
