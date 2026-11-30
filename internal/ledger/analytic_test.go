package ledger

import (
	"reflect"
	"testing"
)

func TestAnalyticSignature(t *testing.T) {
	pairs := []AnalyticPair{{Analytic: 10, Value: 42}, {Analytic: 2, Value: 25}, {Analytic: 1, Value: 10}}
	if got := AnalyticSignature(pairs); got != "1:10|2:25|10:42" {
		t.Errorf("signature = %q", got)
	}
	if pairs[0].Analytic != 10 {
		t.Error("the input was reordered")
	}
}

func TestAnalyticSetPairsViolations(t *testing.T) {
	tests := []struct {
		name  string
		pairs []AnalyticPair
		want  []string
	}{
		{"empty", nil, []string{KeyAnalyticSetEmpty}},
		{"valid", []AnalyticPair{{1, 1}, {2, 2}}, nil},
		{"duplicate reported once", []AnalyticPair{{1, 1}, {1, 2}, {1, 3}, {2, 2}}, []string{KeyAnalyticSetDuplicateAnalytic}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var keys []string
			for _, v := range AnalyticSetPairsViolations(tt.pairs) {
				keys = append(keys, v.Key)
			}
			if !reflect.DeepEqual(keys, tt.want) {
				t.Errorf("keys = %v, want %v", keys, tt.want)
			}
		})
	}
}

func TestAnalyticValueFullCode(t *testing.T) {
	if got := AnalyticValueFullCode("PROJECT", "G", "X"); got != "PROJECT~G~X" {
		t.Errorf("full code = %q", got)
	}
}
