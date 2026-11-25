package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// purchPostAccounts находит счета, нужные для проводок разноски закупки: торговые счета валют счета шапки и счетов
// строк (при разных валютах; нет торгового счета валюты - нарушение) и счета строк-услуг, которые ведутся по
// контрагентам (в их проводку ставится поставщик).
func purchPostAccounts(ctx context.Context, q queryer, t ledger.PurchTable,
	p ledger.PurchPostPlan) (acc ledger.PurchPostAccounts, vs []ledger.Violation, err error) {
	if !p.SameCurrency {
		if acc.HeaderTrading, err = tradingAccountOf(ctx, q, p.HeaderCurrency); err != nil {
			return acc, nil, err
		}
		if acc.HeaderTrading == 0 {
			vs = append(vs, ledger.InventTradingAccountMissing(ledger.FieldPurchAccount, p.HeaderCurrency))
		}
		if acc.LinesTrading, err = tradingAccountOf(ctx, q, p.LinesCurrency); err != nil {
			return acc, nil, err
		}
		if acc.LinesTrading == 0 {
			vs = append(vs, ledger.InventTradingAccountMissing(ledger.FieldPurchLines, p.LinesCurrency))
		}
	}
	acc.CounterpartyRequired = map[ledger.AccountID]bool{}
	for _, l := range t.Lines {
		if !l.IsService() || l.Account.ID == 0 {
			continue
		}
		if _, known := acc.CounterpartyRequired[l.Account.ID]; known {
			continue
		}
		var required bool
		if err = q.QueryRowContext(ctx, `SELECT `+effectiveCounterpartyRequired+` FROM ledger_accounts a WHERE a.id = ?`,
			int64(l.Account.ID)).Scan(&required); err != nil {
			return acc, nil, fmt.Errorf("read counterparty requirement of account %d: %w", l.Account.ID, err)
		}
		acc.CounterpartyRequired[l.Account.ID] = required
	}
	return acc, vs, nil
}

// PostPurchTable разносит закупку в одной транзакции: проверяет ее полноту (ledger.PurchPostViolations), создает
// операцию главной книги типа purch (дата и примечание закупки) с проводками ledger.PurchLines - кредит счета шапки на
// amount_sum с поставщиком, дебет счета каждой строки (у товара с номенклатурой, складом и количеством, у услуги без
// склада), у товара группы «сразу в расход» еще списание остатка на счет расходов группы, а при разных валютах еще
// пара торговых проводок - проводит ее штатным путем (postBatchTx: проверки типа, курс в exchange_rates, остатки
// счетов и номенклатуры) и проставляет purch_table.ledger_batch_id. При одной валюте amount_sum перед разноской
// приводится к сумме строк. При любом нарушении возвращает все найденные и ничего не создает; у нарушений
// проводок в Params["purch_field"] указано поле закупки, которое нужно исправить. Закупка уже разнесена -
// нарушение; неизвестный id - ErrPurchNotFound.
func (s *Service) PostPurchTable(ctx context.Context, id ledger.PurchID) (_ ledger.PurchTable, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.PurchTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.PurchTable{}, nil, fmt.Errorf("begin purchase post: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getPurchTable(ctx, tx, id)
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if cur.Posted {
		return ledger.PurchTable{}, []ledger.Violation{ledger.PurchAlreadyPosted(id)}, nil
	}
	plan, vs := ledger.PurchPostViolations(cur)
	if len(vs) > 0 {
		return ledger.PurchTable{}, vs, nil
	}
	accounts, vs, err := purchPostAccounts(ctx, tx, cur, plan)
	if err != nil || len(vs) > 0 {
		return ledger.PurchTable{}, vs, err
	}
	if plan.AmountSum != cur.AmountSum {
		// Сумма шапки меняется до связи с операцией: у разнесенной закупки ее менять нельзя.
		if _, err = tx.ExecContext(ctx, `UPDATE purch_table SET amount_sum = ? WHERE id = ?`, int64(plan.AmountSum), int64(id)); err != nil {
			return ledger.PurchTable{}, nil, fmt.Errorf("update amount of purchase %d: %w", id, err)
		}
	}
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.Purch,
			Lines: ledger.PurchLines(cur, plan, accounts)}
		batch, werr := writeBatch(ctx, tx, in, in.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		if _, werr = tx.ExecContext(ctx, `UPDATE purch_table SET ledger_batch_id = ? WHERE id = ?`,
			int64(batch), int64(id)); werr != nil {
			return fmt.Errorf("link purchase %d to batch %d: %w", id, batch, werr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.PurchTable{}, markPurchFields(vs, cur), err
	}
	return commitPurchTable(ctx, tx, id)
}

// markPurchFields добавляет нарушениям проводок в Params["purch_field"] поле закупки t, которое нужно исправить.
func markPurchFields(vs []ledger.Violation, t ledger.PurchTable) []ledger.Violation {
	for i, v := range vs {
		field := ledger.PurchFieldOf(v, t)
		if field == "" {
			continue
		}
		params := make(map[string]string, len(v.Params)+1)
		for k, val := range v.Params {
			params[k] = val
		}
		params[ledger.ParamPurchField] = field
		vs[i].Params = params
	}
	return vs
}

// commitPurchTable читает закупку и фиксирует транзакцию.
func commitPurchTable(ctx context.Context, tx *sql.Tx, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error) {
	t, err := getPurchTable(ctx, tx, id)
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.PurchTable{}, nil, fmt.Errorf("commit purchase posting: %w", err)
	}
	return t, nil, nil
}

// UnpostPurchTable отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostBatchTx: остатки счетов и номенклатуры возвращаются; курс в exchange_rates, как при UnpostBatch, остается),
// сбрасывает purch_table.ledger_batch_id (до удаления: разнесенную закупку удалять и менять нельзя) и удаляет
// операцию вместе с проводками. Если товар уже списан - нарушение error.stock_unpost_insufficient, ничего не
// меняется. Закупка не разнесена - нарушение; неизвестный id - ErrPurchNotFound.
func (s *Service) UnpostPurchTable(ctx context.Context, id ledger.PurchID) (_ ledger.PurchTable, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.PurchTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.PurchTable{}, nil, fmt.Errorf("begin purchase unpost: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getPurchTable(ctx, tx, id)
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if !cur.Posted {
		return ledger.PurchTable{}, []ledger.Violation{ledger.PurchNotPosted(id)}, nil
	}
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, cur.BatchID); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if _, uerr = tx.ExecContext(ctx, `UPDATE purch_table SET ledger_batch_id = NULL WHERE id = ?`, int64(id)); uerr != nil {
			return fmt.Errorf("unlink purchase %d: %w", id, uerr)
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(cur.BatchID)); uerr != nil {
			return fmt.Errorf("delete batch %d of purchase %d: %w", cur.BatchID, id, uerr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.PurchTable{}, vs, err
	}
	return commitPurchTable(ctx, tx, id)
}
