package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// contractEnv - JSON-RPC сервер сервиса договоров с моком оболочки.
type contractEnv struct {
	*testEnv
	contract *ContractShellMock
}

func newContractEnv(t *testing.T) *contractEnv {
	t.Helper()
	mock := NewContractShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterContractServiceServer(env.rpc, NewContractService(mock))
	return &contractEnv{testEnv: env, contract: mock}
}

// labelJSON - значение перечисления с названием (вид, состояние, операция).
type labelJSON struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type violationListJSON []struct {
	Field  string            `json:"field"`
	Key    string            `json:"key"`
	Params map[string]string `json:"params"`
}

type contractJSON struct {
	ID           int64 `json:"id,string"`
	Counterparty struct {
		ID       int64  `json:"id,string"`
		FullCode string `json:"full_code"`
	} `json:"counterparty"`
	Kind          labelJSON    `json:"kind"`
	State         labelJSON    `json:"state"`
	Currency      currencyJSON `json:"currency"`
	DateStart     int64        `json:"date_start,string"`
	DateEnd       int64        `json:"date_end,string"`
	Note          string       `json:"note"`
	HasOperations bool         `json:"has_operations"`
}

type contractResultJSON struct {
	Contract   *contractJSON     `json:"contract"`
	Violations violationListJSON `json:"violations"`
	Warnings   violationListJSON `json:"warnings"`
}

type contractBatchJSON struct {
	ID            int64          `json:"id,string"`
	ContractID    int64          `json:"contract_id,string"`
	KindID        string         `json:"kind_id"`
	Currency      currencyJSON   `json:"currency"`
	Operation     labelJSON      `json:"operation"`
	DateTime      int64          `json:"date_time,string"`
	Note          string         `json:"note"`
	Account       accountRefJSON `json:"account"`
	Net           int64          `json:"net,string"`
	LedgerBatchID int64          `json:"ledger_batch_id,string"`
	Posted        bool           `json:"posted"`
	Lines         []struct {
		ID            int64 `json:"id,string"`
		SalaryAccount struct {
			ID        int64  `json:"id,string"`
			Name      string `json:"name"`
			Direction string `json:"direction"`
		} `json:"salary_account"`
		Account      accountRefJSON  `json:"account"`
		Amount       int64           `json:"amount,string"`
		Counterparty *accountRefJSON `json:"counterparty"`
	} `json:"lines"`
}

type contractBatchResultJSON struct {
	Batch      *contractBatchJSON `json:"batch"`
	Violations violationListJSON  `json:"violations"`
}

// storedContract - сохраненный открытый договор с операциями.
func storedContract() ledger.Contract {
	return ledger.Contract{ID: 5, Counterparty: ledger.CounterpartyRef{ID: 2, FullCode: "P~F", Name: "Friend"},
		Kind: ledger.ContractKind{ID: ledger.ContractKindWork, Label: "Work"}, State: ledger.ContractState{ID: ledger.ContractOpen, Label: "Open"},
		Currency: usd, DateStart: 20260101, DateEnd: 20261231, Note: "staff", HasOperations: true}
}

// storedPayout - разнесенная выплата: начисление 1000 и удержание 130 на счетах строк, нетто 870.
func storedPayout() ledger.ContractBatch {
	return ledger.ContractBatch{ID: 9, ContractID: 5, Kind: ledger.ContractKindWork, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpPayout, Label: "Payout"}, DateTime: 20260315123045, Note: "march",
		Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: usd},
		Net:     870, BatchID: 12, Posted: true,
		Lines: []ledger.ContractLine{
			{ID: 21, SalaryAccount: ledger.SalaryAccountRef{ID: 1, Name: "Salary", Direction: ledger.SalaryAccrual},
				Account:      ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 7, FullCode: "4~1", Name: "Income"}, Currency: usd},
				Counterparty: ledger.CounterpartyRef{ID: 2, FullCode: "P~F", Name: "Friend"}, Amount: -1000},
			{ID: 22, SalaryAccount: ledger.SalaryAccountRef{ID: 2, Name: "Tax", Direction: ledger.SalaryDeduction},
				Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 8, FullCode: "5~1", Name: "Tax"}, Currency: usd}, Amount: 130}}}
}

const contractInputJSON = `{"counterparty_id":2,"kind_id":"work","currency_id":"USD","date_start":20260101,"date_end":20261231,"note":"staff"}`

var wantContractInput = ledger.ContractInput{CounterpartyID: 2, Kind: ledger.ContractKindWork, Currency: "USD",
	DateStart: 20260101, DateEnd: 20261231, Note: "staff"}

const payoutInputJSON = `{"date_time":20260315123045,"note":"march","account_id":4,` +
	`"lines":[{"salary_account_id":1,"account_id":7,"amount":1000,"counterparty_id":2},{"salary_account_id":2,"amount":130}]}`

var wantPayoutInput = ledger.ContractPayoutInput{DateTime: 20260315123045, Note: "march", AccountID: 4,
	Lines: []ledger.ContractPayoutLineInput{{SalaryAccountID: 1, AccountID: 7, CounterpartyID: 2, Amount: 1000},
		{SalaryAccountID: 2, Amount: 130}}}

func TestListContractReferences(t *testing.T) {
	env := newContractEnv(t)
	env.contract.ListContractKindsMock.Return([]ledger.ContractKind{{ID: ledger.ContractKindWork, Label: "Work"}}, nil)
	env.contract.ListContractStatesMock.Return([]ledger.ContractState{{ID: ledger.ContractDraft, Label: "Draft"},
		{ID: ledger.ContractOpen, Label: "Open"}, {ID: ledger.ContractClosed, Label: "Closed"}}, nil)
	env.contract.ListContractOperationsMock.Expect(minimock.AnyContext, ledger.ContractKindWork).Return(
		[]ledger.ContractOperation{{ID: ledger.ContractOpOpen, Label: "Open"}, {ID: ledger.ContractOpPayout, Label: "Payout"}}, nil)
	var kinds struct {
		Kinds []labelJSON `json:"kinds"`
	}
	decodeResult(t, env.call(ledgerpb.ContractServiceListContractKindsMethod, `{}`), &kinds)
	if len(kinds.Kinds) != 1 || kinds.Kinds[0] != (labelJSON{"work", "Work"}) {
		t.Errorf("kinds = %+v", kinds)
	}
	var states struct {
		States []labelJSON `json:"states"`
	}
	decodeResult(t, env.call(ledgerpb.ContractServiceListContractStatesMethod, `{}`), &states)
	if len(states.States) != 3 || states.States[2] != (labelJSON{"closed", "Closed"}) {
		t.Errorf("states = %+v", states)
	}
	var ops struct {
		Operations []labelJSON `json:"operations"`
	}
	decodeResult(t, env.call(ledgerpb.ContractServiceListContractOperationsMethod, `{"kind_id":"work"}`), &ops)
	if len(ops.Operations) != 2 || ops.Operations[1] != (labelJSON{"payout", "Payout"}) {
		t.Errorf("operations = %+v", ops)
	}
}

func TestListContracts(t *testing.T) {
	env := newContractEnv(t)
	env.contract.ListContractsMock.Expect(minimock.AnyContext, ledger.ContractFilter{Number: "5", Kind: ledger.ContractKindWork,
		State: ledger.ContractOpen, Counterparty: 2}).Return([]ledger.Contract{storedContract()}, nil)
	var got struct {
		Contracts []contractJSON `json:"contracts"`
	}
	decodeResult(t, env.call(ledgerpb.ContractServiceListContractsMethod,
		`{"number":"5","kind_id":"work","state_id":"open","counterparty_id":2}`), &got)
	if len(got.Contracts) != 1 {
		t.Fatalf("list = %+v", got)
	}
	c := got.Contracts[0]
	if c.ID != 5 || c.Counterparty.ID != 2 || c.Counterparty.FullCode != "P~F" || c.Kind != (labelJSON{"work", "Work"}) ||
		c.State != (labelJSON{"open", "Open"}) || c.Currency.ID != "USD" || c.DateStart != 20260101 || c.DateEnd != 20261231 ||
		c.Note != "staff" || !c.HasOperations {
		t.Errorf("contract = %+v", c)
	}
}

func TestGetContract(t *testing.T) {
	env := newContractEnv(t)
	env.contract.GetContractMock.Expect(minimock.AnyContext, 5).Return(storedContract(), nil)
	var got contractJSON
	decodeResult(t, env.call(ledgerpb.ContractServiceGetContractMethod, `{"id":5}`), &got)
	if got.ID != 5 || got.State.ID != "open" {
		t.Errorf("contract = %+v", got)
	}
}

func decodeContractResult(t *testing.T, resp rpcResponse) contractResultJSON {
	t.Helper()
	var got contractResultJSON
	decodeResult(t, resp, &got)
	return got
}

func TestCreateAndUpdateContractConvertRequest(t *testing.T) {
	env := newContractEnv(t)
	env.contract.CreateContractMock.Expect(minimock.AnyContext, wantContractInput, nil, false).Return(storedContract(), nil, nil)
	got := decodeContractResult(t, env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":`+contractInputJSON+`}`))
	if got.Contract == nil || got.Contract.ID != 5 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	env.contract.UpdateContractMock.Expect(minimock.AnyContext, 5, wantContractInput, true).Return(storedContract(), nil, nil)
	got = decodeContractResult(t, env.call(ledgerpb.ContractServiceUpdateContractMethod,
		`{"id":5,"contract":`+contractInputJSON+`,"confirm_warnings":true}`))
	if got.Contract == nil || got.Contract.ID != 5 {
		t.Errorf("update = %+v", got)
	}
	for _, method := range []string{ledgerpb.ContractServiceCreateContractMethod, ledgerpb.ContractServiceUpdateContractMethod} {
		resp := env.call(method, `{"id":5}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
			t.Errorf("%s without contract: %+v", method, resp.Error)
		}
	}
}

// Начальный взнос вклада передается оболочке вместе с договором.
func TestCreateContractPassesDepositStart(t *testing.T) {
	env := newContractEnv(t)
	start := &ledger.ContractDepositStartInput{Amount: 150000, AccountID: 12, Note: "initial"}
	env.contract.CreateContractMock.Expect(minimock.AnyContext, wantContractInput, start, true).Return(storedContract(), nil, nil)
	got := decodeContractResult(t, env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":`+contractInputJSON+
		`,"deposit_start":{"amount":"150000","account_id":"12","note":"initial"},"confirm_warnings":true}`))
	if got.Contract == nil || got.Contract.ID != 5 || len(got.Violations) != 0 {
		t.Errorf("create with deposit start = %+v", got)
	}
}

func TestContractViolationsAreReturnedInResult(t *testing.T) {
	env := newContractEnv(t)
	env.contract.CreateContractMock.Return(ledger.Contract{}, []ledger.Violation{ledger.ContractCounterpartyRequired(), ledger.ContractDatesOrder()}, nil)
	got := decodeContractResult(t, env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":`+contractInputJSON+`}`))
	if got.Contract != nil || len(got.Violations) != 1 || got.Violations[0].Field != "counterparty_id" ||
		got.Violations[0].Key != "error.contract_counterparty_required" || len(got.Warnings) != 1 ||
		got.Warnings[0].Key != "error.contract_dates_order" {
		t.Errorf("create violations = %+v", got)
	}
}

// Предупреждения: не подтверждены - договора в ответе нет, подтверждены - договор сохранен, предупреждения для сведения.
func TestContractWarningsAreReturnedSeparately(t *testing.T) {
	env := newContractEnv(t)
	warning := ledger.ContractLoanAccountKindInvalid(7)
	env.contract.CreateContractMock.When(minimock.AnyContext, wantContractInput, nil, false).Then(ledger.Contract{}, []ledger.Violation{warning}, nil)
	env.contract.CreateContractMock.When(minimock.AnyContext, wantContractInput, nil, true).Then(storedContract(), []ledger.Violation{warning}, nil)
	got := decodeContractResult(t, env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":`+contractInputJSON+`}`))
	if got.Contract != nil || len(got.Violations) != 0 || len(got.Warnings) != 1 || got.Warnings[0].Field != "loan.loan_account_id" ||
		got.Warnings[0].Key != ledger.KeyContractLoanAccountKind {
		t.Errorf("unconfirmed = %+v", got)
	}
	got = decodeContractResult(t, env.call(ledgerpb.ContractServiceCreateContractMethod,
		`{"contract":`+contractInputJSON+`,"confirm_warnings":true}`))
	if got.Contract == nil || got.Contract.ID != 5 || len(got.Violations) != 0 || len(got.Warnings) != 1 {
		t.Errorf("confirmed = %+v", got)
	}
}

func TestDeleteContract(t *testing.T) {
	env := newContractEnv(t)
	env.contract.DeleteContractMock.Expect(minimock.AnyContext, 5).Return(nil, nil)
	resp := env.call(ledgerpb.ContractServiceDeleteContractMethod, `{"id":5}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Errorf("delete: %s, %+v", resp.Result, resp.Error)
	}
	env.contract.DeleteContractMock.Expect(minimock.AnyContext, 6).Return([]ledger.Violation{ledger.ContractHasOperations(ledger.FieldContractID, 6)}, nil)
	resp = env.call(ledgerpb.ContractServiceDeleteContractMethod, `{"id":6}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.contract_has_operations") {
		t.Errorf("delete with operations: %s, %+v", resp.Result, resp.Error)
	}
}

func TestListAndGetContractBatches(t *testing.T) {
	env := newContractEnv(t)
	history := ledger.ContractBatch{ID: 8, ContractID: 5, Kind: ledger.ContractKindWork, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpOpen, Label: "Open"}, DateTime: 20260101000000}
	env.contract.ListContractBatchesMock.Expect(minimock.AnyContext, ledger.ContractBatchFilter{Contract: 5, Number: "9"}).
		Return([]ledger.ContractBatch{storedPayout(), history}, nil)
	env.contract.GetContractBatchMock.Expect(minimock.AnyContext, 9).Return(storedPayout(), nil)
	var list struct {
		Batches []contractBatchJSON `json:"batches"`
	}
	decodeResult(t, env.call(ledgerpb.ContractServiceListContractBatchesMethod, `{"contract_id":5,"number":"9"}`), &list)
	if len(list.Batches) != 2 {
		t.Fatalf("list = %+v", list)
	}
	p := list.Batches[0]
	if p.ID != 9 || p.ContractID != 5 || p.KindID != "work" || p.Currency.ID != "USD" || p.Operation != (labelJSON{"payout", "Payout"}) ||
		p.DateTime != 20260315123045 || p.Note != "march" || p.Account != (accountRefJSON{4, "1~20", "Bank"}) || p.Net != 870 ||
		p.LedgerBatchID != 12 || !p.Posted || len(p.Lines) != 2 {
		t.Errorf("payout = %+v", p)
	}
	l := p.Lines[0]
	if l.ID != 21 || l.SalaryAccount.ID != 1 || l.SalaryAccount.Name != "Salary" || l.SalaryAccount.Direction != "SALARY_DIRECTION_ACCRUAL" ||
		l.Account.ID != 7 || l.Amount != -1000 || l.Counterparty == nil || *l.Counterparty != (accountRefJSON{2, "P~F", "Friend"}) {
		t.Errorf("accrual line = %+v", l)
	}
	if l = p.Lines[1]; l.SalaryAccount.Direction != "SALARY_DIRECTION_DEDUCTION" || l.Amount != 130 || l.Counterparty != nil {
		t.Errorf("deduction line = %+v", l)
	}
	h := list.Batches[1]
	if h.Operation.ID != "open" || h.Account.ID != 0 || h.Posted || h.Net != 0 || len(h.Lines) != 0 {
		t.Errorf("history = %+v", h)
	}
	var one contractBatchJSON
	decodeResult(t, env.call(ledgerpb.ContractServiceGetContractBatchMethod, `{"id":9}`), &one)
	if one.ID != 9 || len(one.Lines) != 2 {
		t.Errorf("get = %+v", one)
	}
}

func decodeContractBatchResult(t *testing.T, resp rpcResponse) contractBatchResultJSON {
	t.Helper()
	var got contractBatchResultJSON
	decodeResult(t, resp, &got)
	return got
}

func TestCreateAndUpdatePayoutConvertRequest(t *testing.T) {
	env := newContractEnv(t)
	create := wantPayoutInput
	create.ContractID = 5
	env.contract.CreatePayoutMock.Expect(minimock.AnyContext, create).Return(storedPayout(), nil, nil)
	got := decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceCreatePayoutMethod, `{"contract_id":5,"payout":`+payoutInputJSON+`}`))
	if got.Batch == nil || got.Batch.ID != 9 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	env.contract.UpdatePayoutMock.Expect(minimock.AnyContext, 9, wantPayoutInput).Return(storedPayout(), nil, nil)
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceUpdatePayoutMethod, `{"id":9,"payout":`+payoutInputJSON+`}`))
	if got.Batch == nil || got.Batch.ID != 9 {
		t.Errorf("update = %+v", got)
	}
	for _, method := range []string{ledgerpb.ContractServiceCreatePayoutMethod, ledgerpb.ContractServiceUpdatePayoutMethod} {
		resp := env.call(method, `{"id":9,"contract_id":5}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
			t.Errorf("%s without payout: %+v", method, resp.Error)
		}
	}
}

func TestPayoutViolationsAreReturnedInResult(t *testing.T) {
	env := newContractEnv(t)
	post := ledger.ContractNetNotPositive(-5)
	post.Params = map[string]string{ledger.ParamContractField: "lines"}
	env.contract.CreatePayoutMock.Return(ledger.ContractBatch{}, []ledger.Violation{ledger.ContractLineAmountInvalid(1, 0)}, nil)
	env.contract.PostContractBatchMock.Expect(minimock.AnyContext, 9).Return(ledger.ContractBatch{}, []ledger.Violation{post}, nil)
	env.contract.UnpostContractBatchMock.Expect(minimock.AnyContext, 9).Return(ledger.ContractBatch{}, []ledger.Violation{ledger.ContractNotPosted(9)}, nil)
	got := decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceCreatePayoutMethod, `{"contract_id":5,"payout":`+payoutInputJSON+`}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Field != "lines[1].amount" ||
		got.Violations[0].Key != "error.contract_line_amount_invalid" {
		t.Errorf("create violations = %+v", got)
	}
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServicePostContractBatchMethod, `{"id":9}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.contract_net_not_positive" ||
		got.Violations[0].Params["contract_field"] != "lines" {
		t.Errorf("post violations = %+v", got)
	}
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceUnpostContractBatchMethod, `{"id":9}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Field != "id" || got.Violations[0].Key != "error.contract_not_posted" {
		t.Errorf("unpost violations = %+v", got)
	}
}

func TestPostUnpostDeleteContractBatch(t *testing.T) {
	env := newContractEnv(t)
	posted := storedPayout()
	env.contract.PostContractBatchMock.Expect(minimock.AnyContext, 9).Return(posted, nil, nil)
	got := decodeContractBatchResult(t, env.call(ledgerpb.ContractServicePostContractBatchMethod, `{"id":9}`))
	if got.Batch == nil || !got.Batch.Posted || got.Batch.LedgerBatchID != 12 || len(got.Violations) != 0 {
		t.Errorf("post = %+v", got)
	}
	posted.Posted, posted.BatchID = false, 0
	env.contract.UnpostContractBatchMock.Expect(minimock.AnyContext, 9).Return(posted, nil, nil)
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceUnpostContractBatchMethod, `{"id":9}`))
	if got.Batch == nil || got.Batch.Posted || got.Batch.LedgerBatchID != 0 {
		t.Errorf("unpost = %+v", got)
	}
	env.contract.DeleteContractBatchMock.Expect(minimock.AnyContext, 9).Return(nil, nil)
	resp := env.call(ledgerpb.ContractServiceDeleteContractBatchMethod, `{"id":9}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Errorf("delete: %s, %+v", resp.Result, resp.Error)
	}
	env.contract.DeleteContractBatchMock.Expect(minimock.AnyContext, 10).Return([]ledger.Violation{ledger.ContractPosted(10)}, nil)
	resp = env.call(ledgerpb.ContractServiceDeleteContractBatchMethod, `{"id":10}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.contract_posted") {
		t.Errorf("delete posted: %s, %+v", resp.Result, resp.Error)
	}
}

// Открытие и закрытие: запросы переводятся в доменные значения (операция, момент, примечание), нарушения возвращаются в ответе.
func TestCreateAndUpdateStateOperation(t *testing.T) {
	env := newContractEnv(t)
	opening := ledger.ContractBatch{ID: 8, ContractID: 5, Kind: ledger.ContractKindWork, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpOpen, Label: "Open"}, DateTime: 20260315123045, Note: "go"}
	env.contract.CreateStateOperationMock.Expect(minimock.AnyContext, ledger.ContractStateOperationInput{ContractID: 5,
		Operation: ledger.ContractOpOpen, DateTime: 20260315123045, Note: "go"}).Return(opening, nil, nil)
	got := decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceCreateStateOperationMethod,
		`{"contract_id":5,"operation_id":"open","date_time":20260315123045,"note":"go"}`))
	if got.Batch == nil || got.Batch.ID != 8 || got.Batch.Operation != (labelJSON{"open", "Open"}) || got.Batch.Posted ||
		got.Batch.LedgerBatchID != 0 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	// ContractID и Operation при изменении не передаются: изменяются только момент и примечание.
	env.contract.UpdateStateOperationMock.Expect(minimock.AnyContext, 8, ledger.ContractStateOperationInput{DateTime: 20260316000000, Note: "late"}).
		Return(opening, nil, nil)
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceUpdateStateOperationMethod,
		`{"id":8,"date_time":20260316000000,"note":"late","operation_id":"close"}`))
	if got.Batch == nil || got.Batch.ID != 8 {
		t.Errorf("update = %+v", got)
	}
	env.contract.CreateStateOperationMock.Expect(minimock.AnyContext, ledger.ContractStateOperationInput{ContractID: 5,
		Operation: ledger.ContractOpPayout}).Return(ledger.ContractBatch{},
		[]ledger.Violation{ledger.ContractNotStateOperation(ledger.FieldContractOperation, ledger.ContractOpPayout)}, nil)
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceCreateStateOperationMethod, `{"contract_id":5,"operation_id":"payout"}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Field != "operation_id" ||
		got.Violations[0].Key != "error.contract_not_state_operation" {
		t.Errorf("create violations = %+v", got)
	}
	env.contract.UpdateStateOperationMock.Expect(minimock.AnyContext, 9, ledger.ContractStateOperationInput{}).
		Return(ledger.ContractBatch{}, []ledger.Violation{ledger.ContractPosted(9)}, nil)
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceUpdateStateOperationMethod, `{"id":9}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.contract_posted" {
		t.Errorf("update violations = %+v", got)
	}
}

// Проведение и отмена проведения открытия и закрытия: нарушения состояния договора возвращаются в ответе.
func TestPostUnpostStateOperationViolations(t *testing.T) {
	env := newContractEnv(t)
	posted := ledger.ContractBatch{ID: 8, ContractID: 5, Kind: ledger.ContractKindWork, Currency: usd, Posted: true,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpClose, Label: "Close"}}
	env.contract.PostContractBatchMock.Expect(minimock.AnyContext, 8).Return(posted, nil, nil)
	got := decodeContractBatchResult(t, env.call(ledgerpb.ContractServicePostContractBatchMethod, `{"id":8}`))
	if got.Batch == nil || !got.Batch.Posted || got.Batch.LedgerBatchID != 0 || got.Batch.Operation.ID != "close" {
		t.Errorf("post = %+v", got)
	}
	env.contract.UnpostContractBatchMock.Expect(minimock.AnyContext, 7).Return(ledger.ContractBatch{},
		[]ledger.Violation{ledger.ContractHasPostedOperations(5)}, nil)
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServiceUnpostContractBatchMethod, `{"id":7}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.contract_has_posted_operations" {
		t.Errorf("unpost violations = %+v", got)
	}
	env.contract.PostContractBatchMock.Expect(minimock.AnyContext, 6).Return(ledger.ContractBatch{},
		[]ledger.Violation{ledger.ContractNotDraft(5)}, nil)
	got = decodeContractBatchResult(t, env.call(ledgerpb.ContractServicePostContractBatchMethod, `{"id":6}`))
	if got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.contract_not_draft" {
		t.Errorf("post violations = %+v", got)
	}
}

func TestContractErrors(t *testing.T) {
	env := newContractEnv(t)
	m := env.contract
	m.ListContractKindsMock.Return(nil, database.ErrNoDatabase)
	m.ListContractStatesMock.Return(nil, database.ErrNoDatabase)
	m.ListContractOperationsMock.Return(nil, database.ErrNoDatabase)
	m.ListContractsMock.Return(nil, database.ErrNoDatabase)
	m.GetContractMock.Return(ledger.Contract{}, database.ErrNoDatabase)
	m.CreateContractMock.Return(ledger.Contract{}, nil, database.ErrNoDatabase)
	m.UpdateContractMock.Return(ledger.Contract{}, nil, database.ErrNoDatabase)
	m.DeleteContractMock.Return(nil, database.ErrNoDatabase)
	m.ListContractBatchesMock.Return(nil, database.ErrNoDatabase)
	m.GetContractBatchMock.Return(ledger.ContractBatch{}, database.ErrNoDatabase)
	m.CreatePayoutMock.Return(ledger.ContractBatch{}, nil, database.ErrNoDatabase)
	m.UpdatePayoutMock.Return(ledger.ContractBatch{}, nil, database.ErrNoDatabase)
	m.CreateStateOperationMock.Return(ledger.ContractBatch{}, nil, database.ErrNoDatabase)
	m.UpdateStateOperationMock.Return(ledger.ContractBatch{}, nil, database.ErrNoDatabase)
	m.DeleteContractBatchMock.Return(nil, database.ErrNoDatabase)
	m.PostContractBatchMock.Return(ledger.ContractBatch{}, nil, database.ErrNoDatabase)
	m.UnpostContractBatchMock.Return(ledger.ContractBatch{}, nil, database.ErrNoDatabase)
	for _, method := range []string{ledgerpb.ContractServiceListContractKindsMethod, ledgerpb.ContractServiceListContractStatesMethod,
		ledgerpb.ContractServiceListContractOperationsMethod, ledgerpb.ContractServiceListContractsMethod, ledgerpb.ContractServiceGetContractMethod,
		ledgerpb.ContractServiceCreateContractMethod, ledgerpb.ContractServiceUpdateContractMethod, ledgerpb.ContractServiceDeleteContractMethod,
		ledgerpb.ContractServiceCreateStateOperationMethod, ledgerpb.ContractServiceUpdateStateOperationMethod,
		ledgerpb.ContractServiceListContractBatchesMethod,
		ledgerpb.ContractServiceGetContractBatchMethod, ledgerpb.ContractServiceCreatePayoutMethod, ledgerpb.ContractServiceUpdatePayoutMethod,
		ledgerpb.ContractServiceDeleteContractBatchMethod, ledgerpb.ContractServicePostContractBatchMethod, ledgerpb.ContractServiceUnpostContractBatchMethod} {
		resp := env.call(method, `{"id":5,"contract":{},"payout":{}}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}
