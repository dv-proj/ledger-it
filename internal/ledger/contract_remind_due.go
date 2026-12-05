package ledger

import (
	"cmp"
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
// в пределах срока договора (правило days без даты начала договора дат не дает). Проведенная операция сбрасывает
// отсчет: даты не позже последней проведенной операции того же вида отбрасываются, пропущенные до нее не ждут своих
// операций. Операция раньше плановой даты эту дату не закрывает. Первая оставшаяся дата - кандидат операции; ближайшая
// дата договора - наименьший кандидат (при равенстве - по коду операции). У договора не в состоянии «Открыт» дат нет.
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

// operationRemindDue возвращает первую плановую дату операции op договора c по ее правилам rules позже всех
// проведенных операций (см. ContractRemindDue) с наибольшим диапазоном уведомления правил, дающих эту дату; nil -
// таких дат в сроке договора нет. from - начало отсчета плановых дат, done - местные даты проведенных операций op.
func operationRemindDue(c Contract, op ContractOperationID, rules []ContractRemindRule, from int64, done []int64,
	today int64) *RemindDue {
	if len(done) > 0 {
		from = max(from, timeYMD(ymdTime(slices.Max(done)).AddDate(0, 0, 1)))
	}
	if !ValidDate(from) {
		return nil
	}
	var res *RemindDue
	for _, r := range rules {
		if r.Period == RemindDays && c.DateStart == 0 {
			continue
		}
		dates, _ := RemindDatesFrom([]RemindRule{{Period: r.Period, DayNo: r.DayNo}}, c.DateStart, from, 1)
		if len(dates) == 0 || !ContractDateInRange(c, op, dates[0]) {
			continue
		}
		switch d := dates[0]; {
		case res == nil || d < res.Date:
			res = &RemindDue{Operation: op, Date: d, Overdue: d < today, NotifyDays: r.NotifyDays}
		case d == res.Date && r.NotifyDays != nil && (res.NotifyDays == nil || *r.NotifyDays > *res.NotifyDays):
			res.NotifyDays = r.NotifyDays
		}
	}
	return res
}

// SortNearestContractOperations упорядочивает строки отчета ближайших операций по дате, затем по договору.
func SortNearestContractOperations(rows []NearestContractOperation) {
	slices.SortFunc(rows, func(a, b NearestContractOperation) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.ContractID, b.ContractID))
	})
}
