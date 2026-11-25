package ledger

import (
	"reflect"
	"testing"
)

func TestContractEnums(t *testing.T) {
	if !ContractKindWork.AllowsOperation(ContractOpPayout) || ContractKindID("x").AllowsOperation(ContractOpOpen) {
		t.Error("kind operations are wrong")
	}
	if got := ContractKindWork.NameKey(); got != "contract_kind.work" {
		t.Errorf("kind key = %q", got)
	}
	if got := ContractClosed.NameKey(); got != "contract_state.closed" {
		t.Errorf("state key = %q", got)
	}
	if got := ContractOpPayout.NameKey(); got != "contract_operation.payout" {
		t.Errorf("operation key = %q", got)
	}
	if ContractWorkPayout != "contract_work_payout" || !ContractWorkPayout.IsAuto() || ContractWorkPayout.NameKey() != "operation.contract_work_payout" {
		t.Errorf("ledger operation = %q", ContractWorkPayout)
	}
	for op, want := range map[ContractOperationID][3]any{
		ContractOpOpen:   {ContractDraft, ContractOpen, true},
		ContractOpClose:  {ContractOpen, ContractClosed, true},
		ContractOpPayout: {ContractStateID(""), ContractStateID(""), false},
	} {
		from, to, ok := op.Transition()
		if from != want[0] || to != want[1] || ok != want[2] {
			t.Errorf("transition of %s = %q, %q, %v", op, from, to, ok)
		}
	}
	if !ContractOpOpen.IsStateOperation() || !ContractOpClose.IsStateOperation() || ContractOpPayout.IsStateOperation() {
		t.Error("state operations are wrong")
	}
	if SalaryAccrual.SignedAmount(10) != -10 || SalaryDeduction.SignedAmount(10) != 10 {
		t.Error("signed amounts are wrong")
	}
	if !SalaryAccrual.Valid() || SalaryDirection("x").Valid() {
		t.Error("direction validity is wrong")
	}
	if (ContractLine{Amount: -7}).Positive() != 7 || (ContractLine{Amount: 7}).Positive() != 7 {
		t.Error("positive amount is wrong")
	}
}

func contractKeys(vs []Violation) []string {
	var res []string
	for _, v := range vs {
		res = append(res, v.Field+"="+v.Key)
	}
	return res
}

func TestContractInputViolations(t *testing.T) {
	ok := ContractInput{CounterpartyID: 1, Kind: ContractKindWork, Currency: "USD", DateStart: 20260101, DateEnd: 20260131}
	if vs := ContractInputViolations(ok); len(vs) != 0 {
		t.Errorf("valid input: %v", vs)
	}
	tests := []struct {
		name string
		edit func(*ContractInput)
		want []string
	}{
		{"empty", func(in *ContractInput) { *in = ContractInput{} },
			[]string{"counterparty_id=error.contract_counterparty_required", "kind_id=error.contract_kind_required",
				"currency_id=error.contract_currency_required"}},
		{"bad dates", func(in *ContractInput) { in.DateStart, in.DateEnd = 20261301, 20260230 },
			[]string{"date_start=error.contract_date_invalid", "date_end=error.contract_date_invalid"}},
		{"order", func(in *ContractInput) { in.DateStart, in.DateEnd = 20260201, 20260131 },
			[]string{"date_end=error.contract_dates_order"}},
		{"open ended", func(in *ContractInput) { in.DateStart, in.DateEnd = 0, 20260131 }, nil},
	}
	for _, tt := range tests {
		in := ok
		tt.edit(&in)
		if got := contractKeys(ContractInputViolations(in)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: violations = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestContractPayoutInputViolations(t *testing.T) {
	in := ContractPayoutInput{DateTime: 20260101120000, Lines: []ContractPayoutLineInput{{SalaryAccountID: 1, Amount: 5}}}
	if vs := ContractPayoutInputViolations(in); len(vs) != 0 {
		t.Errorf("valid input: %v", vs)
	}
	in = ContractPayoutInput{DateTime: 5, Lines: []ContractPayoutLineInput{{Amount: 5}, {SalaryAccountID: 1, Amount: 0},
		{SalaryAccountID: 1, Amount: -3}}}
	want := []string{"date_time=error.contract_date_invalid", "lines[0].salary_account_id=error.contract_line_salary_account_required",
		"lines[1].amount=error.contract_line_amount_invalid", "lines[2].amount=error.contract_line_amount_invalid"}
	if got := contractKeys(ContractPayoutInputViolations(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestSalaryAccountInputViolations(t *testing.T) {
	if vs := SalaryAccountInputViolations(SalaryAccountInput{Name: "x", AccountID: 1, Direction: SalaryAccrual}); len(vs) != 0 {
		t.Errorf("valid input: %v", vs)
	}
	want := []string{"name=error.contract_salary_account_name_required", "account_id=error.contract_salary_account_account_required",
		"direction=error.contract_salary_account_direction_invalid"}
	if got := contractKeys(SalaryAccountInputViolations(SalaryAccountInput{Name: "  "})); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func payoutFixture() (Contract, ContractBatch) {
	cur := Currency{ID: "USD", Denom: 100}
	acc := func(id AccountID) InventAccount { return InventAccount{AccountRef: AccountRef{ID: id}, Currency: cur} }
	c := Contract{ID: 1, Counterparty: CounterpartyRef{ID: 7}, State: ContractState{ID: ContractOpen}, Currency: cur}
	b := ContractBatch{ID: 3, ContractID: 1, Account: acc(9), Lines: []ContractLine{
		{Account: acc(10), Amount: -1000}, {Account: acc(11), Amount: -200}, {Account: acc(12), Amount: 300}}}
	return c, b
}

func TestContractPayoutNetAndLines(t *testing.T) {
	c, b := payoutFixture()
	net, vs := ContractPayoutPostViolations(c, b)
	if len(vs) != 0 || net != 900 {
		t.Fatalf("net = %d, violations = %v, want 900 and none", net, vs)
	}
	// Контрагент строки (если задан) - в проводку счета с признаком; без признака - пусто; пустой контрагент строки -
	// контрагент договора; счет выплаты - контрагент договора, если у счета есть признак.
	b.Lines[0].Counterparty = CounterpartyRef{ID: 21}
	b.Lines[2].Counterparty = CounterpartyRef{ID: 22}
	lines := ContractPayoutLines(c, b, net, map[AccountID]bool{10: true, 11: true, 9: true})
	want := []BatchLineInput{{AccountID: 10, Amount: -1000, CounterpartyID: 21}, {AccountID: 11, Amount: -200, CounterpartyID: 7},
		{AccountID: 12, Amount: 300}, {AccountID: 9, Amount: 900, CounterpartyID: 7}}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %+v, want %+v", lines, want)
	}
	if lines = ContractPayoutLines(c, b, net, nil); lines[0].CounterpartyID != 0 || lines[3].CounterpartyID != 0 {
		t.Errorf("counterparties without the account flag: %+v", lines)
	}
	var sum Amount
	for _, l := range lines {
		sum += l.Amount
	}
	if sum != 0 {
		t.Errorf("entries are unbalanced: %d", sum)
	}
}

func TestContractPayoutPostViolations(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Contract, *ContractBatch)
		want []string
	}{
		{"contract closed", func(c *Contract, _ *ContractBatch) { c.State.ID = ContractClosed }, []string{"id=error.contract_not_open"}},
		{"no lines", func(_ *Contract, b *ContractBatch) { b.Lines = nil }, []string{"lines=error.contract_lines_required"}},
		{"no payout account", func(_ *Contract, b *ContractBatch) { b.Account = InventAccount{} },
			[]string{"account_id=error.contract_account_required"}},
		{"payout currency", func(_ *Contract, b *ContractBatch) { b.Account.Currency.ID = "EUR" },
			[]string{"account_id=error.contract_account_currency_mismatch"}},
		{"line without account", func(_ *Contract, b *ContractBatch) { b.Lines[1].Account = InventAccount{} },
			[]string{"lines[1].account_id=error.contract_line_account_required"}},
		{"no accrual", func(_ *Contract, b *ContractBatch) { b.Lines = []ContractLine{{Account: b.Account, Amount: 300}} },
			[]string{"lines=error.contract_accrual_required", "lines=error.contract_net_not_positive"}},
		{"net zero", func(_ *Contract, b *ContractBatch) { b.Lines[2].Amount = 1200 },
			[]string{"lines=error.contract_net_not_positive"}},
	}
	for _, tt := range tests {
		c, b := payoutFixture()
		tt.edit(&c, &b)
		_, vs := ContractPayoutPostViolations(c, b)
		if got := contractKeys(vs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: violations = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestContractFieldOf(t *testing.T) {
	_, b := payoutFixture()
	for field, want := range map[string]string{"lines[1].account_id": "lines[1].account_id", "lines[0].amount": "lines[0].amount",
		"lines[3].account_id": "account_id", "lines[9].account_id": "", "lines": "", "x": "", "lines[x].amount": ""} {
		if got := ContractFieldOf(Violation{Field: field}, b); got != want {
			t.Errorf("field of %q = %q, want %q", field, got, want)
		}
	}
}

func TestValidDate(t *testing.T) {
	for v, want := range map[int64]bool{20260131: true, 20240229: true, 20250229: false, 20261301: false, 0: false, 2026013: false} {
		if got := ValidDate(v); got != want {
			t.Errorf("ValidDate(%d) = %v, want %v", v, got, want)
		}
	}
}

func TestContractStateOperationInputViolations(t *testing.T) {
	if vs := ContractStateOperationInputViolations(ContractStateOperationInput{DateTime: 20260101120000}); len(vs) != 0 {
		t.Errorf("valid input: %v", vs)
	}
	got := contractKeys(ContractStateOperationInputViolations(ContractStateOperationInput{DateTime: 5}))
	if want := []string{"date_time=error.contract_date_invalid"}; !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if got := ContractNotStateOperation(FieldContractOperation, ContractOpPayout); got.Key != KeyContractNotStateOperation ||
		got.Params["operation_id"] != "payout" || got.Field != "operation_id" {
		t.Errorf("not a state operation = %+v", got)
	}
}
