package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// contractBatchSelect - запрос шапок операций договоров; порядок столбцов - как в loadContractBatches. Последний
// столбец - счет кредита договора (0 у других видов): по нему в платеже различаются тело и проценты.
const contractBatchSelect = `SELECT b.id, b.contract_id, b.kind_id, b.operation_id, o.label, b.date_time, b.note,
	        c.id, c.symbol, c.name, c.denom,
	        a.id, a.full_code, a.name, ac.id, ac.symbol, ac.name, ac.denom, b.ledger_batch_id, b.posted,
	        ifnull((SELECT l.loan_account_id FROM contract_loan l WHERE l.contract_id = b.contract_id), 0)
	FROM contract_batch b
	JOIN contract_operation o ON o.id = b.operation_id
	JOIN currency c ON c.id = b.currency_id
	LEFT JOIN ledger_accounts a ON a.id = b.account_id
	LEFT JOIN currency ac ON ac.id = a.currency_id`

// contractLineSelect - запрос строк операций вместе с видом начисления или удержания (только у строк выплат; у строк
// операций вклада он пуст); после него добавляется условие WHERE. Порядок столбцов - как в loadContractLines.
const contractLineSelect = `SELECT t.batch_id, t.id, t.amount, s.id, s.name, s.direction,
	        a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom, cp.id, cp.full_code, cp.name
	FROM contract_trans t
	LEFT JOIN contract_salary_trans st ON st.trans_id = t.id
	LEFT JOIN contract_salary_account s ON s.id = st.salary_account_id
	JOIN ledger_accounts a ON a.id = t.account_id
	JOIN currency c ON c.id = a.currency_id
	LEFT JOIN counterparty cp ON cp.id = t.counterparty_id`

// loadContractBatches читает операции договоров по условию where (над contractBatchSelect, таблица b) по убыванию
// date_time, затем id, вместе со строками (по line_no).
func loadContractBatches(ctx context.Context, q dbReader, where string, args ...any) ([]ledger.ContractBatch, error) {
	rows, err := q.QueryContext(ctx, contractBatchSelect+` WHERE `+where+` ORDER BY b.date_time DESC, b.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list contract operations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.ContractBatch
	index := map[ledger.ContractBatchID]int{}
	loanAccounts := map[ledger.ContractBatchID]ledger.AccountID{}
	for rows.Next() {
		var (
			b           ledger.ContractBatch
			kind, op    string
			opLabel     string
			acc         inventAccountColumns
			ledgerBatch sql.NullInt64
			loanAccount ledger.AccountID
		)
		dst := []any{&b.ID, &b.ContractID, &kind, &op, &opLabel, &b.DateTime, &b.Note, &b.Currency.ID, &b.Currency.Symbol, &b.Currency.Name,
			&b.Currency.Denom}
		if err = rows.Scan(append(append(dst, acc.dest()...), &ledgerBatch, &b.Posted, &loanAccount)...); err != nil {
			return nil, fmt.Errorf("scan contract operation: %w", err)
		}
		b.Kind, b.Account = ledger.ContractKindID(kind), acc.value()
		b.Operation = ledger.ContractOperation{ID: ledger.ContractOperationID(op), Label: opLabel}
		b.BatchID = ledger.BatchID(ledgerBatch.Int64)
		loanAccounts[b.ID] = loanAccount
		index[b.ID] = len(res)
		res = append(res, b)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list contract operations: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	if err = loadContractLines(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	if err = loadContractAmends(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	if err = loadVendorDeliveries(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	for i := range res {
		fillContractBatchAmounts(&res[i], loanAccounts[res[i].ID])
	}
	return res, nil
}

// fillContractBatchAmounts вычисляет суммы операции b по ее строкам: у выплаты - нетто, у операций с суммой - сумму
// дебетовых строк, у прочего платежа - еще счет расхода, у платежа по кредиту (loanAccount - счет кредита) - тело и
// проценты.
func fillContractBatchAmounts(b *ledger.ContractBatch, loanAccount ledger.AccountID) {
	// Переполнение суммы строк проверяется при сохранении, поэтому ошибка здесь невозможна.
	b.Net, _ = ledger.ContractPayoutNet(b.Lines)
	if !b.Operation.ID.HasAmount() {
		return
	}
	b.Net = 0
	for _, l := range b.Lines {
		if l.Amount <= 0 {
			continue
		}
		b.Amount += l.Amount
		switch {
		case b.Operation.ID == ledger.ContractOpOtherPayment:
			b.ExpenseAccount = l.Account
		case b.Operation.ID != ledger.ContractOpPayment || b.Kind != ledger.ContractKindLoan:
		case l.Account.ID == loanAccount:
			b.Body += l.Amount
		default:
			b.Interest += l.Amount
		}
	}
}

// loadContractLines читает строки операций batches (индекс по id - index), выбранных условием where, в их поля Lines.
func loadContractLines(ctx context.Context, q rowsQueryer, batches []ledger.ContractBatch,
	index map[ledger.ContractBatchID]int, where string, args []any) error {
	lines, err := q.QueryContext(ctx, contractLineSelect+`
	WHERE t.batch_id IN (SELECT b.id FROM contract_batch b WHERE `+where+`)
	ORDER BY t.batch_id, t.line_no`, args...)
	if err != nil {
		return fmt.Errorf("list contract lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	for lines.Next() {
		var (
			batchID   ledger.ContractBatchID
			l         ledger.ContractLine
			salaryID  sql.NullInt64
			salary    sql.NullString
			direction sql.NullString
			cp        nullCounterpartyRef
		)
		dst := []any{&batchID, &l.ID, &l.Amount, &salaryID, &salary, &direction,
			&l.Account.ID, &l.Account.FullCode, &l.Account.Name, &l.Account.Currency.ID, &l.Account.Currency.Symbol,
			&l.Account.Currency.Name, &l.Account.Currency.Denom}
		if err = lines.Scan(append(dst, cp.dest()...)...); err != nil {
			return fmt.Errorf("scan contract line: %w", err)
		}
		l.SalaryAccount = ledger.SalaryAccountRef{ID: ledger.SalaryAccountID(salaryID.Int64), Name: salary.String,
			Direction: ledger.SalaryDirection(direction.String)}
		l.Counterparty = cp.ref()
		i, ok := index[batchID]
		if !ok {
			return fmt.Errorf("contract line %d refers to unexpected operation %d", l.ID, batchID)
		}
		batches[i].Lines = append(batches[i].Lines, l)
	}
	if err = lines.Err(); err != nil {
		return fmt.Errorf("list contract lines: %w", err)
	}
	return nil
}

// getContractBatch читает операцию договора со строками; неизвестный id - ErrContractBatchNotFound.
func getContractBatch(ctx context.Context, q dbReader, id ledger.ContractBatchID) (ledger.ContractBatch, error) {
	list, err := loadContractBatches(ctx, q, `b.id = ?`, int64(id))
	if err != nil {
		return ledger.ContractBatch{}, err
	}
	if len(list) != 1 {
		return ledger.ContractBatch{}, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return list[0], nil
}

// GetContractBatch возвращает операцию договора со строками; неизвестный id - ErrContractBatchNotFound.
func (s *Service) GetContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, ErrNoDatabase
	}
	return getContractBatch(ctx, db, id)
}

// ListContractBatches возвращает операции договоров (открытие, закрытие и выплаты) со строками по фильтру:
// по убыванию date_time, затем id.
func (s *Service) ListContractBatches(ctx context.Context, f ledger.ContractBatchFilter) ([]ledger.ContractBatch, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	numCond, numArgs := docNumberCond("b.id", ledger.DocNumberFilter(f.Number))
	args := append([]any{int64(f.Contract), int64(f.Contract)}, numArgs...)
	return loadContractBatches(ctx, db, `(? = 0 OR b.contract_id = ?) AND `+numCond, args...)
}

// CreatePayout добавляет неразнесенную выплату по открытому договору в одной транзакции. Строки: вид начисления или
// удержания, необязательный счет (по умолчанию у начисления - счет доходов договора, если он задан, иначе счет вида),
// необязательный контрагент (по умолчанию - контрагент вида, а если его нет - контрагент договора) и сумма больше нуля;
// знак суммы строки задает направление вида
// (начисление -, удержание +), счет и контрагент копируются в строку (изменение вида строки не меняет). Неизвестный
// контрагент строки - нарушение lines[i].counterparty_id. Проверяет структуру (дата, справочники, пригодность
// счетов, валюта счетов равна валюте договора); полнота и сумма нетто - при разноске. Договор не открыт - нарушение
// error.contract_not_open. При нарушениях возвращает их и ничего не сохраняет; неизвестный договор -
// ErrContractNotFound.
func (s *Service) CreatePayout(ctx context.Context, in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.savePayout(ctx, 0, in)
}

// UpdatePayout изменяет неразнесенную выплату (правила - как при создании, договор не меняется: in.ContractID
// игнорируется); строки заменяют прежние целиком. Разнесенную выплату менять нельзя - нарушение error.contract_posted;
// операция не выплата - error.contract_not_payout; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdatePayout(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.savePayout(ctx, id, in)
}

// savePayout создает (id == 0) или изменяет выплату в одной транзакции и читает результат.
func (s *Service) savePayout(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("begin contract payout save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := savePayoutTx(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("commit contract payout save: %w", err)
	}
	return saved, nil, nil
}

// savePayoutTx создает (id == 0) или изменяет выплату в транзакции tx и читает результат; транзакцию фиксирует
// вызывающий. При нарушениях ничего не записано.
func savePayoutTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractPayoutInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contract, headVs, err := payoutContract(ctx, tx, id, in.ContractID)
	if err != nil || len(headVs) > 0 {
		return ledger.ContractBatch{}, headVs, err
	}
	var vs []ledger.Violation
	if id == 0 && contract.State.ID != ledger.ContractOpen {
		vs = append(vs, ledger.ContractNotOpen(contract.ID))
	}
	if !contract.Kind.ID.AllowsOperation(ledger.ContractOpPayout) {
		vs = append(vs, ledger.ContractOperationUnsupported(contract.Kind.ID, ledger.ContractOpPayout))
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	vs = append(vs, ledger.ContractPayoutInputViolations(in)...)
	if ledger.ValidDateTime(in.DateTime) {
		vs = append(vs, ledger.ContractDateRangeViolations(contract, ledger.ContractOpPayout, in.DateTime, userLocation)...)
	}
	payAcc, accVs, err := checkedContractAccount(ctx, tx, ledger.FieldContractAccount, in.AccountID, contract)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	lines, lineVs, err := resolvePayoutLines(ctx, tx, in, contract)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	vs = append(append(vs, accVs...), lineVs...)
	if len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	if id == 0 {
		id, err = insertContractBatch(ctx, tx, contract, ledger.ContractOpPayout, in.DateTime, in.Note, payAcc.ID)
	} else {
		err = updateContractBatch(ctx, tx, id, in.DateTime, in.Note, payAcc.ID)
	}
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = insertPayoutLines(ctx, tx, id, contract.Currency.ID, lines); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	saved, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	return saved, nil, nil
}

// payoutContract возвращает договор, по которому сохраняется выплата: у новой выплаты (id == 0) - договор contractID, у
// существующей - ее договор. Если существующая операция не выплата или проведена - возвращает нарушение.
func payoutContract(ctx context.Context, q dbReader, id ledger.ContractBatchID,
	contractID ledger.ContractID) (ledger.Contract, []ledger.Violation, error) {
	if id != 0 {
		cur, err := getContractBatch(ctx, q, id)
		if err != nil {
			return ledger.Contract{}, nil, err
		}
		switch {
		case cur.Operation.ID != ledger.ContractOpPayout:
			return ledger.Contract{}, []ledger.Violation{ledger.ContractNotPayout(id)}, nil
		case cur.Posted:
			return ledger.Contract{}, []ledger.Violation{ledger.ContractPosted(id)}, nil
		}
		contractID = cur.ContractID
	}
	c, err := getContract(ctx, q, contractID)
	return c, nil, err
}

// checkedContractAccount читает счет договора (id = 0 - счет не задан) и возвращает нарушение, если счета нет, он
// виртуальный или торговый либо его валюта не равна валюте договора (тогда счет пуст).
func checkedContractAccount(ctx context.Context, q queryer, field string, id ledger.AccountID,
	c ledger.Contract) (ledger.InventAccount, []ledger.Violation, error) {
	acc, vs, err := checkedDocAccount(ctx, q, field, id, ledger.ContractAccountUnknown, ledger.ContractAccountInvalid)
	if err != nil || len(vs) > 0 || acc.ID == 0 {
		return acc, vs, err
	}
	if acc.Currency.ID != c.Currency.ID {
		return ledger.InventAccount{}, []ledger.Violation{
			ledger.ContractAccountCurrencyMismatch(field, acc.Currency.ID, c.Currency.ID)}, nil
	}
	return acc, nil, nil
}

// payoutLine - строка выплаты, готовая к записи: вид, счет, контрагент (выбранный при сохранении) и знаковая сумма.
type payoutLine struct {
	salary       ledger.SalaryAccountID
	account      ledger.InventAccount
	counterparty ledger.CounterpartyID
	amount       ledger.Amount
}

// resolvePayoutLines проверяет по БД виды, счета и контрагентов строк выплаты (счет строки по умолчанию -
// ledger.PayoutLineDefaultAccount: у начисления счет доходов договора, если он задан, иначе счет вида;
// контрагент: заданный в строке, иначе контрагент вида, иначе контрагент договора) и переводит суммы в знаковые по
// направлению вида. Строки с нарушениями ввода (нет вида, сумма не больше нуля) пропускаются:
// их нарушения уже собраны ledger.ContractPayoutInputViolations.
func resolvePayoutLines(ctx context.Context, q queryer, in ledger.ContractPayoutInput,
	c ledger.Contract) (lines []payoutLine, vs []ledger.Violation, err error) {
	var sum ledger.Amount
	for i, l := range in.Lines {
		if l.SalaryAccountID == 0 || l.Amount <= 0 {
			continue
		}
		var (
			direction string
			defAcc    int64
			defCp     sql.NullInt64
		)
		switch err = q.QueryRowContext(ctx, `SELECT direction, account_id, counterparty_id FROM contract_salary_account
		  WHERE id = ?`, int64(l.SalaryAccountID)).Scan(&direction, &defAcc, &defCp); {
		case errors.Is(err, sql.ErrNoRows):
			vs = append(vs, ledger.ContractLineSalaryUnknown(i, l.SalaryAccountID))
			continue
		case err != nil:
			return nil, nil, fmt.Errorf("read salary account %d: %w", l.SalaryAccountID, err)
		}
		accID := l.AccountID
		if accID == 0 {
			accID = ledger.PayoutLineDefaultAccount(c, ledger.SalaryDirection(direction), ledger.AccountID(defAcc))
		}
		acc, accVs, aerr := checkedContractAccount(ctx, q, ledger.LineAccountField(i), accID, c)
		if aerr != nil {
			return nil, nil, aerr
		}
		vs = append(vs, accVs...)
		cp, cpVs, cerr := resolveLineCounterparty(ctx, q, i, l.CounterpartyID, ledger.CounterpartyID(defCp.Int64), c)
		if cerr != nil {
			return nil, nil, cerr
		}
		vs = append(vs, cpVs...)
		signed := ledger.SalaryDirection(direction).SignedAmount(l.Amount)
		var serr error
		if sum, serr = ledger.AddAmounts(sum, signed); serr != nil {
			vs = append(vs, ledger.ContractLineAmountInvalid(i, l.Amount))
			continue
		}
		lines = append(lines, payoutLine{salary: l.SalaryAccountID, account: acc, counterparty: cp, amount: signed})
	}
	return lines, vs, nil
}

// resolveLineCounterparty выбирает контрагента строки i при сохранении: заданный в строке (given), иначе контрагент
// вида (byKind), иначе контрагент договора c. Заданный в строке контрагент должен быть в БД, иначе возвращается
// нарушение lines[i].counterparty_id.
func resolveLineCounterparty(ctx context.Context, q queryer, i int, given, byKind ledger.CounterpartyID,
	c ledger.Contract) (ledger.CounterpartyID, []ledger.Violation, error) {
	switch {
	case given != 0:
		known, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(given))
		if err != nil {
			return 0, nil, err
		}
		if !known {
			return 0, []ledger.Violation{ledger.ContractLineCounterpartyUnknown(i, given)}, nil
		}
		return given, nil, nil
	case byKind != 0:
		return byKind, nil, nil
	}
	return c.Counterparty.ID, nil, nil
}

// insertContractBatch вставляет шапку неразнесенной операции op со строками (выплаты или вклада) и возвращает ее id.
func insertContractBatch(ctx context.Context, tx *sql.Tx, c ledger.Contract, op ledger.ContractOperationID, dateTime int64,
	note string, account ledger.AccountID) (ledger.ContractBatchID, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id, date_time, note,
	  account_id) VALUES (?, ?, ?, ?, ?, ?, ?)`, int64(c.ID), string(c.Kind.ID), string(c.Currency.ID), string(op), dateTime,
		note, nullableID(int64(account)))
	if err != nil {
		return 0, fmt.Errorf("insert contract operation %s: %w", op, err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get contract operation id: %w", err)
	}
	return ledger.ContractBatchID(n), nil
}

// updateContractBatch записывает значения шапки неразнесенной операции со строками и удаляет ее строки (их вставит
// вызывающий).
func updateContractBatch(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, dateTime int64, note string,
	account ledger.AccountID) error {
	if _, err := tx.ExecContext(ctx, `UPDATE contract_batch SET date_time = ?, note = ?, account_id = ? WHERE id = ?`,
		dateTime, note, nullableID(int64(account)), int64(id)); err != nil {
		return fmt.Errorf("update contract operation %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM contract_trans WHERE batch_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of contract operation %d: %w", id, err)
	}
	return nil
}

// insertPayoutLines вставляет строки выплаты в порядке ввода: проводку-строку и ее расширение (вид).
func insertPayoutLines(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, currency ledger.CurrencyID,
	lines []payoutLine) error {
	for i, l := range lines {
		res, err := tx.ExecContext(ctx, `INSERT INTO contract_trans (batch_id, currency_id, account_id, counterparty_id, amount,
		  line_no) VALUES (?, ?, ?, ?, ?, ?)`, int64(id), string(currency), int64(l.account.ID), nullableID(int64(l.counterparty)),
			int64(l.amount), i)
		if err != nil {
			return fmt.Errorf("insert line %d of contract payout %d: %w", i, id, err)
		}
		transID, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("get line id of contract payout %d: %w", id, err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO contract_salary_trans (trans_id, salary_account_id) VALUES (?, ?)`,
			transID, int64(l.salary)); err != nil {
			return fmt.Errorf("insert salary line %d of contract payout %d: %w", i, id, err)
		}
	}
	return nil
}

// DeleteContractBatch удаляет непроведенную операцию договора (открытие, закрытие или выплату) вместе со строками.
// Проведенную удалить нельзя - нарушение error.contract_posted (ничего не меняется); неизвестный id -
// ErrContractBatchNotFound.
func (s *Service) DeleteContractBatch(ctx context.Context, id ledger.ContractBatchID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin contract operation delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.ContractPosted(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM contract_batch WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete contract operation %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit contract operation delete: %w", err)
	}
	return nil, nil
}
