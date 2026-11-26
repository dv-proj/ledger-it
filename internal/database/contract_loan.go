package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// loanInputAccountViolations проверяет по БД заданные счета реквизитов кредита l договора self (0 - новый) в валюте
// currency: счета существуют, не виртуальные и не торговые, в валюте договора; счет кредита - из раздела
// «Обязательства», выделенный у возобновляемой линии (dedicatedAccountViolations), счета расходов на проценты и оплаты
// не совпадают со счетом кредита.
func loanInputAccountViolations(ctx context.Context, q queryer, self ledger.ContractID, currency ledger.CurrencyID,
	l ledger.ContractLoanInput) ([]ledger.Violation, error) {
	accs, vs, err := checkedTermsAccounts(ctx, q, currency, []termsAccount{
		{l.LoanAccountID, ledger.FieldContractLoanAccount, ledger.ContractAccountUnknown},
		{l.InterestAccountID, ledger.FieldContractLoanInterestAccount, ledger.ContractAccountUnknown},
		{l.PaymentAccountID, ledger.FieldContractLoanPaymentAccount, ledger.ContractAccountUnknown}})
	if err != nil {
		return nil, err
	}
	if loan := accs[0].ID; loan != 0 {
		var kind string
		if err = q.QueryRowContext(ctx, `SELECT account_kind_id FROM ledger_accounts WHERE id = ?`, int64(loan)).Scan(&kind); err != nil {
			return nil, fmt.Errorf("read kind of account %d: %w", loan, err)
		}
		if ledger.KindID(kind) != ledger.KindLiabilities {
			vs = append(vs, ledger.ContractLoanAccountKindInvalid(loan))
		}
		dedVs, derr := dedicatedAccountViolations(ctx, q, self, ledger.FieldContractLoanAccount, loan, l.Revolving)
		if derr != nil {
			return nil, derr
		}
		vs = append(vs, dedVs...)
	}
	return append(vs, sameAsLoanViolations(l.LoanAccountID, []termsAccount{
		{id: l.InterestAccountID, field: ledger.FieldContractLoanInterestAccount},
		{id: l.PaymentAccountID, field: ledger.FieldContractLoanPaymentAccount}})...), nil
}

// dedicatedAccountViolations проверяет выделенность счета кредита возобновляемой линии для счета account поля field
// договора self (0 - новый): у возобновляемой линии (revolving) счет не должен быть счетом кредита или вклада другого
// договора, иначе - счетом кредита другой возобновляемой линии. Иначе долг линии (остаток счета) смешался бы с
// операциями другого договора.
func dedicatedAccountViolations(ctx context.Context, q queryer, self ledger.ContractID, field string, account ledger.AccountID,
	revolving bool) ([]ledger.Violation, error) {
	if account == 0 {
		return nil, nil
	}
	query := `SELECT contract_id FROM contract_loan WHERE loan_account_id = ?1 AND contract_id <> ?2 AND revolving = 1`
	if revolving {
		query = `SELECT contract_id FROM contract_loan WHERE loan_account_id = ?1 AND contract_id <> ?2
			UNION ALL SELECT contract_id FROM contract_deposit WHERE deposit_account_id = ?1 AND contract_id <> ?2`
	}
	var other int64
	err := q.QueryRowContext(ctx, `SELECT ifnull(min(contract_id), 0) FROM (`+query+`)`, int64(account), int64(self)).Scan(&other)
	if err != nil {
		return nil, fmt.Errorf("check dedicated loan account %d: %w", account, err)
	}
	if other == 0 {
		return nil, nil
	}
	return []ledger.Violation{ledger.ContractLoanAccountNotDedicated(field, account, ledger.ContractID(other))}, nil
}

// sameAsLoanViolations возвращает нарушения "счет совпадает со счетом кредита loan" для заданных счетов accounts.
func sameAsLoanViolations(loan ledger.AccountID, accounts []termsAccount) []ledger.Violation {
	var vs []ledger.Violation
	for _, a := range accounts {
		if loan != 0 && a.id == loan {
			vs = append(vs, ledger.ContractAccountSameAsLoan(a.field, a.id))
		}
	}
	return vs
}

// postedLoanTotals возвращает по проведенным операциям кредита договора id сумму получений и число платежей с гашением
// тела (строкой по счету кредита).
func postedLoanTotals(ctx context.Context, q queryer, id ledger.ContractID) (drawn ledger.Amount, made int, err error) {
	if err = q.QueryRowContext(ctx, `SELECT ifnull(sum(CASE WHEN b.operation_id = 'drawdown' THEN -t.amount END), 0),
		count(DISTINCT CASE WHEN b.operation_id = 'payment' AND t.amount > 0 THEN b.id END)
		FROM contract_batch b
		JOIN contract_loan l ON l.contract_id = b.contract_id
		JOIN contract_trans t ON t.batch_id = b.id AND t.account_id = l.loan_account_id
		WHERE b.contract_id = ? AND b.posted = 1`, int64(id)).Scan(&drawn, &made); err != nil {
		return 0, 0, fmt.Errorf("read posted loan totals of contract %d: %w", id, err)
	}
	return drawn, made, nil
}

// loanOperationInput - значения операции кредита при сохранении: получение (amount) или платеж (тело amount и проценты
// interest).
type loanOperationInput struct {
	op         ledger.ContractOperationID
	contractID ledger.ContractID
	dateTime   int64
	note       string
	accountID  ledger.AccountID
	amount     ledger.Amount
	interest   ledger.Amount
}

// drawdownInput и paymentInput переводят значения получения и платежа в значения операции кредита.
func drawdownInput(in ledger.ContractLoanDrawdownInput) loanOperationInput {
	return loanOperationInput{op: ledger.ContractOpDrawdown, contractID: in.ContractID, dateTime: in.DateTime, note: in.Note,
		accountID: in.AccountID, amount: in.Amount}
}

func paymentInput(in ledger.ContractLoanPaymentInput) loanOperationInput {
	return loanOperationInput{op: ledger.ContractOpPayment, contractID: in.ContractID, dateTime: in.DateTime, note: in.Note,
		accountID: in.AccountID, amount: in.Body, interest: in.Interest}
}

// inputViolations проверяет значения операции, не требующие БД (момент уже заполнен).
func (in loanOperationInput) inputViolations() []ledger.Violation {
	if in.op == ledger.ContractOpDrawdown {
		return ledger.ContractLoanDrawdownInputViolations(ledger.ContractLoanDrawdownInput{DateTime: in.dateTime, Amount: in.amount})
	}
	return ledger.ContractLoanPaymentInputViolations(ledger.ContractLoanPaymentInput{DateTime: in.dateTime, Body: in.amount,
		Interest: in.interest})
}

// lines строит строки операции кредита l со счетом оплаты account.
func (in loanOperationInput) lines(l ledger.ContractLoan, account ledger.AccountID) []ledger.ContractDepositLine {
	if in.op == ledger.ContractOpDrawdown {
		return ledger.ContractLoanDrawdownLines(l, account, in.amount)
	}
	return ledger.ContractLoanPaymentLines(l, account, in.amount, in.interest)
}

// CreateLoanDrawdown добавляет непроведенное получение кредита по открытому договору вида «Банковский кредит» в одной
// транзакции: шапка (счет оплаты - contract_batch.account_id, по умолчанию счет оплаты из реквизитов) и строки Дт счет
// оплаты / Кт счет кредита с контрагентом договора (банком). Нарушения: момент (error.contract_date_invalid) и его
// границы (error.contract_date_out_of_range), сумма (error.contract_amount_invalid), вид договора не допускает операцию
// (error.contract_operation_unsupported), договор не открыт (error.contract_not_open), счет оплаты не найден, виртуальный
// или торговый, в другой валюте либо совпадает со счетом кредита (error.contract_account_same_as_loan). При нарушениях
// ничего не сохраняется; неизвестный договор - ErrContractNotFound.
func (s *Service) CreateLoanDrawdown(ctx context.Context,
	in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveLoanOperation(ctx, 0, drawdownInput(in))
}

// UpdateLoanDrawdown изменяет непроведенное получение кредита (правила - как при создании; in.ContractID игнорируется,
// строки пересоздаются по текущим реквизитам). Проведенное - нарушение error.contract_posted; операция не получение
// кредита - error.contract_not_loan_operation; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdateLoanDrawdown(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.saveLoanOperation(ctx, id, drawdownInput(in))
}

// CreateLoanPayment добавляет непроведенный платеж по открытому кредиту в одной транзакции: шапка (счет оплаты, по
// умолчанию из реквизитов) и строки Дт счет кредита (тело), Дт счет расходов на проценты (проценты; контрагент-банк
// попадает в проводку, если счет ведется по контрагентам) / Кт счет оплаты (итог); нулевая часть строки не дает.
// Нарушения - как у получения кредита, а части платежа: не отрицательны, сумма больше нуля
// (error.contract_loan_payment_invalid по полю "body", "interest" или "amount"). Остаток долга проверяется при
// проведении.
func (s *Service) CreateLoanPayment(ctx context.Context,
	in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveLoanOperation(ctx, 0, paymentInput(in))
}

// UpdateLoanPayment изменяет непроведенный платеж по кредиту (правила - как при создании; in.ContractID игнорируется).
// Проведенный - нарушение error.contract_posted; операция не платеж - error.contract_not_loan_operation; неизвестный id -
// ErrContractBatchNotFound.
func (s *Service) UpdateLoanPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.saveLoanOperation(ctx, id, paymentInput(in))
}

// saveLoanOperation создает (id == 0) или изменяет операцию кредита в одной транзакции.
func (s *Service) saveLoanOperation(ctx context.Context, id ledger.ContractBatchID,
	in loanOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("begin contract loan operation save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := saveLoanOperationTx(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("commit contract loan operation save: %w", err)
	}
	return saved, nil, nil
}

// saveLoanOperationTx создает (id == 0) или изменяет операцию кредита в транзакции tx и читает результат; транзакцию
// фиксирует вызывающий. При нарушениях ничего не записано.
func saveLoanOperationTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in loanOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id != 0 {
		cur, err := getContractBatch(ctx, tx, id)
		if err != nil {
			return ledger.ContractBatch{}, nil, err
		}
		switch {
		case cur.Operation.ID != in.op:
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractNotLoanOperation(ledger.FieldContractID, cur.Operation.ID)}, nil
		case cur.Posted:
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractPosted(id)}, nil
		}
		in.contractID = cur.ContractID
	}
	contract, err := getContract(ctx, tx, in.contractID)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if !contract.Kind.ID.AllowsOperation(in.op) || contract.Loan == nil {
		return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractOperationUnsupported(contract.Kind.ID, in.op)}, nil
	}
	var vs []ledger.Violation
	if id == 0 && contract.State.ID != ledger.ContractOpen {
		vs = append(vs, ledger.ContractNotOpen(contract.ID))
	}
	if in.dateTime == 0 {
		in.dateTime = FormatDateTime(now())
	}
	vs = append(vs, in.inputViolations()...)
	if ledger.ValidDateTime(in.dateTime) {
		vs = append(vs, ledger.ContractDateRangeViolations(contract, in.op, in.dateTime, userLocation)...)
	}
	accountID := in.accountID
	if accountID == 0 {
		accountID = contract.Loan.PaymentAccount.ID
	}
	acc, accVs, err := checkedContractAccount(ctx, tx, ledger.FieldContractAccount, accountID, contract)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	vs = append(append(vs, accVs...), sameAsLoanViolations(contract.Loan.LoanAccount.ID,
		[]termsAccount{{id: acc.ID, field: ledger.FieldContractAccount}})...)
	if len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	if id == 0 {
		id, err = insertContractBatch(ctx, tx, contract, in.op, in.dateTime, in.note, acc.ID)
	} else {
		err = updateContractBatch(ctx, tx, id, in.dateTime, in.note, acc.ID)
	}
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = insertAmountLines(ctx, tx, id, contract, in.lines(*contract.Loan, acc.ID)); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	saved, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	return saved, nil, nil
}

// PreviewLoanPayments рассчитывает платежи по кредиту без записи в БД (см. CreateLoanPayments).
func (s *Service) PreviewLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error) {
	return s.loanPayments(ctx, in, false)
}

// CreateLoanPayments рассчитывает платежи по открытому кредиту и создает их черновики (непроведенные платежи) одной
// транзакцией: все или ничего.
//
// Исходная точка - дата последнего платежа (а без платежей - последнего получения кредита), долг D - получения минус
// тело платежей (у возобновляемой линии - текущий долг по счету кредита, с черновиками - плюс их получения и минус их
// тело), осталось платежей R - число платежей договора минус платежи с гашением тела; при in.IncludeDrafts
// учитываются и непроведенные операции, иначе только проведенные. Даты - следующие in.Periods (не больше R) дат по
// единственному правилу периодичности платежа после исходной точки; даты вне срока договора и даты, на которые платеж
// уже есть, пропускаются и возвращаются с причиной. Суммы - ledger.LoanScheduleValue и ledger.LoanScheduleRows по текущим
// условиям (in.Value > 0 - поправленный платеж или тело). Черновик: момент - местная дата и время суток in.TimeOfDay
// (хранится в UTC), счет оплаты из реквизитов, примечание - перевод ключа contract.remind_note.
//
// Нарушения: запрос (ledger.LoanPaymentsInputViolations), вид договора не кредит (error.contract_operation_unsupported),
// договор не открыт (error.contract_not_open), у платежа не одно правило (error.contract_remind_terms_rule_count),
// получений нет (error.contract_loan_no_drawdown), долга нет (error.contract_loan_no_debt), платежи кончились
// (error.contract_loan_no_payments_left), правило days без даты начала договора, а также нарушения сохранения платежа.
// Неизвестный договор - ErrContractNotFound.
func (s *Service) CreateLoanPayments(ctx context.Context, in ledger.LoanPaymentsInput) (ledger.LoanSchedule, []ledger.Violation, error) {
	return s.loanPayments(ctx, in, true)
}

// loanPayments рассчитывает платежи по кредиту и при create создает их черновики (см. CreateLoanPayments).
func (s *Service) loanPayments(ctx context.Context, in ledger.LoanPaymentsInput,
	create bool) (ledger.LoanSchedule, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.LoanSchedule{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.LoanSchedule{}, nil, fmt.Errorf("begin loan payments calculation: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	contract, err := getContract(ctx, tx, in.ContractID)
	if err != nil {
		return ledger.LoanSchedule{}, nil, err
	}
	res, vs, err := loanSchedule(ctx, tx, contract, in)
	if err != nil || len(vs) > 0 || !create {
		return res, vs, err
	}
	lang, err := dbLanguage(ctx, tx)
	if err != nil {
		return ledger.LoanSchedule{}, nil, err
	}
	for _, r := range res.Rows {
		b, pvs, perr := saveLoanOperationTx(ctx, tx, 0, paymentInput(ledger.ContractLoanPaymentInput{ContractID: contract.ID,
			DateTime: ledger.LocalDateTimeUTC(r.Date, in.TimeOfDay, userLocation), Note: i18n.T(lang, remindNoteKey),
			Body: r.Body, Interest: r.Interest}))
		if perr != nil || len(pvs) > 0 {
			return ledger.LoanSchedule{}, pvs, perr
		}
		res.Created = append(res.Created, b.ID)
	}
	if err = tx.Commit(); err != nil {
		return ledger.LoanSchedule{}, nil, fmt.Errorf("commit loan payments creation: %w", err)
	}
	return res, nil, nil
}

// loanSchedule рассчитывает платежи по кредиту contract для запроса in (см. CreateLoanPayments) без записи в БД.
func loanSchedule(ctx context.Context, q dbReader, contract ledger.Contract, in ledger.LoanPaymentsInput) (ledger.LoanSchedule,
	[]ledger.Violation, error) {
	vs := ledger.LoanPaymentsInputViolations(in)
	switch {
	case contract.Loan == nil:
		vs = append(vs, ledger.ContractOperationUnsupported(contract.Kind.ID, ledger.ContractOpPayment))
	case contract.State.ID != ledger.ContractOpen:
		vs = append(vs, ledger.ContractNotOpen(contract.ID))
	default:
		vs = append(vs, ledger.ContractOpenViolations(contract)...)
	}
	if len(vs) > 0 {
		return ledger.LoanSchedule{}, vs, nil
	}
	batches, err := loadContractBatches(ctx, q, `b.contract_id = ? AND b.operation_id IN ('drawdown', 'payment')`, int64(contract.ID))
	if err != nil {
		return ledger.LoanSchedule{}, nil, err
	}
	l := contract.Loan
	st := ledger.LoanStateOfContract(contract, batches, in.IncludeDrafts)
	if vs = ledger.LoanStateViolations(st, l.PaymentsCount); len(vs) > 0 {
		return ledger.LoanSchedule{}, vs, nil
	}
	rule, _ := contract.PaymentRule()
	start := st.StartDate
	if start == 0 {
		start = ledger.LocalDate(st.Start, userLocation)
	}
	res := ledger.LoanSchedule{StartDate: start, Debt: st.Debt, Remaining: l.PaymentsCount - st.Made}
	res.Computed = ledger.LoanScheduleValue(l.RepaymentKind, l.Rate, rule, res.Debt, res.Remaining)
	res.Value = res.Computed
	if in.Value > 0 {
		res.Value = in.Value
	}
	candidates, vs := ledger.RemindDatesFrom([]ledger.RemindRule{rule}, contract.DateStart, ledger.NextDay(res.StartDate),
		min(in.Periods, res.Remaining))
	if len(vs) > 0 {
		return ledger.LoanSchedule{}, vs, nil
	}
	var dates []int64
	for _, date := range candidates {
		reason, rerr := remindSkipReason(ctx, q, contract, ledger.ContractOpPayment, date)
		if rerr != nil {
			return ledger.LoanSchedule{}, nil, rerr
		}
		if reason != "" {
			res.Skipped = append(res.Skipped, ledger.RemindDraftSkip{Date: date, Reason: reason})
			continue
		}
		dates = append(dates, date)
	}
	res.Rows = ledger.LoanScheduleRows(l.RepaymentKind, l.Rate, res.Debt, res.Remaining, res.StartDate, dates, res.Value)
	return res, nil, nil
}
