package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// lastClose - последнее закрытие периода: местная дата и граница запрета изменений (date_time его операции).
type lastClose struct {
	ID       ledger.PeriodCloseID
	Date     int64
	Boundary int64
	BatchID  ledger.BatchID
}

// readLastClose читает последнее (по close_date) закрытие; ok = false - закрытий нет.
func readLastClose(ctx context.Context, q queryer) (c lastClose, ok bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT p.id, p.close_date, b.date_time, b.id FROM period_close p
		JOIN ledger_batch b ON b.id = p.ledger_batch_id ORDER BY p.close_date DESC LIMIT 1`).
		Scan(&c.ID, &c.Date, &c.Boundary, &c.BatchID)
	if errors.Is(err, sql.ErrNoRows) {
		return lastClose{}, false, nil
	}
	if err != nil {
		return lastClose{}, false, fmt.Errorf("read last period close: %w", err)
	}
	return c, true, nil
}

// readDateFormat читает формат даты БД (для параметров нарушений с датой).
func readDateFormat(ctx context.Context, q queryer) (string, error) {
	var f string
	if err := q.QueryRowContext(ctx, `SELECT date_format FROM settings WHERE id = 1`).Scan(&f); err != nil {
		return "", fmt.Errorf("read date format: %w", err)
	}
	return f, nil
}

// periodLockViolations проверяет запрет изменений: момент dateTime (UTC YYYYMMDDhhmmss) не позже границы последнего
// закрытия - нарушение error.period_closed поля "date_time".
func periodLockViolations(ctx context.Context, q queryer, dateTime int64) ([]ledger.Violation, error) {
	last, ok, err := readLastClose(ctx, q)
	if err != nil || !ok || dateTime > last.Boundary {
		return nil, err
	}
	format, err := readDateFormat(ctx, q)
	if err != nil {
		return nil, err
	}
	return []ledger.Violation{ledger.PeriodClosed(last.Date, format)}, nil
}

// ListPeriodCloses возвращает закрытия по убыванию даты с итогами по валютам (по проводкам операции закрытия: счета
// доходов и расходов) и дату действующего запрета изменений (0 - закрытий нет).
func (s *Service) ListPeriodCloses(ctx context.Context) (_ ledger.PeriodCloseList, err error) {
	db := s.DB()
	if db == nil {
		return ledger.PeriodCloseList{}, ErrNoDatabase
	}
	var res ledger.PeriodCloseList
	if res.Closes, err = readPeriodCloseRows(ctx, db); err != nil {
		return ledger.PeriodCloseList{}, err
	}
	for i := range res.Closes {
		if res.Closes[i].Totals, err = periodCloseTotals(ctx, db, res.Closes[i].BatchID); err != nil {
			return ledger.PeriodCloseList{}, err
		}
	}
	if len(res.Closes) > 0 {
		res.ClosedThrough = res.Closes[0].CloseDate
	}
	return res, nil
}

// readPeriodCloseRows читает строки закрытий (без итогов) по убыванию даты.
func readPeriodCloseRows(ctx context.Context, q rowsQueryer) ([]ledger.PeriodClose, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, close_date, ledger_batch_id, created_at, note FROM period_close
		ORDER BY close_date DESC`)
	if err != nil {
		return nil, fmt.Errorf("list period closes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.PeriodClose
	for rows.Next() {
		var c ledger.PeriodClose
		if err = rows.Scan(&c.ID, &c.CloseDate, &c.BatchID, &c.CreatedAt, &c.Note); err != nil {
			return nil, fmt.Errorf("scan period close: %w", err)
		}
		res = append(res, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list period closes: %w", err)
	}
	return res, nil
}

// periodCloseTotals считает итоги закрытия по проводкам его операции batch.
func periodCloseTotals(ctx context.Context, q rowsQueryer, batch ledger.BatchID) ([]ledger.PeriodCloseTotal, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.account_kind_id, c.id, c.symbol, c.name, c.denom, t.amount
		FROM ledger_trans t JOIN ledger_accounts a ON a.id = t.ledger_account_id JOIN currency c ON c.id = a.currency_id
		WHERE t.ledger_batch_id = ? ORDER BY t.id`, int64(batch))
	if err != nil {
		return nil, fmt.Errorf("read lines of period close batch %d: %w", batch, err)
	}
	defer func() { _ = rows.Close() }()
	var (
		lines []ledger.PeriodCloseLine
		kinds []ledger.KindID
	)
	for rows.Next() {
		var (
			l     ledger.PeriodCloseLine
			kind  ledger.KindID
			cur   ledger.Currency
			sym   sql.NullString
			total ledger.Amount
		)
		if err = rows.Scan(&kind, &cur.ID, &sym, &cur.Name, &cur.Denom, &total); err != nil {
			return nil, fmt.Errorf("scan line of period close batch %d: %w", batch, err)
		}
		cur.Symbol = sym.String
		l.Currency, l.Amount = cur, total
		lines, kinds = append(lines, l), append(kinds, kind)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read lines of period close batch %d: %w", batch, err)
	}
	return ledger.PeriodCloseTotalsOf(lines, kinds)
}

// PreviewPeriodClose считает закрытие без записи: действующую дату (0 - конец прошлого местного месяца), счета капитала
// по валютам, проводки, итоги и нарушения (те же, что у ClosePeriod).
func (s *Service) PreviewPeriodClose(ctx context.Context, in ledger.PeriodCloseInput) (ledger.PeriodClosePreview, error) {
	db := s.DB()
	if db == nil {
		return ledger.PeriodClosePreview{}, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.PeriodClosePreview{}, fmt.Errorf("begin period close preview: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	p, _, err := planPeriodClose(ctx, tx, in)
	return p, err
}

// planPeriodClose строит закрытие по входу in в транзакции tx (см. PreviewPeriodClose); boundary - момент операции
// закрытия (0, если дата некорректна).
func planPeriodClose(ctx context.Context, tx *sql.Tx, in ledger.PeriodCloseInput) (p ledger.PeriodClosePreview,
	boundary int64, err error) {
	today := ledger.LocalDate(FormatDateTime(now()), userLocation)
	date := in.CloseDate
	if date == 0 {
		date = ledger.DefaultPeriodCloseDate(today)
	}
	last, _, err := readLastClose(ctx, tx)
	if err != nil {
		return p, 0, err
	}
	format, err := readDateFormat(ctx, tx)
	if err != nil {
		return p, 0, err
	}
	dateVs := ledger.PeriodCloseDateViolations(date, today, last.Date, format)
	if !ledger.ValidDate(date) {
		return ledger.PeriodClosePreview{CloseDate: date, Violations: dateVs}, 0, nil
	}
	boundary = ledger.LocalDayEnd(date, userLocation)
	draftVs, err := periodCloseDraftViolations(ctx, tx, boundary)
	if err != nil {
		return p, 0, err
	}
	data := ledger.PeriodCloseData{Input: in.Accounts}
	if data.Balances, err = readCloseBalances(ctx, tx, boundary); err != nil {
		return p, 0, err
	}
	if data.Saved, err = readCloseAccounts(ctx, tx); err != nil {
		return p, 0, err
	}
	if data.Currencies, err = readCurrencyMap(ctx, tx); err != nil {
		return p, 0, err
	}
	if data.Accounts, err = readCloseAccountInfo(ctx, tx, data.Saved, data.Input); err != nil {
		return p, 0, err
	}
	if p, err = ledger.BuildPeriodClose(data); err != nil {
		return ledger.PeriodClosePreview{}, 0, fmt.Errorf("build period close: %w", err)
	}
	p.CloseDate = date
	p.Violations = append(append(dateVs, draftVs...), p.Violations...)
	return p, boundary, nil
}

// periodCloseDraftQueries - запросы числа неразнесенных документов каждого вида с моментом не позже границы (параметр).
var periodCloseDraftQueries = map[ledger.PeriodCloseDocKind]string{
	ledger.PeriodCloseDocBatch: `SELECT count(*) FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
		WHERE b.posted = 0 AND o.is_auto = 0 AND b.date_time <= ?`,
	ledger.PeriodCloseDocAccountMovement: `SELECT count(*) FROM account_movement_table WHERE ledger_batch_id IS NULL AND date_time <= ?`,
	ledger.PeriodCloseDocExchange:        `SELECT count(*) FROM exchange_table WHERE ledger_batch_id IS NULL AND date_time <= ?`,
	ledger.PeriodCloseDocInvent:          `SELECT count(*) FROM invent_journal WHERE ledger_batch_id IS NULL AND date_time <= ?`,
	ledger.PeriodCloseDocPurch:           `SELECT count(*) FROM purch_table WHERE ledger_batch_id IS NULL AND date_time <= ?`,
	ledger.PeriodCloseDocSales:           `SELECT count(*) FROM sales_table WHERE ledger_batch_id IS NULL AND date_time <= ?`,
	ledger.PeriodCloseDocContract:        `SELECT count(*) FROM contract_batch WHERE posted = 0 AND date_time <= ?`,
}

// periodCloseDraftViolations возвращает по нарушению на каждый вид документов, у которого есть неразнесенные
// документы с моментом не позже boundary.
func periodCloseDraftViolations(ctx context.Context, q queryer, boundary int64) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	for _, kind := range ledger.PeriodCloseDocKinds() {
		var n int64
		if err := q.QueryRowContext(ctx, periodCloseDraftQueries[kind], boundary).Scan(&n); err != nil {
			return nil, fmt.Errorf("count unposted %s documents: %w", kind, err)
		}
		if n > 0 {
			vs = append(vs, ledger.PeriodCloseDrafts(kind, n))
		}
	}
	return vs, nil
}

// readCloseBalances читает суммы проведенных проводок счетов доходов и расходов (не виртуальных) с моментом не позже
// boundary в разрезе (счет, контрагент).
func readCloseBalances(ctx context.Context, q rowsQueryer, boundary int64) ([]ledger.PeriodCloseBalance, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.full_code, a.name, a.account_kind_id, c.id, c.symbol, c.name, c.denom,
		  t.counterparty_id, cp.full_code, cp.name, sum(t.amount)
		FROM ledger_trans t
		JOIN ledger_batch b ON b.id = t.ledger_batch_id
		JOIN ledger_accounts a ON a.id = t.ledger_account_id
		JOIN currency c ON c.id = a.currency_id
		LEFT JOIN counterparty cp ON cp.id = t.counterparty_id
		WHERE b.posted = 1 AND b.date_time <= ? AND a.account_kind_id IN ('income', 'expenses') AND a.is_virtual = 0
		GROUP BY a.id, t.counterparty_id`, boundary)
	if err != nil {
		return nil, fmt.Errorf("read income and expense balances: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.PeriodCloseBalance
	for rows.Next() {
		var (
			b              ledger.PeriodCloseBalance
			sym            sql.NullString
			cp             sql.NullInt64
			cpCode, cpName sql.NullString
		)
		if err = rows.Scan(&b.Account.ID, &b.Account.FullCode, &b.Account.Name, &b.Kind, &b.Currency.ID, &sym,
			&b.Currency.Name, &b.Currency.Denom, &cp, &cpCode, &cpName, &b.Amount); err != nil {
			return nil, fmt.Errorf("scan income and expense balance: %w", err)
		}
		b.Currency.Symbol = sym.String
		b.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(cp.Int64), FullCode: cpCode.String, Name: cpName.String}
		res = append(res, b)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read income and expense balances: %w", err)
	}
	return res, nil
}

// readCloseAccounts читает сохраненные счета капитала закрытия по валютам.
func readCloseAccounts(ctx context.Context, q rowsQueryer) ([]ledger.PeriodCloseAccountInput, error) {
	rows, err := q.QueryContext(ctx, `SELECT currency_id, income_account_id, expense_account_id FROM period_close_account
		ORDER BY currency_id`)
	if err != nil {
		return nil, fmt.Errorf("read period close accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.PeriodCloseAccountInput
	for rows.Next() {
		var (
			in              ledger.PeriodCloseAccountInput
			income, expense sql.NullInt64
		)
		if err = rows.Scan(&in.Currency, &income, &expense); err != nil {
			return nil, fmt.Errorf("scan period close account: %w", err)
		}
		in.Income, in.Expense = ledger.AccountID(income.Int64), ledger.AccountID(expense.Int64)
		res = append(res, in)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read period close accounts: %w", err)
	}
	return res, nil
}

// readCurrencyMap читает справочник валют.
func readCurrencyMap(ctx context.Context, q rowsQueryer) (map[ledger.CurrencyID]ledger.Currency, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, symbol, name, denom FROM currency`)
	if err != nil {
		return nil, fmt.Errorf("read currencies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	res := map[ledger.CurrencyID]ledger.Currency{}
	for rows.Next() {
		var c ledger.Currency
		if err = scanCurrency(rows, &c); err != nil {
			return nil, fmt.Errorf("scan currency: %w", err)
		}
		res[c.ID] = c
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read currencies: %w", err)
	}
	return res, nil
}

// readCloseAccountInfo читает сведения о счетах капитала из сохраненных и входных; неизвестных счетов в результате нет.
func readCloseAccountInfo(ctx context.Context, q queryer,
	sets ...[]ledger.PeriodCloseAccountInput) (map[ledger.AccountID]ledger.PeriodCloseAccountInfo, error) {
	res := map[ledger.AccountID]ledger.PeriodCloseAccountInfo{}
	for _, set := range sets {
		for _, in := range set {
			for _, id := range []ledger.AccountID{in.Income, in.Expense} {
				if _, known := res[id]; known || id == 0 {
					continue
				}
				var info ledger.PeriodCloseAccountInfo
				err := q.QueryRowContext(ctx, `SELECT id, full_code, name, account_kind_id, is_virtual, currency_id
					FROM ledger_accounts WHERE id = ?`, int64(id)).Scan(&info.Ref.ID, &info.Ref.FullCode, &info.Ref.Name,
					&info.Kind, &info.Virtual, &info.Currency)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return nil, fmt.Errorf("read period close account %d: %w", id, err)
				}
				res[id] = info
			}
		}
	}
	return res, nil
}

// ClosePeriod закрывает период в одной транзакции: сохраняет действующие счета капитала по валютам
// (period_close_account), создает операцию типа period_close на конец местного дня закрытия с проводками расчета
// (примечание - примечание закрытия), проводит ее штатным путем (postBatchTx) и добавляет строку period_close. При
// нарушениях (те же, что у PreviewPeriodClose, и нарушения проведения) ничего не меняет.
func (s *Service) ClosePeriod(ctx context.Context, in ledger.PeriodCloseInput) (_ ledger.PeriodClose, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.PeriodClose{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.PeriodClose{}, nil, fmt.Errorf("begin period close: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	plan, boundary, err := planPeriodClose(ctx, tx, in)
	if err != nil || len(plan.Violations) > 0 {
		return ledger.PeriodClose{}, plan.Violations, err
	}
	if err = saveCloseAccounts(ctx, tx, plan.Accounts); err != nil {
		return ledger.PeriodClose{}, nil, err
	}
	var id ledger.PeriodCloseID
	err = withAutoBypass(ctx, tx, func() error {
		batch := ledger.BatchInput{DateTime: boundary, Notes: in.Note, OperationID: ledger.PeriodClosing}
		for _, l := range plan.Lines {
			batch.Lines = append(batch.Lines, ledger.BatchLineInput{AccountID: l.Account.ID, Amount: l.Amount,
				CounterpartyID: l.Counterparty.ID})
		}
		bid, werr := writeBatch(ctx, tx, batch, batch.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, bid); werr != nil || len(vs) > 0 {
			return werr
		}
		res, werr := tx.ExecContext(ctx, `INSERT INTO period_close (close_date, ledger_batch_id, created_at, note)
			VALUES (?, ?, ?, ?)`, plan.CloseDate, int64(bid), FormatDateTime(now()), in.Note)
		if werr != nil {
			return fmt.Errorf("insert period close: %w", werr)
		}
		newID, werr := res.LastInsertId()
		if werr != nil {
			return fmt.Errorf("get period close id: %w", werr)
		}
		id = ledger.PeriodCloseID(newID)
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.PeriodClose{}, vs, err
	}
	c, err := readPeriodClose(ctx, tx, id)
	if err != nil {
		return ledger.PeriodClose{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.PeriodClose{}, nil, fmt.Errorf("commit period close: %w", err)
	}
	return c, nil, nil
}

// saveCloseAccounts сохраняет действующие счета капитала валют, у которых задан хотя бы один счет.
func saveCloseAccounts(ctx context.Context, tx *sql.Tx, rows []ledger.PeriodCloseAccounts) error {
	nullID := func(id ledger.AccountID) any {
		if id == 0 {
			return nil
		}
		return int64(id)
	}
	for _, r := range rows {
		if r.Income.ID == 0 && r.Expense.ID == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO period_close_account (currency_id, income_account_id, expense_account_id)
			VALUES (?, ?, ?) ON CONFLICT (currency_id)
			DO UPDATE SET income_account_id = excluded.income_account_id, expense_account_id = excluded.expense_account_id`,
			string(r.Currency.ID), nullID(r.Income.ID), nullID(r.Expense.ID)); err != nil {
			return fmt.Errorf("save period close accounts of %s: %w", r.Currency.ID, err)
		}
	}
	return nil
}

// readPeriodClose читает закрытие с итогами.
func readPeriodClose(ctx context.Context, tx *sql.Tx, id ledger.PeriodCloseID) (ledger.PeriodClose, error) {
	var c ledger.PeriodClose
	if err := tx.QueryRowContext(ctx, `SELECT id, close_date, ledger_batch_id, created_at, note FROM period_close WHERE id = ?`,
		int64(id)).Scan(&c.ID, &c.CloseDate, &c.BatchID, &c.CreatedAt, &c.Note); err != nil {
		return ledger.PeriodClose{}, fmt.Errorf("read period close %d: %w", id, err)
	}
	var err error
	if c.Totals, err = periodCloseTotals(ctx, tx, c.BatchID); err != nil {
		return ledger.PeriodClose{}, err
	}
	return c, nil
}

// ReopenLastPeriod отменяет последнее закрытие в одной транзакции: снимает проведение его операции штатным путем
// (unpostBatchTx: остатки счетов возвращаются), удаляет строку period_close и операцию вместе с проводками. Закрытий
// нет - нарушение error.period_close_none.
func (s *Service) ReopenLastPeriod(ctx context.Context) (vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin period reopen: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	last, ok, err := readLastClose(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []ledger.Violation{ledger.PeriodCloseNone()}, nil
	}
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, last.BatchID); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM period_close WHERE id = ?`, int64(last.ID)); uerr != nil {
			return fmt.Errorf("delete period close %d: %w", last.ID, uerr)
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(last.BatchID)); uerr != nil {
			return fmt.Errorf("delete batch %d of period close %d: %w", last.BatchID, last.ID, uerr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return vs, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit period reopen: %w", err)
	}
	return nil, nil
}
