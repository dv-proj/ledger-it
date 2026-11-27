package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountMovementPostAccounts читает для счета шапки и счетов строк документа действующие признаки «вести по
// контрагентам», «денежный счет» и контрагента по умолчанию.
func accountMovementPostAccounts(ctx context.Context, q queryer,
	t ledger.AccountMovementTable) (ledger.AccountMovementPostAccounts, error) {
	acc := ledger.AccountMovementPostAccounts{CounterpartyRequired: map[ledger.AccountID]bool{},
		DefaultCounterparty: map[ledger.AccountID]ledger.CounterpartyID{}, Money: map[ledger.AccountID]bool{}}
	ids := []ledger.AccountID{t.Account.ID}
	for _, l := range t.Lines {
		ids = append(ids, l.Account.ID)
	}
	for _, id := range ids {
		if _, known := acc.CounterpartyRequired[id]; known || id == 0 {
			continue
		}
		var (
			required, money bool
			cp              sql.NullInt64
		)
		if err := q.QueryRowContext(ctx, `SELECT `+effectiveCounterpartyRequired+`, `+effectiveDefaultCounterpartyID+`,
		  `+effectiveMoneyAccount+` FROM ledger_accounts a WHERE a.id = ?`, int64(id)).Scan(&required, &cp, &money); err != nil {
			return acc, fmt.Errorf("read posting settings of account %d: %w", id, err)
		}
		acc.CounterpartyRequired[id], acc.DefaultCounterparty[id] = required, ledger.CounterpartyID(cp.Int64)
		acc.Money[id] = money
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
	id ledger.AccountMovementID) (_ ledger.AccountMovementTable, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.AccountMovementTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, fmt.Errorf("begin account movement post: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getAccountMovement(ctx, tx, id)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, err
	}
	if cur.Posted {
		return ledger.AccountMovementTable{}, []ledger.Violation{ledger.AccountMovementAlreadyPosted(id)}, nil
	}
	accounts, err := accountMovementPostAccounts(ctx, tx, cur)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, err
	}
	if vs = ledger.AccountMovementPostViolations(cur, accounts); len(vs) > 0 {
		return ledger.AccountMovementTable{}, vs, nil
	}
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note),
			OperationID: ledger.AccountMovement, Lines: ledger.AccountMovementLines(cur, accounts)}
		batch, werr := writeBatch(ctx, tx, in, in.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		if _, werr = tx.ExecContext(ctx, `UPDATE account_movement_table SET ledger_batch_id = ? WHERE id = ?`,
			int64(batch), int64(id)); werr != nil {
			return fmt.Errorf("link account movement %d to batch %d: %w", id, batch, werr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		for i, v := range vs {
			vs[i] = ledger.AccountMovementFieldOf(v)
		}
		return ledger.AccountMovementTable{}, vs, err
	}
	return commitAccountMovement(ctx, tx, id, "posting")
}

// UnpostAccountMovement отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostBatchTx: остатки счетов возвращаются), сбрасывает account_movement_table.ledger_batch_id (до удаления:
// разнесенный документ удалять и менять нельзя) и удаляет операцию вместе с проводками. Документ не разнесен -
// нарушение; неизвестный id - ErrAccountMovementNotFound.
func (s *Service) UnpostAccountMovement(ctx context.Context,
	id ledger.AccountMovementID) (_ ledger.AccountMovementTable, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.AccountMovementTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, fmt.Errorf("begin account movement unpost: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getAccountMovement(ctx, tx, id)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, err
	}
	if !cur.Posted {
		return ledger.AccountMovementTable{}, []ledger.Violation{ledger.AccountMovementNotPosted(id)}, nil
	}
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, cur.BatchID); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if _, uerr = tx.ExecContext(ctx, `UPDATE account_movement_table SET ledger_batch_id = NULL WHERE id = ?`, int64(id)); uerr != nil {
			return fmt.Errorf("unlink account movement %d: %w", id, uerr)
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(cur.BatchID)); uerr != nil {
			return fmt.Errorf("delete batch %d of account movement %d: %w", cur.BatchID, id, uerr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.AccountMovementTable{}, vs, err
	}
	return commitAccountMovement(ctx, tx, id, "unposting")
}
