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
// полноту (ledger.InventPostViolations), строит проводки ledger.InventEntries (счета складов, парные проводки по
// одной на строку, доли amount_sum по счетам во второй валюте, пара торговых проводок при двух валютах) и аналитику
// каждой проводки (ledger.InventEntryAnalytics: набор по умолчанию ее счета, поверх - набор журнала, у проводок строки
// затем набор строки; у перемещения - только набор счета) с проверкой по набору счета; создает операцию главной книги
// типа журнала (дата и примечание журнала), проводит ее штатным путем (postBatchTx: проверки типа, курс в
// exchange_rates - только если курса пары на дату еще нет, остатки счетов и номенклатуры; при расходе - достаточность
// остатка, иначе error.stock_insufficient) и проставляет invent_journal.ledger_batch_id. Без второй валюты amount_sum
// перед разноской приводится к сумме строк. При любом нарушении возвращает все найденные и ничего не меняет; у
// нарушений проводок в Params["invent_field"] указано поле журнала, которое нужно исправить. Журнал уже разнесен -
// нарушение; неизвестный id - ErrInventJournalNotFound.
func (s *Service) PostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error) {
	return inTx(ctx, s, "invent journal post", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		return postInventJournalTx(ctx, tx, id)
	}, func(tx *sql.Tx) (ledger.InventJournal, error) { return getInventJournal(ctx, tx, id) }))
}

// postInventJournalTx разносит журнал id в транзакции tx (см. PostInventJournal); возвращает нарушения.
func postInventJournalTx(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID) ([]ledger.Violation, error) {
	cur, err := getInventJournal(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.InventAlreadyPosted(id)}, nil
	}
	plan, vs := ledger.InventPostViolations(cur)
	if len(vs) > 0 {
		return vs, nil
	}
	trading, vs, err := inventTradingAccounts(ctx, tx, plan)
	if err != nil || len(vs) > 0 {
		return vs, err
	}
	if err = updateInventHeader(ctx, tx, cur, plan); err != nil {
		return nil, err
	}
	entries := ledger.InventEntries(cur, plan, trading)
	m := newAnalyticSetMerger(tx)
	an, err := readDocAnalytics(ctx, tx, m, cur.AnalyticSet.ID, ledger.InventLineAnalyticSets(cur),
		ledger.InventEntryAccounts(entries))
	if err != nil {
		return nil, err
	}
	sets, vs := ledger.InventEntryAnalytics(cur, entries, an)
	if len(vs) > 0 {
		return vs, nil
	}
	lines := ledger.InventBatchLines(entries)
	if err = setEntryAnalytics(ctx, m, lines, sets); err != nil {
		return nil, err
	}
	vs, err = postDocBatch(ctx, tx, inventLink(id), ledger.BatchInput{DateTime: cur.DateTime,
		Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: cur.Operation.ID.LedgerOperation(),
		Lines: lines})
	return withDocField(vs, ledger.ParamInventField, func(v ledger.Violation) string {
		return ledger.InventFieldOf(v, entries)
	}), err
}

// inventLink - связь журнала id с его операцией главной книги.
func inventLink(id ledger.InventJournalID) docBatchLink {
	return docBatchLink{table: "invent_journal", what: "invent journal", id: int64(id)}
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

// UnpostInventJournal отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostDocBatch: остатки счетов и номенклатуры возвращаются; курс в exchange_rates, как при UnpostBatch, остается),
// сбрасывает invent_journal.ledger_batch_id (до удаления: разнесенный журнал удалять и менять нельзя) и удаляет
// операцию вместе с проводками. Если товар уже списан - нарушение error.stock_unpost_insufficient, ничего не
// меняется. Журнал не разнесен - нарушение; неизвестный id - ErrInventJournalNotFound.
func (s *Service) UnpostInventJournal(ctx context.Context, id ledger.InventJournalID) (ledger.InventJournal, []ledger.Violation, error) {
	return inTx(ctx, s, "invent journal unpost", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := getInventJournal(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if !cur.Posted {
			return []ledger.Violation{ledger.InventNotPosted(id)}, nil
		}
		return unpostDocBatch(ctx, tx, inventLink(id), cur.BatchID, nil)
	}, func(tx *sql.Tx) (ledger.InventJournal, error) { return getInventJournal(ctx, tx, id) }))
}
