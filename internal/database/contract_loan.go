package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// loanKindStore возвращает хранение вида «Кредит» (см. contractKindStore).
func loanKindStore() contractKindStore {
	return contractKindStore{
		id:        ledger.ContractKindLoan,
		deleteSQL: `DELETE FROM contract_loan WHERE contract_id = ?`,
		// Остаток долга - сумма проведенных строк договора по счету кредита с обратным знаком, у возобновляемой линии -
		// остаток счета кредита по всем проведенным проводкам главной книги (покупки по карте и т. п.) с обратным знаком.
		balanceSQL: `- ifnull((SELECT CASE WHEN l.revolving = 1
	                    THEN (SELECT sum(lt.amount) FROM ledger_trans lt
	                          JOIN ledger_batch lb ON lb.id = lt.ledger_batch_id AND lb.posted = 1
	                          WHERE lt.ledger_account_id = l.loan_account_id)
	                    ELSE (SELECT sum(t.amount) FROM contract_batch b
	                          JOIN contract_trans t ON t.batch_id = b.id AND t.account_id = l.loan_account_id
	                          WHERE b.contract_id = l.contract_id AND b.posted = 1) END
	                FROM contract_loan l WHERE l.contract_id = d.id), 0)`,
		load:  loadContractLoans,
		write: writeContractLoan,
		inputViolations: func(ctx context.Context, q queryer, self ledger.ContractID, in ledger.ContractInput) ([]ledger.Violation, error) {
			if in.Loan == nil {
				return nil, nil
			}
			return loanInputAccountViolations(ctx, q, self, in.Currency, *in.Loan)
		},
		postViolations: loanPostViolations,
		remindDraft: func(ctx context.Context, tx *sql.Tx, c ledger.Contract, sample ledger.ContractBatch, dateTime int64,
			note string) (ledger.ContractBatch, []ledger.Violation, error) {
			return saveLoanOperationTx(ctx, tx, 0, loanOperationInput{op: sample.Operation.ID, contractID: c.ID,
				dateTime: dateTime, note: note, accountID: sample.Account.ID, amount: sample.Amount - sample.Interest,
				interest: sample.Interest})
		},
		termsAccounts: func(t ledger.ContractTermsInput) []termsAccount {
			l := t.Loan
			if l == nil {
				return nil
			}
			return []termsAccount{{l.InterestAccountID, ledger.FieldContractLoanInterestAccount, ledger.ContractAccountUnknown},
				{l.PaymentAccountID, ledger.FieldContractLoanPaymentAccount, ledger.ContractAccountUnknown}}
		},
		termsViolations: loanTermsViolations,
		insertAmend:     insertLoanAmend,
		setAmendOld:     setLoanAmendOld,
		applyTerms:      applyLoanTerms,
		loadAmends:      loadLoanAmends,
	}
}

// loadContractLoans читает реквизиты кредитов contracts (индекс по id - index), выбранных условием where, в их поля Loan.
func loadContractLoans(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	err := scanRows(ctx, q, `SELECT l.contract_id, l.rate, l.amount, l.payments_count, l.repayment_kind_id, l.revolving, `+
		accountColsOf("la")+`, `+accountColsOf("ia")+`, `+accountColsOf("pa")+` FROM contract_loan l`+accountJoinOf("la", "l.loan_account_id")+
		accountJoinOf("ia", "l.interest_account_id")+accountJoinOf("pa", "l.payment_account_id")+`
		WHERE l.contract_id IN (SELECT d.id FROM contract_table d WHERE `+where+`)`, args,
		func(scan func(...any) error) error {
			var (
				id         ledger.ContractID
				l          ledger.ContractLoan
				kind       string
				la, ia, pa inventAccountColumns
			)
			dst := []any{&id, &l.Rate, &l.Amount, &l.PaymentsCount, &kind, &l.Revolving}
			for _, c := range []*inventAccountColumns{&la, &ia, &pa} {
				dst = append(dst, c.dest()...)
			}
			if err := scan(dst...); err != nil {
				return err
			}
			l.RepaymentKind = ledger.ContractRepaymentKindID(kind)
			l.LoanAccount, l.InterestAccount, l.PaymentAccount = la.value(), ia.value(), pa.value()
			i, ok := index[id]
			if !ok {
				return fmt.Errorf("contract loan refers to unexpected contract %d", id)
			}
			contracts[i].Loan = &l
			return nil
		})
	if err != nil {
		return fmt.Errorf("list contract loans: %w", err)
	}
	return nil
}

// writeContractLoan вставляет реквизиты кредита (contract_loan) договора id, если они заданы.
func writeContractLoan(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput) error {
	l := in.Loan
	if l == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_loan (contract_id, kind_id, currency_id, rate, amount, payments_count,
	  repayment_kind_id, loan_account_id, interest_account_id, payment_account_id, revolving)
	  VALUES (?, 'loan', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		int64(id), string(in.Currency), l.Rate, int64(l.Amount), l.PaymentsCount, string(l.RepaymentKind), int64(l.LoanAccountID),
		int64(l.InterestAccountID), int64(l.PaymentAccountID), l.Revolving); err != nil {
		return fmt.Errorf("insert loan of contract %d: %w", id, err)
	}
	return nil
}

// loanPostViolations проверяет проведение операции кредита cur договора c: сумма получений не больше суммы кредита и
// тело платежа не больше долга (ledger.ContractLoanPostViolations); у прочего платежа проверок нет.
func loanPostViolations(ctx context.Context, q queryer, c ledger.Contract, cur ledger.ContractBatch) ([]ledger.Violation, error) {
	if c.Loan == nil || !cur.Operation.ID.IsLoanOperation() {
		return nil, nil
	}
	drawn, _, err := postedLoanTotals(ctx, q, c.ID)
	if err != nil {
		return nil, err
	}
	return ledger.ContractLoanPostViolations(c, cur, drawn), nil
}

// loanTermsViolations проверяет по БД новые условия кредита t изменения условий договора c: счета расходов на
// проценты и оплаты не совпадают со счетом кредита, сумма и число платежей не меньше проведенных получений и платежей
// (у возобновляемой линии лимит не меньше текущего долга).
func loanTermsViolations(ctx context.Context, q dbReader, c ledger.Contract, t ledger.ContractTermsInput) ([]ledger.Violation, error) {
	l := t.Loan
	if l == nil || c.Loan == nil {
		return nil, nil
	}
	drawn, made, err := postedLoanTotals(ctx, q, c.ID)
	if err != nil {
		return nil, err
	}
	return append(sameAsLoanViolations(c.Loan.LoanAccount.ID, []termsAccount{
		{id: l.InterestAccountID, field: ledger.FieldContractLoanInterestAccount},
		{id: l.PaymentAccountID, field: ledger.FieldContractLoanPaymentAccount}}),
		ledger.ContractLoanTermsLimitViolations(c, *l, drawn, made)...), nil
}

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
		kind, kerr := accountKindOf(ctx, q, loan)
		if kerr != nil {
			return nil, kerr
		}
		if kind != ledger.KindLiabilities {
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

// CreateLoanDrawdown добавляет непроведенное получение кредита по открытому договору вида «Кредит» в одной
// транзакции: шапка (счет оплаты - contract_batch.account_id, по умолчанию счет оплаты из реквизитов) и строки Дт счет
// оплаты / Кт счет кредита с контрагентом договора (банком). Нарушения: момент (error.contract_date_invalid) и его
// границы (error.contract_date_out_of_range), сумма (error.contract_amount_invalid), вид договора не допускает операцию
// (error.contract_operation_unsupported), договор не открыт (error.contract_not_open), счет оплаты не найден, виртуальный
// или торговый, в другой валюте либо совпадает со счетом кредита (error.contract_account_same_as_loan). При нарушениях
// ничего не сохраняется; неизвестный договор - ErrContractNotFound.
func (s *Service) CreateLoanDrawdown(ctx context.Context,
	in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveContractOperation(ctx, "contract loan operation", func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveLoanOperationTx(ctx, tx, 0, drawdownInput(in))
	})
}

// UpdateLoanDrawdown изменяет непроведенное получение кредита (правила - как при создании; in.ContractID игнорируется,
// строки пересоздаются по текущим реквизитам). Проведенное - нарушение error.contract_posted; операция не получение
// кредита - error.contract_not_loan_operation; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdateLoanDrawdown(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractLoanDrawdownInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.updateContractOperation(ctx, "contract loan operation", id, func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveLoanOperationTx(ctx, tx, id, drawdownInput(in))
	})
}

// CreateLoanPayment добавляет непроведенный платеж по открытому кредиту в одной транзакции: шапка (счет оплаты, по
// умолчанию из реквизитов) и строки Дт счет кредита (тело), Дт счет расходов на проценты (проценты; контрагент-банк
// попадает в проводку, если счет ведется по контрагентам) / Кт счет оплаты (итог); нулевая часть строки не дает.
// Нарушения - как у получения кредита, а части платежа: не отрицательны, сумма больше нуля
// (error.contract_loan_payment_invalid по полю "body", "interest" или "amount"). Остаток долга проверяется при
// проведении.
func (s *Service) CreateLoanPayment(ctx context.Context,
	in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveContractOperation(ctx, "contract loan operation", func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveLoanOperationTx(ctx, tx, 0, paymentInput(in))
	})
}

// UpdateLoanPayment изменяет непроведенный платеж по кредиту (правила - как при создании; in.ContractID игнорируется).
// Проведенный - нарушение error.contract_posted; операция не платеж - error.contract_not_loan_operation; неизвестный id -
// ErrContractBatchNotFound.
func (s *Service) UpdateLoanPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractLoanPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.updateContractOperation(ctx, "contract loan operation", id, func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveLoanOperationTx(ctx, tx, id, paymentInput(in))
	})
}

// saveLoanOperationTx создает (id == 0) или изменяет операцию кредита в транзакции tx и читает результат; транзакцию
// фиксирует вызывающий. При нарушениях ничего не записано.
func saveLoanOperationTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in loanOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contract, _, vs, err := contractOperationTarget(ctx, tx, id, in.contractID, in.op,
		func(cur ledger.ContractBatch) (ledger.Violation, bool) {
			return ledger.ContractNotLoanOperation(ledger.FieldContractID, cur.Operation.ID), cur.Operation.ID != in.op
		})
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	if !contract.Kind.ID.AllowsOperation(in.op) || contract.Loan == nil {
		return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractOperationUnsupported(contract.Kind.ID, in.op)}, nil
	}
	in.dateTime = orNow(in.dateTime)
	vs = ledger.ContractOperationSaveViolations(contract, id == 0, in.op, in.dateTime, userLocation, in.inputViolations()...)
	accountID := in.accountID
	if accountID == 0 {
		accountID = contract.Loan.PaymentAccount.ID
	}
	acc, accVs, err := contractOperationAccount(ctx, tx, accountID, contract, false)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if vs = append(vs, accVs...); len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	return saveAmountOperation(ctx, tx, id, contract, in.op, in.dateTime, in.note, acc.ID, in.lines(*contract.Loan, acc.ID))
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
	return inTx(ctx, s, "loan payments calculation", func(tx *sql.Tx) (ledger.LoanSchedule, []ledger.Violation, error) {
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
		return res, nil, nil
	})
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

// insertLoanAmend вставляет новые условия кредита изменения условий id в валюте currency (contract_loan_amend).
func insertLoanAmend(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, currency ledger.CurrencyID,
	t ledger.ContractTermsInput) error {
	l := t.Loan
	if l == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_loan_amend (batch_id, kind_id, currency_id, new_rate, new_amount,
	  new_payments_count, new_repayment_kind_id, new_interest_account_id, new_payment_account_id, new_period_kind, new_day_no)
	  VALUES (?, 'loan', ?, ?, ?, ?, ?, ?, ?, ?, ?)`, int64(id), string(currency), l.Rate, int64(l.Amount), l.PaymentsCount,
		string(l.RepaymentKind), int64(l.InterestAccountID), int64(l.PaymentAccountID), string(l.PaymentRule.Period),
		l.PaymentRule.DayNo); err != nil {
		return fmt.Errorf("insert loan values of contract amendment %d: %w", id, err)
	}
	return nil
}

// setLoanAmendOld записывает (old с условиями кредита) или очищает прежние условия кредита изменения условий id.
func setLoanAmendOld(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, old *ledger.ContractTerms) error {
	// Без прежних условий все восемь значений - NULL.
	args := []any{nil, nil, nil, nil, nil, nil, nil, nil, int64(id)}
	if old != nil && old.Loan != nil {
		l := old.Loan
		args = []any{l.Rate, int64(l.Amount), l.PaymentsCount, string(l.RepaymentKind), int64(l.InterestAccount.ID),
			int64(l.PaymentAccount.ID), string(l.PaymentRule.Period), l.PaymentRule.DayNo, int64(id)}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_loan_amend SET old_rate = ?, old_amount = ?, old_payments_count = ?,
	  old_repayment_kind_id = ?, old_interest_account_id = ?, old_payment_account_id = ?, old_period_kind = ?, old_day_no = ?
	  WHERE batch_id = ?`, args...); err != nil {
		return fmt.Errorf("set posting of contract amendment %d: %w", id, err)
	}
	return nil
}

// applyLoanTerms записывает условия кредита из t (если они есть) в договор id: реквизиты (кроме счета кредита) и правило периодичности
// платежа (нулевое правило - правила нет; диапазон уведомления прежнего правила сохраняется).
func applyLoanTerms(ctx context.Context, tx *sql.Tx, id ledger.ContractID, t ledger.ContractTerms) error {
	if t.Loan == nil {
		return nil
	}
	l := *t.Loan
	if _, err := tx.ExecContext(ctx, `UPDATE contract_loan SET rate = ?, amount = ?, payments_count = ?, repayment_kind_id = ?,
	  interest_account_id = ?, payment_account_id = ? WHERE contract_id = ?`, l.Rate, int64(l.Amount), l.PaymentsCount,
		string(l.RepaymentKind), int64(l.InterestAccount.ID), int64(l.PaymentAccount.ID), int64(id)); err != nil {
		return fmt.Errorf("set loan terms of contract %d: %w", id, err)
	}
	// Диапазон уведомления - не условие договора: прежнее значение правила сохраняется, у нового правила - по умолчанию.
	var notify sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT notify_days FROM contract_remind_rule WHERE contract_id = ? AND operation_id = 'payment'
	  ORDER BY id LIMIT 1`, int64(id)).Scan(&notify)
	had := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read payment rule of contract %d: %w", id, err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM contract_remind_rule WHERE contract_id = ? AND operation_id = 'payment'`,
		int64(id)); err != nil {
		return fmt.Errorf("delete payment rule of contract %d: %w", id, err)
	}
	if l.PaymentRule.Period == "" {
		return nil
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO contract_remind_rule (contract_id, kind_id, operation_id, period_kind, day_no)
	  VALUES (?, 'loan', 'payment', ?, ?)`, int64(id), string(l.PaymentRule.Period), l.PaymentRule.DayNo); err != nil {
		return fmt.Errorf("insert payment rule of contract %d: %w", id, err)
	}
	if had {
		if _, err = tx.ExecContext(ctx, `UPDATE contract_remind_rule SET notify_days = ? WHERE contract_id = ? AND operation_id = 'payment'`,
			notify, int64(id)); err != nil {
			return fmt.Errorf("keep notify days of payment rule of contract %d: %w", id, err)
		}
	}
	return nil
}

// loadLoanAmends читает значения изменений условий кредита (условие in над contract_loan_amend x) в значения операций,
// которые возвращает amend.
func loadLoanAmends(ctx context.Context, q rowsQueryer, in string, args []any,
	amend func(ledger.ContractBatchID) (*ledger.ContractAmend, error)) error {
	err := scanRows(ctx, q, `SELECT x.batch_id, x.new_rate, ifnull(x.old_rate, 0), x.new_amount, ifnull(x.old_amount, 0),
		x.new_payments_count, ifnull(x.old_payments_count, 0), x.new_repayment_kind_id, ifnull(x.old_repayment_kind_id, ''),
		x.new_period_kind, x.new_day_no, ifnull(x.old_period_kind, ''), ifnull(x.old_day_no, 0),
		`+accountColsOf("ni")+`, `+accountColsOf("oi")+`, `+accountColsOf("np")+`, `+accountColsOf("op")+`
		FROM contract_loan_amend x`+accountJoinOf("ni", "x.new_interest_account_id")+accountJoinOf("oi", "x.old_interest_account_id")+
		accountJoinOf("np", "x.new_payment_account_id")+accountJoinOf("op", "x.old_payment_account_id")+in, args,
		func(scan func(...any) error) error {
			var (
				id               ledger.ContractBatchID
				nl, ol           ledger.ContractLoanTerms
				nk, ok, np, op   string
				ni, oi, npa, opa inventAccountColumns
			)
			dst := []any{&id, &nl.Rate, &ol.Rate, &nl.Amount, &ol.Amount, &nl.PaymentsCount, &ol.PaymentsCount, &nk, &ok,
				&np, &nl.PaymentRule.DayNo, &op, &ol.PaymentRule.DayNo}
			for _, c := range []*inventAccountColumns{&ni, &oi, &npa, &opa} {
				dst = append(dst, c.dest()...)
			}
			if err := scan(dst...); err != nil {
				return err
			}
			a, err := amend(id)
			if err != nil {
				return err
			}
			nl.RepaymentKind, ol.RepaymentKind = ledger.ContractRepaymentKindID(nk), ledger.ContractRepaymentKindID(ok)
			nl.PaymentRule.Period, ol.PaymentRule.Period = ledger.RemindPeriod(np), ledger.RemindPeriod(op)
			nl.InterestAccount, nl.PaymentAccount = ni.value(), npa.value()
			ol.InterestAccount, ol.PaymentAccount = oi.value(), opa.value()
			a.New.Loan = &nl
			if a.Old != nil {
				a.Old.Loan = &ol
			}
			return nil
		})
	if err != nil {
		return fmt.Errorf("list loan amendments: %w", err)
	}
	return nil
}
