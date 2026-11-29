package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// postingHandler - действие операции одного типа на данные БД при проведении и его отмена при снятии.
// lines - проводки операции, проверенные PlanPosting.
type postingHandler interface {
	// Нарушения, возникшие при применении (например, недопустимый остаток), возвращаются вместо ошибки;
	// транзакцию при них откатывает вызывающий.
	post(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) ([]ledger.Violation, error)
	unpost(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) ([]ledger.Violation, error)
}

// postingHandlers - обработчики проведения по типам операций; тип без обработчика провести нельзя.
var postingHandlers = map[ledger.OperationID]postingHandler{
	ledger.General:            balanceHandler{},
	ledger.CurrencyExchange:   balanceHandler{},
	ledger.InventIncome:       balanceHandler{},
	ledger.InventWriteoff:     balanceHandler{},
	ledger.InventTransfer:     balanceHandler{},
	ledger.InventCorrection:   balanceHandler{},
	ledger.Purch:              balanceHandler{},
	ledger.Sales:              balanceHandler{},
	ledger.ContractWorkPayout: balanceHandler{},

	ledger.ContractDepositTopup:    balanceHandler{},
	ledger.ContractDepositWithdraw: balanceHandler{},
	ledger.ContractDepositInterest: balanceHandler{},
	ledger.ContractOtherPayment:    balanceHandler{},
	ledger.ContractLoanDrawdown:    balanceHandler{},
	ledger.ContractLoanPayment:     balanceHandler{},
	ledger.AccountMovement:         balanceHandler{},
	ledger.PeriodClosing:           balanceHandler{},
	ledger.ContractVendorDelivery:  balanceHandler{},
	ledger.ContractVendorPayment:   balanceHandler{},
	ledger.ContractVendorRefund:    balanceHandler{},
}

// balanceHandler - общая операция: остаток счета каждой проводки (в том числе по торговому счету) меняется
// на ее сумму, а остаток номенклатуры в месте хранения - на количество и сумму проводок-ТМЦ (applyLineStocks).
type balanceHandler struct{}

func (balanceHandler) post(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) ([]ledger.Violation, error) {
	return applyLine(ctx, tx, lines, false)
}

func (balanceHandler) unpost(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine) ([]ledger.Violation, error) {
	return applyLine(ctx, tx, lines, true)
}

// applyLine применяет проводки к остаткам счетов и номенклатуры (при revert - отменяет).
func applyLine(ctx context.Context, tx *sql.Tx, lines []ledger.PostingLine, revert bool) ([]ledger.Violation, error) {
	if err := applyLineBalances(ctx, tx, lines, revert); err != nil {
		return nil, err
	}
	return applyLineStocks(ctx, tx, lines, revert)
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
	// Auto - операция автоматического типа (ledger_operation.is_auto).
	Auto bool
}

// readBatchHeader читает заголовок операции; неизвестный id - ErrBatchNotFound.
func readBatchHeader(ctx context.Context, q queryer, id ledger.BatchID) (batchHeader, error) {
	var h batchHeader
	var posted, auto int64
	err := q.QueryRowContext(ctx, `SELECT b.date_time, b.ledger_operation_id, b.posted, o.is_auto
		FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id WHERE b.id = ?`,
		int64(id)).Scan(&h.DateTime, &h.Operation, &posted, &auto)
	if errors.Is(err, sql.ErrNoRows) {
		return batchHeader{}, fmt.Errorf("%w: id %d", ErrBatchNotFound, id)
	}
	if err != nil {
		return batchHeader{}, fmt.Errorf("read batch: %w", err)
	}
	h.Posted, h.Auto = posted == 1, auto == 1
	return h, nil
}

// readPostingLines читает проводки операции по id со сведениями о счетах; Index - номер в этом порядке.
func readPostingLines(ctx context.Context, q rowsQueryer, id ledger.BatchID) ([]ledger.PostingLine, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.ledger_account_id, t.amount, a.full_code,
	        `+isTradingAccount+`, a.is_virtual, c.id, c.symbol, c.name, c.denom, t.counterparty_id,
	        `+effectiveCounterpartyRequired+`, t.item_id, i.item_type_id, t.location_id, t.qty, loc.account_id, la.full_code
	FROM ledger_trans t
	LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	LEFT JOIN currency c ON c.id = a.currency_id
	LEFT JOIN item i ON i.id = t.item_id
	LEFT JOIN location loc ON loc.id = t.location_id
	LEFT JOIN ledger_accounts la ON la.id = loc.account_id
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
			item, location, locAccount       sql.NullInt64
			fullCode, curID, symbol, curName sql.NullString
			locAccountCode                   sql.NullString
			itemType                         sql.NullString
			trading, virtual                 sql.NullBool
		)
		if err = rows.Scan(&account, &l.Amount, &fullCode, &trading, &virtual, &curID, &symbol, &curName,
			&denom, &counterparty, &l.CounterpartyRequired, &item, &itemType, &location, &l.Qty, &locAccount,
			&locAccountCode); err != nil {
			return nil, fmt.Errorf("scan batch line: %w", err)
		}
		l.Index = len(res)
		l.Account, l.FullCode = ledger.AccountID(account.Int64), fullCode.String
		l.Trading, l.Virtual = trading.Bool, virtual.Bool
		l.Counterparty = ledger.CounterpartyID(counterparty.Int64)
		l.Item, l.ItemType = ledger.ItemID(item.Int64), ledger.ItemTypeID(itemType.String)
		l.Location = ledger.LocationID(location.Int64)
		l.LocationAccount, l.LocationAccountCode = ledger.AccountID(locAccount.Int64), locAccountCode.String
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
// (ledger.PlanPosting; в том числе контрагента по действующему признаку счета и виртуальные счета),
// сохраняет следующий из операции курс (для двух валют: запись в exchange_rates на момент операции, только если у
// пары еще нет курса с датой не позже момента операции), применяет действие операции (остатки счетов и номенклатуры) и помечает
// операцию проведенной. Проводки система не добавляет и не меняет. При любом нарушении возвращает все
// найденные нарушения и ничего не меняет. Неизвестный id - ErrBatchNotFound.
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
	if vs, err = postBatchTx(ctx, tx, id); err != nil || len(vs) > 0 {
		return ledger.Batch{}, vs, err
	}
	return commitBatch(ctx, tx, id)
}

// postBatchTx проводит операцию в транзакции tx без фиксации: проверки, курс, действие операции, признак
// проведения. Тот же путь использует разноска всех документов (обмен валюты, складской журнал, закупка, продажа,
// движение по счету, операции договоров) и закрытие периода; операция в закрытом периоде - нарушение
// error.period_closed (batchLockViolations). При нарушениях возвращает их; изменения,
// сделанные до нарушения, откатывает вызывающий.
func postBatchTx(ctx context.Context, tx *sql.Tx, id ledger.BatchID) ([]ledger.Violation, error) {
	h, err := readBatchHeader(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if h.Posted {
		return []ledger.Violation{ledger.BatchAlreadyPosted()}, nil
	}
	vs, err := batchLockViolations(ctx, tx, h)
	if err != nil {
		return nil, err
	}
	handler, ok := postingHandlers[h.Operation]
	if !ok {
		vs = append(vs, ledger.UnknownBatchOperation(h.Operation))
	}
	lines, err := readPostingLines(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	plan, planVs, err := ledger.PlanPosting(h.Operation, h.DateTime, lines)
	if err != nil {
		return nil, fmt.Errorf("plan batch %d posting: %w", id, err)
	}
	vs = append(vs, planVs...)
	if len(vs) > 0 {
		return vs, nil
	}
	if plan.Rate != nil {
		if err = upsertRate(ctx, tx, *plan.Rate); err != nil {
			return nil, err
		}
	}
	if vs, err = handler.post(ctx, tx, lines); err != nil || len(vs) > 0 {
		return vs, err
	}
	return nil, setPosted(ctx, tx, id, true)
}

// batchLockViolations проверяет запрет изменений для операции с заголовком h: операция с моментом не позже границы
// последнего закрытия периода не проводится и не теряет проведения (error.period_closed). Операции закрытия периода
// не проверяются: ими управляют закрытие и его отмена.
func batchLockViolations(ctx context.Context, q queryer, h batchHeader) ([]ledger.Violation, error) {
	if h.Operation == ledger.PeriodClosing {
		return nil, nil
	}
	return periodLockViolations(ctx, q, h.DateTime)
}

// setPosted ставит или снимает признак проведения операции.
func setPosted(ctx context.Context, tx *sql.Tx, id ledger.BatchID, posted bool) error {
	flag := 0
	if posted {
		flag = 1
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_batch SET posted = ? WHERE id = ?`, flag, int64(id)); err != nil {
		return fmt.Errorf("mark batch posted = %d: %w", flag, err)
	}
	return nil
}

// commitBatch читает операцию и фиксирует транзакцию.
func commitBatch(ctx context.Context, tx *sql.Tx, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error) {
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
// счетов и номенклатуры) и снимает признак. Проводки и курс остаются (прежний перезаписанный курс не восстанавливается).
// Непроведенная операция и операция автоматического типа - нарушения, неизвестный id - ErrBatchNotFound.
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
	if h.Auto {
		return ledger.Batch{}, []ledger.Violation{ledger.BatchAutoReadonly(id, h.Operation)}, nil
	}
	if vs, err = unpostBatchTx(ctx, tx, id); err != nil || len(vs) > 0 {
		return ledger.Batch{}, vs, err
	}
	return commitBatch(ctx, tx, id)
}

// unpostBatchTx снимает проведение операции в транзакции tx без фиксации (обработчик типа и признак). Тот же
// путь использует отмена разноски всех документов и отмена закрытия периода; проверку автоматического типа делает
// вызывающий. Операция в закрытом периоде - нарушение error.period_closed (batchLockViolations).
func unpostBatchTx(ctx context.Context, tx *sql.Tx, id ledger.BatchID) ([]ledger.Violation, error) {
	h, err := readBatchHeader(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if !h.Posted {
		return []ledger.Violation{ledger.BatchNotPosted()}, nil
	}
	if vs, lerr := batchLockViolations(ctx, tx, h); lerr != nil || len(vs) > 0 {
		return vs, lerr
	}
	handler, ok := postingHandlers[h.Operation]
	if !ok {
		return []ledger.Violation{ledger.UnknownBatchOperation(h.Operation)}, nil
	}
	lines, err := readPostingLines(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if vs, herr := handler.unpost(ctx, tx, lines); herr != nil || len(vs) > 0 {
		return vs, herr
	}
	return nil, setPosted(ctx, tx, id, false)
}

// upsertRate сохраняет курс, следующий из операции, только если у пары еще нет ни одного курса с date_time не позже
// момента операции: курс операции может отличаться от рыночного, поэтому существующие курсы не перезаписываются и
// не перекрываются. Курс уже нормализован (ledger.PlanPosting), суммы положительны, валюты различны и упорядочены.
func upsertRate(ctx context.Context, tx *sql.Tx, in ledger.ExchangeRateInput) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO exchange_rates (date_time, from_currency_id, to_currency_id, from_amount, to_amount)
		SELECT ?, ?, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM exchange_rates
		                  WHERE from_currency_id = ? AND to_currency_id = ? AND date_time <= ?)`,
		in.DateTime, string(in.From), string(in.To), int64(in.FromAmount), int64(in.ToAmount),
		string(in.From), string(in.To), in.DateTime); err != nil {
		return fmt.Errorf("save batch exchange rate: %w", err)
	}
	return nil
}
