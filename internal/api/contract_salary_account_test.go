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

// salaryAccountEnv - JSON-RPC сервер сервиса справочника начислений и удержаний с моком оболочки.
type salaryAccountEnv struct {
	*testEnv
	salary *SalaryAccountShellMock
}

func newSalaryAccountEnv(t *testing.T) *salaryAccountEnv {
	t.Helper()
	mock := NewSalaryAccountShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterContractSalaryAccountServiceServer(env.rpc, NewContractSalaryAccountService(mock))
	return &salaryAccountEnv{testEnv: env, salary: mock}
}

type salaryAccountJSON struct {
	ID        int64          `json:"id,string"`
	Name      string         `json:"name"`
	Account   accountRefJSON `json:"account"`
	Currency  *currencyJSON  `json:"currency"`
	Direction string         `json:"direction"`
	InUse     bool           `json:"in_use"`
	// Counterparty - контрагент по умолчанию; nil - не задан.
	Counterparty *accountRefJSON `json:"counterparty"`
}

type salaryAccountResultJSON struct {
	SalaryAccount *salaryAccountJSON `json:"salary_account"`
	Violations    violationListJSON  `json:"violations"`
}

func storedSalaryAccount() ledger.SalaryAccount {
	return ledger.SalaryAccount{ID: 3, Name: "Salary", Direction: ledger.SalaryAccrual, InUse: true,
		Counterparty: ledger.CounterpartyRef{ID: 2, FullCode: "P~F", Name: "Friend"},
		Account:      ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 7, FullCode: "4~1", Name: "Income"}, Currency: usd}}
}

const salaryAccountInputJSON = `{"name":"Salary","account_id":7,"direction":"SALARY_DIRECTION_ACCRUAL","counterparty_id":2}`

var wantSalaryAccountInput = ledger.SalaryAccountInput{Name: "Salary", AccountID: 7, Direction: ledger.SalaryAccrual, CounterpartyID: 2}

func decodeSalaryAccountResult(t *testing.T, resp rpcResponse) salaryAccountResultJSON {
	t.Helper()
	var got salaryAccountResultJSON
	decodeResult(t, resp, &got)
	return got
}

func TestListAndGetSalaryAccounts(t *testing.T) {
	env := newSalaryAccountEnv(t)
	tax := ledger.SalaryAccount{ID: 4, Name: "Tax", Direction: ledger.SalaryDeduction}
	env.salary.ListSalaryAccountsMock.Return([]ledger.SalaryAccount{storedSalaryAccount(), tax}, nil)
	env.salary.GetSalaryAccountMock.Expect(minimock.AnyContext, 3).Return(storedSalaryAccount(), nil)
	var list struct {
		SalaryAccounts []salaryAccountJSON `json:"salary_accounts"`
	}
	decodeResult(t, env.call(ledgerpb.ContractSalaryAccountServiceListSalaryAccountsMethod, `{}`), &list)
	if len(list.SalaryAccounts) != 2 {
		t.Fatalf("list = %+v", list)
	}
	a := list.SalaryAccounts[0]
	if a.ID != 3 || a.Name != "Salary" || a.Account != (accountRefJSON{7, "4~1", "Income"}) || a.Currency == nil || a.Currency.ID != "USD" ||
		a.Direction != "SALARY_DIRECTION_ACCRUAL" || !a.InUse || a.Counterparty == nil || *a.Counterparty != (accountRefJSON{2, "P~F", "Friend"}) {
		t.Errorf("accrual = %+v", a)
	}
	if b := list.SalaryAccounts[1]; b.Direction != "SALARY_DIRECTION_DEDUCTION" || b.Account.ID != 0 || b.Currency != nil || b.InUse || b.Counterparty != nil {
		t.Errorf("deduction = %+v", b)
	}
	var one salaryAccountJSON
	decodeResult(t, env.call(ledgerpb.ContractSalaryAccountServiceGetSalaryAccountMethod, `{"id":3}`), &one)
	if one.ID != 3 || one.Name != "Salary" {
		t.Errorf("get = %+v", one)
	}
}

func TestCreateAndUpdateSalaryAccountConvertRequest(t *testing.T) {
	env := newSalaryAccountEnv(t)
	env.salary.CreateSalaryAccountMock.Expect(minimock.AnyContext, wantSalaryAccountInput).Return(storedSalaryAccount(), nil, nil)
	got := decodeSalaryAccountResult(t, env.call(ledgerpb.ContractSalaryAccountServiceCreateSalaryAccountMethod, salaryAccountInputJSON))
	if got.SalaryAccount == nil || got.SalaryAccount.ID != 3 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	deduction := ledger.SalaryAccountInput{Name: "Tax", AccountID: 8, Direction: ledger.SalaryDeduction}
	env.salary.UpdateSalaryAccountMock.Expect(minimock.AnyContext, 3, deduction).Return(storedSalaryAccount(), nil, nil)
	got = decodeSalaryAccountResult(t, env.call(ledgerpb.ContractSalaryAccountServiceUpdateSalaryAccountMethod,
		`{"id":3,"salary_account":{"name":"Tax","account_id":8,"direction":"SALARY_DIRECTION_DEDUCTION"}}`))
	if got.SalaryAccount == nil || got.SalaryAccount.ID != 3 {
		t.Errorf("update = %+v", got)
	}
	resp := env.call(ledgerpb.ContractSalaryAccountServiceUpdateSalaryAccountMethod, `{"id":3}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without salary_account: %+v", resp.Error)
	}
}

func TestSalaryAccountUnspecifiedDirectionIsEmpty(t *testing.T) {
	env := newSalaryAccountEnv(t)
	env.salary.CreateSalaryAccountMock.Expect(minimock.AnyContext, ledger.SalaryAccountInput{Name: "X", AccountID: 7}).
		Return(ledger.SalaryAccount{}, []ledger.Violation{ledger.SalaryAccountDirectionInvalid("")}, nil)
	got := decodeSalaryAccountResult(t, env.call(ledgerpb.ContractSalaryAccountServiceCreateSalaryAccountMethod, `{"name":"X","account_id":7}`))
	if got.SalaryAccount != nil || len(got.Violations) != 1 || got.Violations[0].Field != "direction" ||
		got.Violations[0].Key != "error.contract_salary_account_direction_invalid" {
		t.Errorf("violations = %+v", got)
	}
}

func TestDeleteSalaryAccount(t *testing.T) {
	env := newSalaryAccountEnv(t)
	env.salary.DeleteSalaryAccountMock.Expect(minimock.AnyContext, 3).Return(nil, nil)
	resp := env.call(ledgerpb.ContractSalaryAccountServiceDeleteSalaryAccountMethod, `{"id":3}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Errorf("delete: %s, %+v", resp.Result, resp.Error)
	}
	env.salary.DeleteSalaryAccountMock.Expect(minimock.AnyContext, 4).Return([]ledger.Violation{ledger.SalaryAccountInUse(4)}, nil)
	resp = env.call(ledgerpb.ContractSalaryAccountServiceDeleteSalaryAccountMethod, `{"id":4}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.contract_salary_account_in_use") {
		t.Errorf("delete in use: %s, %+v", resp.Result, resp.Error)
	}
}

func TestSalaryAccountErrors(t *testing.T) {
	env := newSalaryAccountEnv(t)
	env.salary.ListSalaryAccountsMock.Return(nil, database.ErrNoDatabase)
	env.salary.GetSalaryAccountMock.Return(ledger.SalaryAccount{}, database.ErrNoDatabase)
	env.salary.CreateSalaryAccountMock.Return(ledger.SalaryAccount{}, nil, database.ErrNoDatabase)
	env.salary.UpdateSalaryAccountMock.Return(ledger.SalaryAccount{}, nil, database.ErrNoDatabase)
	env.salary.DeleteSalaryAccountMock.Return(nil, database.ErrNoDatabase)
	for _, method := range []string{ledgerpb.ContractSalaryAccountServiceListSalaryAccountsMethod, ledgerpb.ContractSalaryAccountServiceGetSalaryAccountMethod,
		ledgerpb.ContractSalaryAccountServiceCreateSalaryAccountMethod, ledgerpb.ContractSalaryAccountServiceUpdateSalaryAccountMethod,
		ledgerpb.ContractSalaryAccountServiceDeleteSalaryAccountMethod} {
		resp := env.call(method, `{"id":3,"salary_account":{}}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}
