package ledger

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

// fifoLots - две партии: 10 шт. за 10.00 (дата 1) и 10 шт. за 15.00 (дата 2).
var fifoLots = []LotStock{{Lot: 1, DateTime: 1, Qty: 10, Amount: 1000}, {Lot: 2, DateTime: 2, Qty: 10, Amount: 1500}}

func TestAllocateLots(t *testing.T) {
	tests := []struct {
		name   string
		stocks []LotStock
		qty    Quantity
		want   []LotPart
		fault  LotFault
	}{
		{"part of the first lot", fifoLots, 4, []LotPart{{Lot: 1, DateTime: 1, Qty: 4, Amount: 400}}, LotFaultNone},
		{"whole first lot and part of the second", fifoLots, 15,
			[]LotPart{{Lot: 1, DateTime: 1, Qty: 10, Amount: 1000}, {Lot: 2, DateTime: 2, Qty: 5, Amount: 750}}, LotFaultNone},
		{"all lots", fifoLots, 20,
			[]LotPart{{Lot: 1, DateTime: 1, Qty: 10, Amount: 1000}, {Lot: 2, DateTime: 2, Qty: 10, Amount: 1500}}, LotFaultNone},
		{"not enough", fifoLots, 21, nil, LotFaultInsufficient},
		{"rounding down", []LotStock{{Lot: 3, Qty: 3, Amount: 100}}, 1, []LotPart{{Lot: 3, Qty: 1, Amount: 33}}, LotFaultNone},
		{"rounding up", []LotStock{{Lot: 3, Qty: 3, Amount: 100}}, 2, []LotPart{{Lot: 3, Qty: 2, Amount: 67}}, LotFaultNone},
		{"half away from zero", []LotStock{{Lot: 3, Qty: 2, Amount: 1}}, 1, []LotPart{{Lot: 3, Qty: 1, Amount: 1}}, LotFaultNone},
		{"whole lot takes the whole amount", []LotStock{{Lot: 3, Qty: 3, Amount: 100}}, 3,
			[]LotPart{{Lot: 3, Qty: 3, Amount: 100}}, LotFaultNone},
		{"empty lots are skipped", []LotStock{{Lot: 4, Qty: 0}, {Lot: 5, Qty: 2, Amount: 8}}, 1,
			[]LotPart{{Lot: 5, Qty: 1, Amount: 4}}, LotFaultNone},
		{"no overflow", []LotStock{{Lot: 6, Qty: math.MaxInt64, Amount: math.MaxInt64}}, math.MaxInt64 - 1,
			[]LotPart{{Lot: 6, Qty: math.MaxInt64 - 1, Amount: math.MaxInt64 - 1}}, LotFaultNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, fault, err := AllocateLots(tt.stocks, tt.qty)
			if err != nil || fault != tt.fault || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parts = %+v, fault = %d, err = %v; want %+v, %d", got, fault, err, tt.want, tt.fault)
			}
		})
	}
	// Сумма частей двух партий не теряет копеек: 7 шт. партии 3 шт. за 1.00 и 7 шт. за 2.00 -> 1.00 + 0.80.
	got, _, err := AllocateLots([]LotStock{{Lot: 1, Qty: 3, Amount: 100}, {Lot: 2, Qty: 7, Amount: 200}}, 7)
	if err != nil || len(got) != 2 || got[0].Amount != 100 || got[1].Amount != 114 {
		t.Errorf("parts = %+v, err = %v", got, err)
	}
	if _, _, err = AllocateLots(fifoLots, 0); err == nil {
		t.Error("zero quantity must be an error")
	}
}

func TestAllocateLotsWithAmount(t *testing.T) {
	got, fault, err := AllocateLotsWithAmount(fifoLots, 15, 1000)
	want := []LotPart{{Lot: 1, DateTime: 1, Qty: 10, Amount: 666}, {Lot: 2, DateTime: 2, Qty: 5, Amount: 334}}
	if err != nil || fault != LotFaultNone || !reflect.DeepEqual(got, want) {
		t.Errorf("parts = %+v, fault = %d, err = %v", got, fault, err)
	}
	// Сумма части больше суммы партии: партия ушла бы ниже нуля.
	if got, fault, err = AllocateLotsWithAmount(fifoLots, 15, 3000); err != nil || fault != LotFaultInsufficient || got != nil {
		t.Errorf("negative lot: parts = %+v, fault = %d, err = %v", got, fault, err)
	}
	if _, fault, _ = AllocateLotsWithAmount(fifoLots, 25, 100); fault != LotFaultInsufficient {
		t.Errorf("not enough qty: fault = %d", fault)
	}
}

func TestSpreadRevaluation(t *testing.T) {
	// Три партии по 1 шт. за 1.00, переданы не по порядку FIFO.
	three := []LotStock{{Lot: 7, DateTime: 3, Qty: 1, Amount: 100}, {Lot: 5, DateTime: 1, Qty: 1, Amount: 100},
		{Lot: 6, DateTime: 2, Qty: 1, Amount: 100}}
	tests := []struct {
		name   string
		amount Amount
		want   []LotPart
		fault  LotFault
	}{
		{"up", 100, []LotPart{{Lot: 5, DateTime: 1, Amount: 33}, {Lot: 6, DateTime: 2, Amount: 33}, {Lot: 7, DateTime: 3, Amount: 34}},
			LotFaultNone},
		{"down", -100, []LotPart{{Lot: 5, DateTime: 1, Amount: -33}, {Lot: 6, DateTime: 2, Amount: -33}, {Lot: 7, DateTime: 3, Amount: -34}},
			LotFaultNone},
		{"zero shares are skipped", 2, []LotPart{{Lot: 7, DateTime: 3, Amount: 2}}, LotFaultNone},
		{"down to zero", -300, []LotPart{{Lot: 5, DateTime: 1, Amount: -100}, {Lot: 6, DateTime: 2, Amount: -100},
			{Lot: 7, DateTime: 3, Amount: -100}}, LotFaultNone},
		{"below zero", -301, nil, LotFaultInsufficient},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, fault, err := SpreadRevaluation(three, tt.amount)
			if err != nil || fault != tt.fault || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parts = %+v, fault = %d, err = %v; want %+v, %d", got, fault, err, tt.want, tt.fault)
			}
		})
	}
	// Пропорционально количеству: 1 шт. и 3 шт.
	got, _, err := SpreadRevaluation([]LotStock{{Lot: 1, DateTime: 1, Qty: 1}, {Lot: 2, DateTime: 2, Qty: 3}}, 101)
	if err != nil || len(got) != 2 || got[0].Amount != 25 || got[1].Amount != 76 {
		t.Errorf("parts = %+v, err = %v", got, err)
	}
	if _, fault, _ := SpreadRevaluation(nil, 100); fault != LotFaultNoLots {
		t.Errorf("no lots: fault = %d", fault)
	}
	if _, fault, _ := SpreadRevaluation([]LotStock{{Lot: 1, Qty: 0}}, 100); fault != LotFaultNoLots {
		t.Errorf("empty lots: fault = %d", fault)
	}
}

func TestSpreadByQty(t *testing.T) {
	tests := []struct {
		name    string
		total   Amount
		weights []Quantity
		rest    int
		want    []Amount
	}{
		{"remainder to the last", 100, []Quantity{1, 1, 1}, 2, []Amount{33, 33, 34}},
		{"remainder to the first", 100, []Quantity{1, 1, 1}, 0, []Amount{34, 33, 33}},
		{"small total keeps the sign", 2, []Quantity{1, 1, 1, 1}, 3, []Amount{0, 0, 0, 2}},
		{"negative", -2, []Quantity{1, 1, 1, 1}, 3, []Amount{0, 0, 0, -2}},
		{"huge values", math.MaxInt64, []Quantity{math.MaxInt64, math.MaxInt64}, 1, []Amount{math.MaxInt64 / 2, math.MaxInt64/2 + 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SpreadByQty(tt.total, tt.weights, tt.rest)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("shares = %v, err = %v, want %v", got, err, tt.want)
			}
		})
	}
	if _, err := SpreadByQty(1, []Quantity{1, 0}, 0); err == nil {
		t.Error("zero weight must be an error")
	}
}

func TestMulDivRoundOverflow(t *testing.T) {
	if _, err := mulDivRound(math.MaxInt64, 3, 2); !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("err = %v, want overflow", err)
	}
	if got, err := mulDivRound(-3, 1, 2); err != nil || got != -2 {
		t.Errorf("negative half = %d, %v, want -2", got, err)
	}
}

func TestFIFOBackdatedLimit(t *testing.T) {
	h := FIFOKeyHistory{LastMove: 30, LastOutflow: 20}
	tests := []struct {
		name  string
		date  int64
		use   FIFOKeyUse
		limit int64
	}{
		{"outflow after all moves", 30, FIFOKeyUse{Outflow: true}, 0},
		{"outflow before the last receipt", 25, FIFOKeyUse{Outflow: true}, 30},
		{"backdated receipt after the last outflow", 20, FIFOKeyUse{Receipt: true}, 0},
		{"receipt before the last outflow", 19, FIFOKeyUse{Receipt: true}, 20},
		{"both", 10, FIFOKeyUse{Receipt: true, Outflow: true}, 30},
		{"no history", 1, FIFOKeyUse{Receipt: true, Outflow: true}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hist := h
			if tt.name == "no history" {
				hist = FIFOKeyHistory{}
			}
			limit, ok := FIFOBackdatedLimit(tt.date, tt.use, hist)
			if limit != tt.limit || ok != (tt.limit == 0) {
				t.Errorf("limit = %d, ok = %v, want %d", limit, ok, tt.limit)
			}
		})
	}
	v := StockFIFOBackdated(StockKey{Item: 1, Location: 2}, StockNames{Item: "Flour", Location: "MAIN"}, 20260301101500, "DD.MM.YYYY")
	if v.Key != KeyStockFIFOBackdated || v.Field != FieldBatchDateTime || v.Params["date"] != "01.03.2026" ||
		v.Params["item"] != "Flour" || v.Params["location"] != "MAIN" {
		t.Errorf("violation = %+v", v)
	}
}

func TestLotStockDeltas(t *testing.T) {
	avg := goodsLine(0, 100, 1, 1, 2)
	lot := goodsLine(1, 300, 2, 1, 3)
	lot.Lot = 7
	lot2 := goodsLine(2, -100, 2, 1, -1)
	lot2.Lot = 7
	other := goodsLine(3, 50, 2, 1, 1)
	other.Lot = 8
	lines := []PostingLine{avg, lot, lot2, other}
	got, err := StockDeltas(lines, false)
	if err != nil || !reflect.DeepEqual(got, []StockDelta{{StockKey: StockKey{Item: 1, Location: 1}, Qty: 2, Amount: 100}}) {
		t.Errorf("average deltas = %+v, err = %v", got, err)
	}
	lots, err := LotStockDeltas(lines, true)
	want := []LotStockDelta{{StockKey: StockKey{Item: 2, Location: 1}, Lot: 7, Qty: -2, Amount: -200},
		{StockKey: StockKey{Item: 2, Location: 1}, Lot: 8, Qty: -1, Amount: -50}}
	if err != nil || !reflect.DeepEqual(lots, want) {
		t.Errorf("lot deltas = %+v, err = %v", lots, err)
	}
}

func TestLotLines(t *testing.T) {
	base := BatchLineInput{AccountID: 3, AnalyticSetID: 4, LocationID: 5, ItemID: 6, Qty: -15, Amount: -999, Note: "n"}
	parts := []LotPart{{Lot: 1, Qty: 10, Amount: 1000}, {Lot: 2, Qty: 5, Amount: 750}}
	got := LotLines(base, parts, true)
	want := []BatchLineInput{{AccountID: 3, AnalyticSetID: 4, LocationID: 5, ItemID: 6, Qty: -10, Amount: -1000, Note: "n", LotID: 1},
		{AccountID: 3, AnalyticSetID: 4, LocationID: 5, ItemID: 6, Qty: -5, Amount: -750, Note: "n", LotID: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %+v", got)
	}
	if in := LotLines(base, parts[:1], false); in[0].Qty != 10 || in[0].Amount != 1000 || in[0].LotID != 1 {
		t.Errorf("receipt line = %+v", in[0])
	}
}
