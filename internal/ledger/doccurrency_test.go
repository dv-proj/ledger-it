package ledger

import (
	"reflect"
	"testing"
)

func cand(id AccountID, cur CurrencyID, virtual bool) CurrencyCandidate {
	return CurrencyCandidate{Account: InventAccount{AccountRef: AccountRef{ID: id}, Currency: Currency{ID: cur}},
		Virtual: virtual}
}

func TestPickCurrencyAccount(t *testing.T) {
	children := []CurrencyCandidate{cand(11, "USD", false), cand(12, "EUR", true), cand(13, "EUR", false),
		cand(14, "RUB", false)}
	tests := []struct {
		name   string
		base   CurrencyCandidate
		prefer []CurrencyID
		want   AccountID
		ok     bool
	}{
		{"base in the first currency", cand(1, "RUB", false), []CurrencyID{"RUB", "EUR"}, 1, true},
		{"base in the second currency", cand(1, "EUR", false), []CurrencyID{"RUB", "EUR"}, 1, true},
		{"subaccount in the first currency", cand(1, "USD", false), []CurrencyID{"RUB", "EUR"}, 14, true},
		{"virtual base, subaccount by currency, virtual child skipped", cand(1, "EUR", true), []CurrencyID{"EUR"}, 13, true},
		{"second currency subaccount", cand(1, "JPY", false), []CurrencyID{"CHF", "USD"}, 11, true},
		{"nothing", cand(1, "JPY", false), []CurrencyID{"CHF"}, 0, false},
		{"empty prefer skipped", cand(1, "RUB", false), []CurrencyID{"", "RUB"}, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := PickCurrencyAccount(tt.base, children, tt.prefer)
			if ok != tt.ok || got.ID != tt.want {
				t.Errorf("got %d ok=%v, want %d ok=%v", got.ID, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestAllocateAmount(t *testing.T) {
	tests := []struct {
		name    string
		total   Amount
		weights []Amount
		want    []Amount
	}{
		{"exact", 200, []Amount{50, 50}, []Amount{100, 100}},
		{"remainder to the largest", 100, []Amount{1, 2, 1}, []Amount{25, 51, 24}[:0]},
		{"remainder to the first largest", 10, []Amount{1, 1, 1}, []Amount{4, 3, 3}},
		{"zero weights", 7, []Amount{0, 0}, []Amount{7, 0}},
		{"zero total", 0, []Amount{3, 4}, []Amount{0, 0}},
		{"signed", -10, []Amount{-1, -2}, []Amount{-3, -7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AllocateAmount(tt.total, tt.weights)
			if err != nil {
				t.Fatal(err)
			}
			var sum Amount
			for _, g := range got {
				sum += g
			}
			if sum != tt.total {
				t.Errorf("sum = %d, want %d (%v)", sum, tt.total, got)
			}
			if len(tt.want) > 0 && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConvertByRate(t *testing.T) {
	if got, ok, err := ConvertByRate(10, 3, 2); err != nil || !ok || got != 7 { // 6.67 -> 7
		t.Errorf("got %d ok=%v err=%v, want 7", got, ok, err)
	}
	if got, ok, err := ConvertByRate(-5, 2, 1); err != nil || !ok || got != -3 { // -2.5 -> -3
		t.Errorf("got %d ok=%v err=%v, want -3", got, ok, err)
	}
	if _, ok, _ := ConvertByRate(1, 0, 5); ok {
		t.Error("zero rate must not convert")
	}
}
