package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Общее для закупок и продаж: подбор счетов строк по валюте, счет склада, торговые счета разноски.

// docLocationColumns - столбцы склада документа и его счета с валютой (таблица документа d); порядок - как в
// docLocationDest.
const docLocationColumns = `l.id, l.code, l.name, la.id, la.full_code, la.name, lc.id, lc.symbol, lc.name, lc.denom`

// docLocationJoins - соединения для docLocationColumns.
const docLocationJoins = `
	LEFT JOIN location l ON l.id = d.location_id
	LEFT JOIN ledger_accounts la ON la.id = l.account_id
	LEFT JOIN currency lc ON lc.id = la.currency_id`

// docLocation - столбцы docLocationColumns.
type docLocation struct {
	loc nullLocationRef
	acc inventAccountColumns
}

func (c *docLocation) dest() []any { return append(c.loc.dest(), c.acc.dest()...) }

// pickKey - ключ кэша подбора счета: действующий счет и валюты подбора.
type pickKey struct {
	base   ledger.AccountID
	prefer string
}

// pickResult - результат подбора: счет (нулевой - не найден) и сам действующий счет.
type pickResult struct {
	acc, base ledger.InventAccount
}

// accountPicker подбирает счета строк по валюте (pickCurrencyAccount) с кэшем на время чтения документов.
type accountPicker struct {
	q     readQueryer
	cache map[pickKey]pickResult
}

func newAccountPicker(q readQueryer) *accountPicker {
	return &accountPicker{q: q, cache: map[pickKey]pickResult{}}
}

// pick подбирает для действующего счета base (0 - не задан) счет в одной из валют prefer.
func (p *accountPicker) pick(ctx context.Context, base ledger.AccountID, prefer []ledger.CurrencyID) (pickResult, error) {
	if base == 0 {
		return pickResult{}, nil
	}
	k := pickKey{base: base, prefer: ledger.JoinCurrencies(prefer)}
	if r, ok := p.cache[k]; ok {
		return r, nil
	}
	acc, b, _, err := pickCurrencyAccount(ctx, p.q, base, prefer)
	if err != nil {
		return pickResult{}, err
	}
	r := pickResult{acc: acc, base: b}
	p.cache[k] = r
	return r, nil
}

// docTradingAccounts находит торговые счета валют шапки h и склада w (нужны при торговых проводках); нет торгового
// счета валюты - нарушение на поле шапки headerField или склада locationField.
func docTradingAccounts(ctx context.Context, q queryer, h, w ledger.CurrencyID, headerField,
	locationField string) (acc ledger.DocPostAccounts, vs []ledger.Violation, err error) {
	if acc.HeaderTrading, err = tradingAccountOf(ctx, q, h); err != nil {
		return acc, nil, err
	}
	if acc.HeaderTrading == 0 {
		vs = append(vs, ledger.InventTradingAccountMissing(headerField, h))
	}
	if acc.LocationTrading, err = tradingAccountOf(ctx, q, w); err != nil {
		return acc, nil, err
	}
	if acc.LocationTrading == 0 {
		vs = append(vs, ledger.InventTradingAccountMissing(locationField, w))
	}
	return acc, vs, nil
}

// counterpartyRequiredOf читает действующий признак "вести по контрагентам" счетов ids (нулевые пропускаются).
func counterpartyRequiredOf(ctx context.Context, q queryer, ids []ledger.AccountID) (map[ledger.AccountID]bool, error) {
	res := map[ledger.AccountID]bool{}
	for _, id := range ids {
		if _, known := res[id]; known || id == 0 {
			continue
		}
		var required bool
		if err := q.QueryRowContext(ctx, `SELECT `+effectiveCounterpartyRequired+` FROM ledger_accounts a WHERE a.id = ?`,
			int64(id)).Scan(&required); err != nil {
			return nil, fmt.Errorf("read counterparty requirement of account %d: %w", id, err)
		}
		res[id] = required
	}
	return res, nil
}

// withDocField возвращает нарушения, у которых в Params[param] записано поле документа fieldOf(v) (если оно известно).
func withDocField(vs []ledger.Violation, param string, fieldOf func(ledger.Violation) string) []ledger.Violation {
	for i, v := range vs {
		field := fieldOf(v)
		if field == "" {
			continue
		}
		params := make(map[string]string, len(v.Params)+1)
		for k, val := range v.Params {
			params[k] = val
		}
		params[param] = field
		vs[i].Params = params
	}
	return vs
}

// docLocationAccount читает счет склада документа (0 - склад не выбран, неизвестный склад - пустой счет).
func docLocationAccount(ctx context.Context, q queryer, id ledger.LocationID) (ledger.InventAccount, error) {
	if id == 0 {
		return ledger.InventAccount{}, nil
	}
	acc, _, err := locationAccount(ctx, q, id)
	if err != nil && !errors.Is(err, ErrLocationNotFound) {
		return ledger.InventAccount{}, err
	}
	return acc, nil
}
