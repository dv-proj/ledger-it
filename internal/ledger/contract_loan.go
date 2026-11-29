package ledger

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// Пути полей и ключи переводов нарушений договоров вида «Кредит». Поля реквизитов совпадают с полями диалога
// договора и новых значений изменения условий (loan.*).
const (
	FieldContractLoan                = "loan"
	FieldContractLoanRate            = "loan.rate"
	FieldContractLoanAmount          = "loan.amount"
	FieldContractLoanPaymentsCount   = "loan.payments_count"
	FieldContractLoanRepaymentKind   = "loan.repayment_kind_id"
	FieldContractLoanAccount         = "loan.loan_account_id"
	FieldContractLoanInterestAccount = "loan.interest_account_id"
	FieldContractLoanPaymentAccount  = "loan.payment_account_id"
	FieldContractLoanRevolving       = "loan.revolving"
	FieldContractLoanPaymentPeriod   = "loan.payment_period_kind"
	FieldContractLoanPaymentDay      = "loan.payment_day_no"
	FieldContractBody                = "body"
	FieldContractInterest            = "interest"

	// KeyContractLoanRequired - реквизиты кредита не заданы.
	KeyContractLoanRequired = "error.contract_loan_required"
	// KeyContractLoanRateInvalid - ставка кредита отрицательна.
	KeyContractLoanRateInvalid = "error.contract_loan_rate_invalid"
	// KeyContractLoanAmountInvalid - сумма кредита не больше нуля.
	KeyContractLoanAmountInvalid = "error.contract_loan_amount_invalid"
	// KeyContractLoanPaymentsCountInvalid - число платежей не больше нуля.
	KeyContractLoanPaymentsCountInvalid = "error.contract_loan_payments_count_invalid"
	// KeyContractLoanRepaymentKindInvalid - вид погашения не выбран или неизвестен.
	KeyContractLoanRepaymentKindInvalid = "error.contract_loan_repayment_kind_invalid"
	// KeyContractLoanAccountRequired - счет реквизитов кредита не выбран.
	KeyContractLoanAccountRequired = "error.contract_loan_account_required"
	// KeyContractLoanAccountKind - счет кредита не из раздела «Обязательства».
	KeyContractLoanAccountKind = "error.contract_loan_account_kind"
	// KeyContractAccountSameAsLoan - счет совпадает со счетом кредита.
	KeyContractAccountSameAsLoan = "error.contract_account_same_as_loan"
	// KeyContractNotLoanOperation - операция не получение кредита и не платеж.
	KeyContractNotLoanOperation = "error.contract_not_loan_operation"
	// KeyContractLoanPaymentInvalid - части платежа отрицательны или их сумма не больше нуля.
	KeyContractLoanPaymentInvalid = "error.contract_loan_payment_invalid"
	// KeyContractLoanAmountExceeded - сумма получений превысила бы сумму кредита.
	KeyContractLoanAmountExceeded = "error.contract_loan_amount_exceeded"
	// KeyContractLoanBodyExceedsDebt - гашение тела больше остатка долга.
	KeyContractLoanBodyExceedsDebt = "error.contract_loan_body_exceeds_debt"
	// KeyContractLoanDebtNegative - остаток долга стал бы отрицательным.
	KeyContractLoanDebtNegative = "error.contract_loan_debt_negative"
	// KeyContractLoanDebtNotZero - остаток долга не равен нулю: закрыть нельзя.
	KeyContractLoanDebtNotZero = "error.contract_loan_debt_not_zero"
	// KeyContractLoanAmountBelowDrawn - новая сумма кредита меньше суммы проведенных получений.
	KeyContractLoanAmountBelowDrawn = "error.contract_loan_amount_below_drawn"
	// KeyContractLoanAccountNotDedicated - счет кредита возобновляемой линии используется другим договором (или счет
	// другого договора - счет кредита возобновляемой линии).
	KeyContractLoanAccountNotDedicated = "error.contract_loan_account_not_dedicated"
	// KeyContractLoanLimitExceeded - долг возобновляемой линии превысил бы лимит.
	KeyContractLoanLimitExceeded = "error.contract_loan_limit_exceeded"
	// KeyContractLoanLimitBelowDebt - новый лимит возобновляемой линии меньше текущего долга.
	KeyContractLoanLimitBelowDebt = "error.contract_loan_limit_below_debt"
	// KeyContractLoanPaymentsBelowMade - новое число платежей меньше числа проведенных платежей с гашением тела.
	KeyContractLoanPaymentsBelowMade = "error.contract_loan_payments_below_made"
	// KeyRemindTermsRuleCount - у операции-условия должно быть ровно одно правило напоминаний (проведение открытия).
	KeyRemindTermsRuleCount = "error.contract_remind_terms_rule_count"
	// KeyRemindTermsRuleSingle - у операции-условия допускается только одно правило напоминаний.
	KeyRemindTermsRuleSingle = "error.contract_remind_terms_rule_single"

	// Параметры нарушений: остаток долга, число и предел.
	paramDebt  = "debt"
	paramCount = "count"
	paramLimit = "limit"
)

// ContractRepaymentKindID - вид погашения тела кредита (contract_repayment_kind.id).
type ContractRepaymentKindID string

// Виды погашения тела кредита.
const (
	// RepaymentEqual - равными долями: тело каждого платежа = долг / оставшееся число платежей.
	RepaymentEqual ContractRepaymentKindID = "equal"
	// RepaymentAnnuity - аннуитет: платеж (тело и проценты) постоянен.
	RepaymentAnnuity ContractRepaymentKindID = "annuity"
)

// ContractRepaymentKinds возвращает виды погашения в порядке показа.
func ContractRepaymentKinds() []ContractRepaymentKindID {
	return []ContractRepaymentKindID{RepaymentEqual, RepaymentAnnuity}
}

// NameKey возвращает ключ перевода названия вида погашения.
func (k ContractRepaymentKindID) NameKey() string { return "contract_repayment_kind." + string(k) }

// Valid сообщает, что значение - известный вид погашения.
func (k ContractRepaymentKindID) Valid() bool { return slices.Contains(ContractRepaymentKinds(), k) }

// ContractRepaymentKind - вид погашения с названием на языке БД.
type ContractRepaymentKind struct {
	ID    ContractRepaymentKindID
	Label string
}

// ContractLoan - реквизиты договора вида «Кредит» (contract_loan). Rate - ставка годовых в сотых долях
// процента; Amount - сумма кредита в минимальных единицах валюты договора (у возобновляемой линии - лимит долга);
// PaymentsCount - число платежей. Счета вместе с валютой; все три обязательны и в валюте договора. Периодичность
// платежей - единственное правило напоминаний договора для операции «Платеж» (Contract.RemindRules).
//
// Revolving - возобновляемая линия (кредитная карта, овердрафт): долг - остаток счета кредита по всем проведенным
// проводкам главной книги, а не только по операциям договора; поэтому счет кредита выделенный. Меняется только в
// черновике (это вид кредита, а не условие изменения условий).
type ContractLoan struct {
	Revolving     bool
	Rate          int64
	Amount        Amount
	PaymentsCount int
	RepaymentKind ContractRepaymentKindID
	// LoanAccount - счет кредита (обязательства): не меняется после первой операции.
	LoanAccount InventAccount
	// InterestAccount - счет расходов на проценты.
	InterestAccount InventAccount
	// PaymentAccount - счет оплаты: получение кредита и платежи.
	PaymentAccount InventAccount
}

// ContractLoanInput - значения реквизитов кредита при сохранении договора.
type ContractLoanInput struct {
	Revolving         bool
	Rate              int64
	Amount            Amount
	PaymentsCount     int
	RepaymentKind     ContractRepaymentKindID
	LoanAccountID     AccountID
	InterestAccountID AccountID
	PaymentAccountID  AccountID
}

// ContractLoanDrawdownInput - значения получения кредита при создании и изменении. ContractID нужен только при создании.
// Нулевой DateTime заменяется текущим моментом. Amount - больше нуля. AccountID - счет оплаты (строка Дт), 0 - счет
// оплаты из реквизитов кредита.
type ContractLoanDrawdownInput struct {
	ContractID ContractID
	DateTime   int64
	Note       string
	AccountID  AccountID
	Amount     Amount
}

// ContractLoanPaymentInput - значения платежа по кредиту при создании и изменении. ContractID нужен только при
// создании. Нулевой DateTime заменяется текущим моментом. Body и Interest - гашение тела и процентов (не меньше 0, сумма
// больше 0). AccountID - счет оплаты (строка Кт на итог), 0 - счет оплаты из реквизитов кредита.
type ContractLoanPaymentInput struct {
	ContractID ContractID
	DateTime   int64
	Note       string
	AccountID  AccountID
	Body       Amount
	Interest   Amount
}

// PaymentRule возвращает правило периодичности платежей кредита (первое правило напоминаний операции «Платеж»); ok =
// false - правила нет.
func (c Contract) PaymentRule() (RemindRule, bool) {
	for _, r := range c.RemindRules {
		if r.Operation == ContractOpPayment {
			return RemindRule{Period: r.Period, DayNo: r.DayNo}, true
		}
	}
	return RemindRule{}, false
}

// ContractLoanInputViolations проверяет реквизиты кредита, не требующие БД: они обязательны у вида «Кредит»,
// ставка не отрицательна, сумма и число платежей больше нуля, вид погашения известен, три счета выбраны. Существование
// счетов, их пригодность, вид и валюту проверяет слой БД.
func ContractLoanInputViolations(in ContractInput) []Violation {
	if in.Kind != ContractKindLoan {
		return nil
	}
	if in.Loan == nil {
		return []Violation{contractViolation(FieldContractLoan, KeyContractLoanRequired, "loan parameters are required", nil)}
	}
	l := in.Loan
	return loanTermsViolations(l.Rate, l.Amount, l.PaymentsCount, l.RepaymentKind, []accountField{{l.LoanAccountID, FieldContractLoanAccount},
		{l.InterestAccountID, FieldContractLoanInterestAccount}, {l.PaymentAccountID, FieldContractLoanPaymentAccount}})
}

// loanTermsViolations проверяет ставку, сумму, число платежей, вид погашения и обязательные счета кредита.
func loanTermsViolations(rate int64, amount Amount, count int, kind ContractRepaymentKindID, accounts []accountField) []Violation {
	var vs []Violation
	if rate < 0 {
		vs = append(vs, contractViolation(FieldContractLoanRate, KeyContractLoanRateInvalid,
			fmt.Sprintf("loan rate %d must not be negative", rate), nil))
	}
	if amount <= 0 {
		vs = append(vs, contractViolation(FieldContractLoanAmount, KeyContractLoanAmountInvalid,
			fmt.Sprintf("loan amount %d must be positive", amount), nil))
	}
	if count <= 0 {
		vs = append(vs, contractViolation(FieldContractLoanPaymentsCount, KeyContractLoanPaymentsCountInvalid,
			fmt.Sprintf("payments count %d must be positive", count), nil))
	}
	if !kind.Valid() {
		vs = append(vs, contractViolation(FieldContractLoanRepaymentKind, KeyContractLoanRepaymentKindInvalid,
			fmt.Sprintf("unknown repayment kind %q", kind), map[string]string{"id": string(kind)}))
	}
	for _, a := range accounts {
		if a.id == 0 {
			vs = append(vs, contractViolation(a.field, KeyContractLoanAccountRequired, "loan account "+a.field+" is required", nil))
		}
	}
	return vs
}

// loanPaymentRuleViolations проверяет правило периодичности платежей r (новое значение изменения условий): вид периода
// известен, число в диапазоне вида, у правила days задана дата начала договора dateStart.
func loanPaymentRuleViolations(r RemindRule, dateStart int64) []Violation {
	maxDay := r.Period.MaxDayNo()
	switch {
	case maxDay == 0:
		return []Violation{contractViolation(FieldContractLoanPaymentPeriod, KeyRemindPeriodInvalid,
			fmt.Sprintf("unknown period kind %q", r.Period), nil)}
	case r.DayNo < 1 || r.DayNo > maxDay:
		return []Violation{contractViolation(FieldContractLoanPaymentDay, KeyRemindDayInvalid,
			fmt.Sprintf("day %d is out of range for period %q", r.DayNo, r.Period),
			map[string]string{"period_kind": string(r.Period), paramMin: "1", paramMax: strconv.Itoa(min(maxDay, 1<<30))})}
	case r.Period == RemindDays && dateStart == 0:
		return []Violation{RemindStartRequired()}
	}
	return nil
}

// ContractLoanAccountKindInvalid создает нарушение "счет кредита не из раздела «Обязательства»".
func ContractLoanAccountKindInvalid(id AccountID) Violation {
	return idViolation(FieldContractLoanAccount, KeyContractLoanAccountKind, int64(id),
		fmt.Sprintf("loan account %d is not a liabilities account", id))
}

// ContractAccountSameAsLoan создает нарушение "счет совпадает со счетом кредита" для поля field.
func ContractAccountSameAsLoan(field string, id AccountID) Violation {
	return idViolation(field, KeyContractAccountSameAsLoan, int64(id), fmt.Sprintf("account %d is the loan account of the contract", id))
}

// ContractAccountSameAsBalance создает нарушение "счет совпадает со счетом остатка договора c" (вклада, кредита или
// баланса договора с поставщиком) для поля field.
func ContractAccountSameAsBalance(c Contract, field string, id AccountID) Violation {
	if b := c.balanceSpec(); b != nil {
		return b.sameAs(field, id)
	}
	return ContractAccountSameAsDepositIn(field, id)
}

// ContractLoanAccountNotDedicated создает нарушение "счет id уже используется договором other" для поля field: счет
// кредита возобновляемой линии не может быть счетом кредита или вклада другого договора.
func ContractLoanAccountNotDedicated(field string, id AccountID, other ContractID) Violation {
	return contractViolation(field, KeyContractLoanAccountNotDedicated,
		fmt.Sprintf("account %d is used by contract %d: a revolving loan account must be dedicated", id, other),
		map[string]string{"id": strconv.FormatInt(int64(id), 10), "contract": strconv.FormatInt(int64(other), 10)})
}

// IsRevolving сообщает, что договор c - возобновляемая кредитная линия.
func (c Contract) IsRevolving() bool { return c.Loan != nil && c.Loan.Revolving }

// Available возвращает доступный остаток возобновляемой линии c: лимит минус долг (отрицателен, если долг сверх
// лимита); 0 у других договоров.
func (c Contract) Available() Amount {
	if !c.IsRevolving() {
		return 0
	}
	return c.Loan.Amount - c.Balance
}

// ContractLoanLimitViolations проверяет долг возобновляемой линии c после проведения или отмены проведения операции
// (after) для поля field: если долг растет, он не должен превысить лимит. Уменьшение долга (и долг сверх лимита от
// покупок по карте) не проверяется; у других договоров нарушений нет.
func ContractLoanLimitViolations(c Contract, field string, after Amount) []Violation {
	if !c.IsRevolving() || after <= c.Loan.Amount || after <= c.Balance {
		return nil
	}
	return []Violation{contractViolation(field, KeyContractLoanLimitExceeded,
		fmt.Sprintf("revolving loan debt %d would exceed the limit %d", after, c.Loan.Amount),
		map[string]string{paramLimit: strconv.FormatInt(int64(c.Loan.Amount), 10), paramDebt: strconv.FormatInt(int64(after), 10)})}
}

// ContractNotLoanOperation создает нарушение "операция не получение кредита и не платеж" (field - поле операции или
// FieldContractID у существующей операции).
func ContractNotLoanOperation(field string, op ContractOperationID) Violation {
	return contractViolation(field, KeyContractNotLoanOperation,
		fmt.Sprintf("operation %q is not a loan drawdown or payment", op), map[string]string{FieldBatchOperationID: string(op)})
}

// ContractLoanDrawdownInputViolations проверяет значения получения кредита, не требующие БД: момент и сумму.
func ContractLoanDrawdownInputViolations(in ContractLoanDrawdownInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, in.DateTime))
	}
	if in.Amount <= 0 {
		vs = append(vs, ContractAmountInvalid(in.Amount))
	}
	return vs
}

// ContractLoanPaymentInputViolations проверяет значения платежа по кредиту, не требующие БД: момент, части платежа не
// отрицательны, их сумма больше нуля и не переполняется.
func ContractLoanPaymentInputViolations(in ContractLoanPaymentInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, in.DateTime))
	}
	bad := func(field string, v Amount) Violation {
		return contractViolation(field, KeyContractLoanPaymentInvalid,
			fmt.Sprintf("payment part %s = %d: parts must not be negative and their sum must be positive", field, v), nil)
	}
	if in.Body < 0 {
		vs = append(vs, bad(FieldContractBody, in.Body))
	}
	if in.Interest < 0 {
		vs = append(vs, bad(FieldContractInterest, in.Interest))
	}
	if in.Body >= 0 && in.Interest >= 0 {
		if sum, err := AddAmounts(in.Body, in.Interest); err != nil || sum <= 0 {
			vs = append(vs, bad(FieldContractAmount, sum))
		}
	}
	return vs
}

// ContractLoanDrawdownLines строит строки получения кредита l на сумму amount (больше нуля): Дт счет оплаты account / Кт
// счет кредита.
func ContractLoanDrawdownLines(l ContractLoan, account AccountID, amount Amount) []ContractDepositLine {
	return []ContractDepositLine{{account, amount}, {l.LoanAccount.ID, -amount}}
}

// ContractLoanPaymentLines строит строки платежа по кредиту l: Дт счет кредита на тело body, Дт счет расходов на
// проценты на проценты interest (нулевая часть строки не дает), Кт счет оплаты account на итог.
func ContractLoanPaymentLines(l ContractLoan, account AccountID, body, interest Amount) []ContractDepositLine {
	var lines []ContractDepositLine
	if body > 0 {
		lines = append(lines, ContractDepositLine{l.LoanAccount.ID, body})
	}
	if interest > 0 {
		lines = append(lines, ContractDepositLine{l.InterestAccount.ID, interest})
	}
	return append(lines, ContractDepositLine{account, -(body + interest)})
}

// BalanceEffect возвращает изменение остатка договора c (Contract.Balance) от проведения операции b: у вклада - сумма
// строк по счету вклада, у кредита - сумма строк по счету кредита с обратным знаком (рост долга); 0 у других видов.
func (c Contract) BalanceEffect(b ContractBatch) Amount {
	acc := c.BalanceAccount()
	if acc == 0 {
		return 0
	}
	sum := ContractDepositEffect(acc, b)
	if c.balanceSpec().debt {
		return -sum
	}
	return sum
}

// ContractBalanceViolations проверяет остаток договора c после проведения или отмены проведения операции (after): он не
// должен быть отрицательным - у вклада остаток, у кредита остаток долга. Баланс договора с поставщиком может быть любого
// знака (аванс или долг).
func ContractBalanceViolations(c Contract, after Amount) []Violation {
	if after >= 0 {
		return nil
	}
	if b := c.balanceSpec(); b != nil && b.negativeViolations != nil {
		return b.negativeViolations(after)
	}
	return nil
}

// ContractCloseViolations проверяет закрытие договора c: у вклада остаток, у кредита остаток долга, у договора с
// поставщиком баланс должен быть нулевым.
func ContractCloseViolations(c Contract) []Violation {
	if b := c.balanceSpec(); c.Balance != 0 && b != nil {
		return []Violation{b.notZero(c.Balance)}
	}
	return nil
}

// ContractLoanPostViolations проверяет проведение операции кредита b договора c (кроме общего: договор открыт, строки
// есть): у получения сумма проведенных получений drawn вместе с ним не больше суммы кредита (у возобновляемой линии -
// долг после получения не больше лимита), у платежа гашение тела не больше остатка долга.
func ContractLoanPostViolations(c Contract, b ContractBatch, drawn Amount) []Violation {
	if c.Loan == nil {
		return nil
	}
	switch b.Operation.ID {
	case ContractOpDrawdown:
		if c.Loan.Revolving {
			after, err := AddAmounts(c.Balance, b.Amount)
			if err != nil {
				after = math.MaxInt64
			}
			return ContractLoanLimitViolations(c, FieldContractAmount, after)
		}
		if total, err := AddAmounts(drawn, b.Amount); err != nil || total > c.Loan.Amount {
			return []Violation{contractViolation(FieldContractAmount, KeyContractLoanAmountExceeded,
				fmt.Sprintf("drawdowns %d plus %d exceed the loan amount %d", drawn, b.Amount, c.Loan.Amount),
				map[string]string{"amount": strconv.FormatInt(int64(c.Loan.Amount), 10), "drawn": strconv.FormatInt(int64(drawn), 10)})}
		}
	case ContractOpPayment:
		if b.Body > c.Balance {
			return []Violation{contractViolation(FieldContractBody, KeyContractLoanBodyExceedsDebt,
				fmt.Sprintf("payment body %d exceeds the loan debt %d", b.Body, c.Balance),
				map[string]string{paramDebt: strconv.FormatInt(int64(c.Balance), 10)})}
		}
	}
	return nil
}

// ContractLoanTermsLimitViolations проверяет новые условия t кредита c по проведенным операциям: сумма кредита не меньше
// суммы проведенных получений drawn (у возобновляемой линии лимит не меньше текущего долга), число платежей не меньше
// числа проведенных платежей с гашением тела made.
func ContractLoanTermsLimitViolations(c Contract, t ContractLoanTermsInput, drawn Amount, made int) []Violation {
	var vs []Violation
	switch {
	case c.IsRevolving():
		if t.Amount < c.Balance {
			vs = append(vs, contractViolation(FieldContractLoanAmount, KeyContractLoanLimitBelowDebt,
				fmt.Sprintf("revolving loan limit %d is less than the debt %d", t.Amount, c.Balance),
				map[string]string{paramDebt: strconv.FormatInt(int64(c.Balance), 10)}))
		}
	case t.Amount < drawn:
		vs = append(vs, contractViolation(FieldContractLoanAmount, KeyContractLoanAmountBelowDrawn,
			fmt.Sprintf("loan amount %d is less than the posted drawdowns %d", t.Amount, drawn),
			map[string]string{"drawn": strconv.FormatInt(int64(drawn), 10)}))
	}
	if t.PaymentsCount < made {
		vs = append(vs, contractViolation(FieldContractLoanPaymentsCount, KeyContractLoanPaymentsBelowMade,
			fmt.Sprintf("payments count %d is less than the posted payments %d", t.PaymentsCount, made),
			map[string]string{paramCount: strconv.Itoa(made)}))
	}
	return vs
}

// ContractOpenViolations проверяет проведение открытия договора c: у каждой операции-условия вида
// (ContractKindID.TermsRemindOperations) ровно одно правило напоминаний (у кредита - периодичность платежей).
func ContractOpenViolations(c Contract) []Violation {
	var vs []Violation
	for _, op := range c.Kind.ID.TermsRemindOperations() {
		n := 0
		for _, r := range c.RemindRules {
			if r.Operation == op {
				n++
			}
		}
		if n != 1 {
			vs = append(vs, contractViolation(FieldContractRemindRules, KeyRemindTermsRuleCount,
				fmt.Sprintf("operation %q needs exactly one remind rule, found %d", op, n),
				map[string]string{FieldBatchOperationID: string(op), paramCount: strconv.Itoa(n)}))
		}
	}
	return vs
}

// loanKindSpec - поведение вида «Кредит» (см. contractKindSpec).
var loanKindSpec = contractKindSpec{
	id: ContractKindLoan,
	operations: []ContractLedgerLink{
		{ContractKindLoan, ContractOpDrawdown, ContractLoanDrawdown},
		{ContractKindLoan, ContractOpPayment, ContractLoanPayment},
		{ContractKindLoan, ContractOpOtherPayment, ContractOtherPayment},
	},
	termsRemindOperations: []ContractOperationID{ContractOpPayment},
	paymentSplit:          true,
	has:                   func(c Contract) bool { return c.Loan != nil },
	input: func(c Contract, in *ContractInput) {
		if l := c.Loan; l != nil {
			in.Loan = &ContractLoanInput{Revolving: l.Revolving, Rate: l.Rate, Amount: l.Amount, PaymentsCount: l.PaymentsCount,
				RepaymentKind: l.RepaymentKind, LoanAccountID: l.LoanAccount.ID, InterestAccountID: l.InterestAccount.ID,
				PaymentAccountID: l.PaymentAccount.ID}
		}
	},
	inputViolations: ContractLoanInputViolations,
	// Остаток долга считается по счету кредита: с операциями его менять нельзя.
	lockedFieldViolations: func(cur Contract, in ContractInput) []Violation {
		if cur.Loan == nil || in.Loan == nil {
			return nil
		}
		return balanceAccountLocked(cur.ID, FieldContractLoanAccount, cur.Loan.LoanAccount.ID, in.Loan.LoanAccountID)
	},
	lockTerms: func(cur Contract, in ContractInput, lock func(changed bool, field string)) {
		l, c := in.Loan, cur.Loan
		if l == nil || c == nil {
			return
		}
		lock(l.Revolving != c.Revolving, FieldContractLoanRevolving)
		lock(l.Rate != c.Rate, FieldContractLoanRate)
		lock(l.Amount != c.Amount, FieldContractLoanAmount)
		lock(l.PaymentsCount != c.PaymentsCount, FieldContractLoanPaymentsCount)
		lock(l.RepaymentKind != c.RepaymentKind, FieldContractLoanRepaymentKind)
		lock(l.LoanAccountID != c.LoanAccount.ID, FieldContractLoanAccount)
		lock(l.InterestAccountID != c.InterestAccount.ID, FieldContractLoanInterestAccount)
		lock(l.PaymentAccountID != c.PaymentAccount.ID, FieldContractLoanPaymentAccount)
	},
	withTerms: func(in ContractInput, t ContractTermsInput, res *ContractInput) {
		if l := t.Loan; l != nil && in.Loan != nil {
			cp := *in.Loan
			cp.Rate, cp.Amount, cp.PaymentsCount, cp.RepaymentKind = l.Rate, l.Amount, l.PaymentsCount, l.RepaymentKind
			cp.InterestAccountID, cp.PaymentAccountID = l.InterestAccountID, l.PaymentAccountID
			res.Loan = &cp
		}
	},
	terms: func(c Contract, t *ContractTerms) {
		if l := c.Loan; l != nil {
			rule, _ := c.PaymentRule()
			t.Loan = &ContractLoanTerms{Rate: l.Rate, Amount: l.Amount, PaymentsCount: l.PaymentsCount, RepaymentKind: l.RepaymentKind,
				InterestAccount: l.InterestAccount, PaymentAccount: l.PaymentAccount, PaymentRule: rule}
		}
	},
	termsInput: func(t ContractTerms, in *ContractTermsInput) {
		if l := t.Loan; l != nil {
			in.Loan = &ContractLoanTermsInput{Rate: l.Rate, Amount: l.Amount, PaymentsCount: l.PaymentsCount, RepaymentKind: l.RepaymentKind,
				InterestAccountID: l.InterestAccount.ID, PaymentAccountID: l.PaymentAccount.ID, PaymentRule: l.PaymentRule}
		}
	},
	sameTerms:     func(a, b ContractTermsInput) bool { return sameBlock(a.Loan, b.Loan) },
	completeTerms: func(t, cur ContractTermsInput, res *ContractTermsInput) { res.Loan = cmp.Or(t.Loan, cur.Loan) },
	termsViolations: func(c Contract, t ContractTermsInput) []Violation {
		l := t.Loan
		if l == nil {
			return nil
		}
		vs := loanTermsViolations(l.Rate, l.Amount, l.PaymentsCount, l.RepaymentKind, []accountField{
			{l.InterestAccountID, FieldContractLoanInterestAccount}, {l.PaymentAccountID, FieldContractLoanPaymentAccount}})
		return append(vs, loanPaymentRuleViolations(l.PaymentRule, c.DateStart)...)
	},
	balance: &contractBalanceSpec{
		account: func(c Contract) AccountID { return c.Loan.LoanAccount.ID },
		debt:    true,
		negativeViolations: func(after Amount) []Violation {
			return []Violation{contractViolation(FieldContractID, KeyContractLoanDebtNegative,
				fmt.Sprintf("loan debt would become negative (%d)", after), map[string]string{paramDebt: strconv.FormatInt(int64(after), 10)})}
		},
		notZero: func(balance Amount) Violation {
			return contractViolation(FieldContractID, KeyContractLoanDebtNotZero,
				fmt.Sprintf("loan debt %d is not zero", balance), map[string]string{paramDebt: strconv.FormatInt(int64(balance), 10)})
		},
		sameAs: ContractAccountSameAsLoan,
	},
	otherPaymentAccount: func(c Contract) AccountID { return c.Loan.PaymentAccount.ID },
}
