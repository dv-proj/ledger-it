package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// CreateOtherPayment добавляет непроведенный прочий платеж (комиссии, пени, штрафы) по открытому договору, вид которого
// его допускает, в одной транзакции. Сохраняются шапка (счет оплаты - contract_batch.account_id) и две строки
// (ledger.ContractOtherPaymentLines: Дт счет расхода / Кт счет оплаты) с контрагентом договора (банком); в проводку он
// попадает только по счету, который ведется по контрагентам. Счет оплаты по умолчанию - Contract.OtherPaymentDefaultAccount
// (у вклада - счет зачисления, у кредита - счет оплаты; у договора с поставщиком его нет, а счет расхода по умолчанию -
// счет издержек договора). Нарушения: момент (error.contract_date_invalid) и его границы
// (error.contract_date_out_of_range), сумма (error.contract_amount_invalid), счет расхода не выбран
// (error.contract_expense_account_required) или совпадает со счетом оплаты
// (error.contract_expense_account_same_as_payment), вид договора не допускает операцию
// (error.contract_operation_unsupported), договор не открыт (error.contract_not_open), счет не найден, виртуальный или
// торговый, в другой валюте либо совпадает со счетом вклада или кредита (остаток прочий платеж не меняет). При нарушениях
// ничего не сохраняется; неизвестный договор - ErrContractNotFound.
func (s *Service) CreateOtherPayment(ctx context.Context,
	in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveOtherPayment(ctx, 0, in)
}

// UpdateOtherPayment изменяет непроведенный прочий платеж (правила - как при создании; in.ContractID игнорируется).
// Проведенный менять нельзя - нарушение error.contract_posted; операция не прочий платеж -
// error.contract_not_other_payment; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdateOtherPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.saveOtherPayment(ctx, id, in)
}

// saveOtherPayment создает (id == 0) или изменяет прочий платеж в одной транзакции.
func (s *Service) saveOtherPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("begin contract other payment save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := saveOtherPaymentTx(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("commit contract other payment save: %w", err)
	}
	return saved, nil, nil
}

// saveOtherPaymentTx создает (id == 0) или изменяет прочий платеж в транзакции tx и читает результат; транзакцию
// фиксирует вызывающий. При нарушениях ничего не записано.
func saveOtherPaymentTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contractID := in.ContractID
	if id != 0 {
		cur, err := getContractBatch(ctx, tx, id)
		if err != nil {
			return ledger.ContractBatch{}, nil, err
		}
		switch {
		case cur.Operation.ID != ledger.ContractOpOtherPayment:
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractNotOtherPayment(id)}, nil
		case cur.Posted:
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractPosted(id)}, nil
		}
		contractID = cur.ContractID
	}
	contract, err := getContract(ctx, tx, contractID)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	op := ledger.ContractOpOtherPayment
	if !contract.Kind.ID.AllowsOperation(op) {
		return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractOperationUnsupported(contract.Kind.ID, op)}, nil
	}
	var vs []ledger.Violation
	if id == 0 && contract.State.ID != ledger.ContractOpen {
		vs = append(vs, ledger.ContractNotOpen(contract.ID))
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	if in.ExpenseAccountID == 0 {
		in.ExpenseAccountID = contract.OtherPaymentDefaultExpense()
	}
	vs = append(vs, ledger.ContractOtherPaymentInputViolations(in)...)
	if ledger.ValidDateTime(in.DateTime) {
		vs = append(vs, ledger.ContractDateRangeViolations(contract, op, in.DateTime, userLocation)...)
	}
	expense, payment, accVs, err := otherPaymentAccounts(ctx, tx, contract, in)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if vs = append(vs, accVs...); len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	if id == 0 {
		id, err = insertContractBatch(ctx, tx, contract, op, in.DateTime, in.Note, payment)
	} else {
		err = updateContractBatch(ctx, tx, id, in.DateTime, in.Note, payment)
	}
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = insertAmountLines(ctx, tx, id, contract, ledger.ContractOtherPaymentLines(expense, payment, in.Amount)); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	saved, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	return saved, nil, nil
}

// otherPaymentAccounts проверяет счета прочего платежа in договора contract и возвращает их id: счет расхода (выбран
// пользователем) и счет оплаты (0 - счет по умолчанию). Счета существуют, пригодны, в валюте договора, не совпадают
// между собой и со счетом остатка договора (счетом вклада или кредита).
func otherPaymentAccounts(ctx context.Context, q queryer, contract ledger.Contract,
	in ledger.ContractOtherPaymentInput) (expense, payment ledger.AccountID, vs []ledger.Violation, err error) {
	payID := in.AccountID
	if payID == 0 {
		payID = contract.OtherPaymentDefaultAccount()
	}
	if payID == 0 {
		vs = append(vs, ledger.ContractAccountRequired())
	}
	pay, payVs, err := checkedContractAccount(ctx, q, ledger.FieldContractAccount, payID, contract)
	if err != nil {
		return 0, 0, nil, err
	}
	exp, expVs, err := checkedContractAccount(ctx, q, ledger.FieldContractExpenseAccount, in.ExpenseAccountID, contract)
	if err != nil {
		return 0, 0, nil, err
	}
	vs = append(append(vs, payVs...), expVs...)
	if balance := contract.BalanceAccount(); balance != 0 {
		if pay.ID == balance {
			vs = append(vs, ledger.ContractAccountSameAsBalance(contract, ledger.FieldContractAccount, pay.ID))
		}
		if exp.ID == balance {
			vs = append(vs, ledger.ContractAccountSameAsBalance(contract, ledger.FieldContractExpenseAccount, exp.ID))
		}
	}
	if exp.ID != 0 && exp.ID == pay.ID {
		vs = append(vs, ledger.ContractExpenseSameAsPayment(exp.ID))
	}
	return exp.ID, pay.ID, vs, nil
}
