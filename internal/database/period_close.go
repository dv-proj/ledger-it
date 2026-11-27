package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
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

// PreviewPeriodClose считает закрытие без записи: действующую дату (0 - конец прошлого местного месяца), действующие
// счета итога (из входа или сохраненные), проводки (в том числе по субсчетам валют, которые будут созданы), итоги,
// нарушения (те же, что у ClosePeriod) и предупреждения.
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
	warnings, err := periodCloseDraftWarnings(ctx, tx, boundary)
	if err != nil {
		return p, 0, err
	}
	var data ledger.PeriodCloseData
	if data.Balances, err = readCloseBalances(ctx, tx, boundary); err != nil {
		return p, 0, err
	}
	saved, err := readCloseSetting(ctx, tx)
	if err != nil {
		return p, 0, err
	}
	data.Setting = in.Accounts(saved)
	if data.Accounts, err = readCloseTotalAccounts(ctx, tx, data.Setting.Income, data.Setting.Expense); err != nil {
		return p, 0, err
	}
	if p, err = ledger.BuildPeriodClose(data); err != nil {
		return ledger.PeriodClosePreview{}, 0, fmt.Errorf("build period close: %w", err)
	}
	p.CloseDate = date
	p.Violations = append(dateVs, p.Violations...)
	p.Warnings = warnings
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

// periodCloseDraftWarnings возвращает по предупреждению на каждый вид документов, у которого есть неразнесенные
// документы с моментом не позже boundary.
func periodCloseDraftWarnings(ctx context.Context, q queryer, boundary int64) ([]ledger.Violation, error) {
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

// readCloseSetting читает сохраненные счета итога закрытия (period_close_setting); строки нет - не заданы.
func readCloseSetting(ctx context.Context, q queryer) (ledger.PeriodCloseSetting, error) {
	var income, expense sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT income_account_id, expense_account_id FROM period_close_setting WHERE id = 1`).
		Scan(&income, &expense)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.PeriodCloseSetting{}, nil
	}
	if err != nil {
		return ledger.PeriodCloseSetting{}, fmt.Errorf("read period close setting: %w", err)
	}
	return ledger.PeriodCloseSetting{Income: ledger.AccountID(income.Int64), Expense: ledger.AccountID(expense.Int64)}, nil
}

// periodCloseAccountColumns - столбцы сведений о счете для закрытия (scanCloseAccountInfo; перед ними - code).
const periodCloseAccountColumns = `id, code, full_code, name, account_kind_id, is_virtual, currency_id`

// scanCloseAccountInfo читает код сегмента и сведения о счете (столбцы periodCloseAccountColumns).
func scanCloseAccountInfo(row interface{ Scan(...any) error }) (ledger.AccountCode, ledger.PeriodCloseAccountInfo, error) {
	var (
		code ledger.AccountCode
		info ledger.PeriodCloseAccountInfo
	)
	err := row.Scan(&info.Ref.ID, &code, &info.Ref.FullCode, &info.Ref.Name, &info.Kind, &info.Virtual, &info.Currency)
	return code, info, err
}

// readCloseTotalAccounts читает счета итога ids (нулевые пропускаются) с их прямыми потомками; неизвестных счетов в
// результате нет.
func readCloseTotalAccounts(ctx context.Context, q dbReader,
	ids ...ledger.AccountID) (map[ledger.AccountID]ledger.PeriodCloseTotalAccount, error) {
	res := map[ledger.AccountID]ledger.PeriodCloseTotalAccount{}
	for _, id := range ids {
		if _, known := res[id]; known || id == 0 {
			continue
		}
		_, info, err := scanCloseAccountInfo(q.QueryRowContext(ctx, `SELECT `+periodCloseAccountColumns+`
			FROM ledger_accounts WHERE id = ?`, int64(id)))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read period close total account %d: %w", id, err)
		}
		total := ledger.PeriodCloseTotalAccount{PeriodCloseAccountInfo: info}
		if total.Children, err = readCloseChildren(ctx, q, id); err != nil {
			return nil, err
		}
		res[id] = total
	}
	return res, nil
}

// readCloseChildren читает прямых потомков счета id по коду сегмента.
func readCloseChildren(ctx context.Context, q rowsQueryer,
	id ledger.AccountID) (map[ledger.AccountCode]ledger.PeriodCloseAccountInfo, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+periodCloseAccountColumns+` FROM ledger_accounts c
		WHERE c.level = (SELECT p.level + 1 FROM ledger_accounts p WHERE p.id = ?)
		  AND c.lft > (SELECT p.lft FROM ledger_accounts p WHERE p.id = ?)
		  AND c.rgt < (SELECT p.rgt FROM ledger_accounts p WHERE p.id = ?)`, int64(id), int64(id), int64(id))
	if err != nil {
		return nil, fmt.Errorf("read subaccounts of period close total account %d: %w", id, err)
	}
	defer func() { _ = rows.Close() }()
	res := map[ledger.AccountCode]ledger.PeriodCloseAccountInfo{}
	for rows.Next() {
		code, info, serr := scanCloseAccountInfo(rows)
		if serr != nil {
			return nil, fmt.Errorf("scan subaccount of period close total account %d: %w", id, serr)
		}
		res[code] = info
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read subaccounts of period close total account %d: %w", id, err)
	}
	return res, nil
}

// ClosePeriod закрывает период в одной транзакции: сохраняет действующие счета итога (period_close_setting), создает
// недостающие субсчета валют штатным путем создания счета (writeAccount), создает операцию типа period_close на конец
// местного дня закрытия с проводками расчета (примечание - «Закрытие периода по <дата>» на языке БД и примечание
// закрытия), проводит ее штатным путем (postBatchTx) и добавляет строку period_close с примечанием закрытия. При
// нарушениях (те же, что у PreviewPeriodClose, и нарушения создания счета и проведения) ничего не меняет.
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
	batch, vs, err := prepareCloseBatch(ctx, tx, plan, boundary, in.Note)
	if err != nil || len(vs) > 0 {
		return ledger.PeriodClose{}, vs, err
	}
	var id ledger.PeriodCloseID
	err = withAutoBypass(ctx, tx, func() error {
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

// prepareCloseBatch готовит операцию закрытия по расчету plan: сохраняет действующие счета итога, создает недостающие
// субсчета валют и строит операцию на момент boundary с примечанием «Закрытие периода по <дата>» и примечанием note.
func prepareCloseBatch(ctx context.Context, tx *sql.Tx, plan ledger.PeriodClosePreview, boundary int64,
	note string) (ledger.BatchInput, []ledger.Violation, error) {
	if err := saveCloseSetting(ctx, tx, ledger.PeriodCloseSetting{Income: plan.IncomeAccount.ID,
		Expense: plan.ExpenseAccount.ID}); err != nil {
		return ledger.BatchInput{}, nil, err
	}
	created, vs, err := createCloseSubaccounts(ctx, tx, plan.NewAccounts)
	if err != nil || len(vs) > 0 {
		return ledger.BatchInput{}, vs, err
	}
	notes, err := periodCloseBatchNotes(ctx, tx, plan.CloseDate, note)
	if err != nil {
		return ledger.BatchInput{}, nil, err
	}
	batch := ledger.BatchInput{DateTime: boundary, Notes: notes, OperationID: ledger.PeriodClosing}
	for _, l := range plan.Lines {
		acc := l.Account.ID
		if l.NewAccount {
			acc = created[l.Account.FullCode]
		}
		batch.Lines = append(batch.Lines, ledger.BatchLineInput{AccountID: acc, Amount: l.Amount,
			CounterpartyID: l.Counterparty.ID})
	}
	return batch, nil, nil
}

// saveCloseSetting сохраняет счета итога закрытия (0 - NULL).
func saveCloseSetting(ctx context.Context, tx *sql.Tx, set ledger.PeriodCloseSetting) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO period_close_setting (id, income_account_id, expense_account_id)
		VALUES (1, ?, ?) ON CONFLICT (id)
		DO UPDATE SET income_account_id = excluded.income_account_id, expense_account_id = excluded.expense_account_id`,
		nullableID(int64(set.Income)), nullableID(int64(set.Expense))); err != nil {
		return fmt.Errorf("save period close setting: %w", err)
	}
	return nil
}

// createCloseSubaccounts создает субсчета валют счетов итога штатным путем создания счета: код и название - код
// валюты, вид equity, валюта эта. Возвращает id созданных счетов по полному коду.
func createCloseSubaccounts(ctx context.Context, tx *sql.Tx,
	accounts []ledger.PeriodCloseNewAccount) (map[string]ledger.AccountID, []ledger.Violation, error) {
	res := make(map[string]ledger.AccountID, len(accounts))
	for _, a := range accounts {
		id, vs, err := writeAccount(ctx, tx, 0, ledger.AccountInput{Parent: a.Parent, Code: a.Code, Name: string(a.Currency),
			Currency: a.Currency, Kind: ledger.KindEquity})
		if err != nil || len(vs) > 0 {
			return nil, vs, err
		}
		res[a.FullCode] = id
	}
	return res, nil, nil
}

// periodCloseBatchNoteKey - ключ перевода заголовка примечания операции закрытия (параметр {date}).
const periodCloseBatchNoteKey = "period_close.batch_note"

// periodCloseBatchNotes возвращает примечание операции закрытия на дату closeDate на языке и в формате даты БД.
func periodCloseBatchNotes(ctx context.Context, q queryer, closeDate int64, note string) (string, error) {
	lang, err := dbLanguage(ctx, q)
	if err != nil {
		return "", err
	}
	format, err := readDateFormat(ctx, q)
	if err != nil {
		return "", err
	}
	return ledger.PeriodCloseBatchNotes(i18n.T(lang, periodCloseBatchNoteKey), closeDate, format, note), nil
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
