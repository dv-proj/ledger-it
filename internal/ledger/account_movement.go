package ledger

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений документа «Движение по счету». Пути строк - "lines[i].xxx"
// (LineAccountField, LineAmountField, LineAnalyticSetField), i - номер строки в отправленном списке.
const (
	FieldAccountMovementID       = "id"
	FieldAccountMovementDateTime = "date_time"
	FieldAccountMovementAccount  = "account_id"
	FieldAccountMovementLines    = "lines"

	KeyAccountMovementDateInvalid         = "error.account_movement_date_invalid"
	KeyAccountMovementAccountRequired     = "error.account_movement_account_required"
	KeyAccountMovementAccountUnknown      = "error.account_movement_account_unknown"
	KeyAccountMovementAccountInvalid      = "error.account_movement_account_invalid"
	KeyAccountMovementAccountSame         = "error.account_movement_account_same"
	KeyAccountMovementCurrencyMismatch    = "error.account_movement_currency_mismatch"
	KeyAccountMovementAnalyticSetUnknown  = "error.account_movement_analytic_set_unknown"
	KeyAccountMovementAmountRequired      = "error.account_movement_amount_required"
	KeyAccountMovementAmountInvalid       = "error.account_movement_amount_invalid"
	KeyAccountMovementLineAccountRequired = "error.account_movement_line_account_required"
	KeyAccountMovementLinesRequired       = "error.account_movement_lines_required"
	KeyAccountMovementMoneyIncome         = "error.account_movement_money_income"
	KeyAccountMovementPosted              = "error.account_movement_posted"
	KeyAccountMovementAlreadyPosted       = "error.account_movement_already_posted"
	KeyAccountMovementNotPosted           = "error.account_movement_not_posted"

	// paramCurrency и paramHeaderCurrency - параметры нарушения "счет строки в другой валюте": валюта счета строки
	// и валюта документа.
	paramCurrency       = "currency"
	paramHeaderCurrency = "header_currency"
)

// AccountMovementID - идентификатор документа «Движение по счету» (account_movement_table.id).
type AccountMovementID int64

// AccountMovementLine - строка документа. Amount - в минимальных единицах валюты документа, со знаком относительно
// счета шапки: приход (дебет счета шапки) положителен, расход (кредит счета шапки) отрицателен; не 0.
type AccountMovementLine struct {
	ID int64
	// Account - корреспондирующий счет с валютой; нулевой ID - не задан (черновик).
	Account InventAccount
	Amount  Amount
	// AnalyticSet - набор аналитик строки (ставится в обе проводки пары); нулевой ID - не выбран.
	AnalyticSet AnalyticSetRef
	Note        string
}

// AccountMovementTable - документ «Движение по счету» со строками в порядке строк (line_no). Валюта документа -
// валюта счета шапки, все счета строк в ней.
type AccountMovementTable struct {
	ID       AccountMovementID
	DateTime int64
	Note     string
	// Account - счет шапки вместе с валютой документа.
	Account InventAccount
	// BatchID - операция главной книги, созданная разноской; 0 - документ не разнесен.
	BatchID BatchID
	// Posted - документ разнесен (BatchID != 0).
	Posted bool
	Lines  []AccountMovementLine
}

// AccountMovementTotals - итоги строк документа: приход (сумма положительных строк), расход (модуль суммы
// отрицательных) и сальдо = приход - расход.
type AccountMovementTotals struct {
	Income, Expense, Saldo Amount
}

// Totals возвращает итоги строк документа; переполнение суммы - ошибка (сохранение его не допускает).
func (t AccountMovementTable) Totals() (AccountMovementTotals, error) {
	amounts := make([]Amount, len(t.Lines))
	for i, l := range t.Lines {
		amounts[i] = l.Amount
	}
	tot, _, err := accountMovementTotals(amounts)
	return tot, err
}

// accountMovementTotals считает итоги сумм строк; bad - номер строки, на которой итог переполнился (-1 - нет).
// Расход - модуль суммы отрицательных строк, поэтому она не может достигать MinInt64.
func accountMovementTotals(amounts []Amount) (tot AccountMovementTotals, bad int, err error) {
	var expense Amount // сумма отрицательных строк (со знаком)
	for i, a := range amounts {
		if a > 0 {
			tot.Income, err = AddAmounts(tot.Income, a)
		} else if expense, err = AddAmounts(expense, a); err == nil && expense == math.MinInt64 {
			err = fmt.Errorf("%w: expense %d", ErrAmountOverflow, expense)
		}
		if err != nil {
			return AccountMovementTotals{}, i, err
		}
	}
	// Приход неотрицателен, расход неположителен: сальдо не переполняется.
	tot.Expense, tot.Saldo = -expense, tot.Income+expense
	return tot, -1, nil
}

// AccountMovementFilter - фильтр списка документов; нулевые значения - без ограничения.
type AccountMovementFilter struct {
	// DateFrom и DateTo - границы date_time включительно (YYYYMMDDhhmmss).
	DateFrom, DateTo int64
	// Account - счет шапки.
	Account AccountID
	Posted  PostedFilter
	// Number - подстрока номера (id) документа; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// AccountMovementLineInput - значения строки при сохранении; AccountID = 0 - счет не задан (черновик),
// AnalyticSetID = 0 - набор аналитик не выбран.
type AccountMovementLineInput struct {
	AccountID     AccountID
	Amount        Amount
	AnalyticSetID AnalyticSetID
	Note          string
}

// AccountMovementInput - значения документа при создании и изменении; строки заменяют прежние целиком (их порядок -
// порядок строк). Нулевой DateTime заменяется текущим моментом.
type AccountMovementInput struct {
	DateTime  int64
	Note      string
	AccountID AccountID
	Lines     []AccountMovementLineInput
}

// AccountMovementInputViolations проверяет значения документа, не требующие БД: дату, наличие счета шапки и суммы
// строк (не 0, итоги без переполнения). Существование справочников и пригодность счетов проверяет слой БД
// (AccountMovementAccountViolations).
func AccountMovementInputViolations(in AccountMovementInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, AccountMovementDateInvalid(in.DateTime))
	}
	if in.AccountID == 0 {
		vs = append(vs, AccountMovementAccountRequired())
	}
	amounts := make([]Amount, len(in.Lines))
	for i, l := range in.Lines {
		amounts[i] = l.Amount
		if l.Amount == 0 {
			vs = append(vs, AccountMovementAmountRequired(i))
		}
	}
	if _, bad, err := accountMovementTotals(amounts); err != nil {
		vs = append(vs, AccountMovementAmountInvalid(bad, amounts[bad]))
	}
	return vs
}

// AccountMovementLineAccountViolations проверяет корр. счет строки i относительно счета шапки header: он не равен
// счету шапки и в валюте документа. Пустой счет строки или шапки не проверяется.
func AccountMovementLineAccountViolations(i int, header, line InventAccount) []Violation {
	switch {
	case line.ID == 0 || header.ID == 0:
		return nil
	case line.ID == header.ID:
		return []Violation{AccountMovementAccountSame(i, line.ID)}
	case line.Currency.ID != header.Currency.ID:
		return []Violation{AccountMovementCurrencyMismatch(i, line.ID, line.Currency.ID, header.Currency.ID)}
	}
	return nil
}

// AccountMovementMoneyIncomeViolations проверяет строку i с корр. счетом id и суммой amount: приход (amount > 0) с
// денежного счета (money - действующий признак «денежный счет» корр. счета) недопустим - перевод между денежными
// счетами вводится только в документе счета-отправителя (расходом). Расход на денежный счет допустим; счет шапки
// может быть любым. Пустой счет строки не проверяется.
func AccountMovementMoneyIncomeViolations(i int, id AccountID, amount Amount, money bool) []Violation {
	if id == 0 || amount <= 0 || !money {
		return nil
	}
	return []Violation{AccountMovementMoneyIncome(i, id)}
}

// AccountMovementPostAccounts - сведения о счетах документа, нужные для разноски (см. AccountMovementLines).
type AccountMovementPostAccounts struct {
	// Money - действующий признак «денежный счет» счета шапки и счетов строк.
	Money map[AccountID]bool
}

// AccountMovementPostViolations проверяет документ перед разноской: есть строки, у каждой задан счет (не равный
// счету шапки, в валюте документа) и сумма не 0, приходов с денежных корр. счетов нет (AccountMovementMoneyIncomeViolations).
func AccountMovementPostViolations(t AccountMovementTable, acc AccountMovementPostAccounts) []Violation {
	var vs []Violation
	if t.Account.ID == 0 {
		vs = append(vs, AccountMovementAccountRequired())
	}
	if len(t.Lines) == 0 {
		vs = append(vs, AccountMovementLinesRequired())
	}
	amounts := make([]Amount, len(t.Lines))
	for i, l := range t.Lines {
		amounts[i] = l.Amount
		if l.Account.ID == 0 {
			vs = append(vs, AccountMovementLineAccountRequired(i))
		}
		vs = append(vs, AccountMovementLineAccountViolations(i, t.Account, l.Account)...)
		vs = append(vs, AccountMovementMoneyIncomeViolations(i, l.Account.ID, l.Amount, acc.Money[l.Account.ID])...)
		if l.Amount == 0 {
			vs = append(vs, AccountMovementAmountRequired(i))
		}
	}
	if _, bad, err := accountMovementTotals(amounts); err != nil {
		vs = append(vs, AccountMovementAmountInvalid(bad, amounts[bad]))
	}
	return vs
}

// AccountMovementLines строит проводки операции главной книги для разноски документа: на каждую строку в порядке
// строк пара проводок - корр. счет строки на -amount, счет шапки на +amount; примечание строки - в обеих проводках
// пары. Набор аналитик строки ставится в обе проводки пары.
func AccountMovementLines(t AccountMovementTable) []BatchLineInput {
	lines := make([]BatchLineInput, 0, 2*len(t.Lines))
	for _, l := range t.Lines {
		lines = append(lines,
			BatchLineInput{AccountID: l.Account.ID, Amount: -l.Amount, AnalyticSetID: l.AnalyticSet.ID, Note: l.Note},
			BatchLineInput{AccountID: t.Account.ID, Amount: l.Amount, AnalyticSetID: l.AnalyticSet.ID, Note: l.Note})
	}
	return lines
}

// AccountMovementFieldOf возвращает нарушение проведения операции документа с полем документа вместо пути поля
// проводки "lines[k].xxx" (k - номер из AccountMovementLines): набор аналитик проводок 2i и 2i+1 - поле набора
// строки i; проводка 2i - строка i (сумма - поле суммы, прочее - корр. счет), проводка 2i+1 - счет шапки. Нарушение без пути
// проводки возвращается как есть.
func AccountMovementFieldOf(v Violation) Violation {
	rest, ok := strings.CutPrefix(v.Field, "lines[")
	if !ok {
		return v
	}
	num, suffix, ok := strings.Cut(rest, "].")
	if !ok {
		return v
	}
	k, err := strconv.Atoi(num)
	if err != nil || k < 0 {
		return v
	}
	i := k / 2
	switch {
	case suffix == suffixAnalyticSet:
		v.Field = LineAnalyticSetField(i)
	case k%2 == 1:
		v.Field = FieldAccountMovementAccount
	case suffix == suffixAmount:
		v.Field = LineAmountField(i)
	default:
		v.Field = LineAccountField(i)
	}
	return v
}

// AccountMovementDateInvalid создает нарушение "некорректные дата и время документа".
func AccountMovementDateInvalid(v int64) Violation {
	return Violation{Field: FieldAccountMovementDateTime, Key: KeyAccountMovementDateInvalid,
		Message: fmt.Sprintf("invalid account movement date-time %d, want YYYYMMDDhhmmss", v)}
}

// AccountMovementAccountRequired создает нарушение "счет шапки не выбран".
func AccountMovementAccountRequired() Violation {
	return Violation{Field: FieldAccountMovementAccount, Key: KeyAccountMovementAccountRequired,
		Message: "account movement account is required"}
}

// AccountMovementAccountUnknown создает нарушение "счета нет в БД" (field - путь поля счета).
func AccountMovementAccountUnknown(field string, id AccountID) Violation {
	return idViolation(field, KeyAccountMovementAccountUnknown, int64(id), fmt.Sprintf("unknown account %d", id))
}

// AccountMovementAccountInvalid создает нарушение "виртуальный или торговый счет в документе не используется".
func AccountMovementAccountInvalid(field string, id AccountID) Violation {
	return idViolation(field, KeyAccountMovementAccountInvalid, int64(id), fmt.Sprintf("account %d is virtual or trading", id))
}

// AccountMovementAccountSame создает нарушение "счет строки равен счету шапки" (i - номер строки).
func AccountMovementAccountSame(i int, id AccountID) Violation {
	return idViolation(LineAccountField(i), KeyAccountMovementAccountSame, int64(id),
		fmt.Sprintf("the account %d of line %d equals the header account", id, i))
}

// AccountMovementCurrencyMismatch создает нарушение "счет строки не в валюте документа" (i - номер строки).
func AccountMovementCurrencyMismatch(i int, id AccountID, cur, header CurrencyID) Violation {
	return Violation{Field: LineAccountField(i), Key: KeyAccountMovementCurrencyMismatch,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10), paramCurrency: string(cur), paramHeaderCurrency: string(header)},
		Message: fmt.Sprintf("the account %d of line %d has currency %s, want the document currency %s", id, i, cur, header)}
}

// AccountMovementAnalyticSetUnknown создает нарушение "набора аналитик строки нет в БД" (i - номер строки).
func AccountMovementAnalyticSetUnknown(i int, id AnalyticSetID) Violation {
	return idViolation(LineAnalyticSetField(i), KeyAccountMovementAnalyticSetUnknown, int64(id), fmt.Sprintf("unknown analytic set %d", id))
}

// AccountMovementAmountRequired создает нарушение "сумма строки равна 0" (i - номер строки).
func AccountMovementAmountRequired(i int) Violation {
	return Violation{Field: LineAmountField(i), Key: KeyAccountMovementAmountRequired,
		Message: fmt.Sprintf("line %d amount must not be zero", i)}
}

// AccountMovementAmountInvalid создает нарушение "сумма строки слишком велика: итоги документа переполняются" (i -
// номер строки).
func AccountMovementAmountInvalid(i int, v Amount) Violation {
	return Violation{Field: LineAmountField(i), Key: KeyAccountMovementAmountInvalid,
		Message: fmt.Sprintf("line %d amount %d overflows the document totals", i, v)}
}

// AccountMovementLineAccountRequired создает нарушение "счет строки не выбран" (i - номер строки).
func AccountMovementLineAccountRequired(i int) Violation {
	return Violation{Field: LineAccountField(i), Key: KeyAccountMovementLineAccountRequired,
		Message: fmt.Sprintf("line %d account is required", i)}
}

// AccountMovementMoneyIncome создает нарушение "приход с денежного корр. счета: перевод между денежными счетами
// вводится в документе счета-отправителя" (i - номер строки).
func AccountMovementMoneyIncome(i int, id AccountID) Violation {
	return idViolation(LineAccountField(i), KeyAccountMovementMoneyIncome, int64(id),
		fmt.Sprintf("line %d: income from money account %d must be entered in the document of the sending account", i, id))
}

// AccountMovementLinesRequired создает нарушение "в документе нет строк".
func AccountMovementLinesRequired() Violation {
	return Violation{Field: FieldAccountMovementLines, Key: KeyAccountMovementLinesRequired, Message: "account movement has no lines"}
}

// AccountMovementPosted создает нарушение "документ разнесен, менять и удалять нельзя".
func AccountMovementPosted(id AccountMovementID) Violation {
	return Violation{Field: FieldAccountMovementID, Key: KeyAccountMovementPosted,
		Message: fmt.Sprintf("account movement %d is posted: cancel the posting first", id)}
}

// AccountMovementAlreadyPosted создает нарушение "документ уже разнесен".
func AccountMovementAlreadyPosted(id AccountMovementID) Violation {
	return Violation{Field: FieldAccountMovementID, Key: KeyAccountMovementAlreadyPosted,
		Message: fmt.Sprintf("account movement %d is already posted", id)}
}

// AccountMovementNotPosted создает нарушение "документ не разнесен".
func AccountMovementNotPosted(id AccountMovementID) Violation {
	return Violation{Field: FieldAccountMovementID, Key: KeyAccountMovementNotPosted,
		Message: fmt.Sprintf("account movement %d is not posted", id)}
}
