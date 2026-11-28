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
	rates, err := currentRates(ctx, db, FormatDateTime(now()))
	if err != nil {
		return nil, err
	}
	res, err := ledger.BuildAccountTree(list, rates)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	return res, nil
}

// effectiveCounterpartyRequired - выражение действующего признака "вести по контрагентам" счета с псевдонимом a:
// собственное значение либо значение ближайшего предка (по вложенным множествам) с заданным значением; иначе 0.
const effectiveCounterpartyRequired = `COALESCE((SELECT p.counterparty_required FROM ledger_accounts p
	WHERE p.lft <= a.lft AND p.rgt >= a.rgt AND p.counterparty_required IS NOT NULL
	ORDER BY p.lft DESC LIMIT 1), 0)`

// effectiveMoneyAccount - выражение действующего признака "денежный счет" счета с псевдонимом a: собственное
// значение либо значение ближайшего предка (по вложенным множествам) с заданным значением; иначе 0.
const effectiveMoneyAccount = `COALESCE((SELECT p.money_account FROM ledger_accounts p
	WHERE p.lft <= a.lft AND p.rgt >= a.rgt AND p.money_account IS NOT NULL
	ORDER BY p.lft DESC LIMIT 1), 0)`

// effectiveDefaultCounterpartyID - выражение id действующего контрагента по умолчанию счета с псевдонимом a:
// собственное значение либо значение ближайшего предка (по вложенным множествам) с заданным значением; иначе NULL.
const effectiveDefaultCounterpartyID = `(SELECT p.default_counterparty_id FROM ledger_accounts p
	WHERE p.lft <= a.lft AND p.rgt >= a.rgt AND p.default_counterparty_id IS NOT NULL
	ORDER BY p.lft DESC LIMIT 1)`

// accountSelect - запрос столбцов счета вместе с видом и валютой; порядок столбцов - как в scanAccountRow.
const accountSelect = `SELECT a.id, a.lft, a.rgt, a.level, a.code, a.full_code, a.name, a.balance,
	        (EXISTS (SELECT 1 FROM ledger_trans t WHERE t.ledger_account_id = a.id)
	         OR EXISTS (SELECT 1 FROM exchange_table x WHERE x.from_account_id = a.id OR x.to_account_id = a.id)
	         OR ` + accountInInvent + `), ` + isTradingAccount + `,
	        a.is_virtual, a.counterparty_required,
	        ` + effectiveCounterpartyRequired + `,
	        a.money_account, ` + effectiveMoneyAccount + `,
	        k.id, k.name, c.id, c.symbol, c.name, c.denom,
	        dc.id, dc.full_code, dc.name,
	        ec.id, ec.full_code, ec.name
	FROM ledger_accounts a
	LEFT JOIN counterparty dc ON dc.id = a.default_counterparty_id
	LEFT JOIN counterparty ec ON ec.id = ` + effectiveDefaultCounterpartyID + `
	JOIN account_kind k ON k.id = a.account_kind_id
	JOIN currency c ON c.id = a.currency_id`

// scanAccountRow читает столбцы accountSelect; вид возвращается в kind.
func scanAccountRow(sc scanner, r *ledger.AccountRow, kind *string) error {
	var symbol, dcCode, dcName, ecCode, ecName sql.NullString
	var required, money, dcID, ecID sql.NullInt64
	if err := sc.Scan(&r.ID, &r.Lft, &r.Rgt, &r.Level, &r.Code, &r.FullCode, &r.Name, &r.Balance,
		&r.HasOperations, &r.IsTrading, &r.IsVirtual, &required, &r.CounterpartyRequiredEffective,
		&money, &r.MoneyAccountEffective,
		kind, &r.KindName, &r.Currency.ID, &symbol, &r.Currency.Name, &r.Currency.Denom,
		&dcID, &dcCode, &dcName, &ecID, &ecCode, &ecName); err != nil {
		return err
	}
	r.Currency.Symbol = symbol.String
	r.CounterpartyRequired = ledger.InheritedFlagFromDB(required.Int64, !required.Valid)
	r.MoneyAccount = ledger.InheritedFlagFromDB(money.Int64, !money.Valid)
	r.DefaultCounterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(dcID.Int64), FullCode: dcCode.String, Name: dcName.String}
	r.DefaultCounterpartyEffective = ledger.CounterpartyRef{ID: ledger.CounterpartyID(ecID.Int64), FullCode: ecCode.String,
		Name: ecName.String}
	return nil
}

// readQueryer - чтение одной и нескольких строк: *sql.DB или *sql.Tx.
type readQueryer interface {
	queryer
	rowsQueryer
}

// currentRates читает для каждой пары валют последний курс с date_time не позже at (YYYYMMDDhhmmss UTC); валюта
// кросс-курса - валюта БД по умолчанию.
func currentRates(ctx context.Context, q readQueryer, at int64) (ledger.RateBook, error) {
	var base string
	if err := q.QueryRowContext(ctx, `SELECT default_currency_id FROM settings`).Scan(&base); err != nil {
		return ledger.RateBook{}, fmt.Errorf("read default currency: %w", err)
	}
	rows, err := q.QueryContext(ctx, `SELECT r.date_time, r.from_currency_id, r.to_currency_id, r.from_amount, r.to_amount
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
	return ledger.NewRateBook(rates, ledger.CurrencyID(base)), nil
}

// newAccount - значения нового счета без положения в дереве.
type newAccount struct {
	Code     ledger.AccountCode
	Name     string
	Currency ledger.CurrencyID
	Kind     ledger.KindID
	// Virtual - виртуальный счет (группа торговых счетов): в проводках не используется.
	Virtual bool
	// CounterpartyRequired - признак "вести по контрагентам".
	CounterpartyRequired ledger.InheritedFlag
	// MoneyAccount - признак "денежный счет".
	MoneyAccount ledger.InheritedFlag
	// DefaultCounterparty - контрагент по умолчанию; 0 - не задан (NULL).
	DefaultCounterparty ledger.CounterpartyID
}

// insertChildAccount вставляет счет последним потомком счета parent во вложенные множества: правые
// границы от parent.rgt включительно (в том числе у самого родителя и его предков) и левые границы правее
// parent.rgt сдвигаются на 2, новый счет занимает [parent.rgt, parent.rgt + 1] на уровень глубже родителя.
// parent == 0 - счет верхнего уровня: он занимает два числа после последнего корня (сдвигов нет), уровень 0.
// Полный код - полный код родителя и code через '~' (у счета верхнего уровня - code), остаток нулевой.
// Возвращает id нового счета.
func insertChildAccount(ctx context.Context, tx *sql.Tx, parent ledger.AccountID, a newAccount) (ledger.AccountID, error) {
	sl, err := readSlot(ctx, tx, tableAccounts, int64(parent))
	if err != nil {
		return 0, fmt.Errorf("read slot of account under %d: %w", parent, err)
	}
	if err = a.Code.Validate(); err != nil {
		return 0, fmt.Errorf("insert account under %q: %w", sl.ParentFullCode, err)
	}
	if err = shiftForInsert(ctx, tx, tableAccounts, int64(parent), sl); err != nil {
		return 0, err
	}
	fullCode := string(a.Code)
	if parent != 0 {
		fullCode = sl.ParentFullCode + ledger.FullCodeSeparator + string(a.Code)
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO ledger_accounts (lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id,
		 is_virtual, counterparty_required, money_account, default_counterparty_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?)`,
		sl.Lft, sl.Lft+1, sl.ParentLevel+1, string(a.Code), fullCode, a.Name, string(a.Currency), string(a.Kind), a.Virtual,
		a.CounterpartyRequired.DBValue(), a.MoneyAccount.DBValue(), nullableID(int64(a.DefaultCounterparty)))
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

// nullableID переводит id в аргумент запроса: 0 - NULL.
func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
