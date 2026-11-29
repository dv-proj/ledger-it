package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Изменение условий трудового договора: таблица contract_work_amend и условия contract_work (см. amendKinds).

// insertWorkAmend вставляет новые условия трудового договора изменения условий id в валюте currency.
func insertWorkAmend(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, currency ledger.CurrencyID,
	t ledger.ContractTermsInput) error {
	w := t.Work
	if w == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_work_amend (batch_id, kind_id, currency_id, new_salary,
	  new_income_account_id) VALUES (?, 'work', ?, ?, ?)`, int64(id), string(currency), nullableID(int64(w.Salary)),
		nullableID(int64(w.IncomeAccountID))); err != nil {
		return fmt.Errorf("insert work values of contract amendment %d: %w", id, err)
	}
	return nil
}

// setWorkAmendOld записывает (old с условиями трудового договора) или очищает прежние условия изменения условий id.
func setWorkAmendOld(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, old *ledger.ContractTerms) error {
	var salary, income any
	if old != nil && old.Work != nil {
		salary, income = nullableID(int64(old.Work.Salary)), nullableID(int64(old.Work.IncomeAccount.ID))
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_work_amend SET old_salary = ?, old_income_account_id = ? WHERE batch_id = ?`,
		salary, income, int64(id)); err != nil {
		return fmt.Errorf("set posting of contract amendment %d: %w", id, err)
	}
	return nil
}

// applyWorkTerms записывает условия трудового договора из t (если они есть) в договор id (contract_work).
func applyWorkTerms(ctx context.Context, tx *sql.Tx, id ledger.ContractID, t ledger.ContractTerms) error {
	w := t.Work
	if w == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_work SET salary = ?, income_account_id = ? WHERE contract_id = ?`,
		nullableID(int64(w.Salary)), nullableID(int64(w.IncomeAccount.ID)), int64(id)); err != nil {
		return fmt.Errorf("set work terms of contract %d: %w", id, err)
	}
	return nil
}

// loadWorkAmends читает значения изменений условий трудового договора (условие in над contract_work_amend x) в
// значения операций, которые возвращает amend.
func loadWorkAmends(ctx context.Context, q rowsQueryer, in string, args []any,
	amend func(ledger.ContractBatchID) (*ledger.ContractAmend, error)) error {
	err := scanRows(ctx, q, `SELECT x.batch_id, ifnull(x.new_salary, 0), ifnull(x.old_salary, 0), `+accountColsOf("ni")+`, `+
		accountColsOf("oi")+` FROM contract_work_amend x`+accountJoinOf("ni", "x.new_income_account_id")+
		accountJoinOf("oi", "x.old_income_account_id")+in, args,
		func(scan func(...any) error) error {
			var (
				id     ledger.ContractBatchID
				nw, ow ledger.ContractWork
				ni, oi inventAccountColumns
			)
			if err := scan(append(append([]any{&id, &nw.Salary, &ow.Salary}, ni.dest()...), oi.dest()...)...); err != nil {
				return err
			}
			a, err := amend(id)
			if err != nil {
				return err
			}
			nw.IncomeAccount, ow.IncomeAccount = ni.value(), oi.value()
			a.New.Work = &nw
			if a.Old != nil {
				a.Old.Work = &ow
			}
			return nil
		})
	if err != nil {
		return fmt.Errorf("list work amendments: %w", err)
	}
	return nil
}
