package ledger

import (
	"reflect"
	"testing"
	"time"
	_ "time/tzdata" // зона с переходом на летнее время в тестах не зависит от системы
)

// Даты по правилам в диапазоне: крайние случаи календаря.
func TestRemindDatesBetween(t *testing.T) {
	cases := []struct {
		name     string
		rules    []RemindRule
		start    int64
		from, to int64
		want     []int64
	}{
		{"month 31 in short months", []RemindRule{{RemindMonth, 31}}, 0, 20260101, 20260430,
			[]int64{20260131, 20260228, 20260331, 20260430}},
		{"month 29 in a leap february", []RemindRule{{RemindMonth, 29}}, 0, 20280201, 20280331, []int64{20280229, 20280329}},
		{"5th and 20th", []RemindRule{{RemindMonth, 20}, {RemindMonth, 5}}, 0, 20260110, 20260305,
			[]int64{20260120, 20260205, 20260220, 20260305}},
		// 2026-11-02 - понедельник (ISO 1), 2026-11-08 - воскресенье (ISO 7).
		{"monday", []RemindRule{{RemindWeek, 1}}, 0, 20261102, 20261116, []int64{20261102, 20261109, 20261116}},
		{"sunday", []RemindRule{{RemindWeek, 7}}, 0, 20261101, 20261110, []int64{20261101, 20261108}},
		{"quarter day 92 is the last day", []RemindRule{{RemindQuarter, 92}}, 0, 20260101, 20261231,
			[]int64{20260331, 20260630, 20260930, 20261231}},
		{"quarter day 1", []RemindRule{{RemindQuarter, 1}}, 0, 20260215, 20261001, []int64{20260401, 20260701, 20261001}},
		{"half-year day 184", []RemindRule{{RemindHalfYear, 184}}, 0, 20260101, 20261231, []int64{20260630, 20261231}},
		{"half-year day 2", []RemindRule{{RemindHalfYear, 2}}, 0, 20260101, 20261231, []int64{20260102, 20260702}},
		{"year day 366 in a common year", []RemindRule{{RemindYear, 366}}, 0, 20260101, 20281231,
			[]int64{20261231, 20271231, 20281231}},
		{"year day 60 in a leap year", []RemindRule{{RemindYear, 60}}, 0, 20280101, 20281231, []int64{20280229}},
		{"every 30 days from the start", []RemindRule{{RemindDays, 30}}, 20260101, 20260101, 20260401,
			[]int64{20260131, 20260302, 20260401}},
		{"every 30 days from the middle", []RemindRule{{RemindDays, 30}}, 20260101, 20260303, 20260501,
			[]int64{20260401, 20260501}},
		{"every 7 days before the start", []RemindRule{{RemindDays, 7}}, 20260110, 20260101, 20260124,
			[]int64{20260117, 20260124}},
		{"duplicates merged", []RemindRule{{RemindMonth, 1}, {RemindQuarter, 1}}, 0, 20260101, 20260401,
			[]int64{20260101, 20260201, 20260301, 20260401}},
		{"empty", []RemindRule{{RemindMonth, 15}}, 0, 20260101, 20260110, []int64{}},
	}
	for _, c := range cases {
		got, vs := RemindDatesBetween(c.rules, c.start, c.from, c.to, 0)
		if len(vs) > 0 || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: dates = %v, violations = %v, want %v", c.name, got, contractKeys(vs), c.want)
		}
	}
}

// Правило days без даты начала договора и превышение лимита - нарушения.
func TestRemindDatesViolations(t *testing.T) {
	if _, vs := RemindDatesBetween([]RemindRule{{RemindDays, 5}}, 0, 20260101, 20260201, 0); !reflect.DeepEqual(contractKeys(vs),
		[]string{"date_start=" + KeyRemindStartRequired}) {
		t.Errorf("days without start: violations = %v", contractKeys(vs))
	}
	if _, vs := RemindDatesFrom([]RemindRule{{RemindMonth, 1}, {RemindDays, 5}}, 0, 20260101, 3); len(vs) != 1 {
		t.Errorf("count mode, days without start: violations = %v", contractKeys(vs))
	}
	dates, vs := RemindDatesBetween([]RemindRule{{RemindDays, 1}}, 20260101, 20260101, 20301231, MaxRemindDrafts)
	if dates != nil || !reflect.DeepEqual(contractKeys(vs), []string{"date_to=" + KeyDraftLimit}) || vs[0].Params["limit"] != "120" {
		t.Errorf("limit: dates = %d, violations = %+v", len(dates), vs)
	}
	if dates, vs = RemindDatesBetween([]RemindRule{{RemindDays, 1}}, 20260101, 20260102, 20260501, MaxRemindDrafts); len(vs) > 0 ||
		len(dates) != 120 {
		t.Errorf("exactly the limit: dates = %d, violations = %v", len(dates), contractKeys(vs))
	}
}

// N повторений, начиная с даты: первые N дат объединения правил.
func TestRemindDatesFrom(t *testing.T) {
	cases := []struct {
		name  string
		rules []RemindRule
		start int64
		from  int64
		count int
		want  []int64
	}{
		{"5th and 20th", []RemindRule{{RemindMonth, 5}, {RemindMonth, 20}}, 0, 20260406, 3, []int64{20260420, 20260505, 20260520}},
		{"from the date itself", []RemindRule{{RemindMonth, 5}}, 0, 20260405, 2, []int64{20260405, 20260505}},
		{"year", []RemindRule{{RemindYear, 1}}, 0, 20260102, 2, []int64{20270101, 20280101}},
		// 2026-11-04 - среда (ISO 3); каждые 10 дней от 2026-11-01: 11-е и 21-е.
		{"days and weekly", []RemindRule{{RemindDays, 10}, {RemindWeek, 3}}, 20261101, 20261101, 4,
			[]int64{20261104, 20261111, 20261118, 20261121}},
		{"max", []RemindRule{{RemindHalfYear, 1}}, 0, 20260101, 120, nil},
	}
	for _, c := range cases {
		got, vs := RemindDatesFrom(c.rules, c.start, c.from, c.count)
		if c.want == nil {
			if len(got) != c.count || got[0] != 20260101 || got[c.count-1] != 20850701 || len(vs) > 0 {
				t.Errorf("%s: %d dates %v...%v, violations = %v", c.name, len(got), got[0], got[len(got)-1], contractKeys(vs))
			}
			continue
		}
		if len(vs) > 0 || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: dates = %v, violations = %v, want %v", c.name, got, contractKeys(vs), c.want)
		}
	}
}

func TestRemindRulesViolations(t *testing.T) {
	ok := []ContractRemindRuleInput{{ContractOpPayout, RemindMonth, 5, nil}, {ContractOpPayout, RemindMonth, 20, nil},
		{ContractOpPayout, RemindDays, 14, nil}, {ContractOpPayout, RemindYear, 366, nil}}
	if vs := RemindRulesViolations(ContractKindWork, ok); len(vs) > 0 {
		t.Errorf("valid rules: violations = %v", contractKeys(vs))
	}
	bad := []ContractRemindRuleInput{
		{ContractOpOpen, RemindMonth, 1, nil},      // открытие не планируется
		{ContractOpInterest, RemindMonth, 1, nil},  // операция другого вида
		{ContractOpPayout, "decade", 1, nil},       // неизвестный период
		{ContractOpPayout, RemindWeek, 8, nil},     // вне диапазона
		{ContractOpPayout, RemindDays, 0, nil},     // вне диапазона
		{ContractOpPayout, RemindQuarter, 93, nil}, // вне диапазона
		{ContractOpPayout, RemindHalfYear, 185, nil},
		{ContractOpPayout, RemindMonth, 32, nil},
		{ContractOpPayout, RemindMonth, 5, nil},
		{ContractOpPayout, RemindMonth, 5, nil}, // повтор
		{ContractOpPayout, RemindDays, 3, nil},
		{ContractOpPayout, RemindDays, 4, nil}, // второе правило days
	}
	want := []string{"rules[0].operation_id=" + KeyRemindOperationInvalid, "rules[1].operation_id=" + KeyRemindOperationInvalid,
		"rules[2].period_kind=" + KeyRemindPeriodInvalid, "rules[3].day_no=" + KeyRemindDayInvalid, "rules[4].day_no=" + KeyRemindDayInvalid,
		"rules[5].day_no=" + KeyRemindDayInvalid, "rules[6].day_no=" + KeyRemindDayInvalid, "rules[7].day_no=" + KeyRemindDayInvalid,
		"rules[9].day_no=" + KeyRemindDuplicate, "rules[11].day_no=" + KeyRemindDaysDuplicate}
	if got := contractKeys(RemindRulesViolations(ContractKindWork, bad)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v\nwant %v", got, want)
	}
	if vs := RemindRulesViolations(ContractKindDeposit, []ContractRemindRuleInput{{ContractOpInterest, RemindDays, 30, nil}}); len(vs) > 0 {
		t.Errorf("deposit rule: violations = %v", contractKeys(vs))
	}
}

func TestRemindDraftsInputViolations(t *testing.T) {
	ok := RemindDraftsInput{ContractID: 1, Operation: ContractOpPayout, Mode: RemindModePeriod, From: 20260101, To: 20260131,
		SampleID: 5, TimeOfDay: 93000}
	if vs := RemindDraftsInputViolations(ok); len(vs) > 0 {
		t.Errorf("valid: %v", contractKeys(vs))
	}
	cases := map[string]struct {
		change func(*RemindDraftsInput)
		want   []string
	}{
		"close":         {func(in *RemindDraftsInput) { in.Operation = ContractOpClose }, []string{"operation_id=" + KeyRemindOperationInvalid}},
		"bad mode":      {func(in *RemindDraftsInput) { in.Mode = "x" }, []string{"mode=" + KeyRemindModeInvalid}},
		"bad from":      {func(in *RemindDraftsInput) { in.From = 20260230 }, []string{"date_from=" + KeyContractDateInvalid}},
		"to before":     {func(in *RemindDraftsInput) { in.To = 20251231 }, []string{"date_to=" + KeyRemindRangeInvalid}},
		"count 0":       {func(in *RemindDraftsInput) { in.Mode, in.Count = RemindModeCount, 0 }, []string{"count=" + KeyRemindCountInvalid}},
		"count 121":     {func(in *RemindDraftsInput) { in.Mode, in.Count = RemindModeCount, 121 }, []string{"count=" + KeyRemindCountInvalid}},
		"bad time":      {func(in *RemindDraftsInput) { in.TimeOfDay = 236000 }, []string{"time_of_day=" + KeyRemindTimeInvalid}},
		"no sample":     {func(in *RemindDraftsInput) { in.SampleID = 0 }, []string{"sample_id=" + KeyRemindSampleRequired}},
		"count, no end": {func(in *RemindDraftsInput) { in.Mode, in.Count, in.To = RemindModeCount, 3, 0 }, nil},
	}
	for name, c := range cases {
		in := ok
		c.change(&in)
		if got := contractKeys(RemindDraftsInputViolations(in)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, c.want)
		}
	}
}

// Границы действия договора: пустая граница не ограничивает, у закрытия - только нижняя.
func TestContractDateRange(t *testing.T) {
	c := Contract{DateStart: 20260110, DateEnd: 20260120}
	for _, x := range []struct {
		op   ContractOperationID
		date int64
		want bool
	}{
		{ContractOpPayout, 20260109, false}, {ContractOpPayout, 20260110, true}, {ContractOpPayout, 20260120, true},
		{ContractOpPayout, 20260121, false}, {ContractOpOpen, 20260109, false}, {ContractOpClose, 20260109, false},
		{ContractOpClose, 20270101, true}, {ContractOpTopup, 20260121, false},
	} {
		if got := ContractDateInRange(c, x.op, x.date); got != x.want {
			t.Errorf("%s on %d: in range = %v, want %v", x.op, x.date, got, x.want)
		}
	}
	if !ContractDateInRange(Contract{}, ContractOpPayout, 10000101) {
		t.Error("empty bounds must not restrict")
	}
	vs := ContractDateRangeViolations(c, ContractOpPayout, 20260121000000, time.UTC)
	if !reflect.DeepEqual(contractKeys(vs), []string{"date_time=" + KeyContractDateOutOfRange}) {
		t.Errorf("violations = %v", contractKeys(vs))
	}
	if vs = ContractDateRangeViolations(c, ContractOpPayout, 20260120235959, time.UTC); len(vs) > 0 {
		t.Errorf("last second of the end date: %v", contractKeys(vs))
	}
	// В поясе UTC+3 момент 2026-01-20 21:30 UTC - уже 21-е число (вне срока), а 2026-01-09 21:30 UTC - 10-е (в сроке).
	plus3 := time.FixedZone("UTC+3", 3*3600)
	if vs = ContractDateRangeViolations(c, ContractOpPayout, 20260120213000, plus3); len(vs) != 1 {
		t.Errorf("UTC+3, local 21st: violations = %v", contractKeys(vs))
	}
	if vs = ContractDateRangeViolations(c, ContractOpPayout, 20260109213000, plus3); len(vs) > 0 {
		t.Errorf("UTC+3, local 10th: violations = %v", contractKeys(vs))
	}
}

// Строки операций вклада и их влияние на остаток.
func TestContractDepositLines(t *testing.T) {
	d := ContractDeposit{DepositAccount: InventAccount{AccountRef: AccountRef{ID: 1}}, InterestAccount: InventAccount{AccountRef: AccountRef{ID: 2}},
		PayoutAccount: InventAccount{AccountRef: AccountRef{ID: 3}}}
	cases := []struct {
		op   ContractOperationID
		cap  bool
		want []ContractDepositLine
	}{
		{ContractOpTopup, false, []ContractDepositLine{{1, 100}, {9, -100}}},
		{ContractOpWithdraw, false, []ContractDepositLine{{1, -100}, {9, 100}}},
		{ContractOpInterest, true, []ContractDepositLine{{1, 100}, {9, -100}}},
		{ContractOpInterest, false, []ContractDepositLine{{3, 100}, {9, -100}}},
		{ContractOpPayout, false, nil},
	}
	for _, c := range cases {
		d.Capitalization = c.cap
		if got := ContractDepositLines(d, c.op, 9, 100); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s (capitalization %v): lines = %v, want %v", c.op, c.cap, got, c.want)
		}
	}
	if d.DefaultAccount(ContractOpTopup) != 0 || d.DefaultAccount(ContractOpWithdraw) != 3 || d.DefaultAccount(ContractOpInterest) != 2 {
		t.Error("default accounts are wrong")
	}
	b := ContractBatch{Lines: []ContractLine{{Account: InventAccount{AccountRef: AccountRef{ID: 1}}, Amount: -40},
		{Account: InventAccount{AccountRef: AccountRef{ID: 3}}, Amount: 40}}}
	if got := ContractDepositEffect(1, b); got != -40 {
		t.Errorf("effect = %d", got)
	}
	if vs := ContractDepositBalanceViolations(-1); len(vs) != 1 || vs[0].Key != KeyContractDepositBalanceNegative {
		t.Errorf("negative balance: %v", contractKeys(vs))
	}
	if vs := ContractDepositBalanceViolations(0); len(vs) > 0 {
		t.Errorf("zero balance: %v", contractKeys(vs))
	}
	in := ContractInput{Kind: ContractKindDeposit}
	if got := contractKeys(ContractDepositInputViolations(in)); !reflect.DeepEqual(got, []string{"deposit=" + KeyContractDepositRequired}) {
		t.Errorf("no parameters: %v", got)
	}
	in.Deposit = &ContractDepositInput{Rate: -1}
	if got := contractKeys(ContractDepositInputViolations(in)); !reflect.DeepEqual(got, []string{"deposit.rate=" + KeyContractDepositRateInvalid,
		"deposit.deposit_account_id=" + KeyContractDepositAccountRequired, "deposit.interest_account_id=" + KeyContractDepositAccountRequired,
		"deposit.payout_account_id=" + KeyContractDepositAccountRequired}) {
		t.Errorf("empty parameters: %v", got)
	}
	if vs := ContractDepositInputViolations(ContractInput{Kind: ContractKindWork}); len(vs) > 0 {
		t.Errorf("work contract: %v", contractKeys(vs))
	}
	if !ContractOpTopup.IsDepositOperation() || ContractOpPayout.IsDepositOperation() || ContractOpClose.IsDepositOperation() {
		t.Error("deposit operations are wrong")
	}
	if !ContractKindDeposit.AllowsOperation(ContractOpInterest) || ContractKindDeposit.AllowsOperation(ContractOpPayout) ||
		ContractKindWork.AllowsOperation(ContractOpTopup) {
		t.Error("kind operations are wrong")
	}
}

// Местная дата и время <-> момент UTC: пояс со сдвигом и пояс с переходом на летнее время.
func TestLocalDateTime(t *testing.T) {
	plus3 := time.FixedZone("UTC+3", 3*3600)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		loc        *time.Location
		date, tod  int64
		want       int64
		wantFrom   int64
		wantTo     int64
		stamp      int64
		stampLocal int64
	}{
		{time.UTC, 20260205, 93000, 20260205093000, 20260205000000, 20260206000000, 20260205235959, 20260205},
		{plus3, 20260205, 0, 20260204210000, 20260204210000, 20260205210000, 20260204210000, 20260205},
		{plus3, 20260101, 0, 20251231210000, 20251231210000, 20260101210000, 20251231205959, 20251231},
		// 2026-03-29 в Берлине - переход на летнее время (UTC+1 -> UTC+2): сутки короче на час.
		{berlin, 20260328, 93000, 20260328083000, 20260327230000, 20260328230000, 20260328230000, 20260329},
		{berlin, 20260329, 93000, 20260329073000, 20260328230000, 20260329220000, 20260329215959, 20260329},
		{berlin, 20260330, 0, 20260329220000, 20260329220000, 20260330220000, 20260329220000, 20260330},
	} {
		if got := LocalDateTimeUTC(c.date, c.tod, c.loc); got != c.want {
			t.Errorf("%s %d %06d: UTC = %d, want %d", c.loc, c.date, c.tod, got, c.want)
		}
		if from, to := LocalDayBounds(c.date, c.loc); from != c.wantFrom || to != c.wantTo {
			t.Errorf("%s %d: day = [%d; %d), want [%d; %d)", c.loc, c.date, from, to, c.wantFrom, c.wantTo)
		}
		if got := LocalDate(c.stamp, c.loc); got != c.stampLocal {
			t.Errorf("%s: local date of %d = %d, want %d", c.loc, c.stamp, got, c.stampLocal)
		}
	}
}
