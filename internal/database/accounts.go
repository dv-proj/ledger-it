package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ListAccounts возвращает все счета в порядке обхода дерева (по lft) с родителем, признаком субсчетов,
// признаками "есть проводки" и "торговый", полным кодом и итогом по счету с субсчетами в валюте счета.
// Курсы берутся один запросом: для каждой пары валют - последний курс с date_time не позже текущего
// момента UTC.
func (s *Service) ListAccounts(ctx context.Context) ([]ledger.Account, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, accountSelect+` ORDER BY a.lft`)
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

// accountSelect - запрос столбцов счета вместе с видом и валютой; порядок столбцов - как в scanAccountRow.
const accountSelect = `SELECT a.id, a.lft, a.rgt, a.level, a.code, a.full_code, a.name, a.balance,
	        EXISTS (SELECT 1 FROM ledger_trans t WHERE t.ledger_account_id = a.id), a.trading_currency_id IS NOT NULL,
	        k.id, k.name, c.id, c.symbol, c.name, c.denom
	FROM ledger_accounts a
	JOIN account_kind k ON k.id = a.account_kind_id
	JOIN currency c ON c.id = a.currency_id`

// scanAccountRow читает столбцы accountSelect; вид возвращается в kind.
func scanAccountRow(sc scanner, r *ledger.AccountRow, kind *string) error {
	var symbol sql.NullString
	if err := sc.Scan(&r.ID, &r.Lft, &r.Rgt, &r.Level, &r.Code, &r.FullCode, &r.Name, &r.Balance,
		&r.HasOperations, &r.IsTrading,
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

// newAccount - значения нового счета без положения в дереве.
type newAccount struct {
	Code     ledger.AccountCode
	Name     string
	Currency ledger.CurrencyID
	Kind     ledger.KindID
	// TradingCurrency - валюта, торговым счетом которой является счет; пусто - обычный счет.
	TradingCurrency ledger.CurrencyID
}

// insertChildAccount вставляет счет последним потомком счета parent во вложенные множества: правые
// границы от parent.rgt включительно (в том числе у самого родителя и его предков) и левые границы правее
// parent.rgt сдвигаются на 2, новый счет занимает [parent.rgt, parent.rgt + 1] на уровень глубже родителя.
// parent == 0 - счет верхнего уровня: он занимает два числа после последнего корня (сдвигов нет), уровень 0.
// Полный код - полный код родителя и code через '~' (у счета верхнего уровня - code), остаток нулевой.
// Возвращает id нового счета.
func insertChildAccount(ctx context.Context, tx *sql.Tx, parent ledger.AccountID, a newAccount) (ledger.AccountID, error) {
	var lft, level int64 // lft - левая граница нового счета (она же правая граница родителя до сдвига)
	var parentCode string
	if parent == 0 {
		if err := tx.QueryRowContext(ctx, `SELECT ifnull(max(rgt), 0) + 1 FROM ledger_accounts`).Scan(&lft); err != nil {
			return 0, fmt.Errorf("read last root account: %w", err)
		}
		level = -1
	} else if err := tx.QueryRowContext(ctx, `SELECT rgt, level, full_code FROM ledger_accounts WHERE id = ?`,
		int64(parent)).Scan(&lft, &level, &parentCode); err != nil {
		return 0, fmt.Errorf("read parent account %d: %w", parent, err)
	}
	if err := a.Code.Validate(); err != nil {
		return 0, fmt.Errorf("insert account under %q: %w", parentCode, err)
	}
	if parent != 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_accounts SET rgt = rgt + 2 WHERE rgt >= ?`, lft); err != nil {
			return 0, fmt.Errorf("shift account right bounds: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_accounts SET lft = lft + 2 WHERE lft > ?`, lft); err != nil {
			return 0, fmt.Errorf("shift account left bounds: %w", err)
		}
	}
	var trading any // NULL у обычного счета
	if a.TradingCurrency != "" {
		trading = string(a.TradingCurrency)
	}
	fullCode := string(a.Code)
	if parent != 0 {
		fullCode = parentCode + ledger.FullCodeSeparator + string(a.Code)
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO ledger_accounts (lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id,
		 trading_currency_id) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		lft, lft+1, level+1, string(a.Code), fullCode, a.Name, string(a.Currency), string(a.Kind), trading)
	if err != nil {
		return 0, fmt.Errorf("insert account %q: %w", fullCode, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get account id: %w", err)
	}
	return ledger.AccountID(id), nil
}

// ListKinds возвращает виды счетов по sort_order, затем по id; названия на языке БД.
func (s *Service) ListKinds(ctx context.Context) ([]ledger.Kind, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT id, name, invert_sign FROM account_kind ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("list kinds: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Kind
	for rows.Next() {
		var k ledger.Kind
		if err = rows.Scan(&k.ID, &k.Name, &k.InvertSign); err != nil {
			return nil, fmt.Errorf("scan kind: %w", err)
		}
		res = append(res, k)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list kinds: %w", err)
	}
	return res, nil
}
