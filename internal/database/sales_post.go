package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// salesPostAccounts находит счета, нужные для проводок разноски продажи: торговые счета валют шапки и склада (при
// торговых проводках; нет торгового счета валюты - нарушение).
func salesPostAccounts(ctx context.Context, q dbReader,
	p ledger.SalesPostPlan) (acc ledger.DocPostAccounts, vs []ledger.Violation, err error) {
	if p.Trading {
		if acc, vs, err = docTradingAccounts(ctx, q, p.HeaderCurrency, p.LocationCurrency, ledger.FieldSalesAccount,
			ledger.FieldSalesLocation); err != nil {
			return acc, nil, err
		}
	}
	return acc, vs, nil
}

// computeSalesCosts вычисляет себестоимость строк продажи t: у FIFO-номенклатуры - по партиям склада
// (fifoAllocator.expense: части записываются в Lots строки, себестоимость - их сумма), у остальной - по остаткам средней
// (строки item_lot_id = 0) ее склада (ledger.SalesCosts); записывает себестоимость в строки t и в sales_line.cost (продажа
// еще не разнесена). Не хватает остатка партий - нарушение error.stock_insufficient.
func computeSalesCosts(ctx context.Context, tx *sql.Tx, t *ledger.SalesTable) ([]ledger.Violation, error) {
	stocks := map[ledger.ItemID]ledger.StockBalance{}
	if t.Location.ID != 0 {
		err := scanRows(ctx, tx, `SELECT item_id, qty, amount FROM item_stocks WHERE location_id = ? AND item_lot_id = 0`,
			[]any{int64(t.Location.ID)}, func(scan func(...any) error) error {
				var item ledger.ItemID
				var s ledger.StockBalance
				if err := scan(&item, &s.Qty, &s.Amount); err != nil {
					return err
				}
				stocks[item] = s
				return nil
			})
		if err != nil {
			return nil, fmt.Errorf("read stocks of location %d: %w", t.Location.ID, err)
		}
	}
	costs, err := ledger.SalesCosts(t.Lines, stocks)
	if err != nil {
		return nil, fmt.Errorf("compute costs of sale %d: %w", t.ID, err)
	}
	if vs, ferr := salesFIFOCosts(ctx, tx, t, costs); ferr != nil || len(vs) > 0 {
		return vs, ferr
	}
	for i := range t.Lines {
		if t.Lines[i].Cost == costs[i] {
			continue
		}
		t.Lines[i].Cost = costs[i]
		if _, err = tx.ExecContext(ctx, `UPDATE sales_line SET cost = ? WHERE id = ?`, int64(costs[i]), t.Lines[i].ID); err != nil {
			return nil, fmt.Errorf("update cost of sale line %d: %w", t.Lines[i].ID, err)
		}
	}
	return nil, nil
}

// salesFIFOCosts строит части по партиям строк-товаров продажи t с FIFO-номенклатурой и количеством (строки одной
// номенклатуры берут партии по очереди): части - в Lots строки, их сумма - в costs[i] вместо средней.
func salesFIFOCosts(ctx context.Context, tx *sql.Tx, t *ledger.SalesTable, costs []ledger.Amount) ([]ledger.Violation, error) {
	if t.Location.ID == 0 {
		return nil, nil
	}
	var items []ledger.ItemID
	for _, l := range t.Lines {
		if !l.IsService() && l.Qty > 0 {
			items = append(items, l.Item.ID)
		}
	}
	if len(items) == 0 {
		return nil, nil
	}
	methods, err := itemCostMethods(ctx, tx, items)
	if err != nil {
		return nil, err
	}
	a := newFIFOAllocator(tx)
	for i := range t.Lines {
		l := &t.Lines[i]
		if l.IsService() || l.Qty <= 0 || methods[l.Item.ID] != ledger.CostFIFO {
			continue
		}
		parts, vs, aerr := a.expense(ctx, ledger.StockKey{Item: l.Item.ID, Location: t.Location.ID}, l.Qty)
		if aerr != nil || len(vs) > 0 {
			return vs, aerr
		}
		l.Lots, costs[i] = parts, ledger.LotPartsAmount(parts)
	}
	return nil, nil
}

// PostSalesTable разносит продажу в одной транзакции: вычисляет себестоимость товаров (средняя по остатку склада или по
// партиям FIFO, сохраняется в sales_line.cost), проверяет полноту и строит проводки (ledger.SalesPostViolations) - дебет счета шапки
// на сумму выручки с покупателем, кредит подобранного счета дохода каждой строки (у услуги с номенклатурой и
// количеством -qty, без склада), у товара еще кредит счета склада на себестоимость с номенклатурой, складом и -qty и
// дебет подобранного счета себестоимости (в валюте шапки - по курсу документа), доход в валюте склада - долей
// location_amount, а при двух валютах еще пару торговых проводок; строит аналитику каждой проводки
// (ledger.SalesPostPlan.EntryAnalytics: набор по умолчанию ее счета, поверх - шапка) и проверяет ее по набору счета;
// создает операцию главной книги типа sales (дата и
// примечание продажи), проводит ее штатным путем (postBatchTx: проверки типа, курс в exchange_rates, остатки счетов и
// достаточность остатка номенклатуры) и проставляет sales_table.ledger_batch_id. Суммы шапки перед разноской
// приводятся к правилам. При любом нарушении возвращает все найденные и ничего не меняет; у нарушений проводок в
// Params["sales_field"] указано поле продажи, которое нужно исправить. Продажа уже разнесена - нарушение; неизвестный
// id - ErrSalesNotFound.
func (s *Service) PostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error) {
	return inTx(ctx, s, "sale post", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		return postSalesTx(ctx, tx, id)
	}, func(tx *sql.Tx) (ledger.SalesTable, error) { return getSalesTable(ctx, tx, id) }))
}

// postSalesTx разносит продажу id в транзакции tx (см. PostSalesTable); возвращает нарушения.
func postSalesTx(ctx context.Context, tx *sql.Tx, id ledger.SalesID) ([]ledger.Violation, error) {
	cur, err := getSalesTable(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.SalesAlreadyPosted(id)}, nil
	}
	if vs, cerr := computeSalesCosts(ctx, tx, &cur); cerr != nil || len(vs) > 0 {
		return vs, cerr
	}
	plan, vs := ledger.SalesPostViolations(cur)
	if len(vs) > 0 {
		return vs, nil
	}
	accounts, vs, err := salesPostAccounts(ctx, tx, plan)
	if err != nil || len(vs) > 0 {
		return vs, err
	}
	if err = updateSalesSums(ctx, tx, cur, plan); err != nil {
		return nil, err
	}
	m := newAnalyticSetMerger(tx)
	an, err := readDocAnalytics(ctx, tx, m, cur.AnalyticSet.ID, nil, plan.EntryAccounts())
	if err != nil {
		return nil, err
	}
	sets, vs := plan.EntryAnalytics(an)
	if len(vs) > 0 {
		return vs, nil
	}
	lines := ledger.SalesLines(plan, accounts)
	if err = setEntryAnalytics(ctx, m, lines, sets); err != nil {
		return nil, err
	}
	vs, err = postDocBatch(ctx, tx, salesLink(id), ledger.BatchInput{DateTime: cur.DateTime,
		Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.Sales, Lines: lines})
	return withDocField(vs, ledger.ParamSalesField, func(v ledger.Violation) string {
		return ledger.SalesFieldOf(v, plan)
	}), err
}

// salesLink - связь продажи id с ее операцией главной книги.
func salesLink(id ledger.SalesID) docBatchLink {
	return docBatchLink{table: "sales_table", what: "sale", id: int64(id)}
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

// UnpostSalesTable отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostBatchTx: остатки счетов и номенклатуры возвращаются; курс в exchange_rates, как при UnpostBatch, остается),
// сбрасывает sales_table.ledger_batch_id (до удаления: разнесенную продажу удалять и менять нельзя), обнуляет
// себестоимость строк и удаляет
// операцию вместе с проводками. Если товар уже списан - нарушение error.stock_unpost_insufficient, ничего не
// меняется. Продажа не разнесена - нарушение; неизвестный id - ErrSalesNotFound.
func (s *Service) UnpostSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, []ledger.Violation, error) {
	return inTx(ctx, s, "sale unpost", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := getSalesTable(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if !cur.Posted {
			return []ledger.Violation{ledger.SalesNotPosted(id)}, nil
		}
		return unpostDocBatch(ctx, tx, salesLink(id), cur.BatchID, func() error {
			// Себестоимость вычисляет разноска: у неразнесенной продажи она нулевая.
			if _, cerr := tx.ExecContext(ctx, `UPDATE sales_line SET cost = 0 WHERE sales_table_id = ?`, int64(id)); cerr != nil {
				return fmt.Errorf("clear costs of sale %d: %w", id, cerr)
			}
			return nil
		})
	}, func(tx *sql.Tx) (ledger.SalesTable, error) { return getSalesTable(ctx, tx, id) }))
}
