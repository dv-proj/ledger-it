package ledger

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Пути полей и ключи переводов нарушений закрытия периода.
const (
	FieldPeriodCloseDate = "close_date"
	// FieldPeriodCloseIncomeAccount, FieldPeriodCloseExpenseAccount - счета итога доходов и расходов.
	FieldPeriodCloseIncomeAccount  = "income_account_id"
	FieldPeriodCloseExpenseAccount = "expense_account_id"
	// FieldPeriodClose - закрытие в целом.
	FieldPeriodClose = ""

	// KeyPeriodClosed - операция или документ попадает в закрытый период; параметр {date} - дата последнего закрытия в
	// формате даты БД.
	KeyPeriodClosed = "error.period_closed"
	// KeyPeriodCloseNone - закрытий нет (отменять нечего).
	KeyPeriodCloseNone = "error.period_close_none"
	// KeyPeriodCloseDateInvalid - дата закрытия некорректна.
	KeyPeriodCloseDateInvalid = "error.period_close_date_invalid"
	// KeyPeriodCloseDateNotAfterLast - дата закрытия не позже последнего закрытия; параметр {date} - его дата в формате
	// даты БД.
	KeyPeriodCloseDateNotAfterLast = "error.period_close_date_not_after_last"
	// KeyPeriodCloseDateInFuture - дата закрытия позже сегодняшней местной даты.
	KeyPeriodCloseDateInFuture = "error.period_close_date_in_future"
	// KeyPeriodCloseAccountRequired - счет итога (доходов или расходов) не задан, а сумма обнуления его стороны не 0
	// хотя бы в одной валюте.
	KeyPeriodCloseAccountRequired = "error.period_close_account_required"
	// KeyPeriodCloseAccountInvalid - счет итога неизвестен или не вида equity; параметр {id}.
	KeyPeriodCloseAccountInvalid = "error.period_close_account_invalid"
	// KeyPeriodCloseSubaccountInvalid - субсчет валюты счета итога (прямой потомок с кодом валюты) непригоден: не вида
	// equity, виртуальный или в другой валюте (либо код валюты не годится кодом счета); параметры {full_code},
	// {currency_id}.
	KeyPeriodCloseSubaccountInvalid = "error.period_close_subaccount_invalid"
	// keyPeriodCloseDraftsPrefix - префикс ключей "есть неразнесенные документы вида" (суффикс - PeriodCloseDocKind);
	// параметр {count}.
	keyPeriodCloseDraftsPrefix = "error.period_close_drafts_"
)

// Параметры нарушений: дата (в формате даты БД или YYYYMMDD - см. конструктор) и код валюты.
const (
	ParamDate       = "date"
	ParamCurrencyID = "currency_id"
)

// PeriodCloseID - идентификатор закрытия периода (period_close.id).
type PeriodCloseID int64

// PeriodCloseDocKind - вид документа, о неразнесенных документах которого предупреждает закрытие.
type PeriodCloseDocKind string

// Виды документов, проверяемые при закрытии.
const (
	PeriodCloseDocBatch           PeriodCloseDocKind = "batch"
	PeriodCloseDocAccountMovement PeriodCloseDocKind = "account_movement"
	PeriodCloseDocExchange        PeriodCloseDocKind = "exchange"
	PeriodCloseDocInvent          PeriodCloseDocKind = "invent"
	PeriodCloseDocPurch           PeriodCloseDocKind = "purch"
	PeriodCloseDocSales           PeriodCloseDocKind = "sales"
	PeriodCloseDocContract        PeriodCloseDocKind = "contract"
)

// PeriodCloseDocKinds возвращает виды документов в порядке проверки.
func PeriodCloseDocKinds() []PeriodCloseDocKind {
	return []PeriodCloseDocKind{PeriodCloseDocBatch, PeriodCloseDocAccountMovement, PeriodCloseDocExchange,
		PeriodCloseDocInvent, PeriodCloseDocPurch, PeriodCloseDocSales, PeriodCloseDocContract}
}

// DraftsKey возвращает ключ перевода предупреждения "есть неразнесенные документы этого вида".
func (k PeriodCloseDocKind) DraftsKey() string { return keyPeriodCloseDraftsPrefix + string(k) }

// PeriodCloseTotal - итог закрытия по валюте (положительные - как в отчете): Income - обнуленный кредитовый остаток
// счетов доходов, Expense - обнуленный дебетовый остаток счетов расходов, Result = Income - Expense.
type PeriodCloseTotal struct {
	Currency Currency
	Income   Amount
	Expense  Amount
	Result   Amount
}

// PeriodClose - выполненное закрытие.
type PeriodClose struct {
	ID PeriodCloseID
	// CloseDate - местная дата закрытия YYYYMMDD.
	CloseDate int64
	BatchID   BatchID
	// CreatedAt - момент выполнения закрытия, UTC YYYYMMDDhhmmss.
	CreatedAt int64
	Note      string
	// Totals - итоги по валютам в порядке кода валюты.
	Totals []PeriodCloseTotal
}

// PeriodCloseList - закрытия по убыванию даты и дата действующего запрета (0 - закрытий нет).
type PeriodCloseList struct {
	Closes        []PeriodClose
	ClosedThrough int64
}

// PeriodCloseSetting - счета итога закрытия: доходов и расходов (может быть один счет); 0 - не задан.
type PeriodCloseSetting struct {
	Income  AccountID
	Expense AccountID
}

// PeriodCloseInput - параметры закрытия: местная дата (0 - конец прошлого месяца), счета итога (0 - взять
// сохраненный) и примечание.
type PeriodCloseInput struct {
	CloseDate      int64
	IncomeAccount  AccountID
	ExpenseAccount AccountID
	Note           string
}

// Accounts возвращает действующие счета итога: из входа, а незаданные (0) - сохраненные saved.
func (in PeriodCloseInput) Accounts(saved PeriodCloseSetting) PeriodCloseSetting {
	res := PeriodCloseSetting{Income: in.IncomeAccount, Expense: in.ExpenseAccount}
	if res.Income == 0 {
		res.Income = saved.Income
	}
	if res.Expense == 0 {
		res.Expense = saved.Expense
	}
	return res
}

// PeriodCloseLine - проводка операции закрытия: сумма со знаком (дебет +), контрагент - нулевой ID, если не задан.
// NewAccount - субсчет валюты будет создан закрытием: у Account нулевой ID, полный код и название - будущие.
type PeriodCloseLine struct {
	Account      AccountRef
	Counterparty CounterpartyRef
	Currency     Currency
	Amount       Amount
	NewAccount   bool
}

// PeriodCloseNewAccount - субсчет валюты, который закрытие создаст под счетом итога Parent: код и название - код
// валюты, вид equity, валюта Currency, не виртуальный.
type PeriodCloseNewAccount struct {
	Parent   AccountID
	Code     AccountCode
	FullCode string
	Currency CurrencyID
}

// PeriodClosePreview - расчет закрытия: действующая дата, действующие счета итога (нулевой ID - не задан), проводки,
// итоги, нарушения и предупреждения (не мешают закрытию). NewAccounts - субсчета валют, которые закрытие создаст (по
// одному на полный код, в порядке проводок).
type PeriodClosePreview struct {
	CloseDate      int64
	IncomeAccount  AccountRef
	ExpenseAccount AccountRef
	Lines          []PeriodCloseLine
	Totals         []PeriodCloseTotal
	Violations     []Violation
	Warnings       []Violation
	NewAccounts    []PeriodCloseNewAccount
}

// PeriodCloseBalance - сумма проведенных проводок (часть остатка) счета доходов или расходов по контрагенту.
type PeriodCloseBalance struct {
	Account      AccountRef
	Kind         KindID
	Currency     Currency
	Counterparty CounterpartyRef
	Amount       Amount
}

// PeriodCloseAccountInfo - сведения о счете итога или его субсчете, нужные для проверки.
type PeriodCloseAccountInfo struct {
	Ref      AccountRef
	Kind     KindID
	Virtual  bool
	Currency CurrencyID
}

// PeriodCloseTotalAccount - счет итога и его прямые потомки по коду сегмента (кандидаты в субсчета валют).
type PeriodCloseTotalAccount struct {
	PeriodCloseAccountInfo
	Children map[AccountCode]PeriodCloseAccountInfo
}

// PeriodCloseData - исходные данные расчета закрытия.
type PeriodCloseData struct {
	// Balances - суммы проведенных проводок счетов доходов и расходов по конец дня закрытия (строки с одинаковыми
	// счетом и контрагентом складываются).
	Balances []PeriodCloseBalance
	// Setting - действующие счета итога (PeriodCloseInput.Accounts).
	Setting PeriodCloseSetting
	// Accounts - сведения о счетах итога из Setting; счета нет - он неизвестен.
	Accounts map[AccountID]PeriodCloseTotalAccount
}

// balanceKey - разрез обнуления: счет и контрагент.
type balanceKey struct {
	account      AccountID
	counterparty CounterpartyID
}

// currencyClose - суммы обнуления валюты: сумма проводок закрытия счетов доходов и расходов.
type currencyClose struct {
	income, expense Amount
}

// closeSide - сторона закрытия: счет итога доходов или расходов.
type closeSide struct {
	id    AccountID
	field string
	// sum - сумма обнуления стороны в валюте.
	sum func(currencyClose) Amount
}

// BuildPeriodClose строит операцию закрытия по данным d: на каждую ненулевую сумму s остатка (счет, контрагент) -
// проводка -s по тому же счету и контрагенту; по каждой валюте сумма проводок закрытия счетов доходов уходит с обратным
// знаком на субсчет этой валюты счета итога доходов, расходов - на субсчет валюты счета итога расходов (нулевые не
// проводятся, контрагента нет). Субсчет валюты - прямой потомок счета итога с кодом, равным коду валюты; если его нет,
// проводка - по будущему субсчету (NewAccount) и он попадает в NewAccounts. Нарушения - на поля "income_account_id" /
// "expense_account_id": счет итога не задан при ненулевой сумме своей стороны в какой-либо валюте; заданный счет
// неизвестен или не вида equity (виртуальный и в любой валюте - допустим); существующий субсчет нужной валюты не вида
// equity, виртуальный или в другой валюте. Переполнение - ErrAmountOverflow. CloseDate результата не заполняется.
func BuildPeriodClose(d PeriodCloseData) (PeriodClosePreview, error) {
	lines, sums, err := closeBalances(d.Balances)
	if err != nil {
		return PeriodClosePreview{}, err
	}
	res := PeriodClosePreview{Lines: lines, IncomeAccount: closeAccountRef(d.Setting.Income, d.Accounts),
		ExpenseAccount: closeAccountRef(d.Setting.Expense, d.Accounts)}
	currencies := make([]Currency, 0, len(sums))
	for _, l := range lines {
		if !slices.ContainsFunc(currencies, func(c Currency) bool { return c.ID == l.Currency.ID }) {
			currencies = append(currencies, l.Currency)
		}
	}
	slices.SortFunc(currencies, func(x, y Currency) int { return cmp.Compare(x.ID, y.ID) })
	sides := []closeSide{
		{d.Setting.Income, FieldPeriodCloseIncomeAccount, func(s currencyClose) Amount { return s.income }},
		{d.Setting.Expense, FieldPeriodCloseExpenseAccount, func(s currencyClose) Amount { return s.expense }},
	}
	for _, side := range sides {
		res.Violations = append(res.Violations, closeTotalViolations(side, currencies, sums, d.Accounts)...)
	}
	for _, c := range currencies {
		total, terr := closeTotal(c, sums[c.ID])
		if terr != nil {
			return PeriodClosePreview{}, terr
		}
		res.Totals = append(res.Totals, total)
		for _, side := range sides {
			if err = res.addEquityLine(side, c, side.sum(sums[c.ID]), d.Accounts); err != nil {
				return PeriodClosePreview{}, err
			}
		}
	}
	return res, nil
}

// closeAccountRef возвращает ссылку на счет итога id (неизвестный - только с ID; 0 - пустая).
func closeAccountRef(id AccountID, accounts map[AccountID]PeriodCloseTotalAccount) AccountRef {
	if a, ok := accounts[id]; ok {
		return a.Ref
	}
	return AccountRef{ID: id}
}

// closeTotalViolations проверяет счет итога стороны side: он обязателен, если сумма стороны не 0 хотя бы в одной
// валюте; заданный счет известен и вида equity; существующие субсчета валют с ненулевой суммой стороны - вида equity,
// не виртуальные и в своей валюте.
func closeTotalViolations(side closeSide, currencies []Currency, sums map[CurrencyID]currencyClose,
	accounts map[AccountID]PeriodCloseTotalAccount) []Violation {
	needed := slices.ContainsFunc(currencies, func(c Currency) bool { return side.sum(sums[c.ID]) != 0 })
	if side.id == 0 {
		if needed {
			return []Violation{PeriodCloseAccountRequired(side.field)}
		}
		return nil
	}
	total, ok := accounts[side.id]
	if !ok || total.Kind != KindEquity {
		return []Violation{PeriodCloseAccountInvalid(side.field, side.id)}
	}
	var vs []Violation
	for _, c := range currencies {
		if side.sum(sums[c.ID]) == 0 {
			continue
		}
		code := AccountCode(c.ID)
		if code.Validate() != nil {
			vs = append(vs, PeriodCloseSubaccountInvalid(side.field, FullCode(AccountCode(total.Ref.FullCode), code), c.ID))
			continue
		}
		if child, exists := total.Children[code]; exists &&
			(child.Kind != KindEquity || child.Virtual || child.Currency != c.ID) {
			vs = append(vs, PeriodCloseSubaccountInvalid(side.field, child.Ref.FullCode, c.ID))
		}
	}
	return vs
}

// addEquityLine добавляет проводку суммы обнуления sum валюты c стороны side на субсчет валюты счета итога (с
// обратным знаком); нулевая сумма, незаданный или недопустимый счет итога и недопустимый код субсчета - без проводки.
// Недостающий субсчет добавляется в NewAccounts (один раз на полный код).
func (p *PeriodClosePreview) addEquityLine(side closeSide, c Currency, sum Amount,
	accounts map[AccountID]PeriodCloseTotalAccount) error {
	total, ok := accounts[side.id]
	code := AccountCode(c.ID)
	validCode := code.Validate() == nil
	if sum == 0 || !ok || total.Kind != KindEquity || !validCode {
		return nil
	}
	amount, err := NegateAmount(sum)
	if err != nil {
		return err
	}
	line := PeriodCloseLine{Currency: c, Amount: amount}
	if child, exists := total.Children[code]; exists {
		line.Account = child.Ref
	} else {
		full := FullCode(AccountCode(total.Ref.FullCode), code)
		line.Account, line.NewAccount = AccountRef{FullCode: full, Name: string(c.ID)}, true
		if !slices.ContainsFunc(p.NewAccounts, func(a PeriodCloseNewAccount) bool { return a.FullCode == full }) {
			p.NewAccounts = append(p.NewAccounts, PeriodCloseNewAccount{Parent: side.id, Code: code, FullCode: full,
				Currency: c.ID})
		}
	}
	p.Lines = append(p.Lines, line)
	return nil
}

// closeBalances складывает остатки по (счет, контрагент) и строит проводки обнуления (по полному коду счета, затем по
// полному коду контрагента; без контрагента - первым) и суммы обнуления по валютам.
func closeBalances(balances []PeriodCloseBalance) ([]PeriodCloseLine, map[CurrencyID]currencyClose, error) {
	agg := map[balanceKey]PeriodCloseBalance{}
	for _, b := range balances {
		k := balanceKey{b.Account.ID, b.Counterparty.ID}
		cur, ok := agg[k]
		if !ok {
			agg[k] = b
			continue
		}
		var err error
		if cur.Amount, err = AddAmounts(cur.Amount, b.Amount); err != nil {
			return nil, nil, err
		}
		agg[k] = cur
	}
	keys := make([]balanceKey, 0, len(agg))
	for k, b := range agg {
		if b.Amount != 0 {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(x, y balanceKey) int {
		bx, by := agg[x], agg[y]
		return cmp.Or(cmp.Compare(bx.Account.FullCode, by.Account.FullCode), cmp.Compare(x.account, y.account),
			cmp.Compare(bx.Counterparty.FullCode, by.Counterparty.FullCode), cmp.Compare(x.counterparty, y.counterparty))
	})
	lines := make([]PeriodCloseLine, 0, len(keys))
	sums := map[CurrencyID]currencyClose{}
	for _, k := range keys {
		b := agg[k]
		amount, err := NegateAmount(b.Amount)
		if err != nil {
			return nil, nil, err
		}
		lines = append(lines, PeriodCloseLine{Account: b.Account, Counterparty: b.Counterparty, Currency: b.Currency, Amount: amount})
		s := sums[b.Currency.ID]
		if b.Kind == KindIncome {
			s.income, err = AddAmounts(s.income, amount)
		} else {
			s.expense, err = AddAmounts(s.expense, amount)
		}
		if err != nil {
			return nil, nil, err
		}
		sums[b.Currency.ID] = s
	}
	return lines, sums, nil
}

// closeTotal переводит суммы обнуления валюты в итоги для показа.
func closeTotal(c Currency, s currencyClose) (PeriodCloseTotal, error) {
	expense, err := NegateAmount(s.expense)
	if err != nil {
		return PeriodCloseTotal{}, err
	}
	result, err := AddAmounts(s.income, s.expense)
	if err != nil {
		return PeriodCloseTotal{}, err
	}
	return PeriodCloseTotal{Currency: c, Income: s.income, Expense: expense, Result: result}, nil
}

// PeriodCloseBatchNotes возвращает примечание операции закрытия: заголовок title (шаблон «Закрытие периода по
// {date}» на языке БД) с датой closeDate в формате даты БД dateFormat, затем через ". " примечание закрытия note, если
// оно не пусто.
func PeriodCloseBatchNotes(title string, closeDate int64, dateFormat, note string) string {
	res := strings.ReplaceAll(title, "{"+ParamDate+"}", FormatDate(closeDate, dateFormat))
	if note = strings.TrimSpace(note); note != "" {
		res += ". " + note
	}
	return res
}

// PeriodCloseTotalsOf считает итоги выполненного закрытия по его проводкам: проводки по счетам доходов и расходов
// (kinds - вид счета каждой проводки) дают итоги валют, проводки счетов капитала не учитываются. Итоги - по валютам с
// такими проводками в порядке кода валюты. Переполнение - ErrAmountOverflow.
func PeriodCloseTotalsOf(lines []PeriodCloseLine, kinds []KindID) ([]PeriodCloseTotal, error) {
	sums := map[CurrencyID]currencyClose{}
	currencies := map[CurrencyID]Currency{}
	for i, l := range lines {
		if kinds[i] != KindIncome && kinds[i] != KindExpenses {
			continue
		}
		s := sums[l.Currency.ID]
		var err error
		if kinds[i] == KindIncome {
			s.income, err = AddAmounts(s.income, l.Amount)
		} else {
			s.expense, err = AddAmounts(s.expense, l.Amount)
		}
		if err != nil {
			return nil, err
		}
		sums[l.Currency.ID], currencies[l.Currency.ID] = s, l.Currency
	}
	ids := make([]CurrencyID, 0, len(sums))
	for c := range sums {
		ids = append(ids, c)
	}
	slices.Sort(ids)
	res := make([]PeriodCloseTotal, 0, len(ids))
	for _, c := range ids {
		t, err := closeTotal(currencies[c], sums[c])
		if err != nil {
			return nil, err
		}
		res = append(res, t)
	}
	return res, nil
}

// DefaultPeriodCloseDate возвращает дату закрытия по умолчанию - последний день месяца, предшествующего месяцу даты
// today (YYYYMMDD).
func DefaultPeriodCloseDate(today int64) int64 {
	t := ymdTime(today)
	return timeYMD(time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1))
}

// LocalDayEnd возвращает момент UTC YYYYMMDDhhmmss конца дня date (YYYYMMDD, 23:59:59) в часовом поясе loc - время
// операции закрытия и граница запрета изменений.
func LocalDayEnd(date int64, loc *time.Location) int64 { return LocalDateTimeUTC(date, 235959, loc) }

// PeriodCloseDateViolations проверяет дату закрытия date: корректная дата, не позже сегодняшней местной даты today и
// строго позже даты последнего закрытия last (0 - закрытий нет). dateFormat - формат даты БД для параметра {date}.
func PeriodCloseDateViolations(date, today, last int64, dateFormat string) []Violation {
	if !ValidDate(date) {
		return []Violation{{Field: FieldPeriodCloseDate, Key: KeyPeriodCloseDateInvalid,
			Message: fmt.Sprintf("invalid close date %d, want YYYYMMDD", date)}}
	}
	var vs []Violation
	if date > today {
		vs = append(vs, Violation{Field: FieldPeriodCloseDate, Key: KeyPeriodCloseDateInFuture,
			Message: fmt.Sprintf("close date %d is after today %d", date, today)})
	}
	if last != 0 && date <= last {
		vs = append(vs, Violation{Field: FieldPeriodCloseDate, Key: KeyPeriodCloseDateNotAfterLast,
			Params:  map[string]string{ParamDate: FormatDate(last, dateFormat)},
			Message: fmt.Sprintf("close date %d is not after the last close date %d", date, last)})
	}
	return vs
}

// PeriodCloseDrafts создает предупреждение "есть count неразнесенных документов вида kind с датой в закрываемом периоде".
func PeriodCloseDrafts(kind PeriodCloseDocKind, count int64) Violation {
	return Violation{Field: FieldPeriodCloseDate, Key: kind.DraftsKey(),
		Params:  map[string]string{"count": strconv.FormatInt(count, 10)},
		Message: fmt.Sprintf("%d unposted documents of kind %s in the closed period", count, kind)}
}

// PeriodCloseAccountRequired создает нарушение "счет итога не задан, а сумма обнуления его стороны не 0" для поля field.
func PeriodCloseAccountRequired(field string) Violation {
	return Violation{Field: field, Key: KeyPeriodCloseAccountRequired,
		Message: fmt.Sprintf("an equity total account is required for %s", field)}
}

// PeriodCloseAccountInvalid создает нарушение "счет итога id неизвестен или не вида equity" для поля field.
func PeriodCloseAccountInvalid(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyPeriodCloseAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("account %d is not an equity account", id)}
}

// PeriodCloseSubaccountInvalid создает нарушение "субсчет валюты fullCode счета итога поля field непригоден".
func PeriodCloseSubaccountInvalid(field, fullCode string, currency CurrencyID) Violation {
	return Violation{Field: field, Key: KeyPeriodCloseSubaccountInvalid,
		Params:  map[string]string{ParamFullCode: fullCode, ParamCurrencyID: string(currency)},
		Message: fmt.Sprintf("subaccount %q is not a non-virtual equity account in %s", fullCode, currency)}
}

// PeriodCloseNone создает нарушение "закрытий нет".
func PeriodCloseNone() Violation {
	return Violation{Field: FieldPeriodClose, Key: KeyPeriodCloseNone, Message: "there are no period closes"}
}

// PeriodClosed создает нарушение "дата-время в закрытом периоде" для поля "date_time"; closeDate - дата последнего
// закрытия YYYYMMDD, dateFormat - формат даты БД для параметра {date}.
func PeriodClosed(closeDate int64, dateFormat string) Violation {
	return Violation{Field: FieldBatchDateTime, Key: KeyPeriodClosed,
		Params:  map[string]string{ParamDate: FormatDate(closeDate, dateFormat)},
		Message: fmt.Sprintf("the period is closed through %d", closeDate)}
}
