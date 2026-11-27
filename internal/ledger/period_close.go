package ledger

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"
)

// Пути полей и ключи переводов нарушений закрытия периода.
const (
	FieldPeriodCloseDate = "close_date"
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
	// KeyPeriodCloseAccountRequired - счет капитала валюты не задан, а ее итог (доходов или расходов) не 0; параметр
	// {currency_id}.
	KeyPeriodCloseAccountRequired = "error.period_close_account_required"
	// KeyPeriodCloseAccountInvalid - счет капитала неизвестен, не вида equity, виртуальный или в другой валюте;
	// параметры {currency_id}, {id}.
	KeyPeriodCloseAccountInvalid = "error.period_close_account_invalid"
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

// PeriodCloseDocKind - вид документа, неразнесенные документы которого блокируют закрытие.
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

// DraftsKey возвращает ключ перевода нарушения "есть неразнесенные документы этого вида".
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

// PeriodCloseAccountInput - счета капитала валюты во входе закрытия; 0 - не задан (взять сохраненный).
type PeriodCloseAccountInput struct {
	Currency CurrencyID
	Income   AccountID
	Expense  AccountID
}

// PeriodCloseInput - параметры закрытия: местная дата (0 - конец прошлого месяца), счета капитала и примечание.
type PeriodCloseInput struct {
	CloseDate int64
	Accounts  []PeriodCloseAccountInput
	Note      string
}

// PeriodCloseAccounts - действующие счета капитала валюты; нулевой ID - не задан.
type PeriodCloseAccounts struct {
	Currency Currency
	Income   AccountRef
	Expense  AccountRef
}

// PeriodCloseLine - проводка операции закрытия: сумма со знаком (дебет +), контрагент - нулевой ID, если не задан.
type PeriodCloseLine struct {
	Account      AccountRef
	Counterparty CounterpartyRef
	Currency     Currency
	Amount       Amount
}

// PeriodClosePreview - расчет закрытия: действующая дата, счета капитала по валютам, проводки, итоги и нарушения.
type PeriodClosePreview struct {
	CloseDate  int64
	Accounts   []PeriodCloseAccounts
	Lines      []PeriodCloseLine
	Totals     []PeriodCloseTotal
	Violations []Violation
}

// PeriodCloseBalance - сумма проведенных проводок (часть остатка) счета доходов или расходов по контрагенту.
type PeriodCloseBalance struct {
	Account      AccountRef
	Kind         KindID
	Currency     Currency
	Counterparty CounterpartyRef
	Amount       Amount
}

// PeriodCloseAccountInfo - сведения о счете капитала, нужные для проверки.
type PeriodCloseAccountInfo struct {
	Ref      AccountRef
	Kind     KindID
	Virtual  bool
	Currency CurrencyID
}

// PeriodCloseData - исходные данные расчета закрытия.
type PeriodCloseData struct {
	// Balances - суммы проведенных проводок счетов доходов и расходов по конец дня закрытия (строки с одинаковыми
	// счетом и контрагентом складываются).
	Balances []PeriodCloseBalance
	// Saved - сохраненные счета капитала (period_close_account), Input - счета из входа закрытия.
	Saved []PeriodCloseAccountInput
	Input []PeriodCloseAccountInput
	// Accounts - сведения о счетах из Saved и Input; счета нет - он неизвестен.
	Accounts map[AccountID]PeriodCloseAccountInfo
	// Currencies - валюты БД; валюты входа вне справочника пропускаются.
	Currencies map[CurrencyID]Currency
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

// BuildPeriodClose строит операцию закрытия по данным d: на каждую ненулевую сумму s остатка (счет, контрагент) -
// проводка -s по тому же счету и контрагенту; по каждой валюте сумма проводок закрытия счетов доходов уходит с обратным
// знаком на счет результата по доходам, расходов - на счет результата по расходам (нулевые не проводятся, контрагента
// нет). Строки счетов капитала - по одной на валюту, у которой есть сохраненные или заданные во входе счета или проводки
// закрытия, в порядке кода валюты; ввод заменяет сохраненный счет только ненулевым значением. Нарушения - на поля
// "accounts[i].income_account_id" / "accounts[i].expense_account_id": счет не задан при ненулевом итоге и заданный счет
// недопустим (неизвестен, не вида equity, виртуальный, в другой валюте). Переполнение - ErrAmountOverflow.
// CloseDate результата не заполняется.
func BuildPeriodClose(d PeriodCloseData) (PeriodClosePreview, error) {
	lines, sums, err := closeBalances(d.Balances)
	if err != nil {
		return PeriodClosePreview{}, err
	}
	rows := effectiveCloseAccounts(d, lines)
	var res PeriodClosePreview
	res.Lines = lines
	for i, row := range rows {
		s := sums[row.Currency.ID]
		total, terr := closeTotal(row.Currency, s)
		if terr != nil {
			return PeriodClosePreview{}, terr
		}
		if _, ok := sums[row.Currency.ID]; ok {
			res.Totals = append(res.Totals, total)
		}
		res.Violations = append(res.Violations,
			closeAccountViolations(row.Currency.ID, row.Income.ID, s.income, PeriodCloseIncomeField(i), d.Accounts)...)
		res.Violations = append(res.Violations,
			closeAccountViolations(row.Currency.ID, row.Expense.ID, s.expense, PeriodCloseExpenseField(i), d.Accounts)...)
		for _, eq := range []struct {
			acc AccountRef
			sum Amount
		}{{row.Income, s.income}, {row.Expense, s.expense}} {
			if eq.sum == 0 || eq.acc.ID == 0 {
				continue
			}
			amount, nerr := NegateAmount(eq.sum)
			if nerr != nil {
				return PeriodClosePreview{}, nerr
			}
			res.Lines = append(res.Lines, PeriodCloseLine{Account: eq.acc, Currency: row.Currency, Amount: amount})
		}
	}
	res.Accounts = rows
	return res, nil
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

// effectiveCloseAccounts строит строки счетов капитала по валютам (см. BuildPeriodClose).
func effectiveCloseAccounts(d PeriodCloseData, lines []PeriodCloseLine) []PeriodCloseAccounts {
	byCurrency := map[CurrencyID]*PeriodCloseAccounts{}
	row := func(c Currency) *PeriodCloseAccounts {
		r, ok := byCurrency[c.ID]
		if !ok {
			r = &PeriodCloseAccounts{Currency: c}
			byCurrency[c.ID] = r
		}
		return r
	}
	ref := func(id AccountID) AccountRef {
		if info, ok := d.Accounts[id]; ok {
			return info.Ref
		}
		return AccountRef{ID: id}
	}
	for _, l := range lines {
		row(l.Currency)
	}
	for _, set := range [][]PeriodCloseAccountInput{d.Saved, d.Input} {
		for _, in := range set {
			c, ok := d.Currencies[in.Currency]
			if !ok || in.Income == 0 && in.Expense == 0 {
				continue
			}
			r := row(c)
			if in.Income != 0 {
				r.Income = ref(in.Income)
			}
			if in.Expense != 0 {
				r.Expense = ref(in.Expense)
			}
		}
	}
	res := make([]PeriodCloseAccounts, 0, len(byCurrency))
	for _, r := range byCurrency {
		res = append(res, *r)
	}
	slices.SortFunc(res, func(x, y PeriodCloseAccounts) int { return cmp.Compare(x.Currency.ID, y.Currency.ID) })
	return res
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

// closeAccountViolations проверяет счет капитала id валюты currency при сумме обнуления sum: при ненулевой сумме счет
// обязателен; заданный счет известен, вида equity, не виртуальный и в валюте строки.
func closeAccountViolations(currency CurrencyID, id AccountID, sum Amount, field string,
	accounts map[AccountID]PeriodCloseAccountInfo) []Violation {
	if id == 0 {
		if sum != 0 {
			return []Violation{PeriodCloseAccountRequired(field, currency)}
		}
		return nil
	}
	info, ok := accounts[id]
	if !ok || info.Kind != KindEquity || info.Virtual || info.Currency != currency {
		return []Violation{PeriodCloseAccountInvalid(field, currency, id)}
	}
	return nil
}

// PeriodCloseIncomeField возвращает путь поля счета результата по доходам строки i счетов капитала.
func PeriodCloseIncomeField(i int) string {
	return "accounts[" + strconv.Itoa(i) + "].income_account_id"
}

// PeriodCloseExpenseField возвращает путь поля счета результата по расходам строки i счетов капитала.
func PeriodCloseExpenseField(i int) string {
	return "accounts[" + strconv.Itoa(i) + "].expense_account_id"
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

// PeriodCloseDrafts создает нарушение "есть count неразнесенных документов вида kind с датой в закрываемом периоде".
func PeriodCloseDrafts(kind PeriodCloseDocKind, count int64) Violation {
	return Violation{Field: FieldPeriodCloseDate, Key: kind.DraftsKey(),
		Params:  map[string]string{"count": strconv.FormatInt(count, 10)},
		Message: fmt.Sprintf("%d unposted documents of kind %s in the closed period", count, kind)}
}

// PeriodCloseAccountRequired создает нарушение "счет капитала валюты не задан, а итог не 0" для поля field.
func PeriodCloseAccountRequired(field string, currency CurrencyID) Violation {
	return Violation{Field: field, Key: KeyPeriodCloseAccountRequired,
		Params:  map[string]string{ParamCurrencyID: string(currency)},
		Message: fmt.Sprintf("an equity account is required for currency %s", currency)}
}

// PeriodCloseAccountInvalid создает нарушение "счет капитала id недопустим для валюты" для поля field.
func PeriodCloseAccountInvalid(field string, currency CurrencyID, id AccountID) Violation {
	return Violation{Field: field, Key: KeyPeriodCloseAccountInvalid,
		Params:  map[string]string{ParamCurrencyID: string(currency), "id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("account %d is not a non-virtual equity account in %s", id, currency)}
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
