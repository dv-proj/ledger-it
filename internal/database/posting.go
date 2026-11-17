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

// postingHandler - действие операции одного типа на данные БД при проведении и его отмена при снятии.
// lines - все проводки операции (с добавленными при проведении), проверенные PlanPosting.
type postingHandler interface {
	post(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) error
	unpost(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) error
}

// postingHandlers - обработчики проведения по типам операций; тип без обработчика провести нельзя.
var postingHandlers = map[ledger.OperationID]postingHandler{
	ledger.MoneyMove:        balanceHandler{},
	ledger.CurrencyExchange: balanceHandler{},
}

// balanceHandler - движение денег и обмен валюты: остаток счета каждой проводки (в том числе служебной
// по торговому счету) меняется на ее сумму.
type balanceHandler struct{}

func (balanceHandler) post(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) error {
	return applyLineBalances(ctx, tx, lines, false)
}

func (balanceHandler) unpost(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) error {
	return applyLineBalances(ctx, tx, lines, true)
}

// applyLineBalances прибавляет суммы проводок к остаткам их счетов (при revert - вычитает), одной правкой
// на счет; переполнение остатка - ошибка.
func applyLineBalances(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine, revert bool) error {
	deltas, err := ledger.AccountDeltas(lines, revert)
	if err != nil {
		return err
	}
	for _, d := range deltas {
		var balance ledger.Amount
		if err = tx.QueryRowContext(ctx, `SELECT balance FROM ledger_accounts WHERE id = ?`, int64(d.Account)).
			Scan(&balance); err != nil {
			return fmt.Errorf("read balance of account %d: %w", d.Account, err)
		}
		if balance, err = ledger.AddAmounts(balance, d.Amount); err != nil {
			return fmt.Errorf("balance of account %d: %w", d.Account, err)
		}
		if _, err = tx.ExecContext(ctx, `UPDATE ledger_accounts SET balance = ? WHERE id = ?`,
			int64(balance), int64(d.Account)); err != nil {
			return fmt.Errorf("update balance of account %d: %w", d.Account, err)
		}
	}
	return nil
}

// batchHeader - заголовок операции, нужный для проведения.
type batchHeader struct {
	DateTime  int64
	Operation ledger.OperationID
	Posted    bool
}

// readBatchHeader читает заголовок операции; неизвестный id - ErrBatchNotFound.
func readBatchHeader(ctx context.Context, q queryer, id ledger.BatchID) (batchHeader, error) {
	var h batchHeader
	var posted int64
	err := q.QueryRowContext(ctx, `SELECT date_time, ledger_operation_id, posted FROM ledger_batch WHERE id = ?`,
		int64(id)).Scan(&h.DateTime, &h.Operation, &posted)
	if errors.Is(err, sql.ErrNoRows) {
		return batchHeader{}, fmt.Errorf("%w: id %d", ErrBatchNotFound, id)
	}
	if err != nil {
		return batchHeader{}, fmt.Errorf("read batch: %w", err)
	}
	h.Posted = posted == 1
	return h, nil
}

// readPostingLines читает проводки операции по id со сведениями о счетах; Index - номер в этом порядке.
func readPostingLines(ctx context.Context, q rowsQueryer, id ledger.BatchID) ([]ledger.PostingLine, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.ledger_account_id, t.amount, a.full_code,
	        a.trading_currency_id IS NOT NULL, c.id, c.symbol, c.name, c.denom, t.counterparty_id,
	        `+effectiveCounterpartyRequired+`
	FROM ledger_trans t
	LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	LEFT JOIN currency c ON c.id = a.currency_id
	WHERE t.ledger_batch_id = ?
	ORDER BY t.id`, int64(id))
	if err != nil {
		return nil, fmt.Errorf("read batch lines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.PostingLine
	for rows.Next() {
		var (
			l                                ledger.PostingLine
			account, denom, counterparty     sql.NullInt64
			fullCode, curID, symbol, curName sql.NullString
			trading                          sql.NullBool
		)
		if err = rows.Scan(&account, &l.Amount, &fullCode, &trading, &curID, &symbol, &curName,
			&denom, &counterparty, &l.CounterpartyRequired); err != nil {
			return nil, fmt.Errorf("scan batch line: %w", err)
		}
		l.Index = len(res)
		l.Account, l.FullCode = ledger.AccountID(account.Int64), fullCode.String
		l.Trading = trading.Bool
		l.Counterparty = ledger.CounterpartyID(counterparty.Int64)
		l.Currency = ledger.Currency{ID: ledger.CurrencyID(curID.String), Symbol: symbol.String, Name: curName.String,
			Denom: ledger.Denom(denom.Int64)}
		res = append(res, l)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read batch lines: %w", err)
	}
	return res, nil
}

// PostBatch проводит сохраненную операцию в одной транзакции: проверяет проводки по правилам ее типа
// (ledger.PlanPosting; для обычных строк - и контрагента по действующему признаку счета);
// при обмене валюты удаляет прежние проводки операции по торговым счетам (они
// служебные), находит или создает торговые счета обеих валют и добавляет по ним новые проводки, сохраняет
// следующий из операции курс (если на то же время для пары курса нет; другой курс на то же время -
// нарушение); применяет действие операции (остатки счетов) и помечает операцию проведенной. Движение
// денег курса и торговых проводок не создает. При любом нарушении возвращает все найденные нарушения и ничего не меняет.
// Неизвестный id - ErrBatchNotFound.
func (s *Service) PostBatch(ctx context.Context, id ledger.BatchID) (batch ledger.Batch, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.Batch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Batch{}, nil, fmt.Errorf("begin batch post: %w", err)
	}
	defer func() {
		if err != nil || len(vs) > 0 {
			_ = tx.Rollback()
		}
	}()
	h, err := readBatchHeader(ctx, tx, id)
	if err != nil {
		return ledger.Batch{}, nil, err
	}
	if h.Posted {
		return ledger.Batch{}, []ledger.Violation{ledger.BatchAlreadyPosted()}, nil
	}
	handler, ok := postingHandlers[h.Operation]
	if !ok {
		vs = append(vs, ledger.UnknownBatchOperation(h.Operation))
	}
	lines, err := readPostingLines(ctx, tx, id)
	if err != nil {
		return ledger.Batch{}, nil, err
	}
	plan, planVs, err := ledger.PlanPosting(h.Operation, h.DateTime, lines)
	if err != nil {
		return ledger.Batch{}, nil, fmt.Errorf("plan batch %d posting: %w", id, err)
	}
	vs = append(vs, planVs...)
	execVs, err := executePlan(ctx, tx, id, plan)
	if err != nil {
		return ledger.Batch{}, nil, err
	}
	if vs = append(vs, execVs...); len(vs) > 0 {
		return ledger.Batch{}, vs, nil
	}
	if plan.ReplaceTrading {
		if lines, err = readPostingLines(ctx, tx, id); err != nil {
			return ledger.Batch{}, nil, err
		}
	}
	if err = handler.post(ctx, tx, lines); err != nil {
		return ledger.Batch{}, nil, err
	}
	return finishPosting(ctx, tx, id, true)
}

// executePlan выполняет план проведения в транзакции: заменяет проводки по торговым счетам (создавая
// недостающие счета) и сохраняет курс. Возвращает нарушения (конфликт курса).
func executePlan(ctx context.Context, tx *sql.Tx, id ledger.BatchID, plan ledger.PostingPlan) ([]ledger.Violation, error) {
	if plan.ReplaceTrading {
		if err := deleteTradingLines(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if len(plan.TradingLines) > 0 {
		if err := addTradingLines(ctx, tx, id, plan.TradingLines); err != nil {
			return nil, err
		}
	}
	if plan.Rate != nil {
		return ensureRate(ctx, tx, *plan.Rate)
	}
	return nil, nil
}

// deleteTradingLines удаляет проводки операции по торговым счетам: при проведении обмена они создаются заново.
func deleteTradingLines(ctx context.Context, tx *sql.Tx, id ledger.BatchID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM ledger_trans WHERE ledger_batch_id = ? AND ledger_account_id IN
		(SELECT id FROM ledger_accounts WHERE trading_currency_id IS NOT NULL)`, int64(id)); err != nil {
		return fmt.Errorf("delete trading lines of batch %d: %w", id, err)
	}
	return nil
}

// addTradingLines добавляет в операцию проводки по торговым счетам, создавая недостающие счета.
func addTradingLines(ctx context.Context, tx *sql.Tx, id ledger.BatchID, lines []ledger.TradingLine) error {
	currencies := make([]ledger.CurrencyID, len(lines))
	for i, l := range lines {
		currencies[i] = l.Currency
	}
	accounts, err := ensureTradingAccounts(ctx, tx, currencies)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if _, err = tx.ExecContext(ctx,
			`INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount) VALUES (?, ?, ?)`,
			int64(id), int64(accounts[l.Currency]), int64(l.Amount)); err != nil {
			return fmt.Errorf("insert trading line: %w", err)
		}
	}
	return nil
}

// finishPosting ставит признак проведения, читает операцию и фиксирует транзакцию.
func finishPosting(ctx context.Context, tx *sql.Tx, id ledger.BatchID, posted bool) (ledger.Batch, []ledger.Violation, error) {
	flag := 0
	if posted {
		flag = 1
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_batch SET posted = ? WHERE id = ?`, flag, int64(id)); err != nil {
		return ledger.Batch{}, nil, fmt.Errorf("mark batch posted = %d: %w", flag, err)
	}
	batch, err := loadBatch(ctx, tx, id)
	if err != nil {
		return ledger.Batch{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Batch{}, nil, fmt.Errorf("commit batch posting: %w", err)
	}
	return batch, nil, nil
}

// UnpostBatch снимает проведение в одной транзакции: отменяет действие операции (остатки
// счетов) и снимает признак. Проводки (в том числе добавленные при проведении) и курс остаются.
// Непроведенная операция - нарушение, неизвестный id - ErrBatchNotFound.
func (s *Service) UnpostBatch(ctx context.Context, id ledger.BatchID) (batch ledger.Batch, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.Batch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Batch{}, nil, fmt.Errorf("begin batch unpost: %w", err)
	}
	defer func() {
		if err != nil || len(vs) > 0 {
			_ = tx.Rollback()
		}
	}()
	h, err := readBatchHeader(ctx, tx, id)
	if err != nil {
		return ledger.Batch{}, nil, err
	}
	if !h.Posted {
		return ledger.Batch{}, []ledger.Violation{ledger.BatchNotPosted()}, nil
	}
	handler, ok := postingHandlers[h.Operation]
	if !ok {
		return ledger.Batch{}, []ledger.Violation{ledger.UnknownBatchOperation(h.Operation)}, nil
	}
	lines, err := readPostingLines(ctx, tx, id)
	if err != nil {
		return ledger.Batch{}, nil, err
	}
	if err = handler.unpost(ctx, tx, lines); err != nil {
		return ledger.Batch{}, nil, err
	}
	return finishPosting(ctx, tx, id, false)
}

// ensureRate сохраняет курс, следующий из операции: если на то же время для пары курса нет, он
// добавляется (с обычными проверками курса), такой же курс не дублируется, другой - нарушение.
func ensureRate(ctx context.Context, tx *sql.Tx, in ledger.ExchangeRateInput) ([]ledger.Violation, error) {
	norm := in.Normalize()
	var existing ledger.ExchangeRateInput
	err := tx.QueryRowContext(ctx, `SELECT from_amount, to_amount FROM exchange_rates
		WHERE date_time = ? AND from_currency_id = ? AND to_currency_id = ?`,
		norm.DateTime, string(norm.From), string(norm.To)).Scan(&existing.FromAmount, &existing.ToAmount)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, vs, werr := writeExchangeRate(ctx, tx, 0, norm)
		return vs, werr
	case err != nil:
		return nil, fmt.Errorf("read exchange rate: %w", err)
	case existing.FromAmount == norm.FromAmount && existing.ToAmount == norm.ToAmount:
		return nil, nil
	}
	return []ledger.Violation{ledger.BatchRateConflict(existing, norm)}, nil
}

// ensureTradingAccounts находит торговые счета валют (по trading_currency_id) и создает недостающие:
// счет "<код валюты>" вида trading под группой торговых счетов, а группу - счетом верхнего уровня после
// последнего корня (существующая группа с тем же полным кодом используется). Вид trading при
// необходимости добавляется в справочник видов.
func ensureTradingAccounts(ctx context.Context, tx *sql.Tx,
	currencies []ledger.CurrencyID) (accounts map[ledger.CurrencyID]ledger.AccountID, err error) {
	accounts = make(map[ledger.CurrencyID]ledger.AccountID, len(currencies))
	var missing []ledger.CurrencyID
	for _, c := range currencies {
		var acc int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM ledger_accounts WHERE trading_currency_id = ?`, string(c)).Scan(&acc)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			missing = append(missing, c)
		case err != nil:
			return nil, fmt.Errorf("find trading account of %s: %w", c, err)
		default:
			accounts[c] = ledger.AccountID(acc)
		}
	}
	if len(missing) == 0 {
		return accounts, nil
	}
	st, err := readSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err = seedKinds(ctx, tx, st.Language); err != nil {
		return nil, err
	}
	group, groupCode, err := ensureTradingGroup(ctx, tx, st)
	if err != nil {
		return nil, err
	}
	for _, c := range missing {
		fullCode := groupCode + ledger.FullCodeSeparator + string(c)
		var taken bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_accounts WHERE full_code = ?)`, fullCode).
			Scan(&taken); err != nil {
			return nil, fmt.Errorf("check account %q: %w", fullCode, err)
		}
		if taken {
			return nil, fmt.Errorf("account %q exists but is not marked as the trading account of %s", fullCode, c)
		}
		if accounts[c], err = insertChildAccount(ctx, tx, group, newAccount{Code: ledger.AccountCode(c),
			Name:     i18n.T(st.Language, tradingCurrencyNameKey) + " " + string(c),
			Currency: c, Kind: ledger.KindTrading, TradingCurrency: c}); err != nil {
			return nil, err
		}
	}
	return accounts, nil
}

// ensureTradingGroup находит или создает группу торговых счетов - счет верхнего уровня вида trading после
// последнего корня с кодом "accountcode.trading" на языке БД; возвращает ее id и полный код.
func ensureTradingGroup(ctx context.Context, tx *sql.Tx, st Settings) (ledger.AccountID, string, error) {
	code := i18n.T(st.Language, tradingGroupCodeKey)
	var group int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM ledger_accounts WHERE full_code = ?`, code).Scan(&group)
	switch {
	case err == nil:
		return ledger.AccountID(group), code, nil
	case !errors.Is(err, sql.ErrNoRows):
		return 0, "", fmt.Errorf("find trading accounts group: %w", err)
	}
	id, err := insertChildAccount(ctx, tx, 0, newAccount{Code: ledger.AccountCode(code),
		Name: i18n.T(st.Language, tradingGroupNameKey), Currency: st.DefaultCurrency, Kind: ledger.KindTrading})
	if err != nil {
		return 0, "", err
	}
	return id, code, nil
}
