package ledger

// contractKindSpec - поведение вида договора, о котором общий код договоров спрашивает вид, а не перебирает виды. Код
// вида - в файле contract_<вид>.go, вид регистрируется в contractKindSpecs. Функции блока реквизитов вида
// (Contract.<Вид>, ContractInput.<Вид>, ContractTerms.<Вид>, ContractTermsInput.<Вид>) ничего не делают и возвращают
// нулевые значения, если блока их вида нет. Необязательные поля - nil (у вида такого поведения нет).
type contractKindSpec struct {
	id ContractKindID
	// operations - операции вида со строками (кроме общих открытия, закрытия и изменения условий) в порядке показа и
	// типы операций главной книги, которыми они разносятся.
	operations []ContractLedgerLink
	// termsRemindOperations - операции, правила напоминаний которых - условия договора (TermsRemindOperations).
	termsRemindOperations []ContractOperationID
	// remindable - какие операции вида планируются правилами напоминаний (nil - операции со строками, допустимые для
	// вида).
	remindable func(o ContractOperationID) bool
	// paymentSplit - платеж (ContractOpPayment) гасит тело и проценты: суммы делятся по счету остатка
	// (FillContractBatchAmounts).
	paymentSplit bool

	// has сообщает, что в договоре задан блок реквизитов вида.
	has func(c Contract) bool
	// input переносит блок договора c в значения ввода in (Contract.Input).
	input func(c Contract, in *ContractInput)
	// inputViolations проверяет блок значений договора своего вида без БД (вызывается для in.Kind).
	inputViolations func(in ContractInput) []Violation
	// lockedFieldViolations проверяет, что у договора cur с операциями не меняется счет остатка (вызывается для in.Kind).
	lockedFieldViolations func(cur Contract, in ContractInput) []Violation
	// lockTerms отмечает (lock) поля блока, которые in меняет у договора cur после открытия (LockedTermsViolations).
	lockTerms func(cur Contract, in ContractInput, lock func(changed bool, field string))
	// withTerms переносит условия вида из t в копию блока значений договора res (ContractInput.WithTerms).
	withTerms func(in ContractInput, t ContractTermsInput, res *ContractInput)

	// terms переносит условия вида договора c в t (Contract.Terms).
	terms func(c Contract, t *ContractTerms)
	// termsInput переносит условия вида из t в значения ввода in (ContractTerms.Input).
	termsInput func(t ContractTerms, in *ContractTermsInput)
	// sameTerms сообщает, что условия вида в a и b совпадают (оба блока не заданы или равны).
	sameTerms func(a, b ContractTermsInput) bool
	// completeTerms переносит блок условий вида из t, а если его нет - из текущих условий cur, в res (вызывается для
	// вида договора, ContractTermsInput.Completed).
	completeTerms func(t, cur ContractTermsInput, res *ContractTermsInput)
	// termsViolations проверяет условия вида изменения условий договора c без БД (ContractAmendInputViolations).
	termsViolations func(c Contract, t ContractTermsInput) []Violation

	// balance - остаток договора по счету вида; nil - у вида остатка нет.
	balance *contractBalanceSpec
	// otherPaymentAccount и otherPaymentExpense - счета оплаты и расхода прочего платежа по умолчанию (nil - нет);
	// вызываются только для договора с блоком вида.
	otherPaymentAccount, otherPaymentExpense func(c Contract) AccountID
}

// contractBalanceSpec - остаток договора вида (Contract.Balance), который считается по счету остатка.
type contractBalanceSpec struct {
	// account возвращает счет остатка договора c (вызывается только для договора с блоком вида).
	account func(c Contract) AccountID
	// debt - остаток - долг: растет кредитом счета остатка (BalanceEffect меняет знак).
	debt bool
	// negativeViolations - нарушения отрицательного остатка after; nil - остаток может быть любого знака.
	negativeViolations func(after Amount) []Violation
	// notZero - нарушение закрытия договора с ненулевым остатком balance.
	notZero func(balance Amount) Violation
	// sameAs - нарушение "счет id поля field совпадает со счетом остатка".
	sameAs func(field string, id AccountID) Violation
}

// contractKindSpecs - виды договоров. Порядок - порядок блоков реквизитов в Contract: в нем общий код проверяет и
// переносит блоки (порядок показа видов - ContractKinds).
var contractKindSpecs = []*contractKindSpec{&depositKindSpec, &workKindSpec, &loanKindSpec, &vendorKindSpec}

// contractKindOf возвращает поведение вида id; nil - вид неизвестен.
func contractKindOf(id ContractKindID) *contractKindSpec {
	for _, k := range contractKindSpecs {
		if k.id == id {
			return k
		}
	}
	return nil
}

// blockKinds возвращает виды, блоки реквизитов которых заданы в договоре c, в порядке contractKindSpecs (у договора из
// БД - один, его вид).
func (c Contract) blockKinds() []*contractKindSpec {
	var res []*contractKindSpec
	for _, k := range contractKindSpecs {
		if k.has(c) {
			res = append(res, k)
		}
	}
	return res
}

// balanceSpec возвращает остаток первого заданного блока договора c, у вида которого он есть; nil - такого нет.
func (c Contract) balanceSpec() *contractBalanceSpec {
	for _, k := range c.blockKinds() {
		if k.balance != nil {
			return k.balance
		}
	}
	return nil
}

// blockAccount возвращает счет get первого заданного блока договора c, у вида которого он есть (get(k) не nil); 0 -
// такого нет.
func (c Contract) blockAccount(get func(k *contractKindSpec) func(Contract) AccountID) AccountID {
	for _, k := range c.blockKinds() {
		if f := get(k); f != nil {
			return f(c)
		}
	}
	return 0
}

// balanceAccountLocked возвращает нарушение изменения счета остатка (поле field) договора id с операциями: новый счет in
// задан и отличается от текущего cur.
func balanceAccountLocked(id ContractID, field string, cur, in AccountID) []Violation {
	if in == 0 || in == cur {
		return nil
	}
	return []Violation{ContractHasOperations(field, id)}
}

// sameBlock сообщает, что блоки a и b оба не заданы или равны.
func sameBlock[T comparable](a, b *T) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// ContractKindInputViolations проверяет блок реквизитов вида in.Kind значений договора in без БД
// (contractKindSpec.inputViolations: ContractDepositInputViolations, ContractWorkInputViolations и т. п.); у
// неизвестного вида нарушений нет.
func ContractKindInputViolations(in ContractInput) []Violation {
	if k := contractKindOf(in.Kind); k != nil {
		return k.inputViolations(in)
	}
	return nil
}
