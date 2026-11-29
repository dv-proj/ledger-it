package ledger

import (
	"reflect"
	"testing"
)

func TestExchangeInputViolations(t *testing.T) {
	good := ExchangeInput{DateTime: 20260301101500, FromAccountID: 1, FromAmount: 5, ToAccountID: 2, ToAmount: 7}
	if vs := ExchangeInputViolations(good); len(vs) != 0 {
		t.Fatalf("violations = %v", vs)
	}
	tests := []struct {
		name string
		mod  func(in *ExchangeInput)
		want []vk
	}{
		{"date", func(in *ExchangeInput) { in.DateTime = 5 }, []vk{{"date_time", KeyExchangeDateInvalid}}},
		{"accounts required", func(in *ExchangeInput) { in.FromAccountID, in.ToAccountID = 0, 0 },
			[]vk{{"from_account_id", KeyExchangeAccountRequired}, {"to_account_id", KeyExchangeAccountRequired}}},
		{"accounts same", func(in *ExchangeInput) { in.ToAccountID = 1 }, []vk{{"to_account_id", KeyExchangeAccountsSame}}},
		{"amounts", func(in *ExchangeInput) { in.FromAmount, in.ToAmount = 0, -1 },
			[]vk{{"from_amount", KeyExchangeAmountInvalid}, {"to_amount", KeyExchangeAmountInvalid}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := good
			tt.mod(&in)
			if got := keysOf(ExchangeInputViolations(in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExchangeLines(t *testing.T) {
	got := ExchangeLines(ExchangeFullInput{FromAccount: 1, ToAccount: 2, FromTrading: 3, ToTrading: 4, FromAmount: 110, ToAmount: 100,
		AnalyticSet: 7})
	// Набор аналитик обмена - во всех четырех проводках.
	want := []BatchLineInput{
		{AccountID: 1, Amount: -110, AnalyticSetID: 7},
		{AccountID: 3, Amount: 110, AnalyticSetID: 7},
		{AccountID: 2, Amount: 100, AnalyticSetID: 7},
		{AccountID: 4, Amount: -100, AnalyticSetID: 7},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %+v, want %+v", got, want)
	}
}

func TestExchangeFieldOf(t *testing.T) {
	tests := []struct {
		field string
		want  string
	}{
		{"lines[0].analytic_set_id", FieldExchangeAnalyticSet},
		{"lines[1].analytic_set_id", FieldExchangeAnalyticSet},
		{"lines[0].account_id", FieldExchangeFromAccount},
		{"lines[2].analytic_set_id", FieldExchangeAnalyticSet},
		{"lines[2].account_id", FieldExchangeToAccount},
		{"lines[3].amount", FieldExchangeToAccount},
		{"lines", ""},
		{"lines[x].amount", ""},
		{"lines[9].amount", ""},
		{"date_time", ""},
	}
	for _, tt := range tests {
		if got := ExchangeFieldOf(Violation{Field: tt.field}); got != tt.want {
			t.Errorf("%s: field = %q, want %q", tt.field, got, tt.want)
		}
	}
}

func TestOperationDescriptors(t *testing.T) {
	if General.IsAuto() || !CurrencyExchange.IsAuto() || OperationID("unknown").IsAuto() {
		t.Error("IsAuto is wrong")
	}
	if got := CurrencyExchange.NameKey(); got != "operation.currency_exchange" {
		t.Errorf("NameKey = %q", got)
	}
	for _, o := range Operations() {
		if _, ok := operationDescriptors[o]; !ok {
			t.Errorf("operation %s has no descriptor", o)
		}
	}
	if len(Operations()) != len(operationDescriptors) {
		t.Error("descriptors and the operation order differ")
	}
	// Возвращается копия: порядок показа снаружи не испортить.
	Operations()[0] = "x"
	if Operations()[0] != General {
		t.Error("Operations must return a copy")
	}
}

// Правила проведения обмена валюты те же, что у общей операции, а неизвестный тип проверяется только структурно.
func TestPlanPostingCurrencyExchangeMatchesGeneral(t *testing.T) {
	cases := map[string][]PostingLine{
		"two currencies": indexed(pl(1, usdCur, -11000), tl(2, usdCur, 11000), pl(3, eurCur, 10000), tl(4, eurCur, -10000)),
		"unbalanced":     indexed(pl(1, usdCur, -5), pl(2, usdCur, 4)),
		"three":          indexed(pl(1, usdCur, -1), pl(2, usdCur, 1), pl(3, eurCur, -1), pl(4, eurCur, 1), pl(5, jpyCur, -1), pl(6, jpyCur, 1)),
		"rate sign":      indexed(pl(1, usdCur, -1), pl(2, eurCur, -1), tl(3, usdCur, 1), tl(4, eurCur, 1)),
		"one line":       indexed(pl(1, usdCur, 5)),
	}
	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			wantPlan, wantVs, wantErr := PlanPosting(General, dt, lines)
			plan, vs, err := PlanPosting(CurrencyExchange, dt, lines)
			if !reflect.DeepEqual(plan, wantPlan) || !reflect.DeepEqual(vs, wantVs) || (err == nil) != (wantErr == nil) {
				t.Errorf("exchange: plan = %+v, vs = %v, err = %v; general: %+v, %v, %v", plan, vs, err, wantPlan, wantVs, wantErr)
			}
		})
	}
	// Правила типа есть: несбалансированная операция отклоняется, а неизвестный тип пропускает ее (только структура).
	if _, vs, _ := PlanPosting(CurrencyExchange, dt, cases["unbalanced"]); len(vs) == 0 {
		t.Error("an unbalanced exchange batch must be rejected")
	}
	if _, vs, _ := PlanPosting("unknown", dt, cases["unbalanced"]); len(vs) != 0 {
		t.Errorf("unknown operation: violations = %v, want structural checks only", vs)
	}
}

func TestBatchAutoViolations(t *testing.T) {
	v := BatchAutoReadonly(5, CurrencyExchange)
	if v.Field != "id" || v.Key != "error.batch_auto_readonly" || v.Params["id"] != "5" || v.Params["operation_id"] != "currency_exchange" {
		t.Errorf("violation = %+v", v)
	}
	if v = BatchOperationAuto(CurrencyExchange); v.Field != "operation_id" || v.Key != "error.batch_operation_auto" || v.Params["id"] != "currency_exchange" {
		t.Errorf("violation = %+v", v)
	}
	if v = ExchangeTradingAccountMissing(FieldExchangeToAccount, "CHF"); v.Field != "to_account_id" || v.Params["currency_id"] != "CHF" {
		t.Errorf("violation = %+v", v)
	}
	if v = ExchangeSameCurrency("USD"); v.Key != KeyExchangeSameCurrency || v.Params["currency_id"] != "USD" {
		t.Errorf("violation = %+v", v)
	}
}
