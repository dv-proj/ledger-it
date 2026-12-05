package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
)

// Пути полей и ключи переводов нарушений изменения условий. Поля новых значений изменения условий совпадают с полями
// диалога договора (date_end, deposit.*, work.*).
const (
	FieldContractCapitalization = "deposit.capitalization"
	FieldContractRemindRules    = "rules"

	// KeyContractTermsLocked - после проведения открытия условия договора меняются только операцией «Изменение условий».
	KeyContractTermsLocked = "error.contract_terms_locked"
	// KeyContractNotAmend - операция не изменение условий.
	KeyContractNotAmend = "error.contract_not_amend"
	// KeyContractAmendNoChanges - новые значения не отличаются от текущих условий договора.
	KeyContractAmendNoChanges = "error.contract_amend_no_changes"
	// KeyContractAmendBeforeLast - изменение условий раньше последнего проведенного изменения условий договора.
	KeyContractAmendBeforeLast = "error.contract_amend_before_last"
	// KeyContractAmendNotLast - отменить можно только последнее проведенное изменение условий договора.
	KeyContractAmendNotLast = "error.contract_amend_not_last"
	// KeyContractDateEndBeforeOperations - дата окончания раньше даты последней проведенной операции договора.
	KeyContractDateEndBeforeOperations = "error.contract_date_end_before_operations"
)

// ContractDepositTerms - условия вклада, меняемые операцией «Изменение условий»: все параметры, кроме счета вклада.
type ContractDepositTerms struct {
	Rate            int64
	Capitalization  bool
	InterestAccount InventAccount
	PayoutAccount   InventAccount
}

// ContractDepositTermsInput - новые условия вклада при сохранении изменения условий.
type ContractDepositTermsInput struct {
	Rate              int64
	Capitalization    bool
	InterestAccountID AccountID
	PayoutAccountID   AccountID
}

// ContractLoanTerms - условия кредита, меняемые операцией «Изменение условий»: все реквизиты, кроме счета кредита, и
// периодичность платежей (единственное правило напоминаний операции «Платеж»; нулевое - правила нет).
type ContractLoanTerms struct {
	Rate            int64
	Amount          Amount
	PaymentsCount   int
	RepaymentKind   ContractRepaymentKindID
	InterestAccount InventAccount
	PaymentAccount  InventAccount
	PaymentRule     RemindRule
}

// ContractLoanTermsInput - новые условия кредита при сохранении изменения условий.
type ContractLoanTermsInput struct {
	Rate              int64
	Amount            Amount
	PaymentsCount     int
	RepaymentKind     ContractRepaymentKindID
	InterestAccountID AccountID
	PaymentAccountID  AccountID
	PaymentRule       RemindRule
}

// ContractTerms - условия договора, меняемые после открытия только операцией «Изменение условий»: дата окончания
// (YYYYMMDD, 0 - без окончания) и условия своего вида (у других видов nil). Новый вид договора добавляет сюда свое поле.
type ContractTerms struct {
	DateEnd int64
	Deposit *ContractDepositTerms
	Work    *ContractWork
	Loan    *ContractLoanTerms
	Vendor  *ContractVendorTerms
}

// ContractTermsInput - новые условия договора при сохранении изменения условий. Блок своего вида необязателен: nil -
// текущие значения договора (Completed); блоки других видов игнорируются.
type ContractTermsInput struct {
	DateEnd int64
	Deposit *ContractDepositTermsInput
	Work    *ContractWorkInput
	Loan    *ContractLoanTermsInput
	Vendor  *ContractVendorTermsInput
}

// ContractAmend - значения изменения условий: New - новые (ввел пользователь), Old - условия договора до проведения
// (записываются при проведении; nil у непроведенной операции).
type ContractAmend struct {
	New ContractTerms
	Old *ContractTerms
}

// ContractAmendInput - значения изменения условий при создании и изменении. ContractID нужен только при создании.
// Нулевой DateTime заменяется текущим моментом.
type ContractAmendInput struct {
	ContractID ContractID
	DateTime   int64
	Note       string
	Terms      ContractTermsInput
}

// Terms возвращает текущие условия договора.
func (c Contract) Terms() ContractTerms {
	t := ContractTerms{DateEnd: c.DateEnd}
	for _, k := range contractKindSpecs {
		k.terms(c, &t)
	}
	return t
}

// Input возвращает условия как значения ввода (счета - их id).
func (t ContractTerms) Input() ContractTermsInput {
	in := ContractTermsInput{DateEnd: t.DateEnd}
	for _, k := range contractKindSpecs {
		k.termsInput(t, &in)
	}
	return in
}

// Same сообщает, что условия t и u совпадают (счета сравниваются по id).
func (t ContractTerms) Same(u ContractTerms) bool {
	a, b := t.Input(), u.Input()
	if a.DateEnd != b.DateEnd {
		return false
	}
	for _, k := range contractKindSpecs {
		if !k.sameTerms(a, b) {
			return false
		}
	}
	return true
}

// Completed возвращает новые условия для договора c: блок вида договора, не заданный в t, заполняется текущими
// значениями договора; блоки других видов отбрасываются.
func (t ContractTermsInput) Completed(c Contract) ContractTermsInput {
	res := ContractTermsInput{DateEnd: t.DateEnd}
	if k := contractKindOf(c.Kind.ID); k != nil {
		k.completeTerms(t, c.Terms().Input(), &res)
	}
	return res
}

// ContractAmendInputViolations проверяет значения изменения условий договора c, не требующие БД: момент, новую дату
// окончания (корректна, не раньше начала), ставку вклада, обязательные счета вклада, оклад и условия кредита (ставка,
// сумма, число платежей, вид погашения, счета и правило периодичности платежей). terms - новые условия,
// дополненные текущими (ContractTermsInput.Completed). Счета, их валюту и границы по проведенным операциям проверяет
// слой БД.
func ContractAmendInputViolations(c Contract, dateTime int64, terms ContractTermsInput) []Violation {
	var vs []Violation
	if !ValidDateTime(dateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, dateTime))
	}
	switch {
	case terms.DateEnd != 0 && !ValidDate(terms.DateEnd):
		vs = append(vs, ContractDateInvalid(FieldContractDateEnd, terms.DateEnd))
	case terms.DateEnd != 0 && c.DateStart != 0 && terms.DateEnd < c.DateStart:
		vs = append(vs, ContractDatesOrder())
	}
	for _, k := range contractKindSpecs {
		vs = append(vs, k.termsViolations(c, terms)...)
	}
	return vs
}

// LockedTermsViolations возвращает нарушения изменения договора cur после проведения открытия (состояние не
// «Черновик»): кроме примечания ничего не меняется - условия меняет операция «Изменение условий», а набор аналитик, вид,
// валюта, дата начала, счет вклада и счет кредита не меняются никогда. Нулевые набор аналитик, вид и валюта, а также не
// заданные блоки вклада, работы и кредита считаются неизменными. Счет баланса договора с поставщиком меняется, пока не
// заблокирован (Contract.VendorBalanceAccountLocked).
func LockedTermsViolations(cur Contract, in ContractInput) []Violation {
	if cur.State.ID == ContractDraft {
		return nil
	}
	var vs []Violation
	lock := func(changed bool, field string) {
		if changed {
			vs = append(vs, ContractTermsLocked(field, cur.ID))
		}
	}
	lock(in.AnalyticSetID != 0 && in.AnalyticSetID != cur.AnalyticSet.ID, FieldContractAnalyticSet)
	lock(in.Kind != "" && in.Kind != cur.Kind.ID, FieldContractKind)
	lock(in.Currency != "" && in.Currency != cur.Currency.ID, FieldContractCurrency)
	lock(in.DateStart != cur.DateStart, FieldContractDateStart)
	lock(in.DateEnd != cur.DateEnd, FieldContractDateEnd)
	for _, k := range contractKindSpecs {
		k.lockTerms(cur, in, lock)
	}
	return vs
}

// TermsRemindOperations возвращает операции вида договора, правила напоминаний которых - условия договора: у такой
// операции не больше одного правила (ровно одно - для проведения открытия, ContractOpenViolations), после проведения
// открытия оно меняется только изменением условий (LockedRemindRulesViolations). Правила остальных операций
// редактируются свободно. У кредита это периодичность платежа (contractKindSpec.termsRemindOperations).
func (k ContractKindID) TermsRemindOperations() []ContractOperationID {
	if spec := contractKindOf(k); spec != nil {
		return slices.Clone(spec.termsRemindOperations)
	}
	return nil
}

// LockedRemindRulesViolations возвращает нарушения замены правил напоминаний договора cur правилами rules после
// проведения открытия: правила операций-условий (TermsRemindOperations) должны остаться прежними. Сравниваются только
// вид периода и число: диапазон уведомления (NotifyDays) - не условие договора и меняется свободно.
func LockedRemindRulesViolations(cur Contract, rules []ContractRemindRuleInput) []Violation {
	if cur.State.ID == ContractDraft {
		return nil
	}
	type rule struct {
		p   RemindPeriod
		day int
	}
	var vs []Violation
	for _, op := range cur.Kind.ID.TermsRemindOperations() {
		was, now := map[rule]bool{}, map[rule]bool{}
		for _, r := range cur.RemindRules {
			if r.Operation == op {
				was[rule{r.Period, r.DayNo}] = true
			}
		}
		for _, r := range rules {
			if r.Operation == op {
				now[rule{r.Period, r.DayNo}] = true
			}
		}
		if !maps.Equal(was, now) {
			vs = append(vs, ContractTermsLocked(FieldContractRemindRules, cur.ID))
		}
	}
	return vs
}

// ContractDateEndViolations проверяет, что дата окончания dateEnd (0 - без окончания) не раньше местной даты
// lastPosted (YYYYMMDD, 0 - проведенных операций нет) последней проведенной операции договора.
func ContractDateEndViolations(dateEnd, lastPosted int64) []Violation {
	if dateEnd == 0 || lastPosted == 0 || dateEnd >= lastPosted {
		return nil
	}
	return []Violation{contractViolation(FieldContractDateEnd, KeyContractDateEndBeforeOperations,
		fmt.Sprintf("end date %d is before the last posted operation date %d", dateEnd, lastPosted),
		map[string]string{ParamDate: strconv.FormatInt(lastPosted, 10)})}
}

// ContractAmendPostViolations проверяет проведение изменения условий b договора c: договор открыт; операция позже
// последнего проведенного изменения условий last (по моменту, затем номеру; nil - его нет); новые условия отличаются от
// текущих.
func ContractAmendPostViolations(c Contract, b ContractBatch, last *ContractBatch) []Violation {
	var vs []Violation
	if c.State.ID != ContractOpen {
		vs = append(vs, ContractNotOpen(c.ID))
	}
	if last != nil && (b.DateTime < last.DateTime || b.DateTime == last.DateTime && b.ID < last.ID) {
		vs = append(vs, contractViolation(FieldContractDateTime, KeyContractAmendBeforeLast,
			fmt.Sprintf("amendment %d is before the last posted amendment %d", b.ID, last.ID),
			map[string]string{FieldContractDateTime: strconv.FormatInt(last.DateTime, 10), "id": strconv.FormatInt(int64(last.ID), 10)}))
	}
	if b.Amend != nil && b.Amend.New.Same(c.Terms()) {
		vs = append(vs, contractViolation(FieldContractID, KeyContractAmendNoChanges,
			fmt.Sprintf("amendment %d does not change the contract terms", b.ID), nil))
	}
	return vs
}

// ContractTermsLocked создает нарушение "после открытия поле договора меняется только изменением условий" (field - поле).
func ContractTermsLocked(field string, id ContractID) Violation {
	return idViolation(field, KeyContractTermsLocked, int64(id),
		fmt.Sprintf("contract %d is open: %s changes only through a terms amendment", id, field))
}

// ContractNotAmend создает нарушение "операция не изменение условий: менять так нельзя".
func ContractNotAmend(id ContractBatchID) Violation {
	return contractViolation(FieldContractID, KeyContractNotAmend, fmt.Sprintf("contract operation %d is not an amendment", id),
		idParams(int64(id)))
}

// ContractAmendNotLast создает нарушение "отменить можно только последнее проведенное изменение условий" (last - оно).
func ContractAmendNotLast(id, last ContractBatchID) Violation {
	return contractViolation(FieldContractID, KeyContractAmendNotLast,
		fmt.Sprintf("amendment %d is not the last posted one (%d): cancel the later ones first", id, last),
		idParams(int64(last)))
}

// accountField - счет и путь его поля.
type accountField struct {
	id    AccountID
	field string
}

// depositTermsViolations проверяет ставку вклада (не отрицательна) и обязательные счета (выбраны).
func depositTermsViolations(rate int64, accounts []accountField) []Violation {
	var vs []Violation
	if rate < 0 {
		vs = append(vs, contractViolation(FieldContractDepositRate, KeyContractDepositRateInvalid,
			fmt.Sprintf("deposit rate %d must not be negative", rate), nil))
	}
	for _, a := range accounts {
		if a.id == 0 {
			vs = append(vs, contractViolation(a.field, KeyContractDepositAccountRequired, "deposit account "+a.field+" is required", nil))
		}
	}
	return vs
}
