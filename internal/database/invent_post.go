package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// inventTradingAccounts находит торговые счета валюты журнала и второй валюты для пары торговых проводок (если
// проводки идут по счетам двух валют; иначе счета не нужны). Нет торгового счета валюты - нарушение на поле журнала,
// которым определена эта валюта.
func inventTradingAccounts(ctx context.Context, q queryer, p ledger.InventPostPlan) (ledger.TradingAccounts, []ledger.Violation, error) {
	var res ledger.TradingAccounts
	if !p.Trading {
		return res, nil, nil
	}
	var vs []ledger.Violation
	for _, c := range []struct {
		cur   ledger.CurrencyID
		field string
		dst   *ledger.AccountID
	}{{p.Second, p.SecondField, &res.X}, {p.Currency, p.CurrencyField, &res.H}} {
		acc, err := tradingAccountOf(ctx, q, c.cur)
		if err != nil {
			return res, nil, err
		}
		if acc == 0 {
			vs = append(vs, ledger.InventTradingAccountMissing(c.field, c.cur))
		}
		*c.dst = acc
	}
	return res, vs, nil
}

// PostInventJournal разносит журнал в одной транзакции: приводит сохраненную валюту журнала к валюте разноски
// (ledger.InventJournal.PostCurrency: у списания, перемещения и корректировки - валюта счета склада), проверяет
// полноту (ledger.InventPostViolations), создает операцию главной книги типа журнала (дата и примечание журнала) с
// проводками ledger.InventEntries (счета складов, парные счета, доли amount_sum по счетам во второй валюте, пара
// торговых проводок при двух валютах), проводит ее штатным путем (postBatchTx: проверки типа, курс в exchange_rates -
// только если курса пары на дату еще нет, остатки счетов и номенклатуры; при расходе - достаточность остатка, иначе
// error.stock_insufficient) и проставляет invent_journal.ledger_batch_id. Без второй валюты amount_sum перед
// разноской приводится к сумме строк. При любом нарушении возвращает все найденные и ничего не меняет; у нарушений
// проводок в Params["invent_field"] указано поле журнала, которое нужно исправить. Журнал уже разнесен - нарушение;
// неизвестный id - ErrInventJournalNotFound.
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
	trading, vs, err := inventTradingAccounts(ctx, tx, plan)
	if err != nil || len(vs) > 0 {
		return ledger.InventJournal{}, vs, err
	}
	if err = updateInventHeader(ctx, tx, cur, plan); err != nil {
		return ledger.InventJournal{}, nil, err
	}
	entries := ledger.InventEntries(cur, plan, trading)
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note),
			OperationID: cur.Operation.ID.LedgerOperation(), Lines: ledger.InventBatchLines(entries)}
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
		return ledger.InventJournal{}, markInventFields(vs, entries), err
	}
	return commitInventJournal(ctx, tx, id)
}

// updateInventHeader записывает валюту и сумму шапки, уточненные разноской, если они изменились. Они меняются до связи
// с операцией: у разнесенного журнала их менять нельзя.
func updateInventHeader(ctx context.Context, tx *sql.Tx, cur ledger.InventJournal, plan ledger.InventPostPlan) error {
	if h := cur.PostCurrency(); h.ID != cur.Currency.ID {
		if _, err := tx.ExecContext(ctx, `UPDATE invent_journal SET currency_id = ? WHERE id = ?`, nullableCurrency(h),
			int64(cur.ID)); err != nil {
			return fmt.Errorf("update currency of invent journal %d: %w", cur.ID, err)
		}
	}
	if plan.AmountSum != cur.AmountSum {
		return setInventAmountSum(ctx, tx, cur.ID, toStoredAmount(cur.Operation.ID, plan.AmountSum))
	}
	return nil
}

// setInventAmountSum записывает в БД amount_sum журнала как есть (хранимое значение, без перевода знака).
func setInventAmountSum(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID, stored ledger.Amount) error {
	if _, err := tx.ExecContext(ctx, `UPDATE invent_journal SET amount_sum = ? WHERE id = ?`, int64(stored), int64(id)); err != nil {
		return fmt.Errorf("update amount of invent journal %d: %w", id, err)
	}
	return nil
}

// markInventFields добавляет нарушениям проводок в Params["invent_field"] поле журнала, которое нужно исправить
// (entries - проводки разноски по порядку).
func markInventFields(vs []ledger.Violation, entries []ledger.InventEntry) []ledger.Violation {
	for i, v := range vs {
		field := ledger.InventFieldOf(v, entries)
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
