package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// salesPostAccounts находит счета, нужные для проводок разноски продажи: торговые счета валют шапки и склада (при
// торговых проводках; нет торгового счета валюты - нарушение) и счета дохода, которые ведутся по контрагентам (в их
// проводку ставится покупатель).
func salesPostAccounts(ctx context.Context, q queryer, t ledger.SalesTable,
	p ledger.SalesPostPlan) (acc ledger.DocPostAccounts, vs []ledger.Violation, err error) {
	if p.Trading {
		if acc, vs, err = docTradingAccounts(ctx, q, p.HeaderCurrency, p.LocationCurrency, ledger.FieldSalesAccount,
			ledger.FieldSalesLocation); err != nil {
			return acc, nil, err
		}
	}
	ids := make([]ledger.AccountID, len(t.Lines))
	for i, l := range t.Lines {
		ids[i] = l.Account.ID
	}
	acc.CounterpartyRequired, err = counterpartyRequiredOf(ctx, q, ids)
	return acc, vs, err
}

// computeSalesCosts вычисляет себестоимость строк продажи t по остаткам ее склада (ledger.SalesCosts), записывает ее
// в строки t и в sales_line.cost (продажа еще не разнесена).
func computeSalesCosts(ctx context.Context, tx *sql.Tx, t *ledger.SalesTable) error {
	stocks := map[ledger.ItemID]ledger.StockBalance{}
	if t.Location.ID != 0 {
		rows, err := tx.QueryContext(ctx, `SELECT item_id, qty, amount FROM item_stocks WHERE location_id = ?`, int64(t.Location.ID))
		if err != nil {
			return fmt.Errorf("read stocks of location %d: %w", t.Location.ID, err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var item ledger.ItemID
			var s ledger.StockBalance
			if err = rows.Scan(&item, &s.Qty, &s.Amount); err != nil {
				return fmt.Errorf("scan stock of location %d: %w", t.Location.ID, err)
			}
			stocks[item] = s
		}
		if err = rows.Err(); err != nil {
			return fmt.Errorf("read stocks of location %d: %w", t.Location.ID, err)
		}
		if err = rows.Close(); err != nil {
			return fmt.Errorf("read stocks of location %d: %w", t.Location.ID, err)
		}
	}
	costs, err := ledger.SalesCosts(t.Lines, stocks)
	if err != nil {
		return fmt.Errorf("compute costs of sale %d: %w", t.ID, err)
	}
	for i := range t.Lines {
		if t.Lines[i].Cost == costs[i] {
			continue
		}
		t.Lines[i].Cost = costs[i]
		if _, err = tx.ExecContext(ctx, `UPDATE sales_line SET cost = ? WHERE id = ?`, int64(costs[i]), t.Lines[i].ID); err != nil {
			return fmt.Errorf("update cost of sale line %d: %w", t.Lines[i].ID, err)
		}
	}
	return nil
}

// PostSalesTable разносит продажу в одной транзакции: вычисляет себестоимость товаров (средняя по остатку склада,
// сохраняется в sales_line.cost), проверяет полноту и строит проводки (ledger.SalesPostViolations) - дебет счета шапки
// на сумму выручки с покупателем, кредит подобранного счета дохода каждой строки (у услуги с номенклатурой и
// количеством -qty, без склада), у товара еще кредит счета склада на себестоимость с номенклатурой, складом и -qty и
// дебет подобранного счета себестоимости (в валюте шапки - по курсу документа), доход в валюте склада - долей
// location_amount, а при двух валютах еще пару торговых проводок; создает операцию главной книги типа sales (дата и
// примечание продажи), проводит ее штатным путем (postBatchTx: проверки типа, курс в exchange_rates, остатки счетов и
// достаточность остатка номенклатуры) и проставляет sales_table.ledger_batch_id. Суммы шапки перед разноской
// приводятся к правилам. При любом нарушении возвращает все найденные и ничего не меняет; у нарушений проводок в
// Params["sales_field"] указано поле продажи, которое нужно исправить. Продажа уже разнесена - нарушение; неизвестный
// id - ErrSalesNotFound.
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
	if err = computeSalesCosts(ctx, tx, &cur); err != nil {
		return ledger.SalesTable{}, nil, err
	}
	plan, vs := ledger.SalesPostViolations(cur)
	if len(vs) > 0 {
		return ledger.SalesTable{}, vs, nil
	}
	accounts, vs, err := salesPostAccounts(ctx, tx, cur, plan)
	if err != nil || len(vs) > 0 {
		return ledger.SalesTable{}, vs, err
	}
	if err = updateSalesSums(ctx, tx, cur, plan); err != nil {
		return ledger.SalesTable{}, nil, err
	}
	vs, err = writeSalesBatch(ctx, tx, cur, plan, accounts)
	if err != nil || len(vs) > 0 {
		return ledger.SalesTable{}, withDocField(vs, ledger.ParamSalesField, func(v ledger.Violation) string {
			return ledger.SalesFieldOf(v, plan)
		}), err
	}
	return commitSalesTable(ctx, tx, id)
}

// updateSalesSums записывает суммы шапки, пересчитанные разноской, если они изменились. Суммы меняются до связи с
// операцией: у разнесенной продажи их менять нельзя.
func updateSalesSums(ctx context.Context, tx *sql.Tx, cur ledger.SalesTable, plan ledger.SalesPostPlan) error {
	if plan.AmountSum == cur.AmountSum && plan.LocationAmount == cur.LocationAmount {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sales_table SET amount_sum = ?, location_amount = ? WHERE id = ?`,
		int64(plan.AmountSum), int64(plan.LocationAmount), int64(cur.ID)); err != nil {
		return fmt.Errorf("update amounts of sale %d: %w", cur.ID, err)
	}
	return nil
}

// writeSalesBatch создает и проводит операцию главной книги продажи (при действующем обходе защит автоматических
// операций) и связывает ее с продажей. Нарушения проведения возвращаются без изменения полей.
func writeSalesBatch(ctx context.Context, tx *sql.Tx, cur ledger.SalesTable, plan ledger.SalesPostPlan,
	accounts ledger.DocPostAccounts) (vs []ledger.Violation, err error) {
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.Sales,
			Lines: ledger.SalesLines(plan, accounts)}
		batch, werr := writeBatch(ctx, tx, in, in.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		if _, werr = tx.ExecContext(ctx, `UPDATE sales_table SET ledger_batch_id = ? WHERE id = ?`,
			int64(batch), int64(cur.ID)); werr != nil {
			return fmt.Errorf("link sale %d to batch %d: %w", cur.ID, batch, werr)
		}
		return nil
	})
	return vs, err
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
// сбрасывает sales_table.ledger_batch_id (до удаления: разнесенную продажу удалять и менять нельзя), обнуляет
// себестоимость строк и удаляет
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
		// Себестоимость вычисляет разноска: у неразнесенной продажи она нулевая.
		if _, uerr = tx.ExecContext(ctx, `UPDATE sales_line SET cost = 0 WHERE sales_table_id = ?`, int64(id)); uerr != nil {
			return fmt.Errorf("clear costs of sale %d: %w", id, uerr)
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
