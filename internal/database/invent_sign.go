package database

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Инверсия знака (ledger.InventSignMode) выполняется только на границе сервиса: методы Service переводят значения
// между доменными (неотрицательные величины) и хранимыми. Низкоуровневые функции работы с SQL (insert/update/select
// invent_journal и invent_trans, перезапись amount_sum) знака не знают: пишут и читают ровно то, что им передано.
// Инверсия обратима (умножение на ±1), поэтому перевод туда и обратно - одна и та же операция.

// toStoredAmount переводит доменную сумму журнала типа op в хранимую.
func toStoredAmount(op ledger.InventOperationID, a ledger.Amount) ledger.Amount {
	return a * ledger.Amount(op.SignMode().Factor())
}

// fromStoredAmount переводит хранимую сумму журнала типа op в доменную.
func fromStoredAmount(op ledger.InventOperationID, a ledger.Amount) ledger.Amount {
	return toStoredAmount(op, a)
}

// toStoredInput возвращает копию ввода с количеством и суммой строк в хранимом виде; in не меняется.
func toStoredInput(in ledger.InventInput) ledger.InventInput {
	factor := in.OperationID.SignMode().Factor()
	lines := make([]ledger.InventLineInput, len(in.Lines))
	for i, l := range in.Lines {
		l.Qty *= ledger.Quantity(factor)
		l.Amount *= ledger.Amount(factor)
		lines[i] = l
	}
	in.Lines = lines
	return in
}

// fromStoredJournal возвращает копию прочитанного из БД журнала со значениями в доменном виде (сумма шапки и
// количество и сумма строк); j не меняется.
func fromStoredJournal(j ledger.InventJournal) ledger.InventJournal {
	factor := j.Operation.ID.SignMode().Factor()
	j.AmountSum = fromStoredAmount(j.Operation.ID, j.AmountSum)
	lines := make([]ledger.InventLine, len(j.Lines))
	for i, l := range j.Lines {
		l.Qty *= ledger.Quantity(factor)
		l.Amount *= ledger.Amount(factor)
		lines[i] = l
	}
	j.Lines = lines
	return j
}

// getInventJournal читает журнал со строками в доменном виде с вычисляемыми полями (ledger.CompleteInventJournal);
// неизвестный id - ErrInventJournalNotFound.
func getInventJournal(ctx context.Context, q rowsQueryer, id ledger.InventJournalID) (ledger.InventJournal, error) {
	j, err := readInventJournal(ctx, q, id)
	if err != nil {
		return ledger.InventJournal{}, err
	}
	return ledger.CompleteInventJournal(fromStoredJournal(j)), nil
}

// listInventJournals читает журналы по условию (см. loadInventJournals) в доменном виде с вычисляемыми полями.
func listInventJournals(ctx context.Context, q rowsQueryer, where string, args ...any) ([]ledger.InventJournal, error) {
	list, err := loadInventJournals(ctx, q, where, args...)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i] = ledger.CompleteInventJournal(fromStoredJournal(list[i]))
	}
	return list, nil
}
