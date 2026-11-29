package ledger

import (
	"fmt"
	"slices"
	"strconv"
	"time"
)

// Пути полей и ключи переводов нарушений правил напоминаний и создания черновиков. Пути правил - "rules[i].xxx", i -
// номер правила в отправленном списке.
const (
	FieldRemindRules     = "rules"
	FieldRemindContract  = "contract_id"
	FieldRemindOperation = "operation_id"
	FieldRemindMode      = "mode"
	FieldRemindDateFrom  = "date_from"
	FieldRemindDateTo    = "date_to"
	FieldRemindCount     = "count"
	FieldRemindTime      = "time_of_day"
	FieldRemindSample    = "sample_id"

	KeyRemindOperationInvalid  = "error.contract_remind_operation_invalid"
	KeyRemindPeriodInvalid     = "error.contract_remind_period_invalid"
	KeyRemindDayInvalid        = "error.contract_remind_day_invalid"
	KeyRemindDuplicate         = "error.contract_remind_duplicate"
	KeyRemindDaysDuplicate     = "error.contract_remind_days_duplicate"
	KeyRemindStartRequired     = "error.contract_remind_start_required"
	KeyRemindModeInvalid       = "error.contract_remind_mode_invalid"
	KeyRemindRangeInvalid      = "error.contract_remind_range_invalid"
	KeyRemindCountInvalid      = "error.contract_remind_count_invalid"
	KeyRemindTimeInvalid       = "error.contract_remind_time_invalid"
	KeyRemindSampleRequired    = "error.contract_remind_sample_required"
	KeyRemindSampleInvalid     = "error.contract_remind_sample_invalid"
	KeyRemindRulesMissing      = "error.contract_remind_rules_missing"
	KeyDraftLimit              = "error.contract_draft_limit"
	KeyRemindNotifyDaysInvalid = "error.contract_remind_notify_days_invalid"
)

// MaxRemindNotifyDays - наибольший диапазон уведомления правила напоминаний в днях.
const MaxRemindNotifyDays = 366

// Параметры нарушений диапазона: наименьшее и наибольшее допустимое значение.
const (
	paramMin = "min"
	paramMax = "max"
)

// maxRemindDays - наибольшее число дней правила days, которое еще дает даты (около 10 000 лет).
const maxRemindDays = 3_650_000

// MaxRemindDrafts - наибольшее число черновиков, создаваемых по правилам за один запуск.
const MaxRemindDrafts = 120

// RemindPeriod - вид периода правила напоминаний (contract_remind_rule.period_kind).
type RemindPeriod string

// Виды периода правил напоминаний.
const (
	// RemindDays - раз в DayNo дней, отсчет от даты начала договора (первое срабатывание - через DayNo дней после нее).
	RemindDays RemindPeriod = "days"
	// RemindWeek - DayNo-й день недели (1 - понедельник, ISO).
	RemindWeek RemindPeriod = "week"
	// RemindMonth - DayNo-й день месяца; в коротком месяце день, которого нет, заменяется последним днем месяца.
	RemindMonth RemindPeriod = "month"
	// RemindQuarter - DayNo-й день квартала.
	RemindQuarter RemindPeriod = "quarter"
	// RemindHalfYear - DayNo-й день полугодия.
	RemindHalfYear RemindPeriod = "half_year"
	// RemindYear - DayNo-й день года.
	RemindYear RemindPeriod = "year"
)

// RemindPeriods возвращает виды периода в порядке показа.
func RemindPeriods() []RemindPeriod {
	return []RemindPeriod{RemindDays, RemindWeek, RemindMonth, RemindQuarter, RemindHalfYear, RemindYear}
}

// NameKey возвращает ключ перевода названия вида периода.
func (p RemindPeriod) NameKey() string { return "contract_remind_period." + string(p) }

// MaxDayNo возвращает наибольшее значение DayNo для вида периода (RemindDays - без ограничения, максимум int); 0 -
// неизвестный вид.
func (p RemindPeriod) MaxDayNo() int {
	switch p {
	case RemindDays:
		return int(^uint(0) >> 1)
	case RemindWeek:
		return 7
	case RemindMonth:
		return 31
	case RemindQuarter:
		return 92
	case RemindHalfYear:
		return 184
	case RemindYear:
		return 366
	}
	return 0
}

// months возвращает длину календарного периода в месяцах (у недель и дней - 0).
func (p RemindPeriod) months() int {
	switch p {
	case RemindMonth:
		return 1
	case RemindQuarter:
		return 3
	case RemindHalfYear:
		return 6
	case RemindYear:
		return 12
	}
	return 0
}

// ContractRemindRuleInput - значения правила напоминаний при сохранении: операция договора, вид периода и число.
// NotifyDays - диапазон уведомления: за сколько дней (0-MaxRemindNotifyDays) до даты по правилу показывать ее в списке
// договоров (Contract.NotifyDate); nil - не показывать. Это не условие договора: меняется и после открытия.
type ContractRemindRuleInput struct {
	Operation  ContractOperationID
	Period     RemindPeriod
	DayNo      int
	NotifyDays *int
}

// ContractRemindRule - сохраненное правило напоминаний договора (NotifyDays - как у ContractRemindRuleInput).
type ContractRemindRule struct {
	ID         int64
	Operation  ContractOperationID
	Period     RemindPeriod
	DayNo      int
	NotifyDays *int
}

// RemindRulesViolations проверяет правила напоминаний договора вида kind, не требующие БД: операция допустима для вида
// и со строками (не открытие, не закрытие и не изменение условий), вид периода известен, число в диапазоне вида, нет
// повторов, нет двух правил days у одной операции, не больше одного правила у операции-условия
// (ContractKindID.TermsRemindOperations) и диапазон уведомления в пределах 0-MaxRemindNotifyDays.
func RemindRulesViolations(kind ContractKindID, rules []ContractRemindRuleInput) []Violation {
	var vs []Violation
	type key struct {
		op  ContractOperationID
		p   RemindPeriod
		day int
	}
	seen := map[key]bool{}
	daysOf := map[ContractOperationID]bool{}
	termsOf := map[ContractOperationID]bool{}
	for i, r := range rules {
		field := func(name string) string { return "rules[" + strconv.Itoa(i) + "]." + name }
		vs = append(vs, remindNotifyDaysViolations(i, r.NotifyDays)...)
		if slices.Contains(kind.TermsRemindOperations(), r.Operation) {
			if termsOf[r.Operation] {
				vs = append(vs, contractViolation(field("operation_id"), KeyRemindTermsRuleSingle,
					fmt.Sprintf("rule %d: operation %q allows only one remind rule", i, r.Operation),
					map[string]string{FieldBatchOperationID: string(r.Operation)}))
			}
			termsOf[r.Operation] = true
		}
		if !kind.Remindable(r.Operation) {
			vs = append(vs, contractViolation(field("operation_id"), KeyRemindOperationInvalid,
				fmt.Sprintf("rule %d: operation %q cannot be planned for contract kind %q", i, r.Operation, kind),
				map[string]string{"kind_id": string(kind), FieldBatchOperationID: string(r.Operation)}))
		}
		maxDay := r.Period.MaxDayNo()
		if maxDay == 0 {
			vs = append(vs, contractViolation(field("period_kind"), KeyRemindPeriodInvalid,
				fmt.Sprintf("rule %d: unknown period kind %q", i, r.Period), nil))
			continue
		}
		if r.DayNo < 1 || r.DayNo > maxDay {
			vs = append(vs, contractViolation(field("day_no"), KeyRemindDayInvalid,
				fmt.Sprintf("rule %d: day %d is out of range for period %q", i, r.DayNo, r.Period),
				map[string]string{"period_kind": string(r.Period), paramMin: "1", paramMax: strconv.Itoa(min(maxDay, 1<<30))}))
			continue
		}
		k := key{r.Operation, r.Period, r.DayNo}
		switch {
		case seen[k]:
			vs = append(vs, contractViolation(field("day_no"), KeyRemindDuplicate, fmt.Sprintf("rule %d duplicates an earlier rule", i), nil))
		case r.Period == RemindDays && daysOf[r.Operation]:
			vs = append(vs, contractViolation(field("day_no"), KeyRemindDaysDuplicate,
				fmt.Sprintf("rule %d: only one rule of kind days is allowed per operation", i), nil))
		}
		seen[k] = true
		daysOf[r.Operation] = daysOf[r.Operation] || r.Period == RemindDays
	}
	return vs
}

// remindNotifyDaysViolations проверяет диапазон уведомления n правила номер i: не задан или 0-MaxRemindNotifyDays.
func remindNotifyDaysViolations(i int, n *int) []Violation {
	if n == nil || *n >= 0 && *n <= MaxRemindNotifyDays {
		return nil
	}
	return []Violation{contractViolation("rules["+strconv.Itoa(i)+"].notify_days", KeyRemindNotifyDaysInvalid,
		fmt.Sprintf("rule %d: notify days %d must be between 0 and %d", i, *n, MaxRemindNotifyDays),
		map[string]string{paramMin: "0", paramMax: strconv.Itoa(MaxRemindNotifyDays)})}
}

// RemindRule - правило напоминаний без операции: вид периода и число (для вычисления дат одной операции).
type RemindRule struct {
	Period RemindPeriod
	DayNo  int
}

// Дата YYYYMMDD <-> момент UTC.
func ymdTime(v int64) time.Time {
	return time.Date(int(v/10000), time.Month(v/100%100), int(v%100), 0, 0, 0, 0, time.UTC)
}

func timeYMD(t time.Time) int64 { return int64(t.Year())*10000 + int64(t.Month())*100 + int64(t.Day()) }

// RemindStartRequired создает нарушение "правило days задано, а дата начала договора пуста".
func RemindStartRequired() Violation {
	return contractViolation(FieldContractDateStart, KeyRemindStartRequired,
		"a rule of kind days needs the contract start date", nil)
}

// RemindDraftLimit создает нарушение "по правилам набралось больше дат, чем можно создать за один запуск".
func RemindDraftLimit() Violation {
	return contractViolation(FieldRemindDateTo, KeyDraftLimit,
		fmt.Sprintf("more than %d dates by the rules", MaxRemindDrafts), map[string]string{"limit": strconv.Itoa(MaxRemindDrafts)})
}

// RemindDatesBetween возвращает даты YYYYMMDD по правилам rules одной операции в диапазоне [from; to] по возрастанию без
// повторов. dateStart - дата начала договора (0 - не задана: нужна правилам days, иначе нарушение
// error.contract_remind_start_required). Правила со смыслом "день, которого нет в периоде" (31 в коротком месяце, 366-й
// день невисокосного года и т. п.) дают последний день периода. Если дат больше limit - нарушение error.contract_draft_limit
// (limit <= 0 - без ограничения). Все даты должны быть корректны (ValidDate), from <= to.
func RemindDatesBetween(rules []RemindRule, dateStart, from, to int64, limit int) ([]int64, []Violation) {
	var vs []Violation
	if slices.ContainsFunc(rules, func(r RemindRule) bool { return r.Period == RemindDays }) && dateStart == 0 {
		return nil, []Violation{RemindStartRequired()}
	}
	set := map[int64]bool{}
	for _, r := range rules {
		over := false
		emit := func(d time.Time) bool {
			set[timeYMD(d)] = true
			over = limit > 0 && len(set) > limit
			return !over
		}
		remindRuleDates(r, dateStart, ymdTime(from), ymdTime(to), emit)
		if over {
			vs = append(vs, RemindDraftLimit())
			return nil, vs
		}
	}
	res := make([]int64, 0, len(set))
	for d := range set {
		res = append(res, d)
	}
	slices.Sort(res)
	return res, nil
}

// RemindDatesFrom возвращает первые count дат YYYYMMDD по правилам rules одной операции, начиная с from включительно, по
// возрастанию без повторов (count - от 1). Остальное - как у RemindDatesBetween.
func RemindDatesFrom(rules []RemindRule, dateStart, from int64, count int) ([]int64, []Violation) {
	last := ymdTime(from)
	for _, r := range rules {
		// Каждое правило дает не меньше count дат в границах своего горизонта; объединение - не меньше count дат.
		var h time.Time
		switch r.Period {
		case RemindDays:
			h = last.AddDate(0, 0, (count+1)*min(r.DayNo, 1<<20))
		case RemindWeek:
			h = last.AddDate(0, 0, (count+1)*7)
		default:
			h = last.AddDate(0, (count+1)*r.Period.months(), 0)
		}
		if h.After(last) {
			last = h
		}
	}
	if last.Year() > 9999 {
		last = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	}
	dates, vs := RemindDatesBetween(rules, dateStart, from, timeYMD(last), 0)
	if len(dates) > count {
		dates = dates[:count]
	}
	return dates, vs
}

// remindRuleDates передает emit даты правила r в диапазоне [from; to] (даты - моменты UTC 00:00) по возрастанию, пока emit
// возвращает true.
func remindRuleDates(r RemindRule, dateStart int64, from, to time.Time, emit func(time.Time) bool) {
	switch r.Period {
	case RemindDays:
		remindDaysDates(r.DayNo, ymdTime(dateStart), from, to, emit)
	case RemindWeek:
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			wd := int(d.Weekday())
			if wd == 0 {
				wd = 7
			}
			if wd == r.DayNo && !emit(d) {
				return
			}
		}
	default:
		remindPeriodDates(r.Period.months(), r.DayNo, from, to, emit)
	}
}

// remindDaysDates передает emit даты "раз в n дней от start" (первая - start + n) в диапазоне [from; to].
func remindDaysDates(n int, start, from, to time.Time, emit func(time.Time) bool) {
	if n < 1 || n > maxRemindDays {
		return
	}
	// k - номер срабатывания: первое, не раньше from.
	k := 1
	if from.After(start) {
		days := int(from.Sub(start).Hours() / 24)
		k = max(1, (days+n-1)/n)
	}
	for ; ; k++ {
		d := start.AddDate(0, 0, k*n)
		if d.After(to) {
			return
		}
		if !d.Before(from) && !emit(d) {
			return
		}
	}
}

// remindPeriodDates передает emit day-й день каждого календарного периода длиной step месяцев (дня нет в периоде -
// последний день периода) в диапазоне [from; to].
func remindPeriodDates(step, day int, from, to time.Time, emit func(time.Time) bool) {
	if step == 0 {
		return
	}
	for start := periodStart(from, step); !start.After(to); start = start.AddDate(0, step, 0) {
		end := start.AddDate(0, step, -1)
		d := start.AddDate(0, 0, day-1)
		if d.After(end) {
			d = end
		}
		if !d.Before(from) && !d.After(to) && !emit(d) {
			return
		}
	}
}

// periodStart возвращает начало календарного периода длиной step месяцев (1, 3, 6 или 12), содержащего день t.
func periodStart(t time.Time, step int) time.Time {
	month := (int(t.Month())-1)/step*step + 1
	return time.Date(t.Year(), time.Month(month), 1, 0, 0, 0, 0, time.UTC)
}

// RemindDraftMode - способ выбора дат при создании черновиков по правилам.
type RemindDraftMode string

// Способы выбора дат.
const (
	// RemindModePeriod - все даты по правилам в периоде [From; To].
	RemindModePeriod RemindDraftMode = "period"
	// RemindModeCount - первые Count дат по правилам, начиная с From.
	RemindModeCount RemindDraftMode = "count"
)

// RemindDraftsInput - запрос создания черновиков операций по правилам напоминаний. Operation - операция, правила
// которой используются; SampleID - образец (операция того же договора и той же операции, обязателен). TimeOfDay -
// время суток hhmmss для всех черновиков (0 - 00:00:00). Mode period: даты от From до To включительно; Mode count: первые
// Count дат, начиная с From.
type RemindDraftsInput struct {
	ContractID ContractID
	Operation  ContractOperationID
	Mode       RemindDraftMode
	From, To   int64
	Count      int
	SampleID   ContractBatchID
	TimeOfDay  int64
}

// RemindDraftSkipReason - причина, по которой дата по правилам пропущена.
type RemindDraftSkipReason string

// Причины пропуска даты.
const (
	// RemindSkipOutOfRange - дата вне границ действия договора.
	RemindSkipOutOfRange RemindDraftSkipReason = "out_of_range"
	// RemindSkipExists - операция того же вида на эту дату уже есть.
	RemindSkipExists RemindDraftSkipReason = "exists"
)

// RemindDraftSkip - пропущенная дата YYYYMMDD и причина.
type RemindDraftSkip struct {
	Date   int64
	Reason RemindDraftSkipReason
}

// RemindDraftsResult - итог создания черновиков: id созданных операций (по возрастанию даты) и пропущенные даты.
type RemindDraftsResult struct {
	Created []ContractBatchID
	Skipped []RemindDraftSkip
}

// RemindDraftsInputViolations проверяет запрос создания черновиков, не требующий БД: операция со строками (Plannable),
// способ, даты, число повторений, время суток и образец.
func RemindDraftsInputViolations(in RemindDraftsInput) []Violation {
	var vs []Violation
	if !in.Operation.Plannable() {
		vs = append(vs, contractViolation(FieldRemindOperation, KeyRemindOperationInvalid,
			fmt.Sprintf("operation %q cannot be planned", in.Operation), map[string]string{FieldBatchOperationID: string(in.Operation)}))
	}
	if !ValidDate(in.From) {
		vs = append(vs, ContractDateInvalid(FieldRemindDateFrom, in.From))
	}
	switch in.Mode {
	case RemindModePeriod:
		switch {
		case !ValidDate(in.To):
			vs = append(vs, ContractDateInvalid(FieldRemindDateTo, in.To))
		case ValidDate(in.From) && in.To < in.From:
			vs = append(vs, contractViolation(FieldRemindDateTo, KeyRemindRangeInvalid, "period end is before the start", nil))
		}
	case RemindModeCount:
		if in.Count < 1 || in.Count > MaxRemindDrafts {
			vs = append(vs, contractViolation(FieldRemindCount, KeyRemindCountInvalid,
				fmt.Sprintf("count %d must be between 1 and %d", in.Count, MaxRemindDrafts), map[string]string{"limit": strconv.Itoa(MaxRemindDrafts)}))
		}
	default:
		vs = append(vs, contractViolation(FieldRemindMode, KeyRemindModeInvalid, fmt.Sprintf("unknown mode %q", in.Mode), nil))
	}
	if in.TimeOfDay < 0 || in.TimeOfDay > 235959 || !ValidDateTime(20000101000000+in.TimeOfDay) {
		vs = append(vs, contractViolation(FieldRemindTime, KeyRemindTimeInvalid,
			fmt.Sprintf("invalid time of day %d, want hhmmss", in.TimeOfDay), nil))
	}
	if in.SampleID <= 0 {
		vs = append(vs, contractViolation(FieldRemindSample, KeyRemindSampleRequired, "a sample operation is required", nil))
	}
	return vs
}

// RemindSampleInvalid создает нарушение "образец не подходит: другой договор или другая операция".
func RemindSampleInvalid(id ContractBatchID) Violation {
	return idViolation(FieldRemindSample, KeyRemindSampleInvalid, int64(id),
		fmt.Sprintf("operation %d is not a sample of this contract and operation", id))
}

// RemindRulesMissing создает нарушение "у договора нет правил напоминаний для операции".
func RemindRulesMissing(op ContractOperationID) Violation {
	return contractViolation(FieldRemindOperation, KeyRemindRulesMissing,
		fmt.Sprintf("the contract has no remind rules for operation %q", op), map[string]string{FieldBatchOperationID: string(op)})
}

// ContractRemindDates возвращает даты по правилам операции in.Operation договора contract для запроса in; нет правил,
// а также правило days без даты начала договора - нарушение.
func ContractRemindDates(contract Contract, in RemindDraftsInput) ([]int64, []Violation) {
	var rules []RemindRule
	for _, r := range contract.RemindRules {
		if r.Operation == in.Operation {
			rules = append(rules, RemindRule{Period: r.Period, DayNo: r.DayNo})
		}
	}
	if len(rules) == 0 {
		return nil, []Violation{RemindRulesMissing(in.Operation)}
	}
	if in.Mode == RemindModeCount {
		return RemindDatesFrom(rules, contract.DateStart, in.From, in.Count)
	}
	return RemindDatesBetween(rules, contract.DateStart, in.From, in.To, MaxRemindDrafts)
}
