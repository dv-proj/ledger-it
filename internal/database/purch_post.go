package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// purchPostAccounts находит счета, нужные для проводок разноски закупки: торговые счета валют шапки и склада (при
// торговых проводках; нет торгового счета валюты - нарушение).
func purchPostAccounts(ctx context.Context, q dbReader,
	p ledger.PurchPostPlan) (acc ledger.DocPostAccounts, vs []ledger.Violation, err error) {
	if p.Trading {
		if acc, vs, err = docTradingAccounts(ctx, q, p.HeaderCurrency, p.LocationCurrency, ledger.FieldPurchAccount,
			ledger.FieldPurchLocation); err != nil {
			return acc, nil, err
		}
	}
	return acc, vs, nil
}

// PostPurchTable разносит закупку в одной транзакции: проверяет ее полноту и строит проводки
// (ledger.PurchPostViolations) - кредит счета шапки на сумму строк с поставщиком (набор аналитик закупки), дебет счета
// каждой строки с объединением набора закупки и набора строки (у товара
// счета склада с номенклатурой, складом и количеством, у услуги подобранного счета расходов без склада), у товара
// «сразу в расход» еще списание со склада на подобранный счет расходов, проводки по счетам в валюте склада - долей
// location_amount, а при двух валютах еще пару торговых проводок; проверяет совместимость аналитики документа с наборами
// по умолчанию счетов (ledger.PurchAccountAnalyticViolations) и добавляет набор счета в каждую неторговую проводку с
// низшим приоритетом (строка, шапка, счет); создает операцию главной книги типа purch (дата и
// примечание закупки), проводит ее штатным путем (postBatchTx: проверки типа, курс в exchange_rates, остатки счетов и
// номенклатуры) и проставляет purch_table.ledger_batch_id. Суммы шапки перед разноской приводятся к правилам (сумма
// строк; при одной валюте location_amount = amount_sum). При любом нарушении возвращает все найденные и ничего не
// создает; у нарушений проводок в Params["purch_field"] указано поле закупки, которое нужно исправить. Закупка уже
// разнесена - нарушение; неизвестный id - ErrPurchNotFound.
func (s *Service) PostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error) {
	return inTx(ctx, s, "purchase post", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		return postPurchTx(ctx, tx, id)
	}, func(tx *sql.Tx) (ledger.PurchTable, error) { return getPurchTable(ctx, tx, id) }))
}

// postPurchTx разносит закупку id в транзакции tx (см. PostPurchTable); возвращает нарушения.
func postPurchTx(ctx context.Context, tx *sql.Tx, id ledger.PurchID) ([]ledger.Violation, error) {
	cur, err := getPurchTable(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.PurchAlreadyPosted(id)}, nil
	}
	plan, vs := ledger.PurchPostViolations(cur)
	if len(vs) > 0 {
		return vs, nil
	}
	accounts, vs, err := purchPostAccounts(ctx, tx, plan)
	if err != nil || len(vs) > 0 {
		return vs, err
	}
	if plan.AmountSum != cur.AmountSum || plan.LocationAmount != cur.LocationAmount {
		// Суммы шапки меняются до связи с операцией: у разнесенной закупки их менять нельзя.
		if _, err = tx.ExecContext(ctx, `UPDATE purch_table SET amount_sum = ?, location_amount = ? WHERE id = ?`,
			int64(plan.AmountSum), int64(plan.LocationAmount), int64(id)); err != nil {
			return nil, fmt.Errorf("update amounts of purchase %d: %w", id, err)
		}
	}
	m := newAnalyticSetMerger(tx)
	accIDs := []ledger.AccountID{cur.Account.ID}
	for _, l := range cur.Lines {
		accIDs = append(accIDs, l.Account.ID, l.ExpenseAccount.ID)
	}
	an, err := readDocAnalytics(ctx, tx, m, cur.AnalyticSet.ID, ledger.PurchLineAnalyticSets(cur), accIDs)
	if err != nil {
		return nil, err
	}
	if vs = ledger.PurchAccountAnalyticViolations(cur, an.DocAnalytics); len(vs) > 0 {
		return vs, nil
	}
	lineSets, err := m.mergeLines(ctx, cur.AnalyticSet.ID, ledger.PurchLineAnalyticSets(cur))
	if err != nil {
		return nil, err
	}
	lines := ledger.PurchLines(plan, accounts, lineSets)
	if err = an.mergeAccountAnalytics(ctx, m, lines, plan.AccountAnalytics); err != nil {
		return nil, err
	}
	vs, err = postDocBatch(ctx, tx, purchLink(id), ledger.BatchInput{DateTime: cur.DateTime,
		Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.Purch, Lines: lines})
	return withDocField(vs, ledger.ParamPurchField, func(v ledger.Violation) string {
		return ledger.PurchFieldOf(v, plan)
	}), err
}

// purchLink - связь закупки id с ее операцией главной книги.
func purchLink(id ledger.PurchID) docBatchLink {
	return docBatchLink{table: "purch_table", what: "purchase", id: int64(id)}
}

// UnpostPurchTable отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostDocBatch: остатки счетов и номенклатуры возвращаются; курс в exchange_rates, как при UnpostBatch, остается),
// сбрасывает purch_table.ledger_batch_id и удаляет операцию вместе с проводками. Если товар уже списан - нарушение
// error.stock_unpost_insufficient, ничего не меняется. Закупка не разнесена - нарушение; неизвестный id -
// ErrPurchNotFound.
func (s *Service) UnpostPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, []ledger.Violation, error) {
	return inTx(ctx, s, "purchase unpost", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := getPurchTable(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if !cur.Posted {
			return []ledger.Violation{ledger.PurchNotPosted(id)}, nil
		}
		return unpostDocBatch(ctx, tx, purchLink(id), cur.BatchID, nil)
	}, func(tx *sql.Tx) (ledger.PurchTable, error) { return getPurchTable(ctx, tx, id) }))
}
