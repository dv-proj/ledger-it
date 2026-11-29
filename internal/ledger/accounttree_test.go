package ledger

import (
	"errors"
	"math"
	"math/big"
	"reflect"
	"testing"
)

var (
	curUSD = Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}
	curUZS = Currency{ID: "UZS", Name: "Uzbek Sum", Denom: 100}
	curJPY = Currency{ID: "JPY", Name: "Yen", Denom: 1}
	curRUB = Currency{ID: "RUB", Name: "Ruble", Denom: 100}
	curEUR = Currency{ID: "EUR", Name: "Euro", Denom: 100}
)

// treeRow создает строку дерева; id совпадает с lft для краткости тестов.
func treeRow(lft, rgt int64, cur Currency, balance Amount) AccountRow {
	return AccountRow{ID: AccountID(lft), Lft: lft, Rgt: rgt, Currency: cur, Balance: balance}
}

// rate создает курс: from < to по коду, как хранится в БД.
func rate(dt int64, from, to Currency, fromAmount, toAmount Amount) ExchangeRate {
	return ExchangeRate{DateTime: dt, From: from, To: to, FromAmount: fromAmount, ToAmount: toAmount}
}

func TestRateBookConvert(t *testing.T) {
	// 1 USD (100 минимальных) = 12 500 UZS (1 250 000 минимальных): суммы курса в минимальных единицах.
	usdUzs := rate(1, curUSD, curUZS, 100, 1250000)
	// 1 USD (100 минимальных) = 150 JPY (150 минимальных).
	jpyUsd := rate(1, curJPY, curUSD, 150, 100)
	tests := []struct {
		name     string
		rates    []ExchangeRate
		sum      int64
		src, dst CurrencyID
		want     int64
		wantOK   bool
	}{
		{"from to direct", []ExchangeRate{usdUzs}, 250, "USD", "UZS", 3125000, true},
		{"to from reverse", []ExchangeRate{usdUzs}, 3125000, "UZS", "USD", 250, true},
		{"denom 100 to denom 1", []ExchangeRate{jpyUsd}, 100, "USD", "JPY", 150, true},
		{"denom 1 to denom 100", []ExchangeRate{jpyUsd}, 300, "JPY", "USD", 200, true},
		{"round half up", []ExchangeRate{rate(1, curJPY, curUSD, 2, 1)}, 3, "JPY", "USD", 2, true},
		{"round half away negative", []ExchangeRate{rate(1, curJPY, curUSD, 2, 1)}, -3, "JPY", "USD", -2, true},
		{"round down below half", []ExchangeRate{rate(1, curJPY, curUSD, 3, 1)}, 4, "JPY", "USD", 1, true},
		{"round up above half", []ExchangeRate{rate(1, curJPY, curUSD, 3, 1)}, 5, "JPY", "USD", 2, true},
		{"round negative below half", []ExchangeRate{rate(1, curJPY, curUSD, 3, 1)}, -4, "JPY", "USD", -1, true},
		{"round negative above half", []ExchangeRate{rate(1, curJPY, curUSD, 3, 1)}, -5, "JPY", "USD", -2, true},
		{"latest date wins", []ExchangeRate{rate(2, curUSD, curUZS, 1, 3), rate(5, curUSD, curUZS, 1, 4),
			rate(3, curUSD, curUZS, 1, 5)}, 10, "USD", "UZS", 40, true},
		{"no cross rate", []ExchangeRate{usdUzs, jpyUsd}, 10, "JPY", "UZS", 0, false},
		{"no rate", nil, 10, "USD", "UZS", 0, false},
		{"no overflow", []ExchangeRate{rate(1, curUSD, curUZS, 1, math.MaxInt64)}, math.MaxInt64, "USD", "UZS",
			0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NewRateBook(tt.rates, "").Convert(big.NewInt(tt.sum), tt.src, tt.dst)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			want := big.NewInt(tt.want)
			if tt.name == "no overflow" {
				want = new(big.Int).Mul(big.NewInt(math.MaxInt64), big.NewInt(math.MaxInt64))
			}
			if got.Cmp(want) != 0 {
				t.Errorf("result = %v, want %v", got, want)
			}
		})
	}
}

func TestBuildAccountTreeParentsAndChildren(t *testing.T) {
	rows := []AccountRow{
		treeRow(1, 10, curUSD, 0),  // 1: корень
		treeRow(2, 5, curUSD, 0),   // 2: потомок 1
		treeRow(3, 4, curUSD, 0),   // 3: потомок 2, лист
		treeRow(6, 7, curUSD, 0),   // 6: потомок 1, лист
		treeRow(8, 9, curUSD, 0),   // 8: потомок 1, лист
		treeRow(11, 12, curUSD, 0), // 11: корень, лист
		treeRow(13, 16, curUSD, 0), // 13: корень
		treeRow(14, 15, curUSD, 0), // 14: потомок 13
	}
	got, err := BuildAccountTree(rows, NewRateBook(nil, ""))
	if err != nil {
		t.Fatal(err)
	}
	wantParent := []AccountID{0, 1, 2, 1, 1, 0, 0, 13}
	wantChildren := []bool{true, true, false, false, false, false, true, false}
	for i, a := range got {
		if a.ParentID != wantParent[i] || a.HasChildren != wantChildren[i] || a.ID != rows[i].ID {
			t.Errorf("account %d: parent = %d, has_children = %v; want %d, %v",
				a.ID, a.ParentID, a.HasChildren, wantParent[i], wantChildren[i])
		}
	}
}

func TestBuildAccountTreeEmpty(t *testing.T) {
	got, err := BuildAccountTree(nil, NewRateBook(nil, ""))
	if err != nil || len(got) != 0 {
		t.Errorf("result = %v, err = %v", got, err)
	}
}

func TestBuildAccountTreeTotals(t *testing.T) {
	// 1 USD = 12 500 UZS, 1 USD = 150 JPY (минимальные единицы, см. RateBook.Convert).
	rates := NewRateBook([]ExchangeRate{
		rate(1, curUSD, curUZS, 100, 1250000),
		rate(1, curJPY, curUSD, 150, 100),
	}, "")
	tests := []struct {
		name        string
		rows        []AccountRow
		rates       RateBook
		wantTotal   []Amount
		wantMissing [][]CurrencyPair
	}{
		{
			name: "nested same currency",
			rows: []AccountRow{
				treeRow(1, 8, curUSD, 100), treeRow(2, 5, curUSD, 20), treeRow(3, 4, curUSD, -5), treeRow(6, 7, curUSD, 7),
			},
			rates:     rates,
			wantTotal: []Amount{122, 15, -5, 7},
		},
		{
			name: "foreign group converted once",
			rows: []AccountRow{
				treeRow(1, 6, curUSD, 100), treeRow(2, 3, curUZS, 625000), treeRow(4, 5, curUZS, 625000),
			},
			rates: rates,
			// Сумма UZS 1 250 000 пересчитывается одним действием в 100 USD.
			wantTotal: []Amount{200, 625000, 625000},
		},
		{
			name: "conversion rounds the group sum, not each leaf",
			rows: []AccountRow{
				treeRow(1, 6, curUSD, 0), treeRow(2, 3, curJPY, 1), treeRow(4, 5, curJPY, 1),
			},
			rates: rates,
			// 2 JPY * 100 / 150 = 1.33 -> 1; по отдельности 0.67 -> 1 дало бы 2.
			wantTotal: []Amount{1, 1, 1},
		},
		{
			name: "own balance joins the group of own currency, descendants in own currency",
			rows: []AccountRow{
				treeRow(1, 4, curJPY, 150), treeRow(2, 3, curUSD, 100),
			},
			rates:     rates,
			wantTotal: []Amount{300, 100},
		},
		{
			name: "zero foreign subaccount needs no rate",
			rows: []AccountRow{
				treeRow(1, 4, curUSD, 5), treeRow(2, 3, curJPY, 0),
			},
			rates:     NewRateBook(nil, ""),
			wantTotal: []Amount{5, 0},
		},
		{
			name: "foreign groups cancelling to zero need no rate",
			rows: []AccountRow{
				treeRow(1, 6, curUSD, 5), treeRow(2, 3, curJPY, 7), treeRow(4, 5, curJPY, -7),
			},
			rates:     NewRateBook(nil, ""),
			wantTotal: []Amount{5, 7, -7},
		},
		{
			name: "missing rate is reported and the group is left out",
			rows: []AccountRow{
				treeRow(1, 8, curUSD, 5), treeRow(2, 3, curJPY, 7), treeRow(4, 5, curJPY, 1), treeRow(6, 7, curUZS, 9),
			},
			rates:       NewRateBook(nil, ""),
			wantTotal:   []Amount{5, 7, 1, 9},
			wantMissing: [][]CurrencyPair{{{From: "JPY", To: "USD"}, {From: "UZS", To: "USD"}}, nil, nil, nil},
		},
		{
			name: "missing rate only for the account holding the group",
			rows: []AccountRow{
				treeRow(1, 6, curUSD, 1), treeRow(2, 5, curUSD, 2), treeRow(3, 4, curUZS, 0),
				treeRow(7, 12, curJPY, 3), treeRow(8, 9, curUZS, 4), treeRow(10, 11, curUSD, 150),
			},
			rates: NewRateBook([]ExchangeRate{rate(1, curJPY, curUSD, 150, 100)}, ""),
			// У JPY-корня нет курса JPY/UZS: UZS-группа не входит в итог.
			wantTotal:   []Amount{3, 2, 0, 3 + 225, 4, 150},
			wantMissing: [][]CurrencyPair{nil, nil, nil, {{From: "UZS", To: "JPY"}}, nil, nil},
		},
		{
			name: "negative balances",
			rows: []AccountRow{
				treeRow(1, 4, curUSD, -100), treeRow(2, 3, curJPY, -3),
			},
			rates: NewRateBook([]ExchangeRate{rate(1, curJPY, curUSD, 2, 1)}, ""),
			// -3 JPY * 1 / 2 = -1.5 -> -2 (от нуля).
			wantTotal: []Amount{-102, -3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildAccountTree(tt.rows, tt.rates)
			if err != nil {
				t.Fatal(err)
			}
			for i, a := range got {
				if a.TotalBalance != tt.wantTotal[i] {
					t.Errorf("account %d: total = %d, want %d", a.ID, a.TotalBalance, tt.wantTotal[i])
				}
				var wantMissing []CurrencyPair
				if tt.wantMissing != nil {
					wantMissing = tt.wantMissing[i]
				}
				if !reflect.DeepEqual(a.MissingRates, wantMissing) {
					t.Errorf("account %d: missing = %v, want %v", a.ID, a.MissingRates, wantMissing)
				}
			}
		})
	}
}

func TestBuildAccountTreeOverflow(t *testing.T) {
	rows := []AccountRow{
		treeRow(1, 6, curUSD, math.MaxInt64), treeRow(2, 3, curUSD, math.MaxInt64), treeRow(4, 5, curUSD, 1),
	}
	if _, err := BuildAccountTree(rows, NewRateBook(nil, "")); !errors.Is(err, ErrTotalOverflow) {
		t.Errorf("err = %v, want ErrTotalOverflow", err)
	}
}

func TestRateBookCrossRate(t *testing.T) {
	// 1 USD = 90 RUB, 1 EUR = 100 RUB (минимальные единицы с копейками и центами), база - RUB.
	rates := []ExchangeRate{
		rate(1, curRUB, curUSD, 9000, 100),
		rate(1, curEUR, curRUB, 100, 10000),
	}
	book := NewRateBook(rates, curRUB.ID)
	from, to, ok := book.Rate(curEUR.ID, curUSD.ID)
	if !ok || from != 9 || to != 10 {
		t.Errorf("EUR->USD = %d/%d ok=%v, want 9/10", from, to, ok)
	}
	if got, ok := book.Convert(big.NewInt(900), curEUR.ID, curUSD.ID); !ok || got.Int64() != 1000 {
		t.Errorf("Convert 900 EUR = %v ok=%v, want 1000", got, ok)
	}
	if from, to, ok = book.Rate(curUSD.ID, curUSD.ID); !ok || from != 1 || to != 1 {
		t.Errorf("same currency = %d/%d ok=%v, want 1/1", from, to, ok)
	}
	if _, _, ok = NewRateBook(rates, "").Rate(curEUR.ID, curUSD.ID); ok {
		t.Error("cross rate without base must not be found")
	}
	if _, _, ok = book.Rate(curEUR.ID, curJPY.ID); ok {
		t.Error("cross rate with a missing leg must not be found")
	}
}
