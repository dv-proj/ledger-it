package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Общий путь сохранения операций договоров (выплата, вклад, кредит, прочий платеж, операции договора с поставщиком,
// открытие и закрытие, изменение условий): транзакция (saveContractOperation), договор и операция сохраняемой операции
// (contractOperationTarget), общие нарушения (ledger.ContractOperationSaveViolations), счет операции
// (contractOperationAccount), шапка (writeContractBatchHeader) и строки с одной суммой (saveAmountOperation). Виды
// отличаются только проверкой и записью своих значений.

// saveContractOperation выполняет сохранение операции договора save в одной транзакции и фиксирует ее, если нарушений
// нет; what - название операции для текстов ошибок.
func (s *Service) saveContractOperation(ctx context.Context, what string,
	save func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error)) (ledger.ContractBatch, []ledger.Violation, error) {
	return inTx(ctx, s, what+" save", save)
}

// updateContractOperation - saveContractOperation для изменения существующей операции id: id <= 0 -
// ErrContractBatchNotFound.
func (s *Service) updateContractOperation(ctx context.Context, what string, id ledger.ContractBatchID,
	save func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error)) (ledger.ContractBatch, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ContractBatch{}, nil, fmt.Errorf("%w: id %d", ErrContractBatchNotFound, id)
	}
	return s.saveContractOperation(ctx, what, save)
}

// contractOperationTarget возвращает договор и операцию сохраняемой операции договора: у новой (id == 0) - договор
// contractID и операцию op, у существующей - ее договор и операцию. Существующая операция другого вида (wrong
// возвращает нарушение и true) или проведенная (error.contract_posted) - нарушение.
func contractOperationTarget(ctx context.Context, q dbReader, id ledger.ContractBatchID, contractID ledger.ContractID,
	op ledger.ContractOperationID, wrong func(cur ledger.ContractBatch) (ledger.Violation, bool)) (ledger.Contract,
	ledger.ContractOperationID, []ledger.Violation, error) {
	if id != 0 {
		cur, err := getContractBatch(ctx, q, id)
		if err != nil {
			return ledger.Contract{}, "", nil, err
		}
		if v, bad := wrong(cur); bad {
			return ledger.Contract{}, "", []ledger.Violation{v}, nil
		}
		if cur.Posted {
			return ledger.Contract{}, "", []ledger.Violation{ledger.ContractPosted(id)}, nil
		}
		contractID, op = cur.ContractID, cur.Operation.ID
	}
	c, err := getContract(ctx, q, contractID)
	if err != nil {
		return ledger.Contract{}, "", nil, err
	}
	return c, op, nil, nil
}

// contractOperationAccount проверяет счет id операции договора c (поле FieldContractAccount): не задан (0) - при required нарушение
// error.contract_account_required, иначе пустой счет; задан - существует, не виртуальный и не торговый, в валюте
// договора (checkedContractAccount) и не совпадает со счетом остатка договора (ledger.Contract.BalanceAccount: счет
// вклада, кредита или баланса договора с поставщиком). При нарушении счет пуст.
func contractOperationAccount(ctx context.Context, q queryer, id ledger.AccountID, c ledger.Contract,
	required bool) (ledger.InventAccount, []ledger.Violation, error) {
	field := ledger.FieldContractAccount
	if id == 0 && required {
		return ledger.InventAccount{}, []ledger.Violation{ledger.ContractAccountRequired()}, nil
	}
	acc, vs, err := checkedContractAccount(ctx, q, field, id, c)
	if err != nil || len(vs) > 0 {
		return acc, vs, err
	}
	if balance := c.BalanceAccount(); acc.ID != 0 && acc.ID == balance {
		return ledger.InventAccount{}, []ledger.Violation{ledger.ContractAccountSameAsBalance(c, field, acc.ID)}, nil
	}
	return acc, nil, nil
}

// writeContractBatchHeader вставляет (id == 0) шапку неразнесенной операции op со строками договора c или переписывает
// шапку существующей и удаляет ее строки (их вставит вызывающий); возвращает id операции.
func writeContractBatchHeader(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, c ledger.Contract,
	op ledger.ContractOperationID, dateTime int64, note string, account ledger.AccountID) (ledger.ContractBatchID, error) {
	if id == 0 {
		return insertContractBatch(ctx, tx, c, op, dateTime, note, account)
	}
	return id, updateContractBatch(ctx, tx, id, dateTime, note, account)
}

// saveAmountOperation записывает операцию op с одной суммой (вклад, кредит, прочий платеж, платеж поставщику) договора
// c: шапку со счетом оплаты account и строки lines; возвращает сохраненную операцию.
func saveAmountOperation(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, c ledger.Contract,
	op ledger.ContractOperationID, dateTime int64, note string, account ledger.AccountID,
	lines []ledger.ContractDepositLine) (ledger.ContractBatch, []ledger.Violation, error) {
	id, err := writeContractBatchHeader(ctx, tx, id, c, op, dateTime, note, account)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = insertAmountLines(ctx, tx, id, c, lines); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	saved, err := getContractBatch(ctx, tx, id)
	return saved, nil, err
}
