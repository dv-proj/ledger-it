package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// locationAccount читает счет склада id с валютой и код склада. Склад без счета - нулевой счет; неизвестный склад -
// ErrLocationNotFound.
func locationAccount(ctx context.Context, q queryer, id ledger.LocationID) (acc ledger.InventAccount, code string, err error) {
	var (
		accID, denom                       sql.NullInt64
		fullCode, name, cur, symbol, cname sql.NullString
	)
	err = q.QueryRowContext(ctx, `SELECT l.code, a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom
	  FROM location l
	  LEFT JOIN ledger_accounts a ON a.id = l.account_id
	  LEFT JOIN currency c ON c.id = a.currency_id
	 WHERE l.id = ?`, int64(id)).Scan(&code, &accID, &fullCode, &name, &cur, &symbol, &cname, &denom)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.InventAccount{}, "", fmt.Errorf("%w: id %d", ErrLocationNotFound, id)
	}
	if err != nil {
		return ledger.InventAccount{}, "", fmt.Errorf("read account of location %d: %w", id, err)
	}
	if accID.Valid {
		acc = ledger.InventAccount{
			AccountRef: ledger.AccountRef{ID: ledger.AccountID(accID.Int64), FullCode: fullCode.String, Name: name.String},
			Currency: ledger.Currency{ID: ledger.CurrencyID(cur.String), Symbol: symbol.String, Name: cname.String,
				Denom: ledger.Denom(denom.Int64)},
		}
	}
	return acc, code, nil
}

// currencyCandidateSelect - столбцы счета-кандидата подбора по валюте; порядок - как в scanCurrencyCandidate.
const currencyCandidateSelect = `SELECT a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom, a.is_virtual,
	        a.account_kind_id = 'trading'
	FROM ledger_accounts a JOIN currency c ON c.id = a.currency_id`

// scanCurrencyCandidate читает столбцы currencyCandidateSelect.
func scanCurrencyCandidate(sc scanner, c *ledger.CurrencyCandidate) error {
	var symbol sql.NullString
	if err := sc.Scan(&c.Account.ID, &c.Account.FullCode, &c.Account.Name, &c.Account.Currency.ID, &symbol,
		&c.Account.Currency.Name, &c.Account.Currency.Denom, &c.Virtual, &c.Trading); err != nil {
		return err
	}
	c.Account.Currency.Symbol = symbol.String
	return nil
}

// pickCurrencyAccount подбирает счет по валюте (ledger.PickCurrencyAccount) для действующего счета id: сам счет или
// его прямой субсчет в одной из валют prefer. id = 0 - счет не задан (base пуст, ok = false). base - сам счет (для
// текста нарушения). Неизвестный id - ошибка.
func pickCurrencyAccount(ctx context.Context, q readQueryer, id ledger.AccountID,
	prefer []ledger.CurrencyID) (acc ledger.InventAccount, base ledger.InventAccount, ok bool, err error) {
	if id == 0 {
		return ledger.InventAccount{}, ledger.InventAccount{}, false, nil
	}
	var b ledger.CurrencyCandidate
	if err = scanCurrencyCandidate(q.QueryRowContext(ctx, currencyCandidateSelect+` WHERE a.id = +?`, int64(id)), &b); err != nil {
		return ledger.InventAccount{}, ledger.InventAccount{}, false, fmt.Errorf("read account %d: %w", id, err)
	}
	rows, err := q.QueryContext(ctx, currencyCandidateSelect+`
	 JOIN ledger_accounts p ON p.id = +?
	 WHERE a.lft > p.lft AND a.rgt < p.rgt AND a.level = p.level + 1
	 ORDER BY a.lft`, int64(id))
	if err != nil {
		return ledger.InventAccount{}, ledger.InventAccount{}, false, fmt.Errorf("read subaccounts of %d: %w", id, err)
	}
	defer func() { _ = rows.Close() }()
	var children []ledger.CurrencyCandidate
	for rows.Next() {
		var c ledger.CurrencyCandidate
		if err = scanCurrencyCandidate(rows, &c); err != nil {
			return ledger.InventAccount{}, ledger.InventAccount{}, false, fmt.Errorf("scan subaccount of %d: %w", id, err)
		}
		children = append(children, c)
	}
	if err = rows.Err(); err != nil {
		return ledger.InventAccount{}, ledger.InventAccount{}, false, fmt.Errorf("read subaccounts of %d: %w", id, err)
	}
	acc, ok = ledger.PickCurrencyAccount(b, children, prefer)
	return acc, b.Account, ok, nil
}
