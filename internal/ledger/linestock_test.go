package ledger

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

// goodsLine создает проводку-ТМЦ по счету 1 в USD; счет склада - тоже 1.
func goodsLine(index int, amount Amount, item ItemID, loc LocationID, qty Quantity) PostingLine {
	return PostingLine{Index: index, Account: 1, Currency: Currency{ID: "USD", Denom: 100}, Amount: amount,
		Item: item, ItemType: ItemTypeItem, Location: loc, Qty: qty, LocationAccount: 1, LocationAccountCode: "STOCK"}
}

// onAccount переносит проводку на счет account (валюта та же).
func onAccount(l PostingLine, account AccountID) PostingLine {
	l.Account = account
	return l
}

func TestStockLineViolations(t *testing.T) {
	service := goodsLine(0, 100, 1, 0, 2)
	service.ItemType = ItemTypeService
	foreign := onAccount(goodsLine(1, 100, 1, 1, 2), 2)
	noLocationAccount := goodsLine(2, 100, 1, 1, 2)
	noLocationAccount.LocationAccount, noLocationAccount.LocationAccountCode = 0, ""
	serviceOnOther := onAccount(service, 5)
	tests := []struct {
		name string
		line PostingLine
		want [][2]string
	}{
		{"plain line", PostingLine{Account: 1, Amount: 5}, nil},
		{"receipt", goodsLine(0, 100, 1, 1, 2), nil},
		{"write-off", goodsLine(0, -100, 1, 1, -2), nil},
		{"revaluation", goodsLine(0, 100, 1, 1, 0), nil},
		{"zero amount does not contradict the quantity", goodsLine(0, 0, 1, 1, 3), nil},
		{"service without a location", service, nil},
		{"goods on another account", foreign, [][2]string{{"lines[1].account_id", KeyLineStockAccountMismatch}}},
		{"goods at a location without an account", noLocationAccount,
			[][2]string{{"lines[2].account_id", KeyLineStockAccountMismatch}}},
		{"service on any account", serviceOnOther, nil},
		{"goods without a location", goodsLine(1, 100, 1, 0, 2), [][2]string{{"lines[1].location_id", KeyLineStockIncomplete}}},
		{"location without an item", PostingLine{Index: 2, Account: 1, Amount: 5, Location: 1},
			[][2]string{{"lines[2].item_id", KeyLineStockIncomplete}}},
		{"qty without an item", PostingLine{Index: 3, Account: 1, Amount: 5, Qty: 1}, [][2]string{{"lines[3].qty", KeyLineQtyWithoutItem}}},
		{"debit with a negative qty", goodsLine(0, 100, 1, 1, -2), [][2]string{{"lines[0].qty", KeyLineQtySign}}},
		{"credit with a positive qty", goodsLine(0, -100, 1, 1, 2), [][2]string{{"lines[0].qty", KeyLineQtySign}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got [][2]string
			for _, v := range StockLineViolations(tt.line) {
				got = append(got, [2]string{v.Field, v.Key})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStockDeltas(t *testing.T) {
	service := goodsLine(0, 100, 7, 1, 2)
	service.ItemType = ItemTypeService
	noAccount := goodsLine(0, 100, 8, 1, 2)
	noAccount.Account = 0
	lines := []PostingLine{
		goodsLine(0, 1000, 2, 1, 10), goodsLine(1, -400, 2, 1, -4), // один ключ: итог 6 / 600
		goodsLine(2, 50, 1, 2, 1),                                // другая номенклатура, меньший id идет первым
		onAccount(goodsLine(6, 20, 2, 1, 1), 2),                  // тот же товар и место: ключ без счета
		goodsLine(3, 70, 2, 2, 0),                                // переоценка в другом месте
		goodsLine(4, 300, 3, 1, 3), goodsLine(5, -300, 3, 1, -3), // итог 0 / 0 - пропускается
		service, noAccount, {Account: 1, Amount: 9}, // не меняют остатков
	}
	want := []StockDelta{
		{StockKey{1, 2}, 1, 50},
		{StockKey{2, 1}, 7, 620},
		{StockKey{2, 2}, 0, 70},
	}
	got, err := StockDeltas(lines, false)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("deltas = %+v, err = %v, want %+v", got, err, want)
	}
	// Снятие проведения - те же итоги с обратным знаком.
	rev, err := StockDeltas(lines, true)
	if err != nil || len(rev) != 3 || rev[1].Qty != -7 || rev[1].Amount != -620 || rev[2].Amount != -70 {
		t.Errorf("reverted deltas = %+v, err = %v", rev, err)
	}
	if got, _ = StockDeltas(nil, false); len(got) != 0 {
		t.Errorf("deltas of nothing = %+v", got)
	}
}

func TestStockDeltasOverflow(t *testing.T) {
	_, err := StockDeltas([]PostingLine{goodsLine(0, 1, 1, 1, math.MaxInt64), goodsLine(1, 1, 1, 1, 1)}, false)
	if !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("qty overflow: err = %v", err)
	}
	_, err = StockDeltas([]PostingLine{goodsLine(0, math.MinInt64, 1, 1, -1)}, true)
	if !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("negation overflow: err = %v", err)
	}
}

func TestPlanPostingChecksStockLines(t *testing.T) {
	lines := []PostingLine{goodsLine(0, 100, 1, 0, 1), {Index: 1, Account: 2, Currency: Currency{ID: "USD", Denom: 100}, Amount: -100}}
	_, vs, err := PlanPosting(General, 20260101000000, lines)
	if err != nil || len(vs) != 1 || vs[0].Key != KeyLineStockIncomplete {
		t.Errorf("violations = %+v, err = %v", vs, err)
	}
}
