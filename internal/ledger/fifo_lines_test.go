package ledger

import (
	"reflect"
	"testing"
)

// fifoTestLine возвращает проводку-ТМЦ номенклатуры 1 на складе 1 по счету 1 (Index - index).
func fifoTestLine(index int, lot LotID, qty Quantity, amount Amount) PostingLine {
	return PostingLine{Index: index, Account: 1, Item: 1, ItemType: ItemTypeItem, Location: 1, Lot: lot, Qty: qty, Amount: amount}
}

// lotFieldKeys возвращает пары "поле: ключ" нарушений.
func lotFieldKeys(vs []Violation) []string {
	res := make([]string, len(vs))
	for i, v := range vs {
		res[i] = v.Field + ": " + v.Key
	}
	return res
}

func TestFIFOLineViolations(t *testing.T) {
	k := StockKey{Item: 1, Location: 1}
	base := FIFOPostInput{Batch: 10, DateTime: 20260310000000, FIFO: map[ItemID]bool{1: true},
		Lots: map[LotID]LotInfo{
			5: {Item: 1, DateTime: 20260301000000, Batch: 3, Posted: true},
			6: {Item: 1, DateTime: 20260320000000, Batch: 4, Posted: true},
			7: {Item: 1, DateTime: 20260301000000, Batch: 8},
			8: {Item: 1, DateTime: 20260310000000, Batch: 10},
			9: {Item: 2, DateTime: 20260301000000, Batch: 3, Posted: true},
		},
		Stocks: map[LotStockKey]StockBalance{{StockKey: k, Lot: 5}: {Qty: 10, Amount: 1000}},
		Names:  map[StockKey]StockNames{k: {Item: "Goods", Location: "MAIN"}}}
	notStock := fifoTestLine(0, 5, -1, -100)
	notStock.Location = 0
	average := fifoTestLine(0, 5, -1, -100)
	average.Item = 3
	tests := []struct {
		name  string
		lines []PostingLine
		want  []string
	}{
		{"ok: outflows of one lot and own receipt with its mirror", []PostingLine{fifoTestLine(0, 5, -4, -400), fifoTestLine(1, 5, -6, -600),
			fifoTestLine(2, 8, 3, 300), fifoTestLine(3, 8, -3, -300)}, []string{}},
		{"noop line without a lot", []PostingLine{fifoTestLine(0, 0, 0, 0)}, []string{}},
		{"outflow without a lot", []PostingLine{fifoTestLine(0, 0, -1, -100)}, []string{"lines[0].item_lot_id: " + KeyItemLotRequired}},
		{"revaluation without a lot", []PostingLine{fifoTestLine(0, 0, 0, 50)}, []string{"lines[0].item_lot_id: " + KeyItemLotRequired}},
		{"receipt without a lot", []PostingLine{fifoTestLine(0, 0, 1, 100)}, []string{"lines[0].item_lot_id: " + KeyItemLotReceiptMissing}},
		{"lot on a line without stock", []PostingLine{notStock}, []string{"lines[0].item_lot_id: " + KeyItemLotNotFIFO}},
		{"lot on an average item", []PostingLine{average}, []string{"lines[0].item_lot_id: " + KeyItemLotNotFIFO}},
		{"lot of another item", []PostingLine{fifoTestLine(0, 9, -1, -100)}, []string{"lines[0].item_lot_id: " + KeyItemLotWrongItem}},
		{"lot after the batch", []PostingLine{fifoTestLine(0, 6, -1, -100)}, []string{"lines[0].item_lot_id: " + KeyItemLotAfterBatch}},
		{"lot of a draft", []PostingLine{fifoTestLine(0, 7, -1, -100)}, []string{"lines[0].item_lot_id: " + KeyItemLotUnposted}},
		{"receipt into a lot of this batch", []PostingLine{fifoTestLine(0, 8, 3, 300)}, []string{}},
		{"receipt into an earlier posted lot", []PostingLine{fifoTestLine(0, 5, 3, 300)}, []string{}},
		{"receipt into a lot after the batch", []PostingLine{fifoTestLine(0, 6, 3, 300)}, []string{"lines[0].item_lot_id: " + KeyItemLotAfterBatch}},
		{"receipt into a lot of a draft", []PostingLine{fifoTestLine(0, 7, 3, 300)}, []string{"lines[0].item_lot_id: " + KeyItemLotUnposted}},
		{"revaluation of a lot of this batch", []PostingLine{fifoTestLine(0, 8, 3, 300), fifoTestLine(1, 8, 0, 10)}, []string{}},
		{"not enough qty in total", []PostingLine{fifoTestLine(0, 5, 1, 100), fifoTestLine(1, 5, -6, -600), fifoTestLine(2, 5, -6, -500)},
			[]string{"lines[1].item_lot_id: " + KeyItemLotInsufficient}},
		{"not enough amount", []PostingLine{fifoTestLine(0, 5, -1, -1001)}, []string{"lines[0].item_lot_id: " + KeyItemLotInsufficient}},
		{"amount without qty", []PostingLine{fifoTestLine(0, 5, -10, -900)}, []string{"lines[0].item_lot_id: " + KeyItemLotAmountWithoutQty}},
		{"revaluation of an empty lot", []PostingLine{fifoTestLine(0, 8, 0, 10)}, []string{"lines[0].item_lot_id: " + KeyItemLotAmountWithoutQty}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := base
			in.Lines = tt.lines
			vs, err := FIFOLineViolations(in)
			if err != nil || !reflect.DeepEqual(lotFieldKeys(vs), tt.want) {
				t.Errorf("violations = %v, err = %v; want %v", lotFieldKeys(vs), err, tt.want)
			}
		})
	}
	in := base
	in.DateFormat = "2006.01.02"
	in.Lines = []PostingLine{fifoTestLine(0, 6, -1, -100)}
	if vs, _ := FIFOLineViolations(in); vs[0].Params[ParamLot] != "6" || vs[0].Params[ParamDate] == "" {
		t.Errorf("after batch params = %v", vs[0].Params)
	}
}

func TestPlanLineLots(t *testing.T) {
	line := func(index int, item ItemID, lot LotID, qty Quantity, amount Amount) IndexedLine {
		return IndexedLine{Index: index, BatchLineInput: BatchLineInput{AccountID: 1, ItemID: item, LocationID: 1, LotID: lot, Qty: qty,
			Amount: amount}}
	}
	lots := map[LotID]LotInfo{5: {Item: 1, Batch: 3, Posted: true}, 6: {Item: 1, Batch: 10}}
	lotsOf := func(p LotPlan) []LotID {
		res := make([]LotID, len(p.Lines))
		for i, l := range p.Lines {
			res[i] = l.LotID
		}
		return res
	}
	tests := []struct {
		name     string
		lines    []IndexedLine
		mode     LotCreation
		lots     []LotID
		newLines []int
		mirrors  map[int]int
	}{
		{"general: stored as entered", []IndexedLine{line(0, 1, 0, 2, 200), line(1, 1, 5, -1, -100), line(2, 1, 6, -1, -100),
			line(3, 1, 0, -2, -200)}, LotsAsEntered, []LotID{0, 5, 6, 0}, nil, map[int]int{}},
		{"create_lots: new lots for receipts only", []IndexedLine{line(0, 1, 0, 4, 800), line(1, 1, 5, 1, 100), line(2, 1, 0, -4, -800),
			line(3, 1, 0, 1, 100), line(4, 1, 0, 0, 50)}, LotsForReceipts, []LotID{0, 5, 0, 0, 0}, []int{0, 3}, map[int]int{}},
		{"document: new lots and mirror", []IndexedLine{line(0, 1, 0, 4, 800), line(1, 1, 0, 1, 100), line(2, 1, 0, -4, -800),
			line(3, 1, 5, -1, -100)}, LotsForDocument, []LotID{0, 0, 0, 5}, []int{0, 1}, map[int]int{2: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fifo := make([]bool, len(tt.lines))
			for i := range fifo {
				fifo[i] = true
			}
			p, vs := PlanLineLots(tt.lines, fifo, lots, tt.mode)
			if len(vs) > 0 || !reflect.DeepEqual(lotsOf(p), tt.lots) || !reflect.DeepEqual(p.New, tt.newLines) ||
				!reflect.DeepEqual(p.Mirror, tt.mirrors) {
				t.Errorf("plan = %v, new %v, mirror %v, vs %v", lotsOf(p), p.New, p.Mirror, vs)
			}
		})
	}
	_, vs := PlanLineLots([]IndexedLine{line(0, 1, 99, -1, -100), line(3, 2, 5, -1, -100), line(4, 0, 5, 0, 0)},
		[]bool{true, true, false}, lots, LotsAsEntered)
	if got := lotFieldKeys(vs); !reflect.DeepEqual(got, []string{"lines[0].item_lot_id: " + KeyItemLotUnknown,
		"lines[3].item_lot_id: " + KeyItemLotWrongItem, "lines[4].item_lot_id: " + KeyItemLotWrongItem}) {
		t.Errorf("violations = %v", got)
	}
	// Документ: приход не FIFO партию не получает.
	if p, vs := PlanLineLots([]IndexedLine{line(0, 1, 0, 1, 100)}, []bool{false}, lots, LotsForDocument); len(vs) > 0 || len(p.New) != 0 {
		t.Errorf("non-FIFO receipt: %+v, %v", p, vs)
	}
}
