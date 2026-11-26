package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// CreateDepositOperation добавляет неразнесенную операцию вклада (пополнение, снятие или начисление процентов) по
// открытому договору вида «Банковский вклад» в одной транзакции. Сохраняются шапка и две строки (ledger.ContractDepositLines):
// счета копируются в строки при сохранении, контрагент строк - контрагент договора (банк); в проводку он попадает только по
// счету, который ведется по контрагентам. Нарушения: момент (error.contract_date_invalid) и его границы
// (error.contract_date_out_of_range), сумма (error.contract_amount_invalid), операция не вклада
// (error.contract_not_deposit_operation), вид договора не допускает операцию (error.contract_operation_unsupported),
// договор не открыт (error.contract_not_open), счет не задан, не найден, виртуальный или торговый, в другой валюте либо
// совпадает со счетом вклада; при нарушениях ничего не сохраняется. Неизвестный договор - ErrContractNotFound.
func (s *Service) CreateDepositOperation(ctx context.Context,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveDepositOperation(ctx, 0, in)
}

// UpdateDepositOperation изменяет неразнесенную операцию вклада (правила - как при создании; in.ContractID и in.Operation
// игнорируются, строки пересоздаются по текущим параметрам вклада). Проведенную менять нельзя - нарушение
// error.contract_posted; операция не вклада - error.contract_not_deposit_operation; неизвестный id -
// ErrContractBatchNotFound.
func (s *Service) UpdateDepositOperation(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.saveDepositOperation(ctx, id, in)
}

// saveDepositOperation создает (id == 0) или изменяет операцию вклада в одной транзакции.
func (s *Service) saveDepositOperation(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("begin contract deposit operation save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := saveDepositOperationTx(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("commit contract deposit operation save: %w", err)
	}
	return saved, nil, nil
}

// saveDepositOperationTx создает (id == 0) или изменяет операцию вклада в транзакции tx и читает результат;
// транзакцию фиксирует вызывающий. При нарушениях ничего не записано.
func saveDepositOperationTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractDepositOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contract, op, headVs, err := depositOperationTarget(ctx, tx, id, in)
	if err != nil || len(headVs) > 0 {
		return ledger.ContractBatch{}, headVs, err
	}
	var vs []ledger.Violation
	switch {
	case !op.IsDepositOperation():
		vs = append(vs, ledger.ContractNotDepositOperation(ledger.FieldContractOperation, op))
	case !contract.Kind.ID.AllowsOperation(op) || contract.Deposit == nil:
		vs = append(vs, ledger.ContractOperationUnsupported(contract.Kind.ID, op))
	case id == 0 && contract.State.ID != ledger.ContractOpen:
		vs = append(vs, ledger.ContractNotOpen(contract.ID))
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	vs = append(vs, ledger.ContractDepositOperationInputViolations(in)...)
	if ledger.ValidDateTime(in.DateTime) {
		vs = append(vs, ledger.ContractDateRangeViolations(contract, op, in.DateTime, userLocation)...)
	}
	if contract.Deposit == nil || !op.IsDepositOperation() {
		return ledger.ContractBatch{}, vs, nil
	}
	acc, accVs, err := depositOperationAccount(ctx, tx, contract, op, in.AccountID)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if vs = append(vs, accVs...); len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	if id == 0 {
		id, err = insertContractBatch(ctx, tx, contract, op, in.DateTime, in.Note, acc.ID)
	} else {
		err = updateContractBatch(ctx, tx, id, in.DateTime, in.Note, acc.ID)
	}
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = insertAmountLines(ctx, tx, id, contract, ledger.ContractDepositLines(*contract.Deposit, op, acc.ID, in.Amount)); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	saved, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	return saved, nil, nil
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

// depositOperationTarget возвращает договор и операцию сохраняемой операции вклада: у новой (id == 0) - из in, у
// существующей - ее. Если существующая операция не вклада или проведена - возвращает нарушение.
func depositOperationTarget(ctx context.Context, q dbReader, id ledger.ContractBatchID,
	in ledger.ContractDepositOperationInput) (ledger.Contract, ledger.ContractOperationID, []ledger.Violation, error) {
	contractID, op := in.ContractID, in.Operation
	if id != 0 {
		cur, err := getContractBatch(ctx, q, id)
		if err != nil {
			return ledger.Contract{}, "", nil, err
		}
		switch {
		case !cur.Operation.ID.IsDepositOperation():
			return ledger.Contract{}, "", []ledger.Violation{ledger.ContractNotDepositOperation(ledger.FieldContractID, cur.Operation.ID)}, nil
		case cur.Posted:
			return ledger.Contract{}, "", []ledger.Violation{ledger.ContractPosted(id)}, nil
		}
		contractID, op = cur.ContractID, cur.Operation.ID
	}
	c, err := getContract(ctx, q, contractID)
	return c, op, nil, err
}

// depositOperationAccount проверяет счет-корреспондент операции вклада op договора contract (0 - счет из параметров
// вклада): счет задан, существует, пригоден, в валюте договора и не совпадает со счетом вклада.
func depositOperationAccount(ctx context.Context, q queryer, contract ledger.Contract, op ledger.ContractOperationID,
	accountID ledger.AccountID) (ledger.InventAccount, []ledger.Violation, error) {
	if accountID == 0 {
		accountID = contract.Deposit.DefaultAccount(op)
	}
	if accountID == 0 {
		return ledger.InventAccount{}, []ledger.Violation{ledger.ContractAccountRequired()}, nil
	}
	acc, vs, err := checkedContractAccount(ctx, q, ledger.FieldContractAccount, accountID, contract)
	if err != nil || len(vs) > 0 {
		return acc, vs, err
	}
	if acc.ID == contract.Deposit.DepositAccount.ID {
		return ledger.InventAccount{}, []ledger.Violation{ledger.ContractAccountSameAsDeposit(acc.ID)}, nil
	}
	return acc, nil, nil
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

// amountUnpostViolations проверяет отмену проведения операции вклада или кредита либо прочего платежа cur: у закрытого
// договора она запрещена (сначала отменить закрытие), остаток вклада и долг после отмены не должны быть отрицательными,
// а долг возобновляемой линии, если растет (отмена платежа), - больше лимита.
func amountUnpostViolations(cur ledger.ContractBatch, contract ledger.Contract) []ledger.Violation {
	if contract.State.ID == ledger.ContractClosed {
		return []ledger.Violation{ledger.ContractIsClosed(contract.ID)}
	}
	after := contract.Balance - contract.BalanceEffect(cur)
	return append(ledger.ContractBalanceViolations(contract, after),
		ledger.ContractLoanLimitViolations(contract, ledger.FieldContractID, after)...)
}
