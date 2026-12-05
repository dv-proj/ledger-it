package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Смена счета баланса договора с поставщиком (пока он не заблокирован, ledger.Contract.VendorBalanceAccountLocked).

// vendorBalanceChanged сообщает, что in меняет счет баланса договора с поставщиком cur, оставляя его вид.
func vendorBalanceChanged(cur ledger.Contract, in ledger.ContractInput) bool {
	return cur.Vendor != nil && in.Vendor != nil && (in.Kind == "" || in.Kind == cur.Kind.ID) &&
		in.Vendor.BalanceAccountID != cur.Vendor.BalanceAccount.ID
}

// vendorBalanceDraftViolations проверяет, что новый счет баланса account не использован в неразнесенных операциях
// договора id (счет оплаты или счет строки): иначе обе стороны проводки попали бы на один счет.
func vendorBalanceDraftViolations(ctx context.Context, q queryer, id ledger.ContractID,
	account ledger.AccountID) ([]ledger.Violation, error) {
	var used bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM contract_batch b
	    WHERE b.contract_id = ?1 AND b.posted = 0 AND b.account_id = ?2)
	  OR EXISTS (SELECT 1 FROM contract_batch b JOIN contract_trans t ON t.batch_id = b.id
	    WHERE b.contract_id = ?1 AND b.posted = 0 AND t.account_id = +?2)`, int64(id), int64(account)).Scan(&used); err != nil {
		return nil, fmt.Errorf("check drafts of contract %d: %w", id, err)
	}
	if used {
		return []ledger.Violation{ledger.ContractAccountSameAsVendorBalance(ledger.FieldContractVendorBalanceAccount, account)}, nil
	}
	return nil, nil
}

// moveVendorDraftLines переносит строки неразнесенных операций договора cur с прежнего счета баланса на account:
// платежи и возвраты хранят строки, и без переноса провелись бы по прежнему счету. Строки поставки строятся при
// разноске по счету договора.
func moveVendorDraftLines(ctx context.Context, tx *sql.Tx, cur ledger.Contract, account ledger.AccountID) error {
	if _, err := tx.ExecContext(ctx, `UPDATE contract_trans SET account_id = ?
	  WHERE account_id = ? AND batch_id IN (SELECT id FROM contract_batch WHERE contract_id = ? AND posted = 0)`,
		int64(account), int64(cur.Vendor.BalanceAccount.ID), int64(cur.ID)); err != nil {
		return fmt.Errorf("move draft lines of contract %d: %w", cur.ID, err)
	}
	return nil
}

// moveDraftsToVendorBalance переносит черновики договора-черновика cur на новый счет баланса из in, если он меняется;
// при нарушениях (vendorBalanceDraftViolations) ничего не записано.
func moveDraftsToVendorBalance(ctx context.Context, tx *sql.Tx, cur ledger.Contract,
	in ledger.ContractInput) ([]ledger.Violation, error) {
	if !vendorBalanceChanged(cur, in) {
		return nil, nil
	}
	vs, err := vendorBalanceDraftViolations(ctx, tx, cur.ID, in.Vendor.BalanceAccountID)
	if err != nil || len(vs) > 0 {
		return vs, err
	}
	return nil, moveVendorDraftLines(ctx, tx, cur, in.Vendor.BalanceAccountID)
}

// changeVendorBalanceAccount меняет счет баланса открытого договора cur на account в транзакции tx: счет проверяется
// как при сохранении договора. Возвращает запрещающие нарушения (тогда ничего не записано) и предупреждения (счет
// записан: без подтверждения вызывающий откатывает транзакцию).
func changeVendorBalanceAccount(ctx context.Context, tx *sql.Tx, cur ledger.Contract,
	account ledger.AccountID) ([]ledger.Violation, error) {
	if account == 0 {
		return []ledger.Violation{ledger.ContractVendorBalanceAccountRequired()}, nil
	}
	accs, vs, err := checkedTermsAccounts(ctx, tx, cur.Currency.ID, []termsAccount{
		{account, ledger.FieldContractVendorBalanceAccount, ledger.ContractAccountUnknown}})
	if err != nil {
		return nil, err
	}
	if account == cur.Vendor.ExpenseAccount.ID {
		vs = append(vs, ledger.ContractAccountSameAsVendorBalance(ledger.FieldContractVendorBalanceAccount, account))
	}
	draftVs, err := vendorBalanceDraftViolations(ctx, tx, cur.ID, account)
	if err != nil {
		return nil, err
	}
	vs = append(vs, draftVs...)
	if id := accs[0].ID; id != 0 {
		kind, kerr := accountKindOf(ctx, tx, id)
		if kerr != nil {
			return nil, kerr
		}
		if kind != ledger.KindAssets && kind != ledger.KindLiabilities {
			vs = append(vs, ledger.ContractVendorBalanceAccountKindInvalid(id))
		}
	}
	if blocking, _ := ledger.SplitContractViolations(vs); len(blocking) > 0 {
		return vs, nil
	}
	if err = moveVendorDraftLines(ctx, tx, cur, account); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE contract_vendor SET balance_account_id = ? WHERE contract_id = ?`,
		int64(account), int64(cur.ID)); err != nil {
		return nil, fmt.Errorf("set balance account of contract %d: %w", cur.ID, err)
	}
	return vs, nil
}
