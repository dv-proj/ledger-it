package ledger

import (
	"reflect"
	"testing"
)

func TestStoredLinesDropsEmptyKeepsIndexes(t *testing.T) {
	in := BatchInput{Lines: []BatchLineInput{{}, {AccountID: 3}, {Amount: 5}, {}, {AccountID: 4, Amount: -1}}}
	var got []int
	for _, l := range in.StoredLines() {
		got = append(got, l.Index)
	}
	if want := []int{1, 2, 4}; !reflect.DeepEqual(got, want) {
		t.Errorf("indexes = %v, want %v", got, want)
	}
	if n := len((BatchInput{}).StoredLines()); n != 0 {
		t.Errorf("lines = %d, want 0", n)
	}
}

func TestOperationsAndBatchViolations(t *testing.T) {
	if ops := Operations(); !reflect.DeepEqual(ops, []OperationID{"general", "currency_exchange", "invent_income", "invent_transfer", "invent_correction", "invent_writeoff", "purch", "sales", "contract_work_payout", "contract_deposit_topup", "contract_deposit_withdraw", "contract_deposit_interest", "contract_other_payment", "contract_loan_drawdown", "contract_loan_payment", "account_movement", "period_close", "contract_vendor_delivery", "contract_vendor_payment", "contract_vendor_refund"}) ||
		Purch != "purch" || !Purch.IsAuto() || Sales != "sales" || !Sales.IsAuto() ||
		InventCorrection != "invent_correction" || !InventCorrection.IsAuto() ||
		InventTransfer != "invent_transfer" || !InventTransfer.IsAuto() ||
		InventWriteoff != "invent_writeoff" || !InventWriteoff.IsAuto() ||
		InventIncome != "invent_income" || !InventIncome.IsAuto() || CurrencyExchange != "currency_exchange" || General != "general" {
		t.Errorf("operations = %v", ops)
	}
	if got := General.NameKey(); got != "operation.general" {
		t.Errorf("NameKey = %q", got)
	}
	v := UnknownBatchAccount(3, 42)
	if v.Field != "lines[3].account_id" || v.Key != "error.batch_account_unknown" || v.Params["id"] != "42" {
		t.Errorf("violation = %+v", v)
	}
	if v = UnknownBatchOperation("x"); v.Field != "operation_id" || v.Key != "error.batch_operation_unknown" || v.Params["id"] != "x" {
		t.Errorf("violation = %+v", v)
	}
	if v = BatchVirtualAccount(2); v.Field != "lines[2].account_id" || v.Key != "error.batch_virtual_account" {
		t.Errorf("violation = %+v", v)
	}
	if v = InvalidBatchDate(1); v.Field != "date_time" || v.Key != "error.batch_date_invalid" {
		t.Errorf("violation = %+v", v)
	}
}

func TestAutoBatchNotes(t *testing.T) {
	for _, tc := range []struct {
		id   int64
		note string
		want string
	}{
		{7, "", "№7"},
		{7, "delivery", "№7 delivery"},
		{120, "оплата", "№120 оплата"},
	} {
		if got := AutoBatchNotes(tc.id, tc.note); got != tc.want {
			t.Errorf("AutoBatchNotes(%d, %q) = %q, want %q", tc.id, tc.note, got, tc.want)
		}
	}
}

func TestDocNumberFilter(t *testing.T) {
	for in, want := range map[string]string{"": "", "  ": "", " 12 ": "12", "1 2": "1 2", "\t7\n": "7"} {
		if got := DocNumberFilter(in); got != want {
			t.Errorf("DocNumberFilter(%q) = %q, want %q", in, got, want)
		}
	}
}
