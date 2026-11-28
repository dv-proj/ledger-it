package ledger

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

var (
	usdCur = Currency{ID: "USD", Denom: 100}
	eurCur = Currency{ID: "EUR", Denom: 100}
	jpyCur = Currency{ID: "JPY", Denom: 1}
)

// pl создает полную проводку по обычному счету.
func pl(acc AccountID, cur Currency, amount Amount) PostingLine {
	return PostingLine{Account: acc, FullCode: "x", Currency: cur, Amount: amount}
}

// tl создает проводку по торговому счету.
func tl(acc AccountID, cur Currency, amount Amount) PostingLine {
	l := pl(acc, cur, amount)
	l.Trading = true
	return l
}

// indexed проставляет номера строк по порядку.
func indexed(lines ...PostingLine) []PostingLine {
	for i := range lines {
		lines[i].Index = i
	}
	return lines
}

type vk struct{ field, key string }

func keysOf(vs []Violation) []vk {
	var res []vk
	for _, v := range vs {
		res = append(res, vk{v.Field, v.Key})
	}
	return res
}

const dt = 20260615120000

// vl создает проводку по виртуальному счету.
func vl(acc AccountID, cur Currency, amount Amount) PostingLine {
	l := pl(acc, cur, amount)
	l.Virtual = true
	return l
}

func TestPlanPostingViolations(t *testing.T) {
	unb := vk{"lines", KeyBatchUnbalanced}
	tests := []struct {
		name     string
		op       OperationID
		dateTime int64
		lines    []PostingLine
		want     []vk
	}{
		{"no lines", General, dt, nil, []vk{{"lines", KeyBatchLinesRequired}}},
		{"one line", General, dt, indexed(pl(1, usdCur, 5)), []vk{{"lines", KeyBatchLinesRequired}}},
		{"invalid date", General, 20261340000000, indexed(pl(1, usdCur, 5), pl(2, usdCur, -5)),
			[]vk{{"date_time", KeyBatchDateInvalid}}},
		{"draft and zero lines with indexes", General, dt,
			indexed(pl(1, usdCur, 5), PostingLine{Amount: 3}, pl(2, usdCur, 0), pl(3, usdCur, 5), PostingLine{}),
			[]vk{{"lines[1].account_id", KeyBatchAccountRequired}, {"lines[4].account_id", KeyBatchAccountRequired}}},
		{"virtual account", General, dt, indexed(pl(1, usdCur, 5), vl(2, usdCur, -5)),
			[]vk{{"lines[1].account_id", KeyBatchVirtualAccount}}},
		{"one currency: unbalanced", General, dt, indexed(pl(1, usdCur, 5), pl(2, usdCur, -4)), []vk{unb}},
		{"one currency: unbalanced with trading lines", General, dt,
			indexed(tl(1, usdCur, 5), pl(2, usdCur, -4), tl(3, usdCur, -2)), []vk{unb}},
		{"two currencies: unbalanced in each", General, dt, indexed(pl(1, usdCur, 5), pl(2, eurCur, -4)), []vk{unb, unb}},
		{"two currencies: balanced only in one", General, dt,
			indexed(pl(1, usdCur, 5), pl(2, eurCur, -4), tl(3, usdCur, -5)), []vk{unb}},
		{"three currencies", General, dt, indexed(pl(1, usdCur, 5), pl(2, eurCur, -5), pl(3, jpyCur, 1)),
			[]vk{{"lines", KeyBatchMaxCurrencies}, unb, unb, unb}},
		{"three currencies, balanced", General, dt,
			indexed(pl(1, usdCur, 5), tl(2, usdCur, -5), pl(3, eurCur, 4), tl(4, eurCur, -4), pl(5, jpyCur, 1), tl(6, jpyCur, -1)),
			[]vk{{"lines", KeyBatchMaxCurrencies}}},
		{"two currencies: same signs", General, dt,
			indexed(pl(1, usdCur, 5), pl(2, eurCur, 4), tl(3, usdCur, -5), tl(4, eurCur, -4)), []vk{{"lines", KeyBatchRateSign}}},
		{"two currencies: one ordinary sum is zero", General, dt,
			indexed(pl(1, usdCur, 5), pl(2, usdCur, -5), pl(3, eurCur, 4), tl(4, eurCur, -4)), []vk{{"lines", KeyBatchRateSign}}},
		{"two currencies: a currency has only trading lines", General, dt,
			indexed(pl(1, usdCur, 5), pl(2, usdCur, -5), tl(3, eurCur, 4), tl(4, eurCur, -4)), nil},
		{"two currencies: unbalanced and same signs", General, dt,
			indexed(pl(1, usdCur, 5), pl(2, eurCur, 4)), []vk{unb, unb, {"lines", KeyBatchRateSign}}},
		{"unknown type: structural rules only", "x", dt, indexed(pl(1, usdCur, 5), pl(2, eurCur, 4)), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, vs, err := PlanPosting(tt.op, tt.dateTime, tt.lines)
			if err != nil {
				t.Fatal(err)
			}
			if got := keysOf(vs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
			// Курс строится только для операции без нарушений.
			if len(tt.want) > 0 && plan.Rate != nil {
				t.Errorf("plan = %+v, want empty", plan)
			}
		})
	}
}

func TestPlanPostingViolationParams(t *testing.T) {
	_, vs, _ := PlanPosting(General, dt, indexed(pl(1, usdCur, 5), pl(2, jpyCur, -5), pl(3, eurCur, 1)))
	if vs[0].Key != KeyBatchMaxCurrencies || vs[0].Params["currencies"] != "EUR, JPY, USD" {
		t.Errorf("currencies violation = %+v", vs[0])
	}
	_, vs, _ = PlanPosting(General, dt, indexed(pl(1, jpyCur, 5), pl(2, jpyCur, -12)))
	if want := map[string]string{"currency_id": "JPY", "sum": "-7", "denom": "1"}; !reflect.DeepEqual(vs[0].Params, want) {
		t.Errorf("unbalanced params = %v, want %v", vs[0].Params, want)
	}
	_, vs, _ = PlanPosting(General, dt, indexed(pl(1, usdCur, -5), pl(2, eurCur, -4), tl(3, usdCur, 5), tl(4, eurCur, 4)))
	if want := map[string]string{"from": "EUR", "to": "USD"}; len(vs) != 1 || !reflect.DeepEqual(vs[0].Params, want) {
		t.Errorf("rate sign violations = %v, want params %v", vs, want)
	}
}

func TestPlanPostingSingleCurrency(t *testing.T) {
	plan, vs, err := PlanPosting(General, dt, indexed(pl(1, usdCur, 150), pl(2, usdCur, -100), pl(3, usdCur, -50)))
	if err != nil || len(vs) != 0 || plan.Rate != nil {
		t.Errorf("plan = %+v, violations = %v, err = %v", plan, vs, err)
	}
	// Торговые счета в одной валюте допустимы и курса не дают.
	plan, vs, err = PlanPosting(General, dt, indexed(pl(1, usdCur, 150), tl(2, usdCur, -150)))
	if err != nil || len(vs) != 0 || plan.Rate != nil {
		t.Errorf("with trading: plan = %+v, violations = %v, err = %v", plan, vs, err)
	}
}

func TestPlanPostingTwoCurrencies(t *testing.T) {
	tests := []struct {
		name  string
		lines []PostingLine
		rate  ExchangeRateInput
	}{
		{"USD spent for EUR, currencies sorted, gcd reduced",
			indexed(pl(1, usdCur, -11000), pl(2, eurCur, 10000), tl(3, usdCur, 11000), tl(4, eurCur, -10000)),
			ExchangeRateInput{DateTime: dt, From: "EUR", To: "USD", FromAmount: 10, ToAmount: 11}},
		{"several lines per currency",
			indexed(pl(1, eurCur, -600), pl(2, jpyCur, 50000), pl(3, eurCur, -400), pl(4, jpyCur, 30000),
				tl(5, eurCur, 1000), tl(6, jpyCur, -80000)),
			ExchangeRateInput{DateTime: dt, From: "EUR", To: "JPY", FromAmount: 1, ToAmount: 80}},
		{"trading lines do not affect the rate",
			indexed(pl(1, usdCur, -300), tl(2, usdCur, 700), pl(3, eurCur, 200), tl(4, eurCur, -100), tl(5, usdCur, -400),
				tl(6, eurCur, -100)),
			ExchangeRateInput{DateTime: dt, From: "EUR", To: "USD", FromAmount: 2, ToAmount: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, vs, err := PlanPosting(General, dt, tt.lines)
			if err != nil || len(vs) != 0 {
				t.Fatalf("violations = %v, err = %v", vs, err)
			}
			if plan.Rate == nil || *plan.Rate != tt.rate {
				t.Errorf("rate = %+v, want %+v", plan.Rate, tt.rate)
			}
		})
	}
}

func TestPlanPostingOverflow(t *testing.T) {
	_, _, err := PlanPosting(General, dt, indexed(pl(1, usdCur, math.MaxInt64), pl(2, usdCur, 1), pl(3, usdCur, -1)))
	if !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("err = %v, want ErrAmountOverflow", err)
	}
	_, _, err = PlanPosting(General, dt, indexed(pl(1, usdCur, math.MinInt64), pl(2, eurCur, 1), tl(3, usdCur, 1), tl(4, eurCur, -1)))
	if !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("abs of MinInt64: err = %v, want ErrAmountOverflow", err)
	}
}

func TestAmountArithmetic(t *testing.T) {
	if s, err := AddAmounts(2, -5); s != -3 || err != nil {
		t.Errorf("2 + -5 = %d, %v", s, err)
	}
	for _, c := range [][2]Amount{{math.MaxInt64, 1}, {math.MinInt64, -1}} {
		if _, err := AddAmounts(c[0], c[1]); !errors.Is(err, ErrAmountOverflow) {
			t.Errorf("%d + %d: err = %v", c[0], c[1], err)
		}
	}
	if _, err := NegateAmount(math.MinInt64); !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("negate MinInt64: err = %v", err)
	}
	if n, err := NegateAmount(math.MaxInt64); n != -math.MaxInt64 || err != nil {
		t.Errorf("negate MaxInt64 = %d, %v", n, err)
	}
}

func TestAccountDeltas(t *testing.T) {
	lines := indexed(pl(5, usdCur, 10), PostingLine{Amount: 3}, pl(2, usdCur, -4), pl(5, usdCur, 1))
	got, err := AccountDeltas(lines, false)
	if want := []AccountDelta{{2, -4}, {5, 11}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("deltas = %v, err = %v, want %v", got, err, want)
	}
	got, err = AccountDeltas(lines, true)
	if want := []AccountDelta{{2, 4}, {5, -11}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("reverted deltas = %v, err = %v, want %v", got, err, want)
	}
	if _, err = AccountDeltas(indexed(pl(1, usdCur, math.MaxInt64), pl(1, usdCur, 1)), false); !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("err = %v", err)
	}
}

func TestPostingStateViolations(t *testing.T) {
	for v, key := range map[*Violation]string{
		ptr(BatchAlreadyPosted()): KeyBatchAlreadyPosted,
		ptr(BatchNotPosted()):     KeyBatchNotPosted,
	} {
		if v.Field != FieldBatchLines || v.Key != key || v.Message == "" {
			t.Errorf("violation = %+v, want key %s", *v, key)
		}
	}
}

func ptr(v Violation) *Violation { return &v }

// cpl создает проводку по обычному счету с контрагентом cp и действующим признаком счета required.
func cpl(acc AccountID, amount Amount, cp CounterpartyID, required bool) PostingLine {
	l := pl(acc, usdCur, amount)
	l.Counterparty, l.CounterpartyRequired = cp, required
	return l
}

func TestPlanPostingCounterparty(t *testing.T) {
	tests := []struct {
		name  string
		op    OperationID
		lines []PostingLine
		want  []vk
	}{
		{"required and present", General, indexed(cpl(1, 5, 7, true), cpl(2, -5, 0, false)), nil},
		{"required and missing", General, indexed(cpl(1, 5, 0, true), cpl(2, -5, 0, false)),
			[]vk{{"lines[0].counterparty_id", KeyBatchCounterpartyRequired}}},
		{"not required and present is allowed", General, indexed(cpl(1, 5, 0, false), cpl(2, -5, 7, false)), nil},
		{"required missing next to a counterparty on a not required account", General, indexed(cpl(1, 5, 0, true), cpl(2, -5, 7, false)),
			[]vk{{"lines[0].counterparty_id", KeyBatchCounterpartyRequired}}},
		{"returned together with line violations", General, indexed(cpl(1, 5, 0, true), cpl(2, 0, 0, false), cpl(3, -5, 0, false)),
			[]vk{{"lines[0].counterparty_id", KeyBatchCounterpartyRequired}}},
		{"line without an account is not checked", General,
			indexed(cpl(1, 5, 0, false), cpl(2, -5, 0, false), PostingLine{Account: 0, Amount: 1, Counterparty: 7}),
			[]vk{{"lines[2].account_id", KeyBatchAccountRequired}}},
		{"counterparty on a trading line is forbidden", General, indexed(cpl(1, 5, 0, false),
			func() PostingLine { l := tl(2, usdCur, -5); l.Counterparty = 7; return l }()),
			[]vk{{"lines[1].counterparty_id", KeyBatchCounterpartyForbidden}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, vs, err := PlanPosting(tt.op, dt, tt.lines)
			if err != nil {
				t.Fatal(err)
			}
			if got := keysOf(vs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
		})
	}
}

// Движение номенклатуры-ТМЦ без стоимости (нулевая сумма при ненулевом количестве) допустимо; нулевая сумма без
// количества, без номенклатуры или у услуги - по-прежнему нарушение.
func TestPlanPostingFreeStockMovement(t *testing.T) {
	stock := func(acc AccountID, amount Amount, qty Quantity, typ ItemTypeID) PostingLine {
		l := pl(acc, usdCur, amount)
		l.Item, l.ItemType, l.Location, l.Qty, l.LocationAccount = 7, typ, 3, qty, acc
		return l
	}
	tests := []struct {
		name  string
		lines []PostingLine
		want  []vk
	}{
		{"free item movement", indexed(pl(1, usdCur, 100), stock(2, -100, -1, ItemTypeItem), stock(2, 0, -1, ItemTypeItem)), nil},
		{"only free movement completes the batch", indexed(pl(1, usdCur, 100), stock(2, -100, -1, ItemTypeItem), stock(3, 0, -1, ItemTypeItem)), nil},
		{"no qty", indexed(pl(1, usdCur, 100), stock(2, -100, -1, ItemTypeItem), stock(2, 0, 0, ItemTypeItem)), nil},
		{"service", indexed(pl(1, usdCur, 100), stock(2, -100, -1, ItemTypeItem), stock(2, 0, -1, ItemTypeService)), nil},
		{"no item", indexed(pl(1, usdCur, 100), stock(2, -100, -1, ItemTypeItem), pl(2, usdCur, 0)), nil},
	}
	for _, tc := range tests {
		_, vs, err := PlanPosting(General, dt, tc.lines)
		if err != nil || !reflect.DeepEqual(keysOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", tc.name, keysOf(vs), err, tc.want)
		}
	}
	// Общая проводка с нулевой строкой проводится без нарушений.
	if _, vs, err := PlanPosting(General, dt, indexed(pl(1, usdCur, 5), pl(2, usdCur, -5), pl(3, usdCur, 0))); err != nil || len(vs) != 0 {
		t.Errorf("zero line: %v, %v", keysOf(vs), err)
	}
	// Только одна полная строка и одна бесплатная: обе считаются полными, баланс сходится.
	if _, vs, err := PlanPosting(General, dt, indexed(stock(2, 0, -1, ItemTypeItem), stock(3, 0, 1, ItemTypeItem))); err != nil || len(vs) != 0 {
		t.Errorf("two free movements: %v, %v", keysOf(vs), err)
	}
}
