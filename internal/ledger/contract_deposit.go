package ledger

import (
	"cmp"
	"fmt"
	"strconv"
	"time"
)

// Пути полей и ключи переводов нарушений договоров вида «Вклад».
const (
	FieldContractDeposit          = "deposit"
	FieldContractDepositRate      = "deposit.rate"
	FieldContractDepositAccount   = "deposit.deposit_account_id"
	FieldContractInterestAccount  = "deposit.interest_account_id"
	FieldContractPayoutAccount    = "deposit.payout_account_id"
	FieldContractAmount           = "amount"
	KeyContractDepositRequired    = "error.contract_deposit_required"
	KeyContractDepositRateInvalid = "error.contract_deposit_rate_invalid"
	// KeyContractDepositAccountRequired - счет параметров вклада не выбран.
	KeyContractDepositAccountRequired = "error.contract_deposit_account_required"
	// KeyContractDepositAccountUnknown - счета параметров вклада нет в БД.
	KeyContractDepositAccountUnknown = "error.contract_deposit_account_unknown"
	// KeyContractAmountInvalid - сумма операции вклада должна быть больше нуля.
	KeyContractAmountInvalid = "error.contract_amount_invalid"
	// KeyContractNotDepositOperation - операция не пополнение, не снятие и не начисление процентов.
	KeyContractNotDepositOperation = "error.contract_not_deposit_operation"
	// KeyContractAccountSameAsDeposit - счет операции совпадает со счетом вклада.
	KeyContractAccountSameAsDeposit = "error.contract_account_same_as_deposit"
	// KeyContractDepositBalanceNegative - остаток вклада стал бы отрицательным.
	KeyContractDepositBalanceNegative = "error.contract_deposit_balance_negative"
	// KeyContractDepositBalanceNotZero - остаток вклада не равен нулю: закрыть нельзя.
	KeyContractDepositBalanceNotZero = "error.contract_deposit_balance_not_zero"
	// KeyContractDateOutOfRange - дата-время операции вне границ действия договора.
	KeyContractDateOutOfRange = "error.contract_date_out_of_range"
)

// ContractDeposit - параметры договора вида «Вклад» (contract_deposit). Rate - ставка годовых в сотых долях
// процента (10,25 % = 1025). Счета вместе с валютой; все три обязательны и в валюте договора.
type ContractDeposit struct {
	Rate           int64
	Capitalization bool
	// DepositAccount - счет вклада (активы).
	DepositAccount InventAccount
	// InterestAccount - счет дохода по процентам.
	InterestAccount InventAccount
	// PayoutAccount - счет зачисления: проценты без капитализации, частичные снятия.
	PayoutAccount InventAccount
}

// ContractDepositInput - значения параметров вклада при сохранении договора.
type ContractDepositInput struct {
	Rate              int64
	Capitalization    bool
	DepositAccountID  AccountID
	InterestAccountID AccountID
	PayoutAccountID   AccountID
}

// ContractDepositOperationInput - значения операции вклада (пополнение, снятие, начисление процентов) при создании и
// изменении. ContractID и Operation нужны только при создании. Нулевой DateTime заменяется текущим моментом. Amount -
// больше нуля. AccountID - счет-корреспондент операции (contract_batch.account_id): у пополнения - счет списания
// (обязателен), у снятия - счет зачисления, у процентов - счет дохода по процентам; если он не задан, берется счет из
// параметров вклада (DefaultAccount).
type ContractDepositOperationInput struct {
	ContractID ContractID
	Operation  ContractOperationID
	DateTime   int64
	Note       string
	AccountID  AccountID
	Amount     Amount
}

// ContractDepositLine - строка операции вклада до сохранения: счет и знаковая сумма (дебет положителен).
type ContractDepositLine struct {
	AccountID AccountID
	Amount    Amount
}

// DefaultAccount возвращает счет-корреспондент операции вклада op по умолчанию (0 - счета по умолчанию нет): у снятия -
// счет зачисления, у процентов - счет дохода по процентам, у пополнения нет.
func (d ContractDeposit) DefaultAccount(op ContractOperationID) AccountID {
	switch op {
	case ContractOpWithdraw:
		return d.PayoutAccount.ID
	case ContractOpInterest:
		return d.InterestAccount.ID
	}
	return 0
}

// ContractDepositLines строит строки операции вклада op на сумму amount (больше нуля) со счетом-корреспондентом account:
// первая - строка стороны договора, вторая - балансирующая по счету-корреспонденту. Пополнение: Дт счет вклада / Кт
// счет-корреспондент; снятие: Дт счет-корреспондент / Кт счет вклада; проценты: Кт счет-корреспондент (дохода) / Дт счет
// вклада при капитализации и счет зачисления без нее. У прочих операций строк нет.
func ContractDepositLines(d ContractDeposit, op ContractOperationID, account AccountID, amount Amount) []ContractDepositLine {
	switch op {
	case ContractOpTopup:
		return []ContractDepositLine{{d.DepositAccount.ID, amount}, {account, -amount}}
	case ContractOpWithdraw:
		return []ContractDepositLine{{d.DepositAccount.ID, -amount}, {account, amount}}
	case ContractOpInterest:
		debit := d.PayoutAccount.ID
		if d.Capitalization {
			debit = d.DepositAccount.ID
		}
		return []ContractDepositLine{{debit, amount}, {account, -amount}}
	}
	return nil
}

// ContractDepositInputViolations проверяет параметры вклада, не требующие БД: они обязательны у вида «Вклад»,
// ставка не отрицательна, три счета выбраны. Существование счетов, их пригодность и валюту проверяет слой БД.
func ContractDepositInputViolations(in ContractInput) []Violation {
	if in.Kind != ContractKindDeposit {
		return nil
	}
	if in.Deposit == nil {
		return []Violation{contractViolation(FieldContractDeposit, KeyContractDepositRequired, "deposit parameters are required", nil)}
	}
	d := in.Deposit
	return depositTermsViolations(d.Rate, []accountField{{d.DepositAccountID, FieldContractDepositAccount},
		{d.InterestAccountID, FieldContractInterestAccount}, {d.PayoutAccountID, FieldContractPayoutAccount}})
}

// ContractDepositAccountUnknown создает нарушение "счета параметров вклада нет в БД" (field - путь поля счета).
func ContractDepositAccountUnknown(field string, id AccountID) Violation {
	return idViolation(field, KeyContractDepositAccountUnknown, int64(id), fmt.Sprintf("unknown account %d", id))
}

// ContractDepositOperationInputViolations проверяет значения операции вклада, не требующие БД: момент и сумму.
func ContractDepositOperationInputViolations(in ContractDepositOperationInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, in.DateTime))
	}
	if in.Amount <= 0 {
		vs = append(vs, ContractAmountInvalid(in.Amount))
	}
	return vs
}

// ContractAmountInvalid создает нарушение "сумма операции должна быть больше нуля".
func ContractAmountInvalid(v Amount) Violation {
	return contractViolation(FieldContractAmount, KeyContractAmountInvalid, fmt.Sprintf("amount %d must be positive", v), nil)
}

// ContractNotDepositOperation создает нарушение "операция не пополнение, не снятие и не начисление процентов" (field -
// поле операции или FieldContractID у существующей операции).
func ContractNotDepositOperation(field string, op ContractOperationID) Violation {
	return contractViolation(field, KeyContractNotDepositOperation,
		fmt.Sprintf("operation %q is not a deposit top-up, withdrawal or interest", op), map[string]string{FieldBatchOperationID: string(op)})
}

// ContractDepositBalanceNegative создает нарушение "остаток вклада стал бы отрицательным" (balance - остаток после операции).
func ContractDepositBalanceNegative(balance Amount) Violation {
	return contractViolation(FieldContractID, KeyContractDepositBalanceNegative,
		fmt.Sprintf("deposit balance would become negative (%d)", balance), map[string]string{"balance": strconv.FormatInt(int64(balance), 10)})
}

// ContractDepositBalanceNotZero создает нарушение "остаток вклада не равен нулю: закрыть нельзя".
func ContractDepositBalanceNotZero(balance Amount) Violation {
	return contractViolation(FieldContractID, KeyContractDepositBalanceNotZero,
		fmt.Sprintf("deposit balance %d is not zero", balance), map[string]string{"balance": strconv.FormatInt(int64(balance), 10)})
}

// ContractDepositPostViolations проверяет операцию вклада b договора c перед разноской: договор открыт и у операции
// есть строки. Остаток проверяется отдельно (ContractDepositBalanceViolations).
func ContractDepositPostViolations(c Contract, b ContractBatch) []Violation {
	var vs []Violation
	if c.State.ID != ContractOpen {
		vs = append(vs, ContractNotOpen(c.ID))
	}
	if len(b.Lines) == 0 {
		vs = append(vs, ContractLinesRequired())
	}
	return vs
}

// ContractDepositBalanceViolations проверяет остаток вклада после проведения или отмены проведения операции: он не
// должен быть отрицательным (balanceAfter - остаток после изменения).
func ContractDepositBalanceViolations(balanceAfter Amount) []Violation {
	if balanceAfter < 0 {
		return []Violation{ContractDepositBalanceNegative(balanceAfter)}
	}
	return nil
}

// ContractDepositEffect возвращает изменение остатка вклада от проведения операции b: сумма ее строк по счету вклада
// deposit (знаковая).
func ContractDepositEffect(deposit AccountID, b ContractBatch) Amount {
	var sum Amount
	for _, l := range b.Lines {
		if l.Account.ID == deposit {
			sum += l.Amount
		}
	}
	return sum
}

// ContractDateInRange сообщает, что дата date (YYYYMMDD) входит в границы действия договора c для операции op: пустая
// граница не ограничивает, у закрытия проверяется только нижняя граница.
func ContractDateInRange(c Contract, op ContractOperationID, date int64) bool {
	if c.DateStart != 0 && date < c.DateStart {
		return false
	}
	return op == ContractOpClose || c.DateEnd == 0 || date <= c.DateEnd
}

// ContractDateRangeViolations проверяет, что момент dateTime (YYYYMMDDhhmmss UTC, уже проверенный на корректность)
// операции op лежит в границах действия договора c: с датами договора сравнивается дата момента в часовом поясе
// пользователя loc.
func ContractDateRangeViolations(c Contract, op ContractOperationID, dateTime int64, loc *time.Location) []Violation {
	if ContractDateInRange(c, op, LocalDate(dateTime, loc)) {
		return nil
	}
	return []Violation{contractViolation(FieldContractDateTime, KeyContractDateOutOfRange,
		fmt.Sprintf("operation date-time %d is out of the contract period %d..%d", dateTime, c.DateStart, c.DateEnd),
		map[string]string{"date_start": strconv.FormatInt(c.DateStart, 10), "date_end": strconv.FormatInt(c.DateEnd, 10)})}
}

// ContractDepositLinesForLedger строит проводки операции главной книги для разноски операции вклада b договора c: по
// проводке на каждую строку операции. Контрагент ставится только в проводку по счету, который ведется по контрагентам
// (required - действующий признак счетов): контрагент строки, а если он не сохранен, - контрагент договора (банк).
func ContractDepositLinesForLedger(c Contract, b ContractBatch, required map[AccountID]bool) []BatchLineInput {
	lines := make([]BatchLineInput, 0, len(b.Lines))
	for _, l := range b.Lines {
		in := BatchLineInput{AccountID: l.Account.ID, Amount: l.Amount}
		if required[l.Account.ID] {
			in.CounterpartyID = l.Counterparty.ID
			if in.CounterpartyID == 0 {
				in.CounterpartyID = c.Counterparty.ID
			}
		}
		lines = append(lines, in)
	}
	return lines
}

// LocalDate возвращает дату YYYYMMDD момента dateTime (YYYYMMDDhhmmss UTC) в часовом поясе loc. Некорректный момент -
// его цифры даты как есть.
func LocalDate(dateTime int64, loc *time.Location) int64 {
	t, err := time.ParseInLocation(rateDateTimeLayout, strconv.FormatInt(dateTime, 10), time.UTC)
	if err != nil {
		return dateTime / 1_000_000
	}
	return timeYMD(t.In(loc))
}

// LocalDateTimeUTC возвращает момент YYYYMMDDhhmmss UTC для даты date (YYYYMMDD) и времени суток timeOfDay (hhmmss) в
// часовом поясе loc (с учетом перехода на летнее время в этот день).
func LocalDateTimeUTC(date, timeOfDay int64, loc *time.Location) int64 {
	t := time.Date(int(date/10000), time.Month(date/100%100), int(date%100), int(timeOfDay/10000), int(timeOfDay/100%100),
		int(timeOfDay%100), 0, loc).UTC()
	return timeYMD(t)*1_000_000 + int64(t.Hour()*10000+t.Minute()*100+t.Second())
}

// LocalDayBounds возвращает моменты UTC YYYYMMDDhhmmss начала дня date (YYYYMMDD) в часовом поясе loc и начала
// следующего дня: операции этого дня - моменты в [from; to).
func LocalDayBounds(date int64, loc *time.Location) (from, to int64) {
	next := timeYMD(ymdTime(date).AddDate(0, 0, 1))
	return LocalDateTimeUTC(date, 0, loc), LocalDateTimeUTC(next, 0, loc)
}

// ContractAmountUnpostViolations проверяет отмену проведения операции вклада или кредита либо прочего платежа cur: у
// закрытого договора она запрещена (сначала отменить закрытие), остаток вклада и долг после отмены не должны быть
// отрицательными, а долг возобновляемой линии, если растет (отмена платежа), - больше лимита.
func ContractAmountUnpostViolations(cur ContractBatch, contract Contract) []Violation {
	if contract.State.ID == ContractClosed {
		return []Violation{ContractIsClosed(contract.ID)}
	}
	after := contract.Balance - contract.BalanceEffect(cur)
	return append(ContractBalanceViolations(contract, after),
		ContractLoanLimitViolations(contract, FieldContractID, after)...)
}

// depositKindSpec - поведение вида «Вклад» (см. contractKindSpec).
var depositKindSpec = contractKindSpec{
	id: ContractKindDeposit,
	operations: []ContractLedgerLink{
		{ContractKindDeposit, ContractOpTopup, ContractDepositTopup},
		{ContractKindDeposit, ContractOpWithdraw, ContractDepositWithdraw},
		{ContractKindDeposit, ContractOpInterest, ContractDepositInterest},
		{ContractKindDeposit, ContractOpOtherPayment, ContractOtherPayment},
	},
	has: func(c Contract) bool { return c.Deposit != nil },
	input: func(c Contract, in *ContractInput) {
		if d := c.Deposit; d != nil {
			in.Deposit = &ContractDepositInput{Rate: d.Rate, Capitalization: d.Capitalization, DepositAccountID: d.DepositAccount.ID,
				InterestAccountID: d.InterestAccount.ID, PayoutAccountID: d.PayoutAccount.ID}
		}
	},
	inputViolations: ContractDepositInputViolations,
	// Остаток вклада считается по счету вклада: с операциями его менять нельзя.
	lockedFieldViolations: func(cur Contract, in ContractInput) []Violation {
		if cur.Deposit == nil || in.Deposit == nil {
			return nil
		}
		return balanceAccountLocked(cur.ID, FieldContractDepositAccount, cur.Deposit.DepositAccount.ID, in.Deposit.DepositAccountID)
	},
	lockTerms: func(cur Contract, in ContractInput, lock func(changed bool, field string)) {
		d, c := in.Deposit, cur.Deposit
		if d == nil || c == nil {
			return
		}
		lock(d.Rate != c.Rate, FieldContractDepositRate)
		lock(d.Capitalization != c.Capitalization, FieldContractCapitalization)
		lock(d.DepositAccountID != c.DepositAccount.ID, FieldContractDepositAccount)
		lock(d.InterestAccountID != c.InterestAccount.ID, FieldContractInterestAccount)
		lock(d.PayoutAccountID != c.PayoutAccount.ID, FieldContractPayoutAccount)
	},
	withTerms: func(in ContractInput, t ContractTermsInput, res *ContractInput) {
		if d := t.Deposit; d != nil && in.Deposit != nil {
			cp := *in.Deposit
			cp.Rate, cp.Capitalization, cp.InterestAccountID, cp.PayoutAccountID = d.Rate, d.Capitalization, d.InterestAccountID,
				d.PayoutAccountID
			res.Deposit = &cp
		}
	},
	terms: func(c Contract, t *ContractTerms) {
		if d := c.Deposit; d != nil {
			t.Deposit = &ContractDepositTerms{Rate: d.Rate, Capitalization: d.Capitalization, InterestAccount: d.InterestAccount,
				PayoutAccount: d.PayoutAccount}
		}
	},
	termsInput: func(t ContractTerms, in *ContractTermsInput) {
		if d := t.Deposit; d != nil {
			in.Deposit = &ContractDepositTermsInput{Rate: d.Rate, Capitalization: d.Capitalization, InterestAccountID: d.InterestAccount.ID,
				PayoutAccountID: d.PayoutAccount.ID}
		}
	},
	sameTerms:     func(a, b ContractTermsInput) bool { return sameBlock(a.Deposit, b.Deposit) },
	completeTerms: func(t, cur ContractTermsInput, res *ContractTermsInput) { res.Deposit = cmp.Or(t.Deposit, cur.Deposit) },
	termsViolations: func(_ Contract, t ContractTermsInput) []Violation {
		if d := t.Deposit; d != nil {
			return depositTermsViolations(d.Rate, []accountField{{d.InterestAccountID, FieldContractInterestAccount},
				{d.PayoutAccountID, FieldContractPayoutAccount}})
		}
		return nil
	},
	balance: &contractBalanceSpec{
		account:            func(c Contract) AccountID { return c.Deposit.DepositAccount.ID },
		negativeViolations: ContractDepositBalanceViolations,
		notZero:            ContractDepositBalanceNotZero,
		sameAs:             ContractAccountSameAsDepositIn,
	},
	otherPaymentAccount: func(c Contract) AccountID { return c.Deposit.PayoutAccount.ID },
}
