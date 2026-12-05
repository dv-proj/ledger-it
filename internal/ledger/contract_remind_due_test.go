package ledger

import (
	"fmt"
	"reflect"
	"testing"
)

// dueString - краткая запись даты для сравнения: "операция дата" и " overdue" у просроченной; nil - пусто.
func dueString(d *RemindDue) string {
	if d == nil {
		return ""
	}
	s := fmt.Sprintf("%s %d", d.Operation, d.Date)
	if d.Overdue {
		s += " overdue"
	}
	return s
}

func notifyIn(n int) *int { return &n }

// Ближайшая невыполненная дата договора и дата уведомления: проведенная операция отбрасывает даты не позже нее.
func TestContractRemindDue(t *testing.T) {
	month10 := func(notify *int) ContractRemindRule {
		return ContractRemindRule{Operation: ContractOpPayment, Period: RemindMonth, DayNo: 10, NotifyDays: notify}
	}
	three := notifyIn(3)
	cases := []struct {
		name         string
		state        ContractStateID
		start, end   int64
		rules        []ContractRemindRule
		open         int64
		payments     []int64
		drawdowns    []int64
		today        int64
		want, notify string
	}{
		{"all done, next in the future", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260310, 20260110, 20260210}, nil, 20260320, "payment 20260410", ""},
		{"an early operation does not close its date", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260108, 20260203, 20260308}, nil, 20260309, "payment 20260310", "payment 20260310"},
		{"late operations", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260115, 20260210, 20260312}, nil, 20260320, "payment 20260410", ""},
		{"a later operation resets missed dates", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260110, 20260310}, nil, 20260320, "payment 20260410", ""},
		{"missed date after the last operation is overdue", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260209}, nil, 20260320, "payment 20260210 overdue", "payment 20260210 overdue"},
		{"two operations on one date", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260110, 20260110}, nil, 20260120, "payment 20260210", ""},
		{"nothing done yet", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			nil, nil, 20260107, "payment 20260110", "payment 20260110"},
		{"dates start from the open date", ContractOpen, 20251101, 0, []ContractRemindRule{month10(three)}, 20260105,
			nil, nil, 20260101, "payment 20260110", ""},
		{"dates start from the start date", ContractOpen, 20260201, 0, []ContractRemindRule{month10(three)}, 20260105,
			nil, nil, 20260101, "payment 20260210", ""},
		{"end date: all done", ContractOpen, 20260101, 20260228, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260110, 20260210}, nil, 20260320, "", ""},
		{"end date: last date open", ContractOpen, 20260101, 20260228, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260110}, nil, 20260320, "payment 20260210 overdue", "payment 20260210 overdue"},
		{"end date: a late operation after the last date", ContractOpen, 20260101, 20260228, []ContractRemindRule{month10(three)},
			20260105, []int64{20260110, 20260227}, nil, 20260320, "", ""},
		{"notify window: in", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260110, 20260210, 20260310}, nil, 20260407, "payment 20260410", "payment 20260410"},
		{"notify window: out", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260105,
			[]int64{20260110, 20260210, 20260310}, nil, 20260406, "payment 20260410", ""},
		{"notify window 0: the day itself", ContractOpen, 20260101, 0, []ContractRemindRule{month10(notifyIn(0))}, 20260105,
			nil, nil, 20260110, "payment 20260110", "payment 20260110"},
		{"no notify days", ContractOpen, 20260101, 0, []ContractRemindRule{month10(nil)}, 20260105,
			nil, nil, 20260320, "payment 20260110 overdue", ""},
		{"largest notify days of the rules of the date", ContractOpen, 20260101, 0, []ContractRemindRule{month10(nil),
			{Operation: ContractOpPayment, Period: RemindQuarter, DayNo: 10, NotifyDays: notifyIn(5)},
			{Operation: ContractOpPayment, Period: RemindYear, DayNo: 100, NotifyDays: three}}, 20260105,
			[]int64{20260110, 20260210, 20260310}, nil, 20260405, "payment 20260410", "payment 20260410"},
		{"nearest over operations, notify of another", ContractOpen, 20260101, 0, []ContractRemindRule{month10(nil),
			{Operation: ContractOpDrawdown, Period: RemindMonth, DayNo: 12, NotifyDays: notifyIn(5)}}, 20260105,
			[]int64{20260110}, []int64{20260112}, 20260208, "payment 20260210", "drawdown 20260212"},
		{"same date: lower operation code", ContractOpen, 20260101, 0, []ContractRemindRule{month10(nil),
			{Operation: ContractOpDrawdown, Period: RemindMonth, DayNo: 10}}, 20260105,
			nil, nil, 20260105, "drawdown 20260110", ""},
		{"days rule without the start date", ContractOpen, 0, 0, []ContractRemindRule{
			{Operation: ContractOpPayment, Period: RemindDays, DayNo: 7, NotifyDays: three}}, 20260105,
			nil, nil, 20260106, "", ""},
		{"days rule without the start date and a month rule", ContractOpen, 0, 0, []ContractRemindRule{month10(three),
			{Operation: ContractOpPayment, Period: RemindDays, DayNo: 7}}, 20260105,
			nil, nil, 20260107, "payment 20260110", "payment 20260110"},
		{"every day for years", ContractOpen, 20200101, 0, []ContractRemindRule{
			{Operation: ContractOpPayment, Period: RemindDays, DayNo: 1}}, 20200101,
			[]int64{20200102}, nil, 20261129, "payment 20200103 overdue", ""},
		{"days rule keeps its grid after missed dates", ContractOpen, 20260831, 20270111, []ContractRemindRule{
			{Operation: ContractOpPayment, Period: RemindDays, DayNo: 7, NotifyDays: three}}, 20260831,
			[]int64{20261205, 20261130}, nil, 20261205, "payment 20261207", "payment 20261207"},
		{"the start day is not a planned date", ContractOpen, 20260930, 0, []ContractRemindRule{
			{Operation: ContractOpPayment, Period: RemindMonth, DayNo: 30, NotifyDays: three}}, 20260930,
			[]int64{20261031}, nil, 20261129, "payment 20261130", "payment 20261130"},
		{"the open day is not a planned date", ContractOpen, 20260101, 0, []ContractRemindRule{month10(three)}, 20260110,
			nil, nil, 20260111, "payment 20260210", ""},
		{"day 31 without the start date: the open day is not planned", ContractOpen, 0, 0, []ContractRemindRule{
			{Operation: ContractOpPayment, Period: RemindMonth, DayNo: 31, NotifyDays: three}}, 20260831,
			[]int64{20260930, 20261031}, nil, 20261129, "payment 20261130", "payment 20261130"},
		{"not open", ContractDraft, 20260101, 0, []ContractRemindRule{month10(three)}, 0,
			nil, nil, 20260320, "", ""},
		{"no rules", ContractOpen, 20260101, 0, nil, 20260105, nil, nil, 20260320, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Contract{State: ContractState{ID: tc.state}, DateStart: tc.start, DateEnd: tc.end, RemindRules: tc.rules}
			posted := ContractPostedDates{Open: tc.open, Ops: map[ContractOperationID][]int64{
				ContractOpPayment: tc.payments, ContractOpDrawdown: tc.drawdowns}}
			nearest, notify := ContractRemindDue(c, posted, tc.today)
			if got := dueString(nearest); got != tc.want {
				t.Errorf("nearest = %q, want %q", got, tc.want)
			}
			if got := dueString(notify); got != tc.notify {
				t.Errorf("notify = %q, want %q", got, tc.notify)
			}
		})
	}
}

// Диапазон уведомления правила проверяется: 0-366 или не задан.
func TestRemindRulesNotifyDaysViolations(t *testing.T) {
	rules := []ContractRemindRuleInput{
		{ContractOpPayout, RemindMonth, 1, nil},
		{ContractOpPayout, RemindMonth, 2, notifyIn(0)},
		{ContractOpPayout, RemindMonth, 3, notifyIn(366)},
		{ContractOpPayout, RemindMonth, 4, notifyIn(-1)},
		{ContractOpPayout, RemindMonth, 5, notifyIn(367)},
	}
	want := []string{"rules[3].notify_days=" + KeyRemindNotifyDaysInvalid, "rules[4].notify_days=" + KeyRemindNotifyDaysInvalid}
	if got := contractKeys(RemindRulesViolations(ContractKindWork, rules)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

// Диапазон уведомления - не условие договора: после открытия меняется и у правила-условия.
func TestLockedRemindRulesIgnoreNotifyDays(t *testing.T) {
	c := Contract{Kind: ContractKind{ID: ContractKindLoan}, State: ContractState{ID: ContractOpen},
		RemindRules: []ContractRemindRule{{Operation: ContractOpPayment, Period: RemindMonth, DayNo: 15, NotifyDays: notifyIn(3)}}}
	if vs := LockedRemindRulesViolations(c, []ContractRemindRuleInput{{ContractOpPayment, RemindMonth, 15, notifyIn(10)}}); len(vs) > 0 {
		t.Errorf("notify days change: violations = %v", contractKeys(vs))
	}
	if vs := LockedRemindRulesViolations(c, []ContractRemindRuleInput{{ContractOpPayment, RemindMonth, 16, notifyIn(3)}}); len(vs) != 1 {
		t.Errorf("day change: violations = %v, want terms locked", contractKeys(vs))
	}
}

// Строки отчета ближайших операций - по дате, затем по договору.
func TestSortNearestContractOperations(t *testing.T) {
	rows := []NearestContractOperation{{ContractID: 3, Date: 20260110}, {ContractID: 2, Date: 20260111},
		{ContractID: 1, Date: 20260110}}
	SortNearestContractOperations(rows)
	var got []ContractID
	for _, r := range rows {
		got = append(got, r.ContractID)
	}
	if want := []ContractID{1, 3, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}
