package ledger

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Пути полей и ключи переводов нарушений параметров отчета «Доходы и расходы».
const (
	FieldIncomeExpenseDateFrom = "date_from"
	FieldIncomeExpenseDateTo   = "date_to"
	FieldIncomeExpenseSplit    = "split"

	KeyIncomeExpenseDateRequired   = "report.income_expense.error.date_required"
	KeyIncomeExpensePeriodInvalid  = "report.income_expense.error.period_invalid"
	KeyIncomeExpenseTooManyPeriods = "report.income_expense.error.too_many_periods"
	KeyIncomeExpenseRateMissing    = "report.income_expense.error.rate_missing"
)

// MaxIncomeExpensePeriods - наибольшее число отрезков разбивки отчета «Доходы и расходы».
const MaxIncomeExpensePeriods = 60

// IncomeExpenseSplit - разбивка периода отчета «Доходы и расходы» на отрезки.
type IncomeExpenseSplit int

const (
	// SplitNone - без разбивки: один отрезок на весь период.
	SplitNone IncomeExpenseSplit = iota
	// SplitDay - по дням.
	SplitDay
	// SplitWeek - по неделям с понедельника по воскресенье, крайние отрезки обрезаны границами периода.
	SplitWeek
	// SplitMonth - по календарным месяцам, крайние отрезки обрезаны границами периода.
	SplitMonth
)

// DateRange - отрезок местных дат YYYYMMDD включительно.
type DateRange struct {
	DateFrom, DateTo int64
}

// LocalBounds возвращает моменты UTC YYYYMMDDhhmmss начала первого дня и конца последнего дня отрезка в часовом
// поясе loc (обе границы включительно).
func (r DateRange) LocalBounds(loc *time.Location) (from, to int64) {
	return LocalDateTimeUTC(r.DateFrom, 0, loc), LocalDayEnd(r.DateTo, loc)
}

// IncomeExpenseFilter - параметры отчета «Доходы и расходы»: местные даты YYYYMMDD включительно и разбивка.
type IncomeExpenseFilter struct {
	DateFrom, DateTo int64
	Split            IncomeExpenseSplit
}

// Violations возвращает нарушения параметров: дата не задана (или неверна), начало периода позже конца, отрезков
// разбивки больше MaxIncomeExpensePeriods.
func (f IncomeExpenseFilter) Violations() []Violation {
	var vs []Violation
	if !ValidDate(f.DateFrom) {
		vs = append(vs, IncomeExpenseDateRequired(FieldIncomeExpenseDateFrom))
	}
	if !ValidDate(f.DateTo) {
		vs = append(vs, IncomeExpenseDateRequired(FieldIncomeExpenseDateTo))
	}
	if len(vs) > 0 {
		return vs
	}
	if f.DateFrom > f.DateTo {
		return []Violation{IncomeExpensePeriodInvalid()}
	}
	if n := f.periodCount(); n > MaxIncomeExpensePeriods {
		return []Violation{IncomeExpenseTooManyPeriods(n)}
	}
	return nil
}

// periodCount считает отрезки разбивки корректного периода, не строя их.
func (f IncomeExpenseFilter) periodCount() int {
	from, to := ymdTime(f.DateFrom), ymdTime(f.DateTo)
	switch f.Split {
	case SplitDay:
		return daysBetween(from, to) + 1
	case SplitWeek:
		return daysBetween(weekStart(from), weekStart(to))/7 + 1
	case SplitMonth:
		return (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month()) + 1
	default:
		return 1
	}
}

// Periods возвращает отрезки разбивки корректного периода (см. Violations) по возрастанию дат.
func (f IncomeExpenseFilter) Periods() []DateRange {
	end := ymdTime(f.DateTo)
	var res []DateRange
	for start := ymdTime(f.DateFrom); !start.After(end); {
		next := f.nextStart(start)
		last := next.AddDate(0, 0, -1)
		if last.After(end) {
			last = end
		}
		res = append(res, DateRange{DateFrom: timeYMD(start), DateTo: timeYMD(last)})
		start = next
	}
	return res
}

// nextStart возвращает начало отрезка, следующего за отрезком с началом start.
func (f IncomeExpenseFilter) nextStart(start time.Time) time.Time {
	switch f.Split {
	case SplitDay:
		return start.AddDate(0, 0, 1)
	case SplitWeek:
		return weekStart(start).AddDate(0, 0, 7)
	case SplitMonth:
		return time.Date(start.Year(), start.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	default:
		return ymdTime(f.DateTo).AddDate(0, 0, 1)
	}
}

// weekStart возвращает понедельник недели даты t (полночь UTC).
func weekStart(t time.Time) time.Time {
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

// daysBetween возвращает число дней от from до to (полночи UTC).
func daysBetween(from, to time.Time) int { return int(to.Sub(from).Hours() / 24) }

// IncomeExpenseDateRequired создает нарушение "дата периода не задана" для поля field.
func IncomeExpenseDateRequired(field string) Violation {
	return Violation{Field: field, Key: KeyIncomeExpenseDateRequired,
		Message: fmt.Sprintf("income and expenses %s is required", field)}
}

// IncomeExpensePeriodInvalid создает нарушение "начало периода позже конца".
func IncomeExpensePeriodInvalid() Violation {
	return Violation{Field: FieldIncomeExpenseDateTo, Key: KeyIncomeExpensePeriodInvalid,
		Message: "income and expenses period start is after its end"}
}

// IncomeExpenseTooManyPeriods создает нарушение "отрезков разбивки больше допустимого".
func IncomeExpenseTooManyPeriods(count int) Violation {
	return Violation{Field: FieldIncomeExpenseSplit, Key: KeyIncomeExpenseTooManyPeriods,
		Params:  map[string]string{ParamCount: strconv.Itoa(count), "max": strconv.Itoa(MaxIncomeExpensePeriods)},
		Message: fmt.Sprintf("income and expenses split gives %d periods, max %d", count, MaxIncomeExpensePeriods)}
}

// IncomeExpenseRateMissing создает нарушение "нет курса from -> to на конец местного дня date".
func IncomeExpenseRateMissing(from, to CurrencyID, date int64) Violation {
	return Violation{Field: FieldIncomeExpenseDateTo, Key: KeyIncomeExpenseRateMissing,
		Params:  map[string]string{"from": string(from), "to": string(to), ParamDate: strconv.FormatInt(date, 10)},
		Message: fmt.Sprintf("income and expenses: no exchange rate from %s to %s on %d", from, to, date)}
}

// IncomeExpenseAccount - счет вида income или expenses: позиция в дереве (вложенные множества), ближайший предок,
// вид и валюта.
type IncomeExpenseAccount struct {
	Ref      AccountRef
	ParentID AccountID
	Level    int32
	Lft, Rgt int64
	Kind     KindID
	Currency Currency
}

// IsLeaf сообщает, что у счета нет подчиненных.
func (a IncomeExpenseAccount) IsLeaf() bool { return a.Rgt == a.Lft+1 }

// IncomeExpenseSum - свод собственных проводок счета за отрезок Period (индекс в списке отрезков) в валюте счета со
// знаком БД (дебет положителен).
type IncomeExpenseSum struct {
	Period  int
	Account AccountID
	Amount  Amount
}

// IncomeExpenseRow - строка отчета: счет за отрезок. Own и Total - в валюте счета, ReportOwn и ReportTotal - в валюте
// отчета; знак по виду счета: income - кредит минус дебет, expenses - дебет минус кредит; Total - Own плюс все
// подчиненные счета.
type IncomeExpenseRow struct {
	Account                AccountRef
	ParentID               AccountID
	Level                  int32
	IsLeaf                 bool
	Kind                   KindID
	Currency               Currency
	Own, Total             Amount
	ReportOwn, ReportTotal Amount
}

// IncomeExpensePeriod - отрезок отчета со строками в порядке дерева.
type IncomeExpensePeriod struct {
	DateRange
	Rows []IncomeExpenseRow
}

// IncomeExpenseReport - отчет: валюта отчета и все отрезки разбивки по возрастанию дат, включая пустые.
type IncomeExpenseReport struct {
	Currency Currency
	Periods  []IncomeExpensePeriod
}

// ieCell - суммы счета за отрезок.
type ieCell struct {
	own, total, reportOwn, reportTotal Amount
}

// BuildIncomeExpense строит отчет в валюте report из отрезков, счетов (в порядке lft) и сводов их собственных
// проводок: меняет знак по виду счета, пересчитывает каждый свод по курсам rates (один раз, с округлением) в валюту
// отчета и в валюты предков и сворачивает суммы к предкам среди accounts. Нулевой свод курса не требует. Своды по
// счетам вне accounts и отрезкам вне periods пропускаются. Нет курса - нарушение IncomeExpenseRateMissing по первой
// в порядке кодов паре, date - дата курса (date_to). Переполнение - ErrAmountOverflow.
func BuildIncomeExpense(periods []DateRange, accounts []IncomeExpenseAccount, sums []IncomeExpenseSum,
	report Currency, rates RateBook, date int64) (IncomeExpenseReport, []Violation, error) {
	index := make(map[AccountID]int, len(accounts))
	for i, a := range accounts {
		index[a.Ref.ID] = i
	}
	parents := ieAncestors(accounts)
	cv := ieConverter{rates: rates, missing: map[CurrencyPair]bool{}}
	// cells[отрезок][счет]
	cells := make([][]*ieCell, len(periods))
	for _, s := range sums {
		i, ok := index[s.Account]
		if !ok || s.Period < 0 || s.Period >= len(periods) {
			continue
		}
		amount, err := ieSigned(accounts[i].Kind, s.Amount)
		if err != nil {
			return IncomeExpenseReport{}, nil, err
		}
		if cells[s.Period] == nil {
			cells[s.Period] = make([]*ieCell, len(accounts))
		}
		if err = addIncomeExpense(cells[s.Period], accounts, i, parents, amount, report.ID, &cv); err != nil {
			return IncomeExpenseReport{}, nil, err
		}
	}
	if len(cv.missing) > 0 {
		p := firstPair(cv.missing)
		return IncomeExpenseReport{Currency: report}, []Violation{IncomeExpenseRateMissing(p.From, p.To, date)}, nil
	}
	res := IncomeExpenseReport{Currency: report, Periods: make([]IncomeExpensePeriod, len(periods))}
	for p, r := range periods {
		res.Periods[p] = IncomeExpensePeriod{DateRange: r, Rows: incomeExpenseRows(accounts, cells[p])}
	}
	return res, nil, nil
}

// ieSigned возвращает свод amount со знаком вида счета: income - кредит минус дебет, иначе как в БД.
func ieSigned(kind KindID, amount Amount) (Amount, error) {
	if kind == KindIncome {
		return NegateAmount(amount)
	}
	return amount, nil
}

// firstPair возвращает первую в порядке кодов (From, затем To) пару непустого множества.
func firstPair(pairs map[CurrencyPair]bool) CurrencyPair {
	list := make([]CurrencyPair, 0, len(pairs))
	for p := range pairs {
		list = append(list, p)
	}
	slices.SortFunc(list, func(a, b CurrencyPair) int {
		if a.From != b.From {
			return strings.Compare(string(a.From), string(b.From))
		}
		return strings.Compare(string(a.To), string(b.To))
	})
	return list[0]
}

// ieConverter пересчитывает своды по курсам и запоминает пары без курса.
type ieConverter struct {
	rates   RateBook
	missing map[CurrencyPair]bool
}

// convert пересчитывает amount из src в dst (одинаковые валюты и ноль - без курса); нет курса - пара запоминается,
// результат 0. Результат не помещается в Amount - ErrAmountOverflow.
func (c *ieConverter) convert(amount Amount, src, dst CurrencyID) (Amount, error) {
	if src == dst || amount == 0 {
		return amount, nil
	}
	v, ok := c.rates.Convert(big.NewInt(int64(amount)), src, dst)
	if !ok {
		c.missing[CurrencyPair{From: src, To: dst}] = true
		return 0, nil
	}
	if !v.IsInt64() {
		return 0, ErrAmountOverflow
	}
	return Amount(v.Int64()), nil
}

// ieAncestors возвращает для каждого счета (в порядке lft) индекс ближайшего предка среди accounts; -1 - нет.
func ieAncestors(accounts []IncomeExpenseAccount) []int {
	res := make([]int, len(accounts))
	var stack []int
	for i, a := range accounts {
		for len(stack) > 0 && accounts[stack[len(stack)-1]].Rgt < a.Lft {
			stack = stack[:len(stack)-1]
		}
		res[i] = -1
		if len(stack) > 0 {
			res[i] = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	return res
}

// addIncomeExpense добавляет свод amount счета i (в его валюте) к собственным суммам счета и к итогам его и всех
// предков: в валюте каждого счета и в валюте отчета report; пересчет в каждую валюту - один раз.
func addIncomeExpense(cells []*ieCell, accounts []IncomeExpenseAccount, i int, parents []int, amount Amount,
	report CurrencyID, cv *ieConverter) error {
	src := accounts[i].Currency.ID
	inReport, err := cv.convert(amount, src, report)
	if err != nil {
		return err
	}
	converted := map[CurrencyID]Amount{src: amount, report: inReport}
	for j := i; j >= 0; j = parents[j] {
		if cells[j] == nil {
			cells[j] = &ieCell{}
		}
		cur := accounts[j].Currency.ID
		v, ok := converted[cur]
		if !ok {
			if v, err = cv.convert(amount, src, cur); err != nil {
				return err
			}
			converted[cur] = v
		}
		if j == i {
			err = cells[j].add(amount, v, inReport)
		} else {
			err = cells[j].add(0, v, inReport)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// add добавляет own к собственной сумме (и ее же в валюте отчета, если own не 0 - свод самого счета), total - к итогу
// в валюте счета, report - к итогу в валюте отчета.
func (c *ieCell) add(own, total, report Amount) error {
	var err error
	if own != 0 {
		if c.own, err = AddAmounts(c.own, own); err != nil {
			return err
		}
		if c.reportOwn, err = AddAmounts(c.reportOwn, report); err != nil {
			return err
		}
	}
	if c.total, err = AddAmounts(c.total, total); err != nil {
		return err
	}
	c.reportTotal, err = AddAmounts(c.reportTotal, report)
	return err
}

// incomeExpenseRows возвращает строки отрезка в порядке accounts; строка есть только у счета с проводками в
// поддереве.
func incomeExpenseRows(accounts []IncomeExpenseAccount, cells []*ieCell) []IncomeExpenseRow {
	var res []IncomeExpenseRow
	for i, c := range cells {
		if c == nil {
			continue
		}
		a := accounts[i]
		res = append(res, IncomeExpenseRow{Account: a.Ref, ParentID: a.ParentID, Level: a.Level, IsLeaf: a.IsLeaf(),
			Kind: a.Kind, Currency: a.Currency, Own: c.own, Total: c.total, ReportOwn: c.reportOwn,
			ReportTotal: c.reportTotal})
	}
	return res
}
