package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// CreateDepositOperation добавляет неразнесенную операцию вклада (пополнение, снятие или начисление процентов) по
// открытому договору вида «Вклад» в одной транзакции. Сохраняются шапка и две строки (ledger.ContractDepositLines):
// счета копируются в строки при сохранении, контрагент строк - контрагент договора (банк); в проводку он попадает только по
// счету, который ведется по контрагентам. Нарушения: момент (error.contract_date_invalid) и его границы
// (error.contract_date_out_of_range), сумма (error.contract_amount_invalid), операция не вклада
// (error.contract_not_deposit_operation), вид договора не допускает операцию (error.contract_operation_unsupported),
// договор не открыт (error.contract_not_open), счет не задан, не найден, виртуальный или торговый, в другой валюте либо
// совпадает со счетом вклада; при нарушениях ничего не сохраняется. Неизвестный договор - ErrContractNotFound.
func (s *Service) CreateDepositOperation(ctx context.Context,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveContractOperation(ctx, "contract deposit operation", func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveDepositOperationTx(ctx, tx, 0, in)
	})
}

// UpdateDepositOperation изменяет неразнесенную операцию вклада (правила - как при создании; in.ContractID и in.Operation
// игнорируются, строки пересоздаются по текущим параметрам вклада). Проведенную менять нельзя - нарушение
// error.contract_posted; операция не вклада - error.contract_not_deposit_operation; неизвестный id -
// ErrContractBatchNotFound.
func (s *Service) UpdateDepositOperation(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.updateContractOperation(ctx, "contract deposit operation", id,
		func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
			return saveDepositOperationTx(ctx, tx, id, in)
		})
}

// saveDepositOperationTx создает (id == 0) или изменяет операцию вклада в транзакции tx и читает результат;
// транзакцию фиксирует вызывающий. При нарушениях ничего не записано.
func saveDepositOperationTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contract, op, vs, err := contractOperationTarget(ctx, tx, id, in.ContractID, in.Operation,
		func(cur ledger.ContractBatch) (ledger.Violation, bool) {
			return ledger.ContractNotDepositOperation(ledger.FieldContractID, cur.Operation.ID), !cur.Operation.ID.IsDepositOperation()
		})
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	switch {
	case !op.IsDepositOperation():
		vs = append(vs, ledger.ContractNotDepositOperation(ledger.FieldContractOperation, op))
	case !contract.Kind.ID.AllowsOperation(op) || contract.Deposit == nil:
		vs = append(vs, ledger.ContractOperationUnsupported(contract.Kind.ID, op))
	}
	in.DateTime = orNow(in.DateTime)
	vs = append(vs, ledger.ContractOperationSaveViolations(contract, id == 0 && len(vs) == 0, op, in.DateTime, userLocation,
		ledger.ContractDepositOperationInputViolations(in)...)...)
	if contract.Deposit == nil || !op.IsDepositOperation() {
		return ledger.ContractBatch{}, vs, nil
	}
	accountID := in.AccountID
	if accountID == 0 {
		accountID = contract.Deposit.DefaultAccount(op)
	}
	acc, accVs, err := contractOperationAccount(ctx, tx, accountID, contract, true)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if vs = append(vs, accVs...); len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	return saveAmountOperation(ctx, tx, id, contract, op, in.DateTime, in.Note, acc.ID,
		ledger.ContractDepositLines(*contract.Deposit, op, acc.ID, in.Amount))
}

// insertAmountLines вставляет строки lines операции с одной суммой id договора c (операции вклада, прочего платежа) по
// порядку; контрагент строк - контрагент договора (банк), в проводку он попадает только по счету, который ведется по
// контрагентам.
func insertAmountLines(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, c ledger.Contract,
	lines []ledger.ContractDepositLine) error {
	for i, l := range lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contract_trans (batch_id, currency_id, account_id, counterparty_id, amount,
		  line_no) VALUES (?, ?, ?, ?, ?, ?)`, int64(id), string(c.Currency.ID), int64(l.AccountID),
			nullableID(int64(c.Counterparty.ID)), int64(l.Amount), i); err != nil {
			return fmt.Errorf("insert line %d of contract operation %d: %w", i, id, err)
		}
	}
	return nil
}

// postAmountOperation разносит операцию вклада или кредита либо прочий платеж cur в транзакции tx (см.
// PostContractBatch): договор открыт, строки на месте; у кредита сумма получений не больше суммы кредита и тело платежа
// не больше долга (ledger.ContractLoanPostViolations), остаток вклада и долг после проведения не отрицательны (прочий
// платеж их не меняет); в главную книгу уходит по проводке на строку.
func postAmountOperation(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch, contract ledger.Contract) ([]ledger.Violation, error) {
	vs := ledger.ContractDepositPostViolations(contract, cur)
	var loanVs []ledger.Violation
	if contract.Loan != nil && cur.Operation.ID.IsLoanOperation() {
		drawn, _, err := postedLoanTotals(ctx, tx, contract.ID)
		if err != nil {
			return nil, err
		}
		loanVs = ledger.ContractLoanPostViolations(contract, cur, drawn)
	}
	if len(loanVs) == 0 {
		loanVs = ledger.ContractBalanceViolations(contract, contract.Balance+contract.BalanceEffect(cur))
	}
	if vs = append(vs, loanVs...); len(vs) > 0 {
		return vs, nil
	}
	return postContractLedger(ctx, tx, cur, contract, func(required map[ledger.AccountID]bool) []ledger.BatchLineInput {
		return ledger.ContractDepositLinesForLedger(contract, cur, required)
	})
}

// insertDepositAmend вставляет новые условия вклада изменения условий id в валюте currency (contract_deposit_amend).
func insertDepositAmend(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, currency ledger.CurrencyID,
	t ledger.ContractTermsInput) error {
	d := t.Deposit
	if d == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_deposit_amend (batch_id, kind_id, currency_id, new_rate,
	  new_capitalization, new_interest_account_id, new_payout_account_id) VALUES (?, 'deposit', ?, ?, ?, ?, ?)`, int64(id),
		string(currency), d.Rate, d.Capitalization, int64(d.InterestAccountID), int64(d.PayoutAccountID)); err != nil {
		return fmt.Errorf("insert deposit values of contract amendment %d: %w", id, err)
	}
	return nil
}

// setDepositAmendOld записывает (old с условиями вклада) или очищает прежние условия вклада изменения условий id.
func setDepositAmendOld(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, old *ledger.ContractTerms) error {
	var rate, capitalization, interest, payout any
	if old != nil && old.Deposit != nil {
		d := old.Deposit
		rate, capitalization, interest, payout = d.Rate, d.Capitalization, int64(d.InterestAccount.ID), int64(d.PayoutAccount.ID)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_deposit_amend SET old_rate = ?, old_capitalization = ?,
	  old_interest_account_id = ?, old_payout_account_id = ? WHERE batch_id = ?`,
		rate, capitalization, interest, payout, int64(id)); err != nil {
		return fmt.Errorf("set posting of contract amendment %d: %w", id, err)
	}
	return nil
}

// applyDepositTerms записывает условия вклада из t (если они есть) в договор id (contract_deposit).
func applyDepositTerms(ctx context.Context, tx *sql.Tx, id ledger.ContractID, t ledger.ContractTerms) error {
	d := t.Deposit
	if d == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_deposit SET rate = ?, capitalization = ?, interest_account_id = ?,
	  payout_account_id = ? WHERE contract_id = ?`, d.Rate, d.Capitalization, int64(d.InterestAccount.ID),
		int64(d.PayoutAccount.ID), int64(id)); err != nil {
		return fmt.Errorf("set deposit terms of contract %d: %w", id, err)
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
