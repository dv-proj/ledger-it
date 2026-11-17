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

func TestPlanPostingViolations(t *testing.T) {
	tests := []struct {
		name     string
		op       OperationID
		dateTime int64
		lines    []PostingLine
		want     []vk
	}{
		{"no lines", MoneyMove, dt, nil, []vk{{"lines", KeyBatchLinesRequired}}},
		{"one line", MoneyMove, dt, indexed(pl(1, usdCur, 5)), []vk{{"lines", KeyBatchLinesRequired}}},
		{"invalid date", MoneyMove, 20261340000000, indexed(pl(1, usdCur, 5), pl(2, usdCur, -5)),
			[]vk{{"date_time", KeyBatchDateInvalid}}},
		{"draft and zero lines with indexes", CurrencyExchange, dt,
			indexed(pl(1, usdCur, 5), PostingLine{Amount: 3}, pl(2, usdCur, 0), pl(3, usdCur, 5), PostingLine{}),
			[]vk{{"lines[1].account_id", KeyBatchAccountRequired}, {"lines[2].amount", KeyBatchAmountZero},
				{"lines[4].account_id", KeyBatchAccountRequired}, {"lines[4].amount", KeyBatchAmountZero}}},
		{"money move: unbalanced in one currency", MoneyMove, dt, indexed(pl(1, usdCur, 5), pl(2, usdCur, -4)),
			[]vk{{"lines", KeyBatchUnbalanced}}},
		{"money move: two currencies", MoneyMove, dt, indexed(pl(1, usdCur, 5), pl(2, eurCur, -5)),
			[]vk{{"lines", KeyBatchSingleCurrency}}},
		{"money move: three currencies", MoneyMove, dt, indexed(pl(1, usdCur, 5), pl(2, eurCur, -5), pl(3, jpyCur, 1)),
			[]vk{{"lines", KeyBatchSingleCurrency}}},
		{"money move: trading line", MoneyMove, dt, indexed(pl(1, usdCur, 5), tl(2, usdCur, -5)),
			[]vk{{"lines[1].account_id", KeyBatchTradingAccountForbidden}}},
		{"money move: trading lines and unbalanced", MoneyMove, dt,
			indexed(tl(1, usdCur, 5), pl(2, usdCur, -4), tl(3, usdCur, -2)),
			[]vk{{"lines[0].account_id", KeyBatchTradingAccountForbidden},
				{"lines[2].account_id", KeyBatchTradingAccountForbidden}, {"lines", KeyBatchUnbalanced}}},
		{"exchange: one currency", CurrencyExchange, dt, indexed(pl(1, usdCur, 5), pl(2, usdCur, -5)),
			[]vk{{"lines", KeyBatchExchangeCurrencies}}},
		{"exchange: three currencies", CurrencyExchange, dt,
			indexed(pl(1, usdCur, 5), pl(2, eurCur, -5), pl(3, jpyCur, 1)), []vk{{"lines", KeyBatchExchangeCurrencies}}},
		{"exchange: a trading line of the third currency does not count", CurrencyExchange, dt,
			indexed(pl(1, usdCur, 5), pl(2, eurCur, -4), tl(3, jpyCur, 9)), nil},
		{"exchange: same signs", CurrencyExchange, dt, indexed(pl(1, usdCur, 5), pl(2, eurCur, 4)),
			[]vk{{"lines", KeyBatchRateSign}}},
		{"exchange: one currency sums to zero", CurrencyExchange, dt,
			indexed(pl(1, usdCur, 5), pl(2, usdCur, -5), pl(3, eurCur, 4)), []vk{{"lines", KeyBatchRateSign}}},
		{"exchange: manual trading lines are replaced, not checked", CurrencyExchange, dt,
			indexed(pl(1, usdCur, 100), pl(2, eurCur, -90), tl(3, usdCur, -100), tl(4, eurCur, 80)), nil},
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
			// Курс и торговые проводки строятся только для обмена без нарушений.
			if len(tt.want) > 0 && (plan.Rate != nil || plan.ReplaceTrading || len(plan.TradingLines) > 0) {
				t.Errorf("plan = %+v, want empty", plan)
			}
		})
	}
}

func TestPlanPostingViolationParams(t *testing.T) {
	_, vs, _ := PlanPosting(MoneyMove, dt, indexed(pl(1, usdCur, 5), pl(2, jpyCur, -5), pl(3, eurCur, 1)))
	if vs[0].Params["currencies"] != "EUR, JPY, USD" {
		t.Errorf("currencies params = %v", vs[0].Params)
	}
	_, vs, _ = PlanPosting(MoneyMove, dt, indexed(pl(1, jpyCur, 5), pl(2, jpyCur, -12)))
	if want := map[string]string{"currency_id": "JPY", "sum": "-7", "denom": "1"}; !reflect.DeepEqual(vs[0].Params, want) {
		t.Errorf("unbalanced params = %v, want %v", vs[0].Params, want)
	}
	_, vs, _ = PlanPosting(CurrencyExchange, dt, indexed(pl(1, usdCur, -5), pl(2, eurCur, -4)))
	if want := map[string]string{"from": "EUR", "to": "USD"}; !reflect.DeepEqual(vs[0].Params, want) {
		t.Errorf("rate sign params = %v, want %v", vs[0].Params, want)
	}
}

func TestPlanPostingMoneyMove(t *testing.T) {
	plan, vs, err := PlanPosting(MoneyMove, dt, indexed(pl(1, usdCur, 150), pl(2, usdCur, -100), pl(3, usdCur, -50)))
	if err != nil || len(vs) != 0 || plan.Rate != nil || plan.ReplaceTrading || len(plan.TradingLines) != 0 {
		t.Errorf("plan = %+v, violations = %v, err = %v", plan, vs, err)
	}
}

func TestPlanPostingExchange(t *testing.T) {
	tests := []struct {
		name    string
		lines   []PostingLine
		rate    ExchangeRateInput
		trading []TradingLine
	}{
		{"USD spent for EUR, currencies sorted, gcd reduced",
			indexed(pl(1, usdCur, -11000), pl(2, eurCur, 10000)),
			ExchangeRateInput{DateTime: dt, From: "EUR", To: "USD", FromAmount: 10, ToAmount: 11},
			[]TradingLine{{"EUR", -10000}, {"USD", 11000}}},
		{"several lines per currency",
			indexed(pl(1, eurCur, -600), pl(2, jpyCur, 50000), pl(3, eurCur, -400), pl(4, jpyCur, 30000)),
			ExchangeRateInput{DateTime: dt, From: "EUR", To: "JPY", FromAmount: 1, ToAmount: 80},
			[]TradingLine{{"EUR", 1000}, {"JPY", -80000}}},
		{"existing trading lines are service lines: ignored for the rate and re-created",
			indexed(pl(1, usdCur, -300), tl(2, usdCur, 7), pl(3, eurCur, 200), tl(4, eurCur, -1), tl(5, jpyCur, 3)),
			ExchangeRateInput{DateTime: dt, From: "EUR", To: "USD", FromAmount: 2, ToAmount: 3},
			[]TradingLine{{"EUR", -200}, {"USD", 300}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, vs, err := PlanPosting(CurrencyExchange, dt, tt.lines)
			if err != nil || len(vs) != 0 {
				t.Fatalf("violations = %v, err = %v", vs, err)
			}
			if plan.Rate == nil || *plan.Rate != tt.rate {
				t.Errorf("rate = %+v, want %+v", plan.Rate, tt.rate)
			}
			if !plan.ReplaceTrading {
				t.Error("ReplaceTrading = false, want true")
			}
			if !reflect.DeepEqual(plan.TradingLines, tt.trading) {
				t.Errorf("trading lines = %+v, want %+v", plan.TradingLines, tt.trading)
			}
		})
	}
}

func TestPlanPostingOverflow(t *testing.T) {
	_, _, err := PlanPosting(MoneyMove, dt, indexed(pl(1, usdCur, math.MaxInt64), pl(2, usdCur, 1), pl(3, usdCur, -1)))
	if !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("err = %v, want ErrAmountOverflow", err)
	}
	_, _, err = PlanPosting(CurrencyExchange, dt, indexed(pl(1, usdCur, math.MinInt64), pl(2, eurCur, 1)))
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
	v := BatchRateConflict(ExchangeRateInput{FromAmount: 9, ToAmount: 10},
		ExchangeRateInput{DateTime: dt, From: "EUR", To: "USD", FromAmount: 10, ToAmount: 11})
	want := map[string]string{"from": "EUR", "to": "USD", "date_time": "20260615120000", "existing_from_amount": "9",
		"existing_to_amount": "10", "new_from_amount": "10", "new_to_amount": "11"}
	if v.Key != KeyBatchRateConflict || !reflect.DeepEqual(v.Params, want) {
		t.Errorf("conflict = %+v", v)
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
		{"required and present", MoneyMove, indexed(cpl(1, 5, 7, true), cpl(2, -5, 0, false)), nil},
		{"required and missing", MoneyMove, indexed(cpl(1, 5, 0, true), cpl(2, -5, 0, false)),
			[]vk{{"lines[0].counterparty_id", KeyBatchCounterpartyRequired}}},
		{"forbidden and present", MoneyMove, indexed(cpl(1, 5, 0, false), cpl(2, -5, 7, false)),
			[]vk{{"lines[1].counterparty_id", KeyBatchCounterpartyForbidden}}},
		{"both on different lines", MoneyMove, indexed(cpl(1, 5, 0, true), cpl(2, -5, 7, false)),
			[]vk{{"lines[0].counterparty_id", KeyBatchCounterpartyRequired}, {"lines[1].counterparty_id", KeyBatchCounterpartyForbidden}}},
		{"returned together with line violations", MoneyMove, indexed(cpl(1, 5, 0, true), cpl(2, 0, 0, false), cpl(3, -5, 0, false)),
			[]vk{{"lines[0].counterparty_id", KeyBatchCounterpartyRequired}, {"lines[1].amount", KeyBatchAmountZero}}},
		{"line without an account is not checked", MoneyMove,
			indexed(cpl(1, 5, 0, false), cpl(2, -5, 0, false), PostingLine{Account: 0, Amount: 1, Counterparty: 7}),
			[]vk{{"lines[2].account_id", KeyBatchAccountRequired}}},
		{"service trading lines are exempt (exchange)", CurrencyExchange, indexed(cpl(1, 5, 0, false),
			func() PostingLine { l := tl(2, eurCur, 5); l.CounterpartyRequired = true; return l }(),
			func() PostingLine { l := cpl(3, -5, 0, false); l.Currency = eurCur; return l }()), nil},
		{"trading line with a counterparty gets only the trading violation", MoneyMove, indexed(cpl(1, 5, 0, false),
			func() PostingLine { l := tl(2, usdCur, -5); l.Counterparty = 7; return l }()),
			[]vk{{"lines[1].account_id", KeyBatchTradingAccountForbidden}}},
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
