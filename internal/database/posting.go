package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// postingHandlers - типы операций, которые можно провести; тип без записи провести нельзя. Действие проведения у всех
// типов одно: остаток номенклатуры в месте хранения меняется на количество и сумму проводок-ТМЦ, а остаток счета
// каждой проводки (в том числе по торговому счету) - на ее сумму; остатки меняют триггеры БД
// ledger_batch_posted_stock и ledger_batch_posted_balance при смене признака проведения (setPosted).
var postingHandlers = map[ledger.OperationID]struct{}{
	ledger.General:                 {},
	ledger.CurrencyExchange:        {},
	ledger.InventIncome:            {},
	ledger.InventWriteoff:          {},
	ledger.InventTransfer:          {},
	ledger.InventCorrection:        {},
	ledger.Purch:                   {},
	ledger.Sales:                   {},
	ledger.ContractWorkPayout:      {},
	ledger.ContractDepositTopup:    {},
	ledger.ContractDepositWithdraw: {},
	ledger.ContractDepositInterest: {},
	ledger.ContractOtherPayment:    {},
	ledger.ContractLoanDrawdown:    {},
	ledger.ContractLoanPayment:     {},
	ledger.AccountMovement:         {},
	ledger.PeriodClosing:           {},
	ledger.ContractVendorDelivery:  {},
	ledger.ContractVendorPayment:   {},
	ledger.ContractVendorRefund:    {},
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
		FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id WHERE b.id = +?`,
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
	        `+isTradingAccount+`, a.is_virtual, c.id, c.symbol, c.name, c.denom, t.analytic_set_id,
	        t.item_id, i.item_type_id, t.location_id, t.qty, loc.account_id, la.full_code, t.id, t.item_lot_id
	FROM ledger_trans t
	LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	LEFT JOIN currency c ON c.id = a.currency_id
	LEFT JOIN item i ON i.id = t.item_id
	LEFT JOIN location loc ON loc.id = t.location_id
	LEFT JOIN ledger_accounts la ON la.id = loc.account_id
	WHERE t.ledger_batch_id = +?
	ORDER BY t.id`, int64(id))
	if err != nil {
		return nil, fmt.Errorf("read batch lines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.PostingLine
	for rows.Next() {
		var (
			l                                ledger.PostingLine
			account, denom, analyticSet      sql.NullInt64
			item, location, locAccount       sql.NullInt64
			fullCode, curID, symbol, curName sql.NullString
			locAccountCode                   sql.NullString
			itemType                         sql.NullString
			trading, virtual                 sql.NullBool
			lot                              sql.NullInt64
		)
		if err = rows.Scan(&account, &l.Amount, &fullCode, &trading, &virtual, &curID, &symbol, &curName,
			&denom, &analyticSet, &item, &itemType, &location, &l.Qty, &locAccount,
			&locAccountCode, &l.ID, &lot); err != nil {
			return nil, fmt.Errorf("scan batch line: %w", err)
		}
		l.Index = len(res)
		l.Account, l.FullCode = ledger.AccountID(account.Int64), fullCode.String
		l.Trading, l.Virtual = trading.Bool, virtual.Bool
		l.AnalyticSet = ledger.AnalyticSetID(analyticSet.Int64)
		l.Item, l.ItemType = ledger.ItemID(item.Int64), ledger.ItemTypeID(itemType.String)
		l.Location, l.Lot = ledger.LocationID(location.Int64), ledger.LotID(lot.Int64)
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
// (ledger.PlanPosting; в том числе набора аналитик по действующему признаку счета и виртуальные счета),
// сохраняет следующий из операции курс (для двух валют: запись в exchange_rates на момент операции, только если у
// пары еще нет курса с датой не позже момента операции), применяет действие операции (остатки счетов и номенклатуры) и помечает
// операцию проведенной. Проводки система при проведении не добавляет и не меняет (ни у одного типа операций): партии
// FIFO строк только проверяются (checkFIFOLines). При любом нарушении возвращает все найденные нарушения и ничего не
// меняет. Неизвестный id - ErrBatchNotFound.
func (s *Service) PostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error) {
	return inTx(ctx, s, "batch post", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		return postBatchTx(ctx, tx, id)
	}, func(tx *sql.Tx) (ledger.Batch, error) { return loadBatch(ctx, tx, id) }))
}

// postBatchTx проводит операцию в транзакции tx без фиксации: проверки, партии FIFO (checkFIFOLines), курс,
// действие операции, признак проведения. Тот же путь использует разноска всех документов (обмен валюты, складской журнал, закупка, продажа,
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
	if _, ok := postingHandlers[h.Operation]; !ok {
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
	if vs, err = checkFIFOLines(ctx, tx, id, h, lines); err != nil || len(vs) > 0 {
		return vs, err
	}
	if plan.Rate != nil {
		if err = upsertRate(ctx, tx, *plan.Rate); err != nil {
			return nil, err
		}
	}
	return setPosted(ctx, tx, id, true)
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

// setPosted ставит или снимает признак проведения операции; триггеры при этом прибавляют итоги проводок-ТМЦ к
// остаткам номенклатуры (ledger_batch_posted_stock) и суммы проводок к остаткам их счетов
// (ledger_batch_posted_balance), при снятии - вычитают. Отказ остатка номенклатуры (недопустимый остаток,
// переполнение) возвращается нарушением (stockTriggerViolations), переполнение остатка счета - ошибкой
// ledger.ErrAmountOverflow.
func setPosted(ctx context.Context, tx *sql.Tx, id ledger.BatchID, posted bool) ([]ledger.Violation, error) {
	flag := 0
	if posted {
		flag = 1
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_batch SET posted = ? WHERE id = ?`, flag, int64(id)); err != nil {
		if vs, verr := stockTriggerViolations(ctx, tx, err, !posted); verr != nil || len(vs) > 0 {
			return vs, verr
		}
		return nil, fmt.Errorf("mark batch %d posted = %d: %w", id, flag, balanceOverflowError(err))
	}
	return nil, nil
}

// withBalanceBypass выполняет fn при действующем обходе защиты остатков счетов (ledger_balance_bypass, строка
// 'manual'). Вызывать только из кода, который пишет остаток сам (пересчет остатков).
func withBalanceBypass(ctx context.Context, tx *sql.Tx, fn func() error) error {
	return withBypassRow(ctx, tx, "ledger_balance_bypass", "account balance", fn)
}

// withBypassRow выполняет fn при строке 'manual' в таблице обхода table (ledger_balance_bypass, item_stocks_bypass):
// строка вставляется перед fn и удаляется после нее (в том числе при ошибке fn); фиксацию с оставшейся строкой
// отклоняет отложенный внешний ключ таблицы. what - название защиты для текста ошибки.
func withBypassRow(ctx context.Context, tx *sql.Tx, table, what string, fn func() error) error {
	//nolint:gosec // таблица - константа вызывающего
	if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (id) VALUES ('manual')`); err != nil {
		return fmt.Errorf("enable %s bypass: %w", what, err)
	}
	fnErr := fn()
	//nolint:gosec // таблица - константа вызывающего
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = 'manual'`); err != nil && fnErr == nil {
		return fmt.Errorf("disable %s bypass: %w", what, err)
	}
	return fnErr
}

// balanceOverflowError добавляет к ошибке ledger.ErrAmountOverflow, если это переполнение остатка счета в триггерах
// остатков (их текст 'account balance overflow', переполнение sum() - 'integer overflow') или отказ STRICT-столбца
// принять дробное значение; иначе возвращает err как есть.
func balanceOverflowError(err error) error {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return err
	}
	msg := se.Error()
	if strings.Contains(msg, "account balance overflow") || strings.Contains(msg, "integer overflow") ||
		strings.Contains(msg, "cannot store REAL value in INTEGER column") {
		return errors.Join(ledger.ErrAmountOverflow, err)
	}
	return err
}

// UnpostBatch снимает проведение в одной транзакции: снимает признак, триггеры отменяют действие операции (остатки
// счетов и номенклатуры). Проводки, их партии FIFO, партии операции и курс остаются (прежний
// перезаписанный курс не восстанавливается).
// Непроведенная операция и операция автоматического типа - нарушения, неизвестный id - ErrBatchNotFound.
func (s *Service) UnpostBatch(ctx context.Context, id ledger.BatchID) (ledger.Batch, []ledger.Violation, error) {
	return inTx(ctx, s, "batch unpost", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		h, err := readBatchHeader(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if h.Auto {
			return []ledger.Violation{ledger.BatchAutoReadonly(id, h.Operation)}, nil
		}
		return unpostBatchTx(ctx, tx, id)
	}, func(tx *sql.Tx) (ledger.Batch, error) { return loadBatch(ctx, tx, id) }))
}

// unpostBatchTx снимает проведение операции в транзакции tx без фиксации (проверки партий FIFO -
// fifoUnpostViolations, обработчик типа, признак с остатками - setPosted; проводки не меняются). Тот же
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
	if _, ok := postingHandlers[h.Operation]; !ok {
		return []ledger.Violation{ledger.UnknownBatchOperation(h.Operation)}, nil
	}
	lines, err := readPostingLines(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if vs, ferr := fifoUnpostViolations(ctx, tx, id, h.DateTime, lines); ferr != nil || len(vs) > 0 {
		return vs, ferr
	}
	return setPosted(ctx, tx, id, false)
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

// withAutoBypass выполняет fn при действующем обходе защиты автоматических операций: строка-признак
// ledger_auto_bypass вставляется перед fn и удаляется после нее (в том числе при ошибке fn). Строка живет
// только внутри транзакции tx: ее не пропустит фиксация (отложенный внешний ключ guard), откат убирает сама
// транзакция. Вызывать только из разноски и отмены разноски автоматических операций (документы, операции договоров, закрытие периода).
func withAutoBypass(ctx context.Context, tx *sql.Tx, fn func() error) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err != nil {
		return fmt.Errorf("enable automatic batch bypass: %w", err)
	}
	fnErr := fn()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ledger_auto_bypass`); err != nil && fnErr == nil {
		return fmt.Errorf("disable automatic batch bypass: %w", err)
	}
	return fnErr
}

// docBatchLink - связь документа с его операцией главной книги: строка id таблицы table, поле ledger_batch_id.
type docBatchLink struct {
	table string
	// what - название документа для текстов ошибок.
	what string
	id   int64
	// postedFlag - у строки документа свой признак posted, который ставится и снимается вместе со связью (операции
	// договоров).
	postedFlag bool
}

// postDocBatch создает операцию главной книги in со строками, уже готовыми к проведению (writeBatch с create:
// приходам FIFO без партии создаются новые партии, зеркальный «сразу в расход» берет партию своего прихода; части
// расхода по партиям документ строит сам), проводит ее штатным путем (postBatchTx: проверки типа, курс, остатки
// счетов и номенклатуры; строки не меняются) и связывает с документом doc; все - при действующем обходе защиты
// автоматических операций. Это общий шаг разноски документов (закупка, продажа, обмен, складской журнал, движение по счету, операции
// договоров). Возвращает нарушения проведения; изменения при нарушениях откатывает вызывающий.
func postDocBatch(ctx context.Context, tx *sql.Tx, doc docBatchLink, in ledger.BatchInput) (vs []ledger.Violation, err error) {
	err = withAutoBypass(ctx, tx, func() error {
		batch, wvs, werr := writeBatch(ctx, tx, in, in.StoredLines(), true)
		if werr != nil {
			return werr
		}
		if len(wvs) > 0 {
			return fmt.Errorf("document batch lines: %s", wvs[0].Message)
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		set := `ledger_batch_id = ?`
		if doc.postedFlag {
			set += `, posted = 1`
		}
		//nolint:gosec // таблица документа - константа его docBatchLink
		if _, werr = tx.ExecContext(ctx, `UPDATE `+doc.table+` SET `+set+` WHERE id = ?`, int64(batch), doc.id); werr != nil {
			return fmt.Errorf("link %s %d to batch %d: %w", doc.what, doc.id, batch, werr)
		}
		return nil
	})
	return vs, err
}

// unpostDocBatch отменяет разноску документа doc с операцией главной книги batch: снимает проведение штатным путем
// (unpostBatchTx: остатки счетов и номенклатуры возвращаются; курс в exchange_rates, как при UnpostBatch, остается),
// сбрасывает связь (до удаления: разнесенный документ удалять и менять нельзя), выполняет cleanup (если задан: то, что
// разноска записала в сам документ) и удаляет операцию вместе с проводками и ее партиями FIFO; все - при действующем
// обходе защиты автоматических операций. Если на партии операции ссылаются строки других операций (в том числе
// черновиков), удаление невозможно - нарушение error.stock_fifo_unpost_used. Возвращает нарушения отмены проведения;
// изменения при нарушениях откатывает вызывающий.
func unpostDocBatch(ctx context.Context, tx *sql.Tx, doc docBatchLink, batch ledger.BatchID,
	cleanup func() error) (vs []ledger.Violation, err error) {
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, batch); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if vs, uerr = ownLotsUsedViolations(ctx, tx, batch, false); uerr != nil || len(vs) > 0 {
			return uerr
		}
		set := `ledger_batch_id = NULL`
		if doc.postedFlag {
			set += `, posted = 0`
		}
		//nolint:gosec // таблица документа - константа его docBatchLink
		if _, uerr = tx.ExecContext(ctx, `UPDATE `+doc.table+` SET `+set+` WHERE id = ?`, doc.id); uerr != nil {
			return fmt.Errorf("unlink %s %d: %w", doc.what, doc.id, uerr)
		}
		if cleanup != nil {
			if uerr = cleanup(); uerr != nil {
				return uerr
			}
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(batch)); uerr != nil {
			return fmt.Errorf("delete batch %d of %s %d: %w", batch, doc.what, doc.id, uerr)
		}
		return nil
	})
	return vs, err
}
