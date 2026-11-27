package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// CreateStateOperation добавляет непроведенную операцию открытия или закрытия договора (in.Operation - open или
// close) в одной транзакции. Договор при этом не меняется: состояние переводит проведение операции
// (PostContractBatch). Нарушения: момент (error.contract_date_invalid), операция не открытие и не закрытие
// (error.contract_not_state_operation), вид договора не допускает операцию (error.contract_operation_unsupported);
// при нарушениях ничего не сохраняется. Неизвестный договор - ErrContractNotFound.
func (s *Service) CreateStateOperation(ctx context.Context,
	in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveStateOperation(ctx, 0, in)
}

// UpdateStateOperation изменяет момент и примечание непроведенной операции открытия или закрытия (in.ContractID и
// in.Operation игнорируются). Проведенную менять нельзя - нарушение error.contract_posted; операция не открытие и не
// закрытие - error.contract_not_state_operation; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdateStateOperation(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.saveStateOperation(ctx, id, in)
}

// saveStateOperation создает (id == 0) или изменяет операцию открытия или закрытия в одной транзакции и читает результат.
func (s *Service) saveStateOperation(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("begin contract state operation save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := saveStateOperationTx(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("commit contract state operation save: %w", err)
	}
	return saved, nil, nil
}

// saveStateOperationTx создает (id == 0) или изменяет операцию открытия или закрытия в транзакции tx и читает
// результат; транзакцию фиксирует вызывающий. При нарушениях ничего не записано.
func saveStateOperationTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractStateOperationInput) (ledger.ContractBatch, []ledger.Violation, error) {
	var vs []ledger.Violation
	contractID, op := in.ContractID, in.Operation
	if id != 0 {
		cur, gerr := getContractBatch(ctx, tx, id)
		if gerr != nil {
			return ledger.ContractBatch{}, nil, gerr
		}
		switch {
		case !cur.Operation.ID.IsStateOperation():
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractNotStateOperation(ledger.FieldContractID, cur.Operation.ID)}, nil
		case cur.Posted:
			return ledger.ContractBatch{}, []ledger.Violation{ledger.ContractPosted(id)}, nil
		}
		contractID, op = cur.ContractID, cur.Operation.ID
	}
	contract, err := getContract(ctx, tx, contractID)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	switch {
	case !op.IsStateOperation():
		vs = append(vs, ledger.ContractNotStateOperation(ledger.FieldContractOperation, op))
	case !contract.Kind.ID.AllowsOperation(op):
		vs = append(vs, ledger.ContractOperationUnsupported(contract.Kind.ID, op))
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	vs = append(vs, ledger.ContractStateOperationInputViolations(in)...)
	if len(vs) == 0 {
		vs = ledger.ContractDateRangeViolations(contract, op, in.DateTime, userLocation)
	}
	if len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	if id == 0 {
		id, err = insertStateOperation(ctx, tx, contract, op, in)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE contract_batch SET date_time = ?, note = ? WHERE id = ?`, in.DateTime, in.Note, int64(id))
		if err != nil {
			err = fmt.Errorf("update contract operation %d: %w", id, err)
		}
	}
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	saved, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	return saved, nil, nil
}

// insertStateOperation вставляет шапку непроведенной операции открытия или закрытия и возвращает ее id.
func insertStateOperation(ctx context.Context, tx execer, c ledger.Contract, op ledger.ContractOperationID,
	in ledger.ContractStateOperationInput) (ledger.ContractBatchID, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id, date_time, note)
	  VALUES (?, ?, ?, ?, ?, ?)`, int64(c.ID), string(c.Kind.ID), string(c.Currency.ID), string(op), in.DateTime, in.Note)
	if err != nil {
		return 0, fmt.Errorf("insert %s operation of contract %d: %w", op, c.ID, err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get contract operation id: %w", err)
	}
	return ledger.ContractBatchID(n), nil
}
