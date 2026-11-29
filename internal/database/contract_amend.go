package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// CreateContractAmend добавляет непроведенное изменение условий открытого договора в одной транзакции: шапку без строк
// и новые значения условий (contract_amend и таблица вида договора). Блок условий вида договора, не заданный в
// in.Terms, заполняется текущими значениями. Нарушения: момент (error.contract_date_invalid) и его границы
// (error.contract_date_out_of_range), вид договора не допускает операцию (error.contract_operation_unsupported), договор
// не открыт (error.contract_not_open), новые значения - как в диалоге договора (дата окончания и ее порядок, не раньше
// последней проведенной операции - error.contract_date_end_before_operations, ставка, счета, оклад). При нарушениях
// ничего не сохраняется; неизвестный договор - ErrContractNotFound.
func (s *Service) CreateContractAmend(ctx context.Context, in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveContractAmend(ctx, 0, in)
}

// UpdateContractAmend изменяет непроведенное изменение условий (правила - как при создании; in.ContractID
// игнорируется). Проведенное менять нельзя - нарушение error.contract_posted; операция не изменение условий -
// error.contract_not_amend; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdateContractAmend(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.saveContractAmend(ctx, id, in)
}

// saveContractAmend создает (id == 0) или изменяет изменение условий в одной транзакции и читает результат.
func (s *Service) saveContractAmend(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("begin contract amendment save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := saveContractAmendTx(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("commit contract amendment save: %w", err)
	}
	return saved, nil, nil
}

// saveContractAmendTx создает (id == 0) или изменяет изменение условий в транзакции tx и читает результат; транзакцию
// фиксирует вызывающий. При нарушениях ничего не записано.
func saveContractAmendTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractAmendInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contractID := in.ContractID
	if id != 0 {
		cur, err := getContractBatch(ctx, tx, id)
		if err != nil {
			return ledger.ContractBatch{}, nil, err
		}
		switch {
		case cur.Operation.ID != ledger.ContractOpAmend:
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractNotAmend(id)}, nil
		case cur.Posted:
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractPosted(id)}, nil
		}
		contractID = cur.ContractID
	}
	contract, err := getContract(ctx, tx, contractID)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	var vs []ledger.Violation
	switch {
	case !contract.Kind.ID.AllowsOperation(ledger.ContractOpAmend):
		vs = append(vs, ledger.ContractOperationUnsupported(contract.Kind.ID, ledger.ContractOpAmend))
	case id == 0 && contract.State.ID != ledger.ContractOpen:
		vs = append(vs, ledger.ContractNotOpen(contract.ID))
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	terms := in.Terms.Completed(contract)
	if ledger.ValidDateTime(in.DateTime) {
		vs = append(vs, ledger.ContractDateRangeViolations(contract, ledger.ContractOpAmend, in.DateTime, userLocation)...)
	}
	termVs, err := amendTermsViolations(ctx, tx, contract, in.DateTime, terms)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if vs = append(vs, termVs...); len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	if id == 0 {
		id, err = insertContractBatch(ctx, tx, contract, ledger.ContractOpAmend, in.DateTime, in.Note, 0)
	} else {
		err = rewriteAmendHeader(ctx, tx, id, in.DateTime, in.Note)
	}
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = insertAmendValues(ctx, tx, id, contract, terms); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	saved, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	return saved, nil, nil
}

// amendTermsViolations проверяет новые условия terms (дополненные текущими) изменения условий с моментом dateTime
// договора c по правилам диалога договора: значения без БД (ledger.ContractAmendInputViolations), счета (существуют,
// пригодны, в валюте договора, у кредита не совпадают со счетом кредита), дату окончания не раньше последней проведенной
// операции договора, у кредита сумму и число платежей не меньше проведенных получений и платежей (у возобновляемой
// линии лимит не меньше текущего долга), у договора с поставщиком склад и строки шаблона (vendorTermsRefViolations).
func amendTermsViolations(ctx context.Context, q dbReader, c ledger.Contract, dateTime int64,
	terms ledger.ContractTermsInput) ([]ledger.Violation, error) {
	vs := ledger.ContractAmendInputViolations(c, dateTime, terms)
	_, accVs, err := resolveContractTerms(ctx, q, c, terms)
	if err != nil {
		return nil, err
	}
	if l := terms.Loan; l != nil && c.Loan != nil {
		drawn, made, terr := postedLoanTotals(ctx, q, c.ID)
		if terr != nil {
			return nil, terr
		}
		accVs = append(append(accVs, sameAsLoanViolations(c.Loan.LoanAccount.ID, []termsAccount{
			{id: l.InterestAccountID, field: ledger.FieldContractLoanInterestAccount},
			{id: l.PaymentAccountID, field: ledger.FieldContractLoanPaymentAccount}})...),
			ledger.ContractLoanTermsLimitViolations(c, *l, drawn, made)...)
	}
	if v := terms.Vendor; v != nil && c.Vendor != nil {
		refVs, verr := vendorTermsRefViolations(ctx, q, c.Currency.ID, c.Vendor.BalanceAccount.ID, *v)
		if verr != nil {
			return nil, verr
		}
		accVs = append(accVs, refVs...)
	}
	last, err := lastPostedOperationDate(ctx, q, c.ID)
	if err != nil {
		return nil, err
	}
	return append(append(vs, accVs...), ledger.ContractDateEndViolations(terms.DateEnd, last)...), nil
}

// resolveContractTerms читает счета новых условий t договора c и возвращает условия вместе с нарушениями счетов (счета
// нет, он виртуальный или торговый либо в другой валюте); у неизвестного, виртуального или торгового счета значение
// пустое.
func resolveContractTerms(ctx context.Context, q queryer, c ledger.Contract,
	t ledger.ContractTermsInput) (ledger.ContractTerms, []ledger.Violation, error) {
	var accounts []termsAccount
	if d := t.Deposit; d != nil {
		accounts = append(accounts, termsAccount{d.InterestAccountID, ledger.FieldContractInterestAccount, ledger.ContractDepositAccountUnknown},
			termsAccount{d.PayoutAccountID, ledger.FieldContractPayoutAccount, ledger.ContractDepositAccountUnknown})
	}
	if w := t.Work; w != nil {
		accounts = append(accounts, termsAccount{w.IncomeAccountID, ledger.FieldContractWorkIncomeAccount, ledger.ContractAccountUnknown})
	}
	if l := t.Loan; l != nil {
		accounts = append(accounts, termsAccount{l.InterestAccountID, ledger.FieldContractLoanInterestAccount, ledger.ContractAccountUnknown},
			termsAccount{l.PaymentAccountID, ledger.FieldContractLoanPaymentAccount, ledger.ContractAccountUnknown})
	}
	accs, vs, err := checkedTermsAccounts(ctx, q, c.Currency.ID, accounts)
	if err != nil {
		return ledger.ContractTerms{}, nil, err
	}
	res := ledger.ContractTerms{DateEnd: t.DateEnd}
	if d := t.Deposit; d != nil {
		res.Deposit = &ledger.ContractDepositTerms{Rate: d.Rate, Capitalization: d.Capitalization, InterestAccount: accs[0],
			PayoutAccount: accs[1]}
	}
	if w := t.Work; w != nil {
		res.Work = &ledger.ContractWork{Salary: w.Salary, IncomeAccount: accs[len(accs)-1]}
	}
	if l := t.Loan; l != nil {
		res.Loan = &ledger.ContractLoanTerms{Rate: l.Rate, Amount: l.Amount, PaymentsCount: l.PaymentsCount, RepaymentKind: l.RepaymentKind,
			InterestAccount: accs[len(accs)-2], PaymentAccount: accs[len(accs)-1], PaymentRule: l.PaymentRule}
	}
	if v := t.Vendor; v != nil {
		vaccs, vvs, verr := checkedTermsAccounts(ctx, q, c.Currency.ID, []termsAccount{
			{v.ExpenseAccountID, ledger.FieldContractVendorExpenseAccount, ledger.ContractAccountUnknown}})
		if verr != nil {
			return ledger.ContractTerms{}, nil, verr
		}
		vs = append(vs, vvs...)
		res.Vendor = &ledger.ContractVendorTerms{ExpenseAccount: vaccs[0], Location: ledger.LocationRef{ID: v.LocationID}}
	}
	return res, vs, nil
}

// lastPostedOperationDate возвращает местную дату (YYYYMMDD) последней проведенной операции договора id; 0 - проведенных
// операций нет.
func lastPostedOperationDate(ctx context.Context, q queryer, id ledger.ContractID) (int64, error) {
	var last sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT max(date_time) FROM contract_batch WHERE contract_id = ? AND posted = 1`,
		int64(id)).Scan(&last); err != nil {
		return 0, fmt.Errorf("read last posted operation of contract %d: %w", id, err)
	}
	if !last.Valid {
		return 0, nil
	}
	return ledger.LocalDate(last.Int64, userLocation), nil
}

// rewriteAmendHeader записывает момент и примечание непроведенного изменения условий id и удаляет его значения (их
// вставит вызывающий).
func rewriteAmendHeader(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, dateTime int64, note string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE contract_batch SET date_time = ?, note = ? WHERE id = ?`, dateTime, note,
		int64(id)); err != nil {
		return fmt.Errorf("update contract amendment %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM contract_amend WHERE batch_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete values of contract amendment %d: %w", id, err)
	}
	return nil
}

// insertAmendValues вставляет новые значения условий t изменения условий id договора c: общие (contract_amend) и своего
// вида (contract_deposit_amend, contract_work_amend, contract_loan_amend). Прежние значения пусты до проведения.
func insertAmendValues(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, c ledger.Contract,
	t ledger.ContractTermsInput) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_amend (batch_id, new_date_end) VALUES (?, ?)`, int64(id),
		nullableID(t.DateEnd)); err != nil {
		return fmt.Errorf("insert values of contract amendment %d: %w", id, err)
	}
	if d := t.Deposit; d != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contract_deposit_amend (batch_id, kind_id, currency_id, new_rate,
		  new_capitalization, new_interest_account_id, new_payout_account_id) VALUES (?, 'deposit', ?, ?, ?, ?, ?)`, int64(id),
			string(c.Currency.ID), d.Rate, d.Capitalization, int64(d.InterestAccountID), int64(d.PayoutAccountID)); err != nil {
			return fmt.Errorf("insert deposit values of contract amendment %d: %w", id, err)
		}
	}
	if w := t.Work; w != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contract_work_amend (batch_id, kind_id, currency_id, new_salary,
		  new_income_account_id) VALUES (?, 'work', ?, ?, ?)`, int64(id), string(c.Currency.ID), nullableID(int64(w.Salary)),
			nullableID(int64(w.IncomeAccountID))); err != nil {
			return fmt.Errorf("insert work values of contract amendment %d: %w", id, err)
		}
	}
	if l := t.Loan; l != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contract_loan_amend (batch_id, kind_id, currency_id, new_rate, new_amount,
		  new_payments_count, new_repayment_kind_id, new_interest_account_id, new_payment_account_id, new_period_kind, new_day_no)
		  VALUES (?, 'loan', ?, ?, ?, ?, ?, ?, ?, ?, ?)`, int64(id), string(c.Currency.ID), l.Rate, int64(l.Amount), l.PaymentsCount,
			string(l.RepaymentKind), int64(l.InterestAccountID), int64(l.PaymentAccountID), string(l.PaymentRule.Period),
			l.PaymentRule.DayNo); err != nil {
			return fmt.Errorf("insert loan values of contract amendment %d: %w", id, err)
		}
	}
	if v := t.Vendor; v != nil {
		return insertVendorAmendValues(ctx, tx, id, c.Currency.ID, *v)
	}
	return nil
}

// lastPostedAmend возвращает последнее (по моменту, затем номеру) проведенное изменение условий договора id; nil - их нет.
func lastPostedAmend(ctx context.Context, q dbReader, id ledger.ContractID) (*ledger.ContractBatch, error) {
	list, err := loadContractBatches(ctx, q, `b.contract_id = ? AND b.operation_id = 'amend' AND b.posted = 1`, int64(id))
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// changeAmendPosting проводит или отменяет проведение изменения условий cur договора contract в транзакции tx.
//
// Проведение: договор открыт, операция позже последнего проведенного изменения условий
// (error.contract_amend_before_last), новые значения отличаются от текущих (error.contract_amend_no_changes) и проходят
// проверки диалога договора, а договор с новыми условиями - все правила сохранения договора (contractCheckViolations,
// включая предупреждения); текущие условия записываются в прежние значения операции, а договор получает новые.
//
// Отмена: только у последнего проведенного изменения условий (error.contract_amend_not_last) и не у закрытого договора
// (error.contract_closed); условия договора возвращаются из прежних значений, прежние значения очищаются.
func changeAmendPosting(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch, contract ledger.Contract,
	post bool) ([]ledger.Violation, error) {
	if cur.Amend == nil {
		return nil, fmt.Errorf("contract amendment %d has no values", cur.ID)
	}
	last, err := lastPostedAmend(ctx, tx, contract.ID)
	if err != nil {
		return nil, err
	}
	if !post {
		return unpostAmend(ctx, tx, cur, contract, last)
	}
	vs := ledger.ContractAmendPostViolations(contract, cur, last)
	termVs, err := amendTermsViolations(ctx, tx, contract, cur.DateTime, cur.Amend.New.Input())
	if err != nil {
		return nil, err
	}
	// Договор с новыми условиями проверяется всеми правилами сохранения, как при открытии.
	fullVs, err := contractCheckViolations(ctx, tx, contract.ID, contract.Input().WithTerms(cur.Amend.New.Input()))
	if err != nil {
		return nil, err
	}
	if vs = ledger.UniqueViolations(append(append(vs, termVs...), fullVs...)); len(vs) > 0 {
		return vs, nil
	}
	old := contract.Terms()
	if err = setAmendPosted(ctx, tx, cur.ID, &old); err != nil {
		return nil, err
	}
	return nil, applyContractTerms(ctx, tx, contract.ID, cur.Amend.New)
}

// unpostAmend отменяет проведение изменения условий cur договора contract (last - последнее проведенное изменение
// условий договора); см. changeAmendPosting.
func unpostAmend(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch, contract ledger.Contract,
	last *ledger.ContractBatch) ([]ledger.Violation, error) {
	switch {
	case contract.State.ID == ledger.ContractClosed:
		return []ledger.Violation{ledger.ContractIsClosed(contract.ID)}, nil
	case last == nil || last.ID != cur.ID:
		lastID := ledger.ContractBatchID(0)
		if last != nil {
			lastID = last.ID
		}
		return []ledger.Violation{ledger.ContractAmendNotLast(cur.ID, lastID)}, nil
	case cur.Amend.Old == nil:
		return nil, fmt.Errorf("posted contract amendment %d has no previous values", cur.ID)
	}
	if err := applyContractTerms(ctx, tx, contract.ID, *cur.Amend.Old); err != nil {
		return nil, err
	}
	return nil, setAmendPosted(ctx, tx, cur.ID, nil)
}

// setAmendPosted проставляет (old != nil) или снимает признак проведения изменения условий id вместе с прежними
// значениями условий old (при снятии они очищаются); выполняется с признаком обхода ledger_auto_bypass.
func setAmendPosted(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, old *ledger.ContractTerms) error {
	var (
		posted                           = 0
		dateEnd, rate, capitalization    any
		interest, payout, salary, income any
		loan                             = make([]any, 8)
	)
	if old != nil {
		posted, dateEnd = 1, nullableID(old.DateEnd)
		if d := old.Deposit; d != nil {
			rate, capitalization, interest, payout = d.Rate, d.Capitalization, int64(d.InterestAccount.ID), int64(d.PayoutAccount.ID)
		}
		if w := old.Work; w != nil {
			salary, income = nullableID(int64(w.Salary)), nullableID(int64(w.IncomeAccount.ID))
		}
		if l := old.Loan; l != nil {
			loan = []any{l.Rate, int64(l.Amount), l.PaymentsCount, string(l.RepaymentKind), int64(l.InterestAccount.ID),
				int64(l.PaymentAccount.ID), string(l.PaymentRule.Period), l.PaymentRule.DayNo}
		}
	}
	return withAutoBypass(ctx, tx, func() error {
		// Прежние значения договора с поставщиком записываются до признака проведения: строки шаблона проведенной
		// операции не добавляются.
		if err := setVendorAmendOld(ctx, tx, id, old); err != nil {
			return err
		}
		for _, u := range []struct {
			query string
			args  []any
		}{
			{`UPDATE contract_amend SET old_date_end = ? WHERE batch_id = ?`, []any{dateEnd, int64(id)}},
			{`UPDATE contract_deposit_amend SET old_rate = ?, old_capitalization = ?, old_interest_account_id = ?,
			  old_payout_account_id = ? WHERE batch_id = ?`, []any{rate, capitalization, interest, payout, int64(id)}},
			{`UPDATE contract_work_amend SET old_salary = ?, old_income_account_id = ? WHERE batch_id = ?`,
				[]any{salary, income, int64(id)}},
			{`UPDATE contract_loan_amend SET old_rate = ?, old_amount = ?, old_payments_count = ?, old_repayment_kind_id = ?,
			  old_interest_account_id = ?, old_payment_account_id = ?, old_period_kind = ?, old_day_no = ? WHERE batch_id = ?`,
				append(loan, int64(id))},
			{`UPDATE contract_batch SET posted = ? WHERE id = ?`, []any{posted, int64(id)}},
		} {
			if _, err := tx.ExecContext(ctx, u.query, u.args...); err != nil {
				return fmt.Errorf("set posting of contract amendment %d: %w", id, err)
			}
		}
		return nil
	})
}

// applyContractTerms записывает условия t в договор id: дату окончания и условия своего вида (contract_deposit,
// contract_work, contract_loan; у кредита еще заменяет правило периодичности платежа - правило напоминаний операции
// «Платеж»).
func applyContractTerms(ctx context.Context, tx *sql.Tx, id ledger.ContractID, t ledger.ContractTerms) error {
	if _, err := tx.ExecContext(ctx, `UPDATE contract_table SET date_end = ? WHERE id = ?`, nullableID(t.DateEnd), int64(id)); err != nil {
		return fmt.Errorf("set end date of contract %d: %w", id, err)
	}
	if d := t.Deposit; d != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE contract_deposit SET rate = ?, capitalization = ?, interest_account_id = ?,
		  payout_account_id = ? WHERE contract_id = ?`, d.Rate, d.Capitalization, int64(d.InterestAccount.ID),
			int64(d.PayoutAccount.ID), int64(id)); err != nil {
			return fmt.Errorf("set deposit terms of contract %d: %w", id, err)
		}
	}
	if w := t.Work; w != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE contract_work SET salary = ?, income_account_id = ? WHERE contract_id = ?`,
			nullableID(int64(w.Salary)), nullableID(int64(w.IncomeAccount.ID)), int64(id)); err != nil {
			return fmt.Errorf("set work terms of contract %d: %w", id, err)
		}
	}
	if l := t.Loan; l != nil {
		return applyLoanTerms(ctx, tx, id, *l)
	}
	if v := t.Vendor; v != nil {
		return applyVendorTerms(ctx, tx, id, *v)
	}
	return nil
}

// applyLoanTerms записывает условия кредита l в договор id: реквизиты (кроме счета кредита) и правило периодичности
// платежа (нулевое правило - правила нет).
func applyLoanTerms(ctx context.Context, tx *sql.Tx, id ledger.ContractID, l ledger.ContractLoanTerms) error {
	if _, err := tx.ExecContext(ctx, `UPDATE contract_loan SET rate = ?, amount = ?, payments_count = ?, repayment_kind_id = ?,
	  interest_account_id = ?, payment_account_id = ? WHERE contract_id = ?`, l.Rate, int64(l.Amount), l.PaymentsCount,
		string(l.RepaymentKind), int64(l.InterestAccount.ID), int64(l.PaymentAccount.ID), int64(id)); err != nil {
		return fmt.Errorf("set loan terms of contract %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM contract_remind_rule WHERE contract_id = ? AND operation_id = 'payment'`,
		int64(id)); err != nil {
		return fmt.Errorf("delete payment rule of contract %d: %w", id, err)
	}
	if l.PaymentRule.Period == "" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_remind_rule (contract_id, kind_id, operation_id, period_kind, day_no)
	  VALUES (?, 'loan', 'payment', ?, ?)`, int64(id), string(l.PaymentRule.Period), l.PaymentRule.DayNo); err != nil {
		return fmt.Errorf("insert payment rule of contract %d: %w", id, err)
	}
	return nil
}

// Столбцы счета (с валютой) под псевдонимом alias и его LEFT JOIN по столбцу col: у незаданного счета все NULL.
func accountColsOf(alias string) string {
	return alias + ".id, " + alias + ".full_code, " + alias + ".name, " + alias + "c.id, " + alias + "c.symbol, " + alias + "c.name, " +
		alias + "c.denom"
}

func accountJoinOf(alias, col string) string {
	return " LEFT JOIN ledger_accounts " + alias + " ON " + alias + ".id = " + col + " LEFT JOIN currency " + alias + "c ON " + alias +
		"c.id = " + alias + ".currency_id"
}

// loadContractAmends читает значения изменений условий среди операций batches (индекс по id - index), выбранных условием
// where, в их поля Amend: новые значения и (у проведенных) прежние.
func loadContractAmends(ctx context.Context, q rowsQueryer, batches []ledger.ContractBatch,
	index map[ledger.ContractBatchID]int, where string, args []any) error {
	in := ` WHERE x.batch_id IN (SELECT b.id FROM contract_batch b WHERE ` + where + `)`
	err := scanRows(ctx, q, `SELECT x.batch_id, ifnull(x.new_date_end, 0), ifnull(x.old_date_end, 0) FROM contract_amend x`+in, args,
		func(scan func(...any) error) error {
			var (
				id         ledger.ContractBatchID
				newE, oldE int64
			)
			if err := scan(&id, &newE, &oldE); err != nil {
				return err
			}
			i, ok := index[id]
			if !ok {
				return fmt.Errorf("contract amendment values refer to unexpected operation %d", id)
			}
			a := &ledger.ContractAmend{New: ledger.ContractTerms{DateEnd: newE}}
			if batches[i].Posted {
				a.Old = &ledger.ContractTerms{DateEnd: oldE}
			}
			batches[i].Amend = a
			return nil
		})
	if err != nil {
		return fmt.Errorf("list contract amendments: %w", err)
	}
	amend := func(id ledger.ContractBatchID) (*ledger.ContractAmend, error) {
		i, ok := index[id]
		if !ok || batches[i].Amend == nil {
			return nil, fmt.Errorf("contract amendment values refer to unexpected operation %d", id)
		}
		return batches[i].Amend, nil
	}
	if err = loadDepositAmends(ctx, q, in, args, amend); err != nil {
		return err
	}
	if err = loadWorkAmends(ctx, q, in, args, amend); err != nil {
		return err
	}
	if err = loadVendorAmends(ctx, q, in, args, amend); err != nil {
		return err
	}
	return loadLoanAmends(ctx, q, in, args, amend)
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

// loadDepositAmends читает значения изменений условий вклада (условие in над contract_deposit_amend x) в значения
// операций, которые возвращает amend.
func loadDepositAmends(ctx context.Context, q rowsQueryer, in string, args []any,
	amend func(ledger.ContractBatchID) (*ledger.ContractAmend, error)) error {
	err := scanRows(ctx, q, `SELECT x.batch_id, x.new_rate, ifnull(x.old_rate, 0), x.new_capitalization, ifnull(x.old_capitalization, 0),
		`+accountColsOf("ni")+`, `+accountColsOf("oi")+`, `+accountColsOf("np")+`, `+accountColsOf("op")+`
		FROM contract_deposit_amend x`+accountJoinOf("ni", "x.new_interest_account_id")+accountJoinOf("oi", "x.old_interest_account_id")+
		accountJoinOf("np", "x.new_payout_account_id")+accountJoinOf("op", "x.old_payout_account_id")+in, args,
		func(scan func(...any) error) error {
			var (
				id               ledger.ContractBatchID
				nd, od           ledger.ContractDepositTerms
				ni, oi, np, oacc inventAccountColumns
			)
			dst := []any{&id, &nd.Rate, &od.Rate, &nd.Capitalization, &od.Capitalization}
			for _, c := range []*inventAccountColumns{&ni, &oi, &np, &oacc} {
				dst = append(dst, c.dest()...)
			}
			if err := scan(dst...); err != nil {
				return err
			}
			a, err := amend(id)
			if err != nil {
				return err
			}
			nd.InterestAccount, nd.PayoutAccount = ni.value(), np.value()
			od.InterestAccount, od.PayoutAccount = oi.value(), oacc.value()
			a.New.Deposit = &nd
			if a.Old != nil {
				a.Old.Deposit = &od
			}
			return nil
		})
	if err != nil {
		return fmt.Errorf("list deposit amendments: %w", err)
	}
	return nil
}

// loadWorkAmends читает значения изменений условий трудового договора (условие in над contract_work_amend x) в
// значения операций, которые возвращает amend.
func loadWorkAmends(ctx context.Context, q rowsQueryer, in string, args []any,
	amend func(ledger.ContractBatchID) (*ledger.ContractAmend, error)) error {
	err := scanRows(ctx, q, `SELECT x.batch_id, ifnull(x.new_salary, 0), ifnull(x.old_salary, 0), `+accountColsOf("ni")+`, `+
		accountColsOf("oi")+` FROM contract_work_amend x`+accountJoinOf("ni", "x.new_income_account_id")+
		accountJoinOf("oi", "x.old_income_account_id")+in, args,
		func(scan func(...any) error) error {
			var (
				id     ledger.ContractBatchID
				nw, ow ledger.ContractWork
				ni, oi inventAccountColumns
			)
			if err := scan(append(append([]any{&id, &nw.Salary, &ow.Salary}, ni.dest()...), oi.dest()...)...); err != nil {
				return err
			}
			a, err := amend(id)
			if err != nil {
				return err
			}
			nw.IncomeAccount, ow.IncomeAccount = ni.value(), oi.value()
			a.New.Work = &nw
			if a.Old != nil {
				a.Old.Work = &ow
			}
			return nil
		})
	if err != nil {
		return fmt.Errorf("list work amendments: %w", err)
	}
	return nil
}

// scanRows выполняет запрос query и передает каждую строку в row (scan - Scan текущей строки).
func scanRows(ctx context.Context, q rowsQueryer, query string, args []any, row func(scan func(...any) error) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err = row(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}
