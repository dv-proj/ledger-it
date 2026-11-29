package database

import (
	"context"
	"database/sql"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountMovementPostAccounts читает для счета шапки и счетов строк документа действующие признаки «вести по
// контрагентам», «денежный счет» и контрагента по умолчанию.
func accountMovementPostAccounts(ctx context.Context, q rowsQueryer,
	t ledger.AccountMovementTable) (ledger.AccountMovementPostAccounts, error) {
	ids := []ledger.AccountID{t.Account.ID}
	for _, l := range t.Lines {
		ids = append(ids, l.Account.ID)
	}
	flags, err := readAccountPostingFlags(ctx, q, ids)
	if err != nil {
		return ledger.AccountMovementPostAccounts{}, err
	}
	acc := ledger.AccountMovementPostAccounts{CounterpartyRequired: make(map[ledger.AccountID]bool, len(flags)),
		DefaultCounterparty: make(map[ledger.AccountID]ledger.CounterpartyID, len(flags)),
		Money:               make(map[ledger.AccountID]bool, len(flags))}
	for id, f := range flags {
		acc.CounterpartyRequired[id], acc.DefaultCounterparty[id], acc.Money[id] = f.counterpartyRequired, f.defaultCounterparty, f.money
	}
	return acc, nil
}

// PostAccountMovement разносит документ в одной транзакции: проверяет его полноту (ledger.AccountMovementPostViolations),
// создает операцию главной книги типа account_movement (дата документа, примечание ledger.AutoBatchNotes) с проводками
// ledger.AccountMovementLines - по паре на строку: корр. счет -amount, счет шапки +amount, примечание строки в обеих -
// проводит ее штатным путем (postBatchTx) и проставляет account_movement_table.ledger_batch_id. При любом нарушении
// возвращает все найденные (нарушения проводок - с полем документа) и ничего не создает. Документ уже разнесен -
// нарушение; неизвестный id - ErrAccountMovementNotFound.
func (s *Service) PostAccountMovement(ctx context.Context,
	id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error) {
	return inTx(ctx, s, "account movement posting", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := getAccountMovement(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if cur.Posted {
			return []ledger.Violation{ledger.AccountMovementAlreadyPosted(id)}, nil
		}
		accounts, err := accountMovementPostAccounts(ctx, tx, cur)
		if err != nil {
			return nil, err
		}
		if vs := ledger.AccountMovementPostViolations(cur, accounts); len(vs) > 0 {
			return vs, nil
		}
		vs, err := postDocBatch(ctx, tx, accountMovementLink(id), ledger.BatchInput{DateTime: cur.DateTime,
			Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.AccountMovement,
			Lines: ledger.AccountMovementLines(cur, accounts)})
		for i, v := range vs {
			vs[i] = ledger.AccountMovementFieldOf(v)
		}
		return vs, err
	}, func(tx *sql.Tx) (ledger.AccountMovementTable, error) { return getAccountMovement(ctx, tx, id) }))
}

// accountMovementLink - связь документа id с его операцией главной книги.
func accountMovementLink(id ledger.AccountMovementID) docBatchLink {
	return docBatchLink{table: "account_movement_table", what: "account movement", id: int64(id)}
}

// UnpostAccountMovement отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostDocBatch: остатки счетов возвращаются), сбрасывает account_movement_table.ledger_batch_id и удаляет операцию
// вместе с проводками. Документ не разнесен - нарушение; неизвестный id - ErrAccountMovementNotFound.
func (s *Service) UnpostAccountMovement(ctx context.Context,
	id ledger.AccountMovementID) (ledger.AccountMovementTable, []ledger.Violation, error) {
	return inTx(ctx, s, "account movement unposting", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := getAccountMovement(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if !cur.Posted {
			return []ledger.Violation{ledger.AccountMovementNotPosted(id)}, nil
		}
		return unpostDocBatch(ctx, tx, accountMovementLink(id), cur.BatchID, nil)
	}, func(tx *sql.Tx) (ledger.AccountMovementTable, error) { return getAccountMovement(ctx, tx, id) }))
}
