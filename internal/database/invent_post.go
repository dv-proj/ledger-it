package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// inventTradingAccounts находит торговые счета валют парного счета и действующих счетов строк журнала для пары
// торговых проводок (при одной валюте торговых проводок нет и счета не нужны). Нет торгового счета валюты - нарушение.
func inventTradingAccounts(ctx context.Context, q queryer,
	p ledger.InventPostPlan) (pair, lines ledger.AccountID, vs []ledger.Violation, err error) {
	if p.SameCurrency {
		return 0, 0, nil, nil
	}
	if pair, err = tradingAccountOf(ctx, q, p.PairCurrency); err != nil {
		return 0, 0, nil, err
	}
	if pair == 0 {
		vs = append(vs, ledger.InventTradingAccountMissing(p.PairField, p.PairCurrency))
	}
	if lines, err = tradingAccountOf(ctx, q, p.LinesCurrency); err != nil {
		return 0, 0, nil, err
	}
	if lines == 0 {
		vs = append(vs, ledger.InventTradingAccountMissing(p.LinesField, p.LinesCurrency))
	}
	return pair, lines, vs, nil
}

// PostInventJournal разносит журнал в одной транзакции: проверяет его полноту (ledger.InventPostViolations),
// создает операцию главной книги типа журнала (invent_income или invent_writeoff; дата и примечание журнала) с
// проводками ledger.InventLines - у поступления кредит парного счета на amount_sum с контрагентом журнала и дебет
// действующего счета каждой строки (счет "N/O" шапки, если задан, иначе счет строки) с номенклатурой, местом хранения
// и количеством, у списания зеркально (дебет парного счета, кредит строк с
// отрицательным количеством), у перемещения (invent_transfer) - кредит счета источника на -amount каждой строки и
// дебет счета получателя на долю amount_sum (пропорционально суммам строк, остаток - последней строке) с
// номенклатурой, местами хранения источника и получателя и количеством ∓qty (см. ledger.InventLines), а при
// разных валютах еще пара торговых проводок, - проводит ее штатным путем
// (postBatchTx: проверки типа, курс в exchange_rates, остатки счетов и номенклатуры; у списания - достаточность
// остатка, иначе error.stock_insufficient) и проставляет invent_journal.ledger_batch_id.
// При одной валюте счетов amount_sum перед разноской приводится к сумме строк. При любом нарушении возвращает все
// найденные и ничего не создает; у нарушений проводок в Params["invent_field"] указано поле журнала, которое нужно
// исправить. Журнал уже разнесен - нарушение; неизвестный id - ErrInventJournalNotFound.
func (s *Service) PostInventJournal(ctx context.Context,
	id ledger.InventJournalID) (_ ledger.InventJournal, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.InventJournal{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.InventJournal{}, nil, fmt.Errorf("begin invent journal post: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getInventJournal(ctx, tx, id)
	if err != nil {
		return ledger.InventJournal{}, nil, err
	}
	if cur.Posted {
		return ledger.InventJournal{}, []ledger.Violation{ledger.InventAlreadyPosted(id)}, nil
	}
	plan, vs := ledger.InventPostViolations(cur)
	if len(vs) > 0 {
		return ledger.InventJournal{}, vs, nil
	}
	pairTrading, linesTrading, vs, err := inventTradingAccounts(ctx, tx, plan)
	if err != nil || len(vs) > 0 {
		return ledger.InventJournal{}, vs, err
	}
	if plan.AmountSum != cur.AmountSum {
		// Сумма шапки меняется до связи с операцией: у разнесенного журнала ее менять нельзя.
		if err = setInventAmountSum(ctx, tx, id, toStoredAmount(cur.Operation.ID, plan.AmountSum)); err != nil {
			return ledger.InventJournal{}, nil, err
		}
	}
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note),
			OperationID: cur.Operation.ID.LedgerOperation(),
			Lines:       ledger.InventLines(cur, plan, pairTrading, linesTrading)}
		batch, werr := writeBatch(ctx, tx, in, in.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		if _, werr = tx.ExecContext(ctx, `UPDATE invent_journal SET ledger_batch_id = ? WHERE id = ?`,
			int64(batch), int64(id)); werr != nil {
			return fmt.Errorf("link invent journal %d to batch %d: %w", id, batch, werr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.InventJournal{}, markInventFields(vs, cur), err
	}
	return commitInventJournal(ctx, tx, id)
}

// setInventAmountSum записывает в БД amount_sum журнала как есть (хранимое значение, без перевода знака).
func setInventAmountSum(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID, stored ledger.Amount) error {
	if _, err := tx.ExecContext(ctx, `UPDATE invent_journal SET amount_sum = ? WHERE id = ?`, int64(stored), int64(id)); err != nil {
		return fmt.Errorf("update amount of invent journal %d: %w", id, err)
	}
	return nil
}

// markInventFields добавляет нарушениям проводок в Params["invent_field"] поле журнала j, которое нужно исправить.
func markInventFields(vs []ledger.Violation, j ledger.InventJournal) []ledger.Violation {
	for i, v := range vs {
		field := ledger.InventFieldOf(v, j)
		if field == "" {
			continue
		}
		params := make(map[string]string, len(v.Params)+1)
		for k, val := range v.Params {
			params[k] = val
		}
		params[ledger.ParamInventField] = field
		vs[i].Params = params
	}
	return vs
}

// commitInventJournal читает журнал и фиксирует транзакцию.
func commitInventJournal(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error) {
	j, err := getInventJournal(ctx, tx, id)
	if err != nil {
		return ledger.InventJournal{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.InventJournal{}, nil, fmt.Errorf("commit invent journal posting: %w", err)
	}
	return j, nil, nil
}

// UnpostInventJournal отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostBatchTx: остатки счетов и номенклатуры возвращаются; курс в exchange_rates, как при UnpostBatch, остается),
// сбрасывает invent_journal.ledger_batch_id (до удаления: разнесенный журнал удалять и менять нельзя) и удаляет
// операцию вместе с проводками. Если товар уже списан - нарушение error.stock_unpost_insufficient, ничего не
// меняется. Журнал не разнесен - нарушение; неизвестный id - ErrInventJournalNotFound.
func (s *Service) UnpostInventJournal(ctx context.Context,
	id ledger.InventJournalID) (_ ledger.InventJournal, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.InventJournal{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.InventJournal{}, nil, fmt.Errorf("begin invent journal unpost: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getInventJournal(ctx, tx, id)
	if err != nil {
		return ledger.InventJournal{}, nil, err
	}
	if !cur.Posted {
		return ledger.InventJournal{}, []ledger.Violation{ledger.InventNotPosted(id)}, nil
	}
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, cur.BatchID); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if _, uerr = tx.ExecContext(ctx, `UPDATE invent_journal SET ledger_batch_id = NULL WHERE id = ?`, int64(id)); uerr != nil {
			return fmt.Errorf("unlink invent journal %d: %w", id, uerr)
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(cur.BatchID)); uerr != nil {
			return fmt.Errorf("delete batch %d of invent journal %d: %w", cur.BatchID, id, uerr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.InventJournal{}, vs, err
	}
	return commitInventJournal(ctx, tx, id)
}
