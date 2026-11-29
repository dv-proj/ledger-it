package ledger

import "fmt"

// Пути полей и ключи переводов нарушений прочего платежа по договору.
const (
	FieldContractExpenseAccount = "expense_account_id"

	// KeyContractNotOtherPayment - операция не прочий платеж.
	KeyContractNotOtherPayment = "error.contract_not_other_payment"
	// KeyContractExpenseAccountRequired - счет расхода прочего платежа не выбран.
	KeyContractExpenseAccountRequired = "error.contract_expense_account_required"
	// KeyContractExpenseSameAsPayment - счет расхода совпадает со счетом оплаты.
	KeyContractExpenseSameAsPayment = "error.contract_expense_account_same_as_payment"
)

// ContractOtherPaymentInput - значения прочего платежа по договору (комиссии, пени, штрафы, страховка) при создании и
// изменении. ContractID нужен только при создании. Нулевой DateTime заменяется текущим моментом. Amount - больше нуля.
// ExpenseAccountID - счет расхода (обязателен, строка Дт); AccountID - счет оплаты (contract_batch.account_id, строка
// Кт), 0 - счет оплаты по умолчанию (Contract.OtherPaymentDefaultAccount). У договора с поставщиком ExpenseAccountID = 0 -
// счет издержек договора (Contract.OtherPaymentDefaultExpense), а счета оплаты по умолчанию нет.
type ContractOtherPaymentInput struct {
	ContractID       ContractID
	DateTime         int64
	Note             string
	ExpenseAccountID AccountID
	AccountID        AccountID
	Amount           Amount
}

// OtherPaymentDefaultAccount возвращает счет оплаты прочего платежа по умолчанию (0 - его нет): у вклада - счет
// зачисления, у кредита - счет оплаты. Новый вид договора с прочим платежом добавляет сюда свой счет.
func (c Contract) OtherPaymentDefaultAccount() AccountID {
	switch {
	case c.Deposit != nil:
		return c.Deposit.PayoutAccount.ID
	case c.Loan != nil:
		return c.Loan.PaymentAccount.ID
	}
	return 0
}

// OtherPaymentDefaultExpense возвращает счет расхода прочего платежа по умолчанию (0 - его нет): у договора с
// поставщиком - счет издержек.
func (c Contract) OtherPaymentDefaultExpense() AccountID {
	if c.Vendor != nil {
		return c.Vendor.ExpenseAccount.ID
	}
	return 0
}

// BalanceAccount возвращает счет договора, по которому считается его остаток (счет вклада, счет кредита или счет
// баланса договора с поставщиком; 0 - такого нет): прочий платеж его не затрагивает.
func (c Contract) BalanceAccount() AccountID {
	switch {
	case c.Deposit != nil:
		return c.Deposit.DepositAccount.ID
	case c.Loan != nil:
		return c.Loan.LoanAccount.ID
	case c.Vendor != nil:
		return c.Vendor.BalanceAccount.ID
	}
	return 0
}

// ContractOtherPaymentInputViolations проверяет значения прочего платежа, не требующие БД: момент, сумму и выбор счета
// расхода. Существование и пригодность счетов проверяет слой БД.
func ContractOtherPaymentInputViolations(in ContractOtherPaymentInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, in.DateTime))
	}
	if in.Amount <= 0 {
		vs = append(vs, ContractAmountInvalid(in.Amount))
	}
	if in.ExpenseAccountID == 0 {
		vs = append(vs, contractViolation(FieldContractExpenseAccount, KeyContractExpenseAccountRequired, "expense account is required", nil))
	}
	return vs
}

// ContractOtherPaymentLines строит строки прочего платежа на сумму amount (больше нуля): Дт счет расхода expense / Кт
// счет оплаты payment.
func ContractOtherPaymentLines(expense, payment AccountID, amount Amount) []ContractDepositLine {
	return []ContractDepositLine{{expense, amount}, {payment, -amount}}
}

// ContractExpenseSameAsPayment создает нарушение "счет расхода совпадает со счетом оплаты".
func ContractExpenseSameAsPayment(id AccountID) Violation {
	return contractViolation(FieldContractExpenseAccount, KeyContractExpenseSameAsPayment,
		fmt.Sprintf("expense account %d is the payment account", id), inventIDParams(int64(id)))
}

// ContractNotOtherPayment создает нарушение "операция не прочий платеж: менять так нельзя".
func ContractNotOtherPayment(id ContractBatchID) Violation {
	return contractViolation(FieldContractID, KeyContractNotOtherPayment, fmt.Sprintf("contract operation %d is not an other payment", id),
		inventIDParams(int64(id)))
}

// ContractAccountSameAsDepositIn создает нарушение "счет совпадает со счетом вклада" для поля field.
func ContractAccountSameAsDepositIn(field string, id AccountID) Violation {
	return contractViolation(field, KeyContractAccountSameAsDeposit,
		fmt.Sprintf("account %d is the deposit account of the contract", id), inventIDParams(int64(id)))
}
