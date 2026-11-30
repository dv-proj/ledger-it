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

// Объединение набора шапки и набора строки: пустая сторона - id другой как есть, иначе состав шапки, значения
// строки заменяют значения той же аналитики, аналитики только строки добавляются.
func TestMergeAnalyticSets(t *testing.T) {
	set := func(id AnalyticSetID, pairs ...AnalyticPair) AnalyticSet {
		s := AnalyticSet{ID: id}
		for _, p := range pairs {
			s.Items = append(s.Items, AnalyticSetItem{Analytic: p.Analytic, Value: AnalyticValue{ID: p.Value}})
		}
		return s
	}
	header := set(1, AnalyticPair{Analytic: 10, Value: 100}, AnalyticPair{Analytic: 20, Value: 200})
	tests := []struct {
		name         string
		header, line AnalyticSet
		id           AnalyticSetID
		pairs        []AnalyticPair
	}{
		{name: "both empty"},
		{name: "line empty", header: header, id: 1},
		{name: "header empty", line: set(5, AnalyticPair{Analytic: 30, Value: 300}), id: 5},
		{name: "same set", header: header, line: header, id: 1},
		{name: "override", header: header, line: set(6, AnalyticPair{Analytic: 20, Value: 201}),
			pairs: []AnalyticPair{{Analytic: 10, Value: 100}, {Analytic: 20, Value: 201}}},
		{name: "add", header: header, line: set(7, AnalyticPair{Analytic: 30, Value: 300}),
			pairs: []AnalyticPair{{Analytic: 10, Value: 100}, {Analytic: 20, Value: 200}, {Analytic: 30, Value: 300}}},
		{name: "override and add", header: header,
			line:  set(8, AnalyticPair{Analytic: 30, Value: 300}, AnalyticPair{Analytic: 10, Value: 101}),
			pairs: []AnalyticPair{{Analytic: 10, Value: 101}, {Analytic: 20, Value: 200}, {Analytic: 30, Value: 300}}},
	}
	for _, tc := range tests {
		id, pairs := MergeAnalyticSets(tc.header, tc.line)
		if id != tc.id || !reflect.DeepEqual(pairs, tc.pairs) {
			t.Errorf("%s: got %d %v, want %d %v", tc.name, id, pairs, tc.id, tc.pairs)
		}
	}
	if header.Items[1].Value.ID != 200 {
		t.Error("the header set was changed")
	}
}
