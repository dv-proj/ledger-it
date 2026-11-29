package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// purchPostAccounts находит счета, нужные для проводок разноски закупки: торговые счета валют шапки и склада (при
// торговых проводках; нет торгового счета валюты - нарушение) и счета расходов, которые ведутся по контрагентам (в их
// проводку ставится поставщик).
func purchPostAccounts(ctx context.Context, q queryer, t ledger.PurchTable,
	p ledger.PurchPostPlan) (acc ledger.DocPostAccounts, vs []ledger.Violation, err error) {
	if p.Trading {
		if acc, vs, err = docTradingAccounts(ctx, q, p.HeaderCurrency, p.LocationCurrency, ledger.FieldPurchAccount,
			ledger.FieldPurchLocation); err != nil {
			return acc, nil, err
		}
	}
	var ids []ledger.AccountID
	for _, l := range t.Lines {
		if l.NeedsExpense() {
			ids = append(ids, l.ExpenseAccount.ID)
		}
	}
	acc.CounterpartyRequired, err = counterpartyRequiredOf(ctx, q, ids)
	return acc, vs, err
}

// PostPurchTable разносит закупку в одной транзакции: проверяет ее полноту и строит проводки
// (ledger.PurchPostViolations) - кредит счета шапки на сумму строк с поставщиком, дебет счета каждой строки (у товара
// счета склада с номенклатурой, складом и количеством, у услуги подобранного счета расходов без склада), у товара
// «сразу в расход» еще списание со склада на подобранный счет расходов, проводки по счетам в валюте склада - долей
// location_amount, а при двух валютах еще пару торговых проводок; создает операцию главной книги типа purch (дата и
// примечание закупки), проводит ее штатным путем (postBatchTx: проверки типа, курс в exchange_rates, остатки счетов и
// номенклатуры) и проставляет purch_table.ledger_batch_id. Суммы шапки перед разноской приводятся к правилам (сумма
// строк; при одной валюте location_amount = amount_sum). При любом нарушении возвращает все найденные и ничего не
// создает; у нарушений проводок в Params["purch_field"] указано поле закупки, которое нужно исправить. Закупка уже
// разнесена - нарушение; неизвестный id - ErrPurchNotFound.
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
	if plan.AmountSum != cur.AmountSum || plan.LocationAmount != cur.LocationAmount {
		// Суммы шапки меняются до связи с операцией: у разнесенной закупки их менять нельзя.
		if _, err = tx.ExecContext(ctx, `UPDATE purch_table SET amount_sum = ?, location_amount = ? WHERE id = ?`,
			int64(plan.AmountSum), int64(plan.LocationAmount), int64(id)); err != nil {
			return ledger.PurchTable{}, nil, fmt.Errorf("update amounts of purchase %d: %w", id, err)
		}
	}
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.Purch,
			Lines: ledger.PurchLines(plan, accounts)}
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
		return ledger.PurchTable{}, withDocField(vs, ledger.ParamPurchField, func(v ledger.Violation) string {
			return ledger.PurchFieldOf(v, plan)
		}), err
	}
	return commitPurchTable(ctx, tx, id)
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
