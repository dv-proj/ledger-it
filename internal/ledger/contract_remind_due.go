package ledger

import (
	"cmp"
	"maps"
	"slices"
)

// RemindDue - ближайшая невыполненная плановая дата операции договора по правилам напоминаний. Date - местная дата
// YYYYMMDD; Overdue - Date раньше сегодняшней; NotifyDays - наибольший диапазон уведомления среди правил, дающих эту
// дату (nil - у всех таких правил не задан).
type RemindDue struct {
	Operation  ContractOperationID
	Date       int64
	Overdue    bool
	NotifyDays *int
}

// ContractPostedDates - местные даты YYYYMMDD проведенных операций договора (черновики не входят): Open - дата
// проведенного открытия (0 - нет), Ops - даты остальных операций по видам операции, в любом порядке.
type ContractPostedDates struct {
	Open int64
	Ops  map[ContractOperationID][]int64
}

// NearestContractOperation - строка отчета ближайших операций: открытый договор и его ближайшая невыполненная дата
// по правилам напоминаний (см. ContractRemindDue).
type NearestContractOperation struct {
	ContractID  ContractID
	Kind        ContractKind
	AnalyticSet AnalyticSetRef
	Note        string
	Operation   ContractOperationID
	Date        int64
	Overdue     bool
}

// ContractRemindDue возвращает ближайшую невыполненную плановую дату открытого договора c (nearest) и ближайшую из тех,
// что попали в диапазон уведомления своего правила (notify: дата минус NotifyDays не позже today, просроченные - всегда);
// nil - такой даты нет. posted - даты проведенных операций договора, today - сегодняшняя местная дата YYYYMMDD.
//
// Плановые даты операции - объединение дат ее правил после max(c.DateStart, posted.Open) (сам день начала не входит)
// в пределах срока договора
// (правило days без даты начала договора дат не дает). Плановая дата d[i] выполнена, если есть еще не учтенная
// проведенная операция того же вида строго между d[i-1] и d[i+1] (у первой даты нижней границы нет); даты
// просматриваются по возрастанию, одна операция закрывает одну дату. Первая невыполненная дата - кандидат операции;
// ближайшая дата договора - наименьший кандидат (при равенстве - по коду операции). У договора не в состоянии «Открыт»
// дат нет.
func ContractRemindDue(c Contract, posted ContractPostedDates, today int64) (nearest, notify *RemindDue) {
	if c.State.ID != ContractOpen || !ValidDate(today) {
		return nil, nil
	}
	from := max(c.DateStart, posted.Open)
	if !ValidDate(from) {
		return nil, nil
	}
	// День начала (открытия) - это само открытие: периодическая операция в этот день не планируется.
	from = timeYMD(ymdTime(from).AddDate(0, 0, 1))
	byOp := map[ContractOperationID][]ContractRemindRule{}
	for _, r := range c.RemindRules {
		byOp[r.Operation] = append(byOp[r.Operation], r)
	}
	ops := make([]ContractOperationID, 0, len(byOp))
	for op := range byOp {
		ops = append(ops, op)
	}
	slices.Sort(ops)
	for _, op := range ops {
		due := operationRemindDue(c, op, byOp[op], from, posted.Ops[op], today)
		if due == nil {
			continue
		}
		if nearest == nil || due.Date < nearest.Date {
			nearest = due
		}
		if (notify == nil || due.Date < notify.Date) && remindNotifies(*due, today) {
			notify = due
		}
	}
	return nearest, notify
}

// remindNotifies сообщает, что дата due попала в диапазон уведомления своего правила на день today.
func remindNotifies(due RemindDue, today int64) bool {
	if due.NotifyDays == nil {
		return false
	}
	return due.Date <= timeYMD(ymdTime(today).AddDate(0, 0, *due.NotifyDays))
}

// operationRemindDue возвращает первую невыполненную плановую дату операции op договора c по ее правилам rules (см.
// ContractRemindDue); nil - такой нет (все даты в сроке договора выполнены или дат нет). from - начало отсчета
// плановых дат, done - местные даты проведенных операций op.
func operationRemindDue(c Contract, op ContractOperationID, rules []ContractRemindRule, from int64, done []int64,
	today int64) *RemindDue {
	done = slices.Sorted(slices.Values(done))
	// Плановые даты нужны до horizon (последняя проведенная операция или сегодня) и еще две после него: первая
	// невыполненная дата не позже второй из них, а у последней проверяемой даты есть верхняя граница.
	horizon := max(from, today)
	if len(done) > 0 {
		horizon = max(horizon, done[len(done)-1])
	}
	notifyOf := plannedRemindDates(c, op, rules, from, horizon)
	planned := slices.Sorted(maps.Keys(notifyOf))
	i := firstUndoneRemindDate(planned, done)
	if i < 0 {
		return nil
	}
	d := planned[i]
	return &RemindDue{Operation: op, Date: d, Overdue: d < today, NotifyDays: notifyOf[d]}
}

// plannedRemindDates возвращает плановые даты операции op договора c по правилам rules от from до horizon и еще две
// после horizon (в пределах срока договора) с наибольшим диапазоном уведомления правил, дающих дату.
func plannedRemindDates(c Contract, op ContractOperationID, rules []ContractRemindRule, from, horizon int64) map[int64]*int {
	notifyOf := map[int64]*int{}
	next := timeYMD(ymdTime(horizon).AddDate(0, 0, 1))
	for _, r := range rules {
		if r.Period == RemindDays && c.DateStart == 0 {
			continue
		}
		rule := []RemindRule{{Period: r.Period, DayNo: r.DayNo}}
		dates, _ := RemindDatesBetween(rule, c.DateStart, from, horizon, 0)
		if ValidDate(next) {
			more, _ := RemindDatesFrom(rule, c.DateStart, next, 2)
			dates = append(dates, more...)
		}
		for _, d := range dates {
			if !ContractDateInRange(c, op, d) {
				continue
			}
			if n, seen := notifyOf[d]; !seen || n == nil || r.NotifyDays != nil && *r.NotifyDays > *n {
				notifyOf[d] = r.NotifyDays
			}
		}
	}
	return notifyOf
}

// firstUndoneRemindDate возвращает номер первой невыполненной даты planned (по возрастанию) при проведенных датах done
// (по возрастанию); -1 - все выполнены. Дата planned[i] выполнена, если есть еще не учтенная проведенная дата строго
// между planned[i-1] и planned[i+1] (у первой нет нижней границы, у последней - верхней); одна дата закрывает одну.
func firstUndoneRemindDate(planned, done []int64) int {
	j := 0
	for i := range planned {
		if i > 0 {
			// Операции не позже предыдущей плановой даты ее не закрыли и к этой не относятся.
			for j < len(done) && done[j] <= planned[i-1] {
				j++
			}
		}
		if j < len(done) && (i+1 == len(planned) || done[j] < planned[i+1]) {
			j++
			continue
		}
		return i
	}
	return -1
}

// SortNearestContractOperations упорядочивает строки отчета ближайших операций по дате, затем по договору.
func SortNearestContractOperations(rows []NearestContractOperation) {
	slices.SortFunc(rows, func(a, b NearestContractOperation) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.ContractID, b.ContractID))
	})
}
