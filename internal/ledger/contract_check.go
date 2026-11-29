package ledger

import (
	"slices"
	"time"
)

// Нарушения сохранения договора делятся на запрещающие и предупреждения.
//
// Запрещающие (договор не сохраняется никогда) - то, что БД не может хранить, или структурно неверное: не выбраны или
// неизвестны контрагент, вид, валюта; нет блока реквизитов своего вида; не выбраны обязательные счета вклада и кредита
// (NOT NULL); неизвестный счет; валюта счета не равна валюте договора (составные внешние ключи); счет виртуальный или
// торговый (триггеры); некорректные даты; отрицательные ставка и оклад, сумма кредита и число платежей не больше нуля,
// неизвестный вид погашения (CHECK и внешние ключи); смена вида, валюты, счета вклада или кредита при операциях
// (error.contract_has_operations); изменение условий после открытия (error.contract_terms_locked).
//
// Предупреждения (договор сохраняется после подтверждения пользователя) - согласованность значений, которую БД не
// проверяет: счет кредита не из раздела «Обязательства», счет совпадает со счетом кредита, счет кредита возобновляемой
// линии не выделенный, окончание договора раньше начала, счет баланса договора с поставщиком не из разделов «Активы» и
// «Обязательства», его счет издержек не из раздела «Издержки».
//
// Проведение открытия и изменения условий проверяет все правила (и запрещающие, и предупреждения) и при любом нарушении
// не выполняется.
var contractWarningKeys = map[string]bool{
	KeyContractLoanAccountKind:          true,
	KeyContractAccountSameAsLoan:        true,
	KeyContractLoanAccountNotDedicated:  true,
	KeyContractDatesOrder:               true,
	KeyContractVendorBalanceAccountKind: true,
	KeyContractVendorExpenseAccountKind: true,
}

// IsContractWarning сообщает, что нарушение сохранения договора v - предупреждение: договор с ним сохраняется после
// подтверждения пользователя (см. contractWarningKeys).
func IsContractWarning(v Violation) bool { return contractWarningKeys[v.Key] }

// SplitContractViolations делит нарушения сохранения договора на запрещающие и предупреждения, сохраняя порядок.
func SplitContractViolations(vs []Violation) (blocking, warnings []Violation) {
	for _, v := range vs {
		if IsContractWarning(v) {
			warnings = append(warnings, v)
		} else {
			blocking = append(blocking, v)
		}
	}
	return blocking, warnings
}

// UniqueViolations возвращает нарушения vs без повторов (одинаковые поле и ключ) в порядке первого появления.
func UniqueViolations(vs []Violation) []Violation {
	type id struct{ field, key string }
	seen := make(map[id]bool, len(vs))
	res := make([]Violation, 0, len(vs))
	for _, v := range vs {
		k := id{v.Field, v.Key}
		if seen[k] {
			continue
		}
		seen[k] = true
		res = append(res, v)
	}
	return res
}

// Input возвращает текущие значения договора c как значения ввода (счета - их id): по ним проведение открытия
// проверяет договор теми же правилами, что и сохранение.
func (c Contract) Input() ContractInput {
	in := ContractInput{CounterpartyID: c.Counterparty.ID, Kind: c.Kind.ID, Currency: c.Currency.ID, DateStart: c.DateStart,
		DateEnd: c.DateEnd, Note: c.Note}
	if d := c.Deposit; d != nil {
		in.Deposit = &ContractDepositInput{Rate: d.Rate, Capitalization: d.Capitalization, DepositAccountID: d.DepositAccount.ID,
			InterestAccountID: d.InterestAccount.ID, PayoutAccountID: d.PayoutAccount.ID}
	}
	if w := c.Work; w != nil {
		in.Work = &ContractWorkInput{Salary: w.Salary, IncomeAccountID: w.IncomeAccount.ID}
	}
	if l := c.Loan; l != nil {
		in.Loan = &ContractLoanInput{Revolving: l.Revolving, Rate: l.Rate, Amount: l.Amount, PaymentsCount: l.PaymentsCount,
			RepaymentKind: l.RepaymentKind, LoanAccountID: l.LoanAccount.ID, InterestAccountID: l.InterestAccount.ID,
			PaymentAccountID: l.PaymentAccount.ID}
	}
	if v := c.Vendor; v != nil {
		in.Vendor = &ContractVendorInput{BalanceAccountID: v.BalanceAccount.ID, ExpenseAccountID: v.ExpenseAccount.ID,
			LocationID: v.Location.ID, Template: vendorLineInputs(v.Template)}
	}
	return in
}

// WithTerms возвращает значения договора in с новыми условиями t (дата окончания и заданные блоки вида); счет вклада,
// счет кредита и вид кредита условиями не меняются. Блоки in не изменяются (копируются).
func (in ContractInput) WithTerms(t ContractTermsInput) ContractInput {
	res := in
	res.DateEnd = t.DateEnd
	if d := t.Deposit; d != nil && in.Deposit != nil {
		cp := *in.Deposit
		cp.Rate, cp.Capitalization, cp.InterestAccountID, cp.PayoutAccountID = d.Rate, d.Capitalization, d.InterestAccountID,
			d.PayoutAccountID
		res.Deposit = &cp
	}
	if w := t.Work; w != nil {
		cp := *w
		res.Work = &cp
	}
	if l := t.Loan; l != nil && in.Loan != nil {
		cp := *in.Loan
		cp.Rate, cp.Amount, cp.PaymentsCount, cp.RepaymentKind = l.Rate, l.Amount, l.PaymentsCount, l.RepaymentKind
		cp.InterestAccountID, cp.PaymentAccountID = l.InterestAccountID, l.PaymentAccountID
		res.Loan = &cp
	}
	if v := t.Vendor; v != nil && in.Vendor != nil {
		cp := *in.Vendor
		cp.ExpenseAccountID, cp.LocationID, cp.Template = v.ExpenseAccountID, v.LocationID, slices.Clone(v.Template)
		res.Vendor = &cp
	}
	return res
}

// ContractOperationSaveViolations собирает общие нарушения сохранения операции op договора c с моментом dateTime: при
// checkOpen (новая операция) договор должен быть открыт (error.contract_not_open), затем идут нарушения ввода inputVs
// (в том числе момента), затем, если момент корректен, его границы (ContractDateRangeViolations в часовом поясе loc).
func ContractOperationSaveViolations(c Contract, checkOpen bool, op ContractOperationID, dateTime int64, loc *time.Location,
	inputVs ...Violation) []Violation {
	var vs []Violation
	if checkOpen && c.State.ID != ContractOpen {
		vs = append(vs, ContractNotOpen(c.ID))
	}
	vs = append(vs, inputVs...)
	if ValidDateTime(dateTime) {
		vs = append(vs, ContractDateRangeViolations(c, op, dateTime, loc)...)
	}
	return vs
}

// ContractStatePostingViolations проверяет, что состояние договора c допускает проведение (post) или отмену
// проведения операции op (открытие или закрытие); posted - есть ли у договора проведенные выплаты (нужно только для
// отмены открытия).
func ContractStatePostingViolations(c Contract, op ContractOperationID, post, hasPostedPayouts bool) []Violation {
	from, to, _ := op.Transition()
	switch {
	case post && c.State.ID != from:
		if op == ContractOpOpen {
			return []Violation{ContractNotDraft(c.ID)}
		}
		return []Violation{ContractNotOpen(c.ID)}
	case post:
		return nil
	case op == ContractOpClose && c.State.ID != to:
		return []Violation{ContractNotClosed(c.ID)}
	case op == ContractOpOpen && c.State.ID == ContractClosed:
		return []Violation{ContractIsClosed(c.ID)}
	case op == ContractOpOpen && c.State.ID != to:
		return []Violation{ContractNotOpen(c.ID)}
	case op == ContractOpOpen && hasPostedPayouts:
		return []Violation{ContractHasPostedOperations(c.ID)}
	}
	return nil
}

// ContractLockedFieldViolations возвращает нарушения изменения вида, валюты и счета остатка (вклада, кредита, баланса
// договора с поставщиком) договора cur, у которого есть операции.
func ContractLockedFieldViolations(cur Contract, in ContractInput) []Violation {
	if !cur.HasOperations {
		return nil
	}
	var vs []Violation
	if in.Kind != "" && in.Kind != cur.Kind.ID {
		vs = append(vs, ContractHasOperations(FieldContractKind, cur.ID))
	}
	if in.Currency != "" && in.Currency != cur.Currency.ID {
		vs = append(vs, ContractHasOperations(FieldContractCurrency, cur.ID))
	}
	// Остаток вклада считается по счету вклада: с операциями его менять нельзя.
	if in.Kind == ContractKindDeposit && cur.Deposit != nil && in.Deposit != nil &&
		in.Deposit.DepositAccountID != 0 && in.Deposit.DepositAccountID != cur.Deposit.DepositAccount.ID {
		vs = append(vs, ContractHasOperations(FieldContractDepositAccount, cur.ID))
	}
	// Остаток долга считается по счету кредита: с операциями его менять нельзя.
	if in.Kind == ContractKindLoan && cur.Loan != nil && in.Loan != nil &&
		in.Loan.LoanAccountID != 0 && in.Loan.LoanAccountID != cur.Loan.LoanAccount.ID {
		vs = append(vs, ContractHasOperations(FieldContractLoanAccount, cur.ID))
	}
	// Баланс договора с поставщиком считается по счету баланса: с операциями его менять нельзя.
	if in.Kind == ContractKindVendor && cur.Vendor != nil && in.Vendor != nil &&
		in.Vendor.BalanceAccountID != 0 && in.Vendor.BalanceAccountID != cur.Vendor.BalanceAccount.ID {
		vs = append(vs, ContractHasOperations(FieldContractVendorBalanceAccount, cur.ID))
	}
	return vs
}
