package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// workKindStore возвращает хранение вида «Работа» (см. contractKindStore): реквизиты contract_work, изменение условий -
// таблица contract_work_amend.
func workKindStore() contractKindStore {
	return contractKindStore{
		id:              ledger.ContractKindWork,
		deleteSQL:       `DELETE FROM contract_work WHERE contract_id = ?`,
		load:            loadContractWorks,
		write:           writeContractWork,
		inputViolations: workInputViolations,
		remindDraft: func(ctx context.Context, tx *sql.Tx, c ledger.Contract, sample ledger.ContractBatch, dateTime int64,
			note string) (ledger.ContractBatch, []ledger.Violation, error) {
			in := ledger.ContractPayoutInput{ContractID: c.ID, DateTime: dateTime, Note: note, AccountID: sample.Account.ID}
			for _, l := range sample.Lines {
				in.Lines = append(in.Lines, ledger.ContractPayoutLineInput{SalaryAccountID: l.SalaryAccount.ID, AccountID: l.Account.ID,
					CounterpartyID: l.Counterparty.ID, Amount: l.Positive()})
			}
			return savePayoutTx(ctx, tx, 0, in)
		},
		termsAccounts: func(t ledger.ContractTermsInput) []termsAccount {
			if w := t.Work; w != nil {
				return []termsAccount{{w.IncomeAccountID, ledger.FieldContractWorkIncomeAccount, ledger.ContractAccountUnknown}}
			}
			return nil
		},
		insertAmend: insertWorkAmend,
		setAmendOld: setWorkAmendOld,
		applyTerms:  applyWorkTerms,
		loadAmends:  loadWorkAmends,
	}
}

// loadContractWorks читает реквизиты трудовых договоров contracts (индекс по id - index), выбранных условием where, в
// их поля Work.
func loadContractWorks(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	rows, err := q.QueryContext(ctx, `SELECT w.contract_id, ifnull(w.salary, 0),
		a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom
		FROM contract_work w
		LEFT JOIN ledger_accounts a ON a.id = w.income_account_id LEFT JOIN currency c ON c.id = a.currency_id
		WHERE w.contract_id IN (SELECT d.id FROM contract_table d WHERE `+where+`)`, args...)
	if err != nil {
		return fmt.Errorf("list contract works: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id  ledger.ContractID
			w   ledger.ContractWork
			acc inventAccountColumns
		)
		if err = rows.Scan(append([]any{&id, &w.Salary}, acc.dest()...)...); err != nil {
			return fmt.Errorf("scan contract work: %w", err)
		}
		w.IncomeAccount = acc.value()
		i, ok := index[id]
		if !ok {
			return fmt.Errorf("contract work refers to unexpected contract %d", id)
		}
		contracts[i].Work = &w
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("list contract works: %w", err)
	}
	return nil
}

// writeContractWork вставляет реквизиты трудового договора id (contract_work): строка есть всегда, не заданные
// реквизиты - пустые.
func writeContractWork(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput) error {
	var w ledger.ContractWorkInput
	if in.Work != nil {
		w = *in.Work
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_work (contract_id, kind_id, currency_id, salary, income_account_id)
	  VALUES (?, 'work', ?, ?, ?)`, int64(id), string(in.Currency), nullableID(int64(w.Salary)),
		nullableID(int64(w.IncomeAccountID))); err != nil {
		return fmt.Errorf("insert work terms of contract %d: %w", id, err)
	}
	return nil
}

// workInputViolations проверяет по БД заданный счет доходов трудового договора: существует, не виртуальный и не
// торговый, в валюте договора (если она задана).
func workInputViolations(ctx context.Context, q queryer, _ ledger.ContractID, in ledger.ContractInput) ([]ledger.Violation, error) {
	if in.Work == nil {
		return nil, nil
	}
	_, vs, err := checkedTermsAccounts(ctx, q, in.Currency, []termsAccount{
		{in.Work.IncomeAccountID, ledger.FieldContractWorkIncomeAccount, ledger.ContractAccountUnknown}})
	return vs, err
}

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
