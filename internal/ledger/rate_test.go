package ledger

import (
	"math"
	"testing"
)

func TestGCD(t *testing.T) {
	for _, tc := range []struct{ a, b, want Amount }{
		{100, 80, 20}, {80, 100, 20}, {7, 13, 1}, {5, 5, 5}, {1, 1, 1}, {0, 9, 9},
		{math.MaxInt64, math.MaxInt64 - 1, 1}, {math.MaxInt64, math.MaxInt64, math.MaxInt64},
		{1 << 62, 1 << 40, 1 << 40},
	} {
		if got := GCD(tc.a, tc.b); got != tc.want {
			t.Errorf("GCD(%d, %d) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		in   ExchangeRateInput
		want ExchangeRateInput
	}{
		{"reduced by gcd", ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 100, ToAmount: 80},
			ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 5, ToAmount: 4}},
		{"swapped order", ExchangeRateInput{From: "USD", To: "EUR", FromAmount: 80, ToAmount: 100},
			ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 5, ToAmount: 4}},
		{"swapped without reduction", ExchangeRateInput{From: "USD", To: "EUR", FromAmount: 3, ToAmount: 7},
			ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 7, ToAmount: 3}},
		{"already canonical", ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 9, ToAmount: 10},
			ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 9, ToAmount: 10}},
		{"large values", ExchangeRateInput{From: "EUR", To: "USD", FromAmount: math.MaxInt64, ToAmount: math.MaxInt64 - 1},
			ExchangeRateInput{From: "EUR", To: "USD", FromAmount: math.MaxInt64, ToAmount: math.MaxInt64 - 1}},
		{"large common divisor", ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 1 << 62, ToAmount: 3 << 40},
			ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 1 << 22, ToAmount: 3}},
		{"non-positive amounts are kept", ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 0, ToAmount: -4},
			ExchangeRateInput{From: "EUR", To: "USD", FromAmount: 0, ToAmount: -4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Normalize(); got != tt.want {
				t.Errorf("Normalize() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestValidDateTime(t *testing.T) {
	for v, want := range map[int64]bool{
		20260315123045: true, 20240229000000: true, 20231231235959: true,
		20230229000000: false, 20261301000000: false, 20260100000000: false, 20260315240000: false,
		20260315126000: false, 20260315: false, 0: false, -20260315123045: false, 120260315123045: false,
	} {
		if got := ValidDateTime(v); got != want {
			t.Errorf("ValidDateTime(%d) = %v, want %v", v, got, want)
		}
	}
}

func TestRateViolations(t *testing.T) {
	ok := ExchangeRateInput{DateTime: 20260315123045, From: "EUR", To: "USD", FromAmount: 1, ToAmount: 2}
	tests := []struct {
		name   string
		mutate func(*ExchangeRateInput)
		want   [][2]string // поле и ключ
	}{
		{"valid", func(*ExchangeRateInput) {}, nil},
		{"date", func(in *ExchangeRateInput) { in.DateTime = 20261301000000 }, [][2]string{{"date_time", "error.rate_date_invalid"}}},
		{"same currency", func(in *ExchangeRateInput) { in.To = in.From }, [][2]string{{"to_currency_id", "error.rate_currency_same"}}},
		{"from amount", func(in *ExchangeRateInput) { in.FromAmount = 0 }, [][2]string{{"from_amount", "error.rate_amount_invalid"}}},
		{"to amount", func(in *ExchangeRateInput) { in.ToAmount = -1 }, [][2]string{{"to_amount", "error.rate_amount_invalid"}}},
		{"several", func(in *ExchangeRateInput) { in.DateTime, in.FromAmount, in.ToAmount = 1, 0, 0 },
			[][2]string{{"date_time", "error.rate_date_invalid"}, {"from_amount", "error.rate_amount_invalid"},
				{"to_amount", "error.rate_amount_invalid"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := ok
			tt.mutate(&in)
			vs := in.RateViolations()
			if len(vs) != len(tt.want) {
				t.Fatalf("violations = %+v, want %v", vs, tt.want)
			}
			for i, w := range tt.want {
				if vs[i].Field != w[0] || vs[i].Key != w[1] || vs[i].Message == "" {
					t.Errorf("violation %d = %+v, want %v", i, vs[i], w)
				}
			}
		})
	}
}
