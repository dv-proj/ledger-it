package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// salesPostAccounts находит счета, нужные для проводок разноски продажи: торговые счета валют счета шапки и счетов
// строк (при разных валютах; нет торгового счета валюты - нарушение) и счета дохода строк, которые ведутся по
// контрагентам (в их проводку ставится покупатель).
func salesPostAccounts(ctx context.Context, q queryer, t ledger.SalesTable,
	p ledger.SalesPostPlan) (acc ledger.SalesPostAccounts, vs []ledger.Violation, err error) {
	if !p.SameCurrency {
		if acc.HeaderTrading, err = tradingAccountOf(ctx, q, p.HeaderCurrency); err != nil {
			return acc, nil, err
		}
		if acc.HeaderTrading == 0 {
			vs = append(vs, ledger.InventTradingAccountMissing(ledger.FieldSalesAccount, p.HeaderCurrency))
		}
		if acc.LinesTrading, err = tradingAccountOf(ctx, q, p.LinesCurrency); err != nil {
			return acc, nil, err
		}
		if acc.LinesTrading == 0 {
			vs = append(vs, ledger.InventTradingAccountMissing(ledger.FieldSalesLines, p.LinesCurrency))
		}
	}
	acc.CounterpartyRequired = map[ledger.AccountID]bool{}
	for _, l := range t.Lines {
		if l.Account.ID == 0 {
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

// PostSalesTable разносит продажу в одной транзакции: проверяет ее полноту (ledger.SalesPostViolations), создает
// операцию главной книги типа sales (дата и примечание продажи) с проводками ledger.SalesLines - дебет счета шапки на
// amount_sum с покупателем, кредит счета дохода каждой строки (у услуги с номенклатурой и количеством -qty, без склада),
// у товара еще списание остатка на счет расходов группы по себестоимости, а при разных валютах еще пара торговых
// проводок - проводит ее штатным путем (postBatchTx: проверки типа, курс в exchange_rates, остатки счетов и
// достаточность остатка номенклатуры) и проставляет sales_table.ledger_batch_id. При одной валюте amount_sum перед
// разноской приводится к сумме выручки строк. При любом нарушении возвращает все найденные и ничего не создает; у
// нарушений проводок в Params["sales_field"] указано поле продажи, которое нужно исправить. Продажа уже разнесена -
// нарушение; неизвестный id - ErrSalesNotFound.
func (s *Service) PostSalesTable(ctx context.Context, id ledger.SalesID) (_ ledger.SalesTable, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.SalesTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.SalesTable{}, nil, fmt.Errorf("begin sale post: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getSalesTable(ctx, tx, id)
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if cur.Posted {
		return ledger.SalesTable{}, []ledger.Violation{ledger.SalesAlreadyPosted(id)}, nil
	}
	plan, vs := ledger.SalesPostViolations(cur)
	if len(vs) > 0 {
		return ledger.SalesTable{}, vs, nil
	}
	accounts, vs, err := salesPostAccounts(ctx, tx, cur, plan)
	if err != nil || len(vs) > 0 {
		return ledger.SalesTable{}, vs, err
	}
	if plan.AmountSum != cur.AmountSum {
		// Сумма шапки меняется до связи с операцией: у разнесенной продажи ее менять нельзя.
		if _, err = tx.ExecContext(ctx, `UPDATE sales_table SET amount_sum = ? WHERE id = ?`, int64(plan.AmountSum), int64(id)); err != nil {
			return ledger.SalesTable{}, nil, fmt.Errorf("update amount of sale %d: %w", id, err)
		}
	}
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.Sales,
			Lines: ledger.SalesLines(cur, plan, accounts)}
		batch, werr := writeBatch(ctx, tx, in, in.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		if _, werr = tx.ExecContext(ctx, `UPDATE sales_table SET ledger_batch_id = ? WHERE id = ?`,
			int64(batch), int64(id)); werr != nil {
			return fmt.Errorf("link sale %d to batch %d: %w", id, batch, werr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.SalesTable{}, markSalesFields(vs, cur), err
	}
	return commitSalesTable(ctx, tx, id)
}

// markSalesFields добавляет нарушениям проводок в Params["sales_field"] поле продажи t, которое нужно исправить.
func markSalesFields(vs []ledger.Violation, t ledger.SalesTable) []ledger.Violation {
	for i, v := range vs {
		field := ledger.SalesFieldOf(v, t)
		if field == "" {
			continue
		}
		params := make(map[string]string, len(v.Params)+1)
		for k, val := range v.Params {
			params[k] = val
		}
		params[ledger.ParamSalesField] = field
		vs[i].Params = params
	}
	return vs
}

// commitSalesTable читает продажу и фиксирует транзакцию.
func commitSalesTable(ctx context.Context, tx *sql.Tx, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error) {
	t, err := getSalesTable(ctx, tx, id)
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.SalesTable{}, nil, fmt.Errorf("commit sale posting: %w", err)
	}
	return t, nil, nil
}

// UnpostSalesTable отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostBatchTx: остатки счетов и номенклатуры возвращаются; курс в exchange_rates, как при UnpostBatch, остается),
// сбрасывает sales_table.ledger_batch_id (до удаления: разнесенную продажу удалять и менять нельзя) и удаляет
// операцию вместе с проводками. Если товар уже списан - нарушение error.stock_unpost_insufficient, ничего не
// меняется. Продажа не разнесена - нарушение; неизвестный id - ErrSalesNotFound.
func (s *Service) UnpostSalesTable(ctx context.Context, id ledger.SalesID) (_ ledger.SalesTable, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.SalesTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.SalesTable{}, nil, fmt.Errorf("begin sale unpost: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getSalesTable(ctx, tx, id)
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if !cur.Posted {
		return ledger.SalesTable{}, []ledger.Violation{ledger.SalesNotPosted(id)}, nil
	}
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, cur.BatchID); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if _, uerr = tx.ExecContext(ctx, `UPDATE sales_table SET ledger_batch_id = NULL WHERE id = ?`, int64(id)); uerr != nil {
			return fmt.Errorf("unlink sale %d: %w", id, uerr)
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(cur.BatchID)); uerr != nil {
			return fmt.Errorf("delete batch %d of sale %d: %w", cur.BatchID, id, uerr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.SalesTable{}, vs, err
	}
	return commitSalesTable(ctx, tx, id)
}
