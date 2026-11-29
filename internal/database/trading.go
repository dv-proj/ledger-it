package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Ключи переводов торговых счетов: код и название группы, название счета валюты.
const (
	tradingGroupCodeKey    = "accountcode.trading"
	tradingGroupNameKey    = "account.trading"
	tradingCurrencyNameKey = "account.trading_currency"
)

// isTradingAccount - условие "счет с псевдонимом a - торговый счет валюты": вид trading (ledger.KindTrading)
// и не виртуальный; его валюта - a.currency_id, на валюту не более одного такого счета (уникальный индекс).
const isTradingAccount = `(a.account_kind_id = 'trading' AND a.is_virtual = 0)`

// tradingAccountOf возвращает id торгового счета валюты c; 0 - счета нет.
func tradingAccountOf(ctx context.Context, q queryer, c ledger.CurrencyID) (ledger.AccountID, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT a.id FROM ledger_accounts a WHERE `+isTradingAccount+` AND a.currency_id = ?`,
		string(c)).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, nil
	case err != nil:
		return 0, fmt.Errorf("find trading account of %s: %w", c, err)
	}
	return ledger.AccountID(id), nil
}

// ensureTradingAccounts создает недостающие торговые счета валют: счет "<код валюты>" вида trading (не
// виртуальный, в этой валюте) под группой торговых счетов (ensureTradingGroup). Если полный код занят
// другим счетом, к коду добавляется "-2", "-3", ... Вид trading при необходимости добавляется в справочник видов.
func ensureTradingAccounts(ctx context.Context, tx *sql.Tx, currencies []ledger.CurrencyID) error {
	var missing []ledger.CurrencyID
	seen := make(map[ledger.CurrencyID]bool, len(currencies))
	for _, c := range currencies {
		if seen[c] {
			continue
		}
		seen[c] = true
		acc, err := tradingAccountOf(ctx, tx, c)
		if err != nil {
			return err
		}
		if acc == 0 {
			missing = append(missing, c)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	st, err := readSettings(ctx, tx)
	if err != nil {
		return err
	}
	if err = seedKinds(ctx, tx, st.Language); err != nil {
		return fmt.Errorf("%w: %w", ErrDictionaryFill, err)
	}
	group, groupCode, err := ensureTradingGroup(ctx, tx, st)
	if err != nil {
		return err
	}
	for _, c := range missing {
		var code ledger.AccountCode
		if code, err = freeChildCode(ctx, tx, groupCode, ledger.AccountCode(c)); err != nil {
			return err
		}
		if _, err = insertChildAccount(ctx, tx, group, newAccount{Code: code,
			Name:     i18n.T(st.Language, tradingCurrencyNameKey) + " " + string(c),
			Currency: c, Kind: ledger.KindTrading}); err != nil {
			return err
		}
	}
	return nil
}

// freeChildCode возвращает code, если полный код потомка parentFullCode с этим кодом свободен, иначе первый
// свободный из code-2, code-3, ...
func freeChildCode(ctx context.Context, q queryer, parentFullCode string, code ledger.AccountCode) (ledger.AccountCode, error) {
	for i := 1; ; i++ {
		candidate := code
		if i > 1 {
			candidate = ledger.AccountCode(fmt.Sprintf("%s-%d", code, i))
		}
		taken, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM ledger_accounts WHERE full_code = ?)`,
			parentFullCode+ledger.FullCodeSeparator+string(candidate))
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
}

// ensureTradingGroup находит или создает группу торговых счетов и возвращает ее id и полный код. Группа -
// виртуальный счет верхнего уровня вида trading (предпочтительно с кодом "accountcode.trading" на языке БД);
// если такой нет, используется счет с этим полным кодом, а если нет и его - создается новая группа после
// последнего корня в валюте БД по умолчанию.
func ensureTradingGroup(ctx context.Context, tx *sql.Tx, st Settings) (ledger.AccountID, string, error) {
	code := i18n.T(st.Language, tradingGroupCodeKey)
	var (
		group    int64
		fullCode string
	)
	err := tx.QueryRowContext(ctx, `SELECT id, full_code FROM ledger_accounts
		WHERE level = 0 AND account_kind_id = ? AND is_virtual = 1
		ORDER BY full_code = ? DESC, lft LIMIT 1`, string(ledger.KindTrading), code).Scan(&group, &fullCode)
	if err == nil {
		return ledger.AccountID(group), fullCode, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, "", fmt.Errorf("find trading accounts group: %w", err)
	}
	err = tx.QueryRowContext(ctx, `SELECT id FROM ledger_accounts WHERE full_code = ?`, code).Scan(&group)
	switch {
	case err == nil:
		return ledger.AccountID(group), code, nil
	case !errors.Is(err, sql.ErrNoRows):
		return 0, "", fmt.Errorf("find trading accounts group: %w", err)
	}
	id, err := insertChildAccount(ctx, tx, 0, newAccount{Code: ledger.AccountCode(code),
		Name: i18n.T(st.Language, tradingGroupNameKey), Currency: st.DefaultCurrency, Kind: ledger.KindTrading,
		Virtual: true})
	if err != nil {
		return 0, "", err
	}
	return id, code, nil
}

// deleteTradingAccount удаляет торговый счет валюты c (если он есть) с закрытием дыры во вложенных
// множествах. Вызывающий проверяет, что у счета нет субсчетов и проводок (иначе валюта используется).
func deleteTradingAccount(ctx context.Context, tx *sql.Tx, c ledger.CurrencyID) error {
	id, err := tradingAccountOf(ctx, tx, c)
	if err != nil || id == 0 {
		return err
	}
	n, err := readAccountNode(ctx, tx, id)
	if err != nil {
		return err
	}
	return deleteAccountNode(ctx, tx, n)
}

// moveTradingGroups переводит виртуальные группы торговых счетов верхнего уровня в валюту cur (новую валюту
// БД по умолчанию). Группа с проводками (их быть не должно) не меняется.
func moveTradingGroups(ctx context.Context, tx *sql.Tx, cur ledger.CurrencyID) error {
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_accounts SET currency_id = ?
		WHERE level = 0 AND account_kind_id = ? AND is_virtual = 1 AND currency_id <> ?
		  AND NOT EXISTS (SELECT 1 FROM ledger_trans t WHERE t.ledger_account_id = ledger_accounts.id)`,
		string(cur), string(ledger.KindTrading), string(cur)); err != nil {
		return fmt.Errorf("move trading accounts group to %s: %w", cur, err)
	}
	return nil
}
