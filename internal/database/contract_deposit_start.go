package database

import (
	"context"
	"database/sql"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// depositStartViolations проверяет начальный взнос start нового договора in до записи: правила без БД
// (ledger.ContractDepositStartViolations) и счет списания по БД, как у пополнения: существует, не виртуальный и не
// торговый, в валюте договора (если она задана) и не совпадает со счетом вклада. Пути полей - deposit_start.*.
func depositStartViolations(ctx context.Context, q queryer, in ledger.ContractInput,
	start *ledger.ContractDepositStartInput) ([]ledger.Violation, error) {
	if start == nil {
		return nil, nil
	}
	vs := ledger.ContractDepositStartViolations(in.Kind, *start)
	if in.Kind != ledger.ContractKindDeposit || start.AccountID == 0 {
		return vs, nil
	}
	_, accVs, err := checkedTermsAccounts(ctx, q, in.Currency, []termsAccount{
		{start.AccountID, ledger.FieldContractDepositStartAccount, ledger.ContractAccountUnknown}})
	if err != nil {
		return nil, err
	}
	if len(accVs) == 0 && in.Deposit != nil && start.AccountID == in.Deposit.DepositAccountID {
		accVs = append(accVs, ledger.ContractAccountSameAsDepositIn(ledger.FieldContractDepositStartAccount, start.AccountID))
	}
	return append(vs, accVs...), nil
}

// createDepositStart создает и проводит в транзакции tx открытие и пополнение (сумма, счет списания и примечание из
// start) только что записанного вклада id - теми же правилами, что и по отдельности (saveStateOperationTx,
// saveDepositOperationTx, changeContractBatchPostingTx). Момент обеих операций - местная полночь даты начала договора
// (без даты - текущего дня). Нарушения переносятся на поля запроса (ledger.DepositStartViolations); откатывает
// транзакцию вызывающий.
func createDepositStart(ctx context.Context, tx *sql.Tx, id ledger.ContractID,
	start ledger.ContractDepositStartInput) ([]ledger.Violation, error) {
	c, err := getContract(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	date := c.DateStart
	if date == 0 {
		date = ledger.LocalDate(FormatDateTime(now()), userLocation)
	}
	moment := ledger.LocalDateTimeUTC(date, 0, userLocation)
	open, vs, err := saveStateOperationTx(ctx, tx, 0, ledger.ContractStateOperationInput{ContractID: id,
		Operation: ledger.ContractOpOpen, DateTime: moment})
	if err == nil && len(vs) == 0 {
		vs, err = changeContractBatchPostingTx(ctx, tx, open.ID, true)
	}
	if err != nil || len(vs) > 0 {
		return ledger.DepositStartViolations(vs), err
	}
	top, vs, err := saveDepositOperationTx(ctx, tx, 0, ledger.ContractDepositOperationInput{ContractID: id,
		Operation: ledger.ContractOpTopup, DateTime: moment, Note: start.Note, AccountID: start.AccountID, Amount: start.Amount})
	if err == nil && len(vs) == 0 {
		vs, err = changeContractBatchPostingTx(ctx, tx, top.ID, true)
	}
	return ledger.DepositStartViolations(vs), err
}
