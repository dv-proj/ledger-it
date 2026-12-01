package ledger

import (
	"fmt"
	"reflect"
	"testing"
)

// Роли строк журнала для партий FIFO: только товары FIFO; расход у списания и недостачи, переоценка у корректировки с
// qty = 0, перенос у перемещения; приход и строки со средней партий не берут; обнуление расчетных сумм.
func TestInventLotUses(t *testing.T) {
	goods := func(id ItemID, qty Quantity, amount Amount) InventLine {
		return InventLine{Item: LineItem{ID: id, Type: ItemType{ID: ItemTypeItem}}, Qty: qty, Amount: amount}
	}
	fifo := map[ItemID]bool{1: true}
	j := InventJournal{Operation: InventOperation{ID: InventCorrectionOperation},
		Lines: []InventLine{goods(1, -2, 5), goods(1, 0, 7), goods(1, 3, 9), goods(2, -1, 4), goods(1, 0, 0)}}
	uses := InventLotUses(j, fifo)
	if want := []InventLotUse{InventLotExpense, InventLotRevaluation, InventLotNone, InventLotNone, InventLotNone}; !reflect.DeepEqual(uses, want) {
		t.Errorf("correction uses = %v, want %v", uses, want)
	}
	ClearInventLotAmounts(&j, uses)
	if j.Lines[0].Amount != 0 || j.Lines[1].Amount != 7 || j.Lines[3].Amount != 4 {
		t.Errorf("cleared lines = %+v", j.Lines)
	}
	for op, want := range map[InventOperationID]InventLotUse{InventWriteoffOperation: InventLotExpense,
		InventTransferOperation: InventLotTransfer, InventIncomeOperation: InventLotNone} {
		j = InventJournal{Operation: InventOperation{ID: op}, Lines: []InventLine{goods(1, 2, 5)}}
		if got := InventLotUses(j, fifo); (want == InventLotNone && got != nil) || (want != InventLotNone && got[0] != want) {
			t.Errorf("%s uses = %v, want %v", op, got, want)
		}
	}
	if got := InventLotUses(j, map[ItemID]bool{}); got != nil {
		t.Errorf("average uses = %v, want nil", got)
	}
}

// Списание FIFO с парным счетом во второй валюте: сумма строки - сумма частей, проводки склада - по частям с
// партиями, парная проводка (доля amount_sum) - по частям пропорционально их суммам без потери копеек.
func TestInventEntriesLots(t *testing.T) {
	stock, pair := invAcc(10, "USD"), invAcc(20, "EUR")
	j := pairJournal(InventWriteoffOperation, "USD", stock, pair, 50, iline(5, 4, 0))
	j.Lines[0].Item.Type.ID = ItemTypeItem
	SetInventLineLots(&j, 0, InventLotExpense, []LotPart{{Lot: 1, Qty: 3, Amount: 100}, {Lot: 2, Qty: 1, Amount: 29}})
	if j.Lines[0].Amount != 129 {
		t.Fatalf("line amount = %d, want 129", j.Lines[0].Amount)
	}
	plan, vs := InventPostViolations(j)
	if len(vs) > 0 {
		t.Fatalf("violations: %v", vs)
	}
	var got []string
	for _, e := range InventEntries(j, plan, TradingAccounts{H: 91, X: 92}) {
		got = append(got, formatEntry(e))
	}
	// Парная 50 EUR по частям 100 : 29 -> 38 и 11, остаток округления 1 - наибольшей части; склад - по частям с партиями.
	want := []string{"20:39 l0", "20:11 l0", "10:-100 q-3 lot1 l0", "10:-29 q-1 lot2 l0", "92:-50 l-1", "91:129 l-1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

// formatEntry - проводка журнала как "счет:сумма [q<qty> lot<партия>] l<строка>".
func formatEntry(e InventEntry) string {
	s := fmt.Sprintf("%d:%d", e.AccountID, e.Amount)
	if e.Qty != 0 {
		s += fmt.Sprintf(" q%d", e.Qty)
	}
	if e.LotID != 0 {
		s += fmt.Sprintf(" lot%d", e.LotID)
	}
	return s + fmt.Sprintf(" l%d", e.Line)
}
