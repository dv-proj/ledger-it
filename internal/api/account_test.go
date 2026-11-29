package api

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountEnv - JSON-RPC сервер сервиса счетов с моком оболочки.
type accountEnv struct {
	*testEnv
	accounts *AccountShellMock
}

func newAccountEnv(t *testing.T) *accountEnv {
	t.Helper()
	mock := NewAccountShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterAccountServiceServer(env.rpc, NewAccountService(mock))
	return &accountEnv{testEnv: env, accounts: mock}
}

func TestListAccountsConvertsResult(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.ListAccountsMock.Expect(minimock.AnyContext).Return([]ledger.Account{
		{
			AccountRow: ledger.AccountRow{ID: 1, Lft: 1, Rgt: 4, Level: 0, Code: "1", Name: "Assets", Kind: ledger.KindAssets,
				KindName: "Assets kind", Currency: usd, Balance: 100},
			HasChildren: true, TotalBalance: 350,
			MissingRates: []ledger.CurrencyPair{{From: "EUR", To: "USD"}},
		},
		{
			AccountRow: ledger.AccountRow{ID: 2, Lft: 2, Rgt: 3, Level: 1, Code: "10", Name: "Cash", Kind: ledger.KindAssets,
				KindName: "Assets kind", Currency: eur, Balance: -250},
			ParentID: 1, TotalBalance: -250,
		},
	}, nil)
	resp := env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Accounts []struct {
			ID           int64        `json:"id,string"`
			Level        int          `json:"level"`
			HasChildren  bool         `json:"has_children"`
			ParentID     int64        `json:"parent_id,string"`
			Code         string       `json:"code"`
			Name         string       `json:"name"`
			KindID       string       `json:"kind_id"`
			KindName     string       `json:"kind_name"`
			Currency     currencyJSON `json:"currency"`
			Balance      int64        `json:"balance,string"`
			TotalBalance int64        `json:"total_balance,string"`
			MissingRates []struct {
				From string `json:"from_currency_id"`
				To   string `json:"to_currency_id"`
			} `json:"missing_rates"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Accounts) != 2 {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	a, b := got.Accounts[0], got.Accounts[1]
	if a.ID != 1 || a.Level != 0 || !a.HasChildren || a.ParentID != 0 || a.Code != "1" || a.Name != "Assets" ||
		a.KindID != "assets" || a.KindName != "Assets kind" || a.Currency.ID != "USD" || a.Currency.Denom != 100 ||
		a.Balance != 100 || a.TotalBalance != 350 || len(a.MissingRates) != 1 ||
		a.MissingRates[0].From != "EUR" || a.MissingRates[0].To != "USD" {
		t.Errorf("account 1 = %+v", a)
	}
	if b.ID != 2 || b.Level != 1 || b.HasChildren || b.ParentID != 1 || b.Currency.ID != "EUR" ||
		b.Balance != -250 || b.TotalBalance != -250 || len(b.MissingRates) != 0 {
		t.Errorf("account 2 = %+v", b)
	}
}

func TestListAccountsEmpty(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.ListAccountsMock.Return(nil, nil)
	resp := env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Accounts []any `json:"accounts"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Accounts) != 0 {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestListAccountsErrors(t *testing.T) {
	for name, err := range map[string]error{"no database": database.ErrNoDatabase, "other": errors.New("disk is full")} {
		env := newAccountEnv(t)
		env.accounts.ListAccountsMock.Return(nil, err)
		resp := env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, err.Error()) {
			t.Errorf("%s: error = %+v", name, resp.Error)
		}
	}
}

func TestListAccountsNewFields(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.ListAccountsMock.Expect(minimock.AnyContext).Return([]ledger.Account{{
		AccountRow: ledger.AccountRow{ID: 7, Code: "EUR", FullCode: "3~TRADING~EUR", Currency: eur, HasOperations: true, IsTrading: true},
	}, {
		AccountRow: ledger.AccountRow{ID: 6, Code: "TRADING", FullCode: "3~TRADING", Currency: eur, IsVirtual: true},
	}}, nil)
	resp := env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`)
	var got struct {
		Accounts []struct {
			HasOperations bool   `json:"has_operations"`
			IsTrading     bool   `json:"is_trading"`
			IsVirtual     bool   `json:"is_virtual"`
			FullCode      string `json:"full_code"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Accounts) != 2 ||
		!got.Accounts[0].HasOperations || !got.Accounts[0].IsTrading || got.Accounts[0].IsVirtual ||
		got.Accounts[0].FullCode != "3~TRADING~EUR" || !got.Accounts[1].IsVirtual || got.Accounts[1].IsTrading {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestCreateAccountConvertsInputAndResult(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.CreateAccountMock.Expect(minimock.AnyContext, ledger.AccountInput{Parent: 4, Code: "10", Name: "Cash",
		Currency: "USD", Kind: ledger.KindAssets}).Return(ledger.Account{
		AccountRow: ledger.AccountRow{ID: 9, Level: 1, Code: "10", FullCode: "1~10", Name: "Cash", Kind: ledger.KindAssets,
			Currency: usd},
		ParentID: 4,
	}, nil, nil)
	resp := env.call(ledgerpb.AccountServiceCreateAccountMethod,
		`{"parent_id":4,"code":"10","name":"Cash","currency_id":"USD","kind_id":"assets"}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Account struct {
			ID       int64  `json:"id,string"`
			ParentID int64  `json:"parent_id,string"`
			FullCode string `json:"full_code"`
		} `json:"account"`
		Violations []any `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got.Account.ID != 9 || got.Account.ParentID != 4 ||
		got.Account.FullCode != "1~10" || got.Violations == nil || len(got.Violations) != 0 {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestCreateAccountViolations(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.CreateAccountMock.Return(ledger.Account{}, []ledger.Violation{ledger.AccountCodeDuplicate("code", "1~10"),
		ledger.AccountNameRequired()}, nil)
	resp := env.call(ledgerpb.AccountServiceCreateAccountMethod, `{"code":"10"}`)
	var got struct {
		Account    any `json:"account"`
		Violations []struct {
			Field  string            `json:"field"`
			Key    string            `json:"key"`
			Params map[string]string `json:"params"`
		} `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || got.Account != nil || len(got.Violations) != 2 ||
		got.Violations[0].Key != "error.account_code_duplicate" || got.Violations[0].Params["full_code"] != "1~10" ||
		got.Violations[1].Field != "name" {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestUpdateAccount(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.UpdateAccountMock.Expect(minimock.AnyContext, 5, ledger.AccountInput{Code: "20", Name: "Bank",
		Currency: "EUR"}).Return(ledger.Account{AccountRow: ledger.AccountRow{ID: 5, Code: "20", Currency: eur}}, nil, nil)
	resp := env.call(ledgerpb.AccountServiceUpdateAccountMethod,
		`{"id":5,"account":{"code":"20","name":"Bank","currency_id":"EUR"}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"id":"5"`) {
		t.Errorf("result = %s, error = %+v", resp.Result, resp.Error)
	}
	// Без значений счета запрос некорректен.
	if resp = env.call(ledgerpb.AccountServiceUpdateAccountMethod, `{"id":5}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("without account: error = %+v", resp.Error)
	}
	// Неизвестный id - ошибка.
	env = newAccountEnv(t)
	env.accounts.UpdateAccountMock.Return(ledger.Account{}, nil, database.ErrAccountNotFound)
	if resp = env.call(ledgerpb.AccountServiceUpdateAccountMethod, `{"id":99,"account":{}}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "account not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}
}

func TestDeleteAccount(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.DeleteAccountMock.Expect(minimock.AnyContext, 3, 7).Return([]ledger.Violation{
		ledger.AccountDeleteTargetRequired(3), ledger.AccountDeleteTrading(3)}, nil)
	resp := env.call(ledgerpb.AccountServiceDeleteAccountMethod, `{"id":3,"target_account_id":7}`)
	var got struct {
		Violations []struct {
			Field string `json:"field"`
			Key   string `json:"key"`
		} `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Violations) != 2 || got.Violations[0].Field != "target_account_id" ||
		got.Violations[0].Key != ledger.KeyAccountDeleteTargetRequired || got.Violations[1].Key != ledger.KeyAccountDeleteTrading {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
	env = newAccountEnv(t)
	env.accounts.DeleteAccountMock.Return(nil, database.ErrAccountNotFound)
	if resp = env.call(ledgerpb.AccountServiceDeleteAccountMethod, `{"id":4}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "account not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}
}

func TestGetAccountUsage(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.GetAccountUsageMock.Expect(minimock.AnyContext, 5).Return(ledger.NewAccountUsage(
		map[string]int64{ledger.UsageLedgerPosted: 3, ledger.UsageSubaccounts: 2},
		[]ledger.Violation{ledger.AccountDeleteClosedPeriod(20260131, "DD.MM.YYYY", 3)}), nil)
	resp := env.call(ledgerpb.AccountServiceGetAccountUsageMethod, `{"id":5}`)
	var got struct {
		NeedsTarget         bool `json:"needs_target"`
		NeedsPostableTarget bool `json:"needs_postable_target"`
		Items               []struct {
			LabelKey string `json:"label_key"`
			Count    string `json:"count"`
		} `json:"items"`
		Warnings []struct {
			Field  string            `json:"field"`
			Key    string            `json:"key"`
			Params map[string]string `json:"params"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	if !got.NeedsTarget || !got.NeedsPostableTarget || len(got.Items) != 2 || got.Items[0].LabelKey != ledger.UsageLedgerPosted ||
		got.Items[0].Count != "3" || got.Items[1].LabelKey != ledger.UsageSubaccounts || got.Items[1].Count != "2" {
		t.Errorf("usage = %s", resp.Result)
	}
	if len(got.Warnings) != 1 || got.Warnings[0].Field != "id" || got.Warnings[0].Key != ledger.KeyAccountDeleteClosedPeriod ||
		got.Warnings[0].Params["date"] != "31.01.2026" || got.Warnings[0].Params["count"] != "3" {
		t.Errorf("warnings = %s", resp.Result)
	}
	env = newAccountEnv(t)
	env.accounts.GetAccountUsageMock.Return(ledger.AccountUsage{}, database.ErrAccountNotFound)
	if resp = env.call(ledgerpb.AccountServiceGetAccountUsageMethod, `{"id":4}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "account not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}
}

func TestAccountEditErrors(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.CreateAccountMock.Return(ledger.Account{}, nil, database.ErrNoDatabase)
	env.accounts.UpdateAccountMock.Return(ledger.Account{}, nil, database.ErrNoDatabase)
	env.accounts.DeleteAccountMock.Return(nil, database.ErrNoDatabase)
	for method, params := range map[string]string{
		ledgerpb.AccountServiceCreateAccountMethod: `{}`,
		ledgerpb.AccountServiceUpdateAccountMethod: `{"id":1,"account":{}}`,
		ledgerpb.AccountServiceDeleteAccountMethod: `{"id":1}`,
	} {
		resp := env.call(method, params)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}

func TestListKindsConvertsResult(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.ListKindsMock.Expect(minimock.AnyContext).Return([]ledger.Kind{{ID: ledger.KindAssets, Name: "Assets"},
		{ID: ledger.KindIncome, Name: "Income", InvertSign: true}}, nil)
	resp := env.call(ledgerpb.AccountServiceListKindsMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Kinds []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			InvertSign bool   `json:"invert_sign"`
		} `json:"kinds"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Kinds) != 2 ||
		got.Kinds[0].ID != "assets" || got.Kinds[0].Name != "Assets" || got.Kinds[0].InvertSign ||
		got.Kinds[1].ID != "income" || !got.Kinds[1].InvertSign {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
}

func TestListKindsNoDatabase(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.ListKindsMock.Return(nil, database.ErrNoDatabase)
	resp := env.call(ledgerpb.AccountServiceListKindsMethod, `{}`)
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "no database is open") {
		t.Errorf("response = %+v", resp)
	}
}

// Признак «денежный счет»: собственное значение из запроса доходит до домена, в ответе - собственное и действующее.
func TestAccountMoneyAccountConversion(t *testing.T) {
	for _, tt := range []struct {
		json string
		want ledger.InheritedFlag
	}{
		{`"INHERITED_FLAG_UNSPECIFIED"`, ledger.FlagInherit}, {`"INHERITED_FLAG_YES"`, ledger.FlagYes}, {`2`, ledger.FlagNo},
	} {
		env := newAccountEnv(t)
		env.accounts.UpdateAccountMock.Expect(minimock.AnyContext, 3, ledger.AccountInput{Code: "1", MoneyAccount: tt.want}).
			Return(ledger.Account{AccountRow: ledger.AccountRow{ID: 3, MoneyAccount: tt.want, MoneyAccountEffective: true}}, nil, nil)
		resp := env.call(ledgerpb.AccountServiceUpdateAccountMethod, `{"id":3,"account":{"code":"1","money_account":`+tt.json+`}}`)
		if resp.Error != nil {
			t.Fatalf("%s: error = %+v", tt.json, resp.Error)
		}
		var got struct {
			Account struct {
				Money     string `json:"money_account"`
				Effective bool   `json:"money_account_effective"`
			} `json:"account"`
		}
		if err := json.Unmarshal(resp.Result, &got); err != nil {
			t.Fatal(err)
		}
		wantName := map[ledger.InheritedFlag]string{ledger.FlagInherit: "", ledger.FlagYes: "INHERITED_FLAG_YES",
			ledger.FlagNo: "INHERITED_FLAG_NO"}[tt.want]
		// Значение по умолчанию (INHERIT) в JSON может быть опущено.
		nameOK := got.Account.Money == wantName || (tt.want == ledger.FlagInherit && got.Account.Money == "INHERITED_FLAG_UNSPECIFIED")
		if !nameOK || !got.Account.Effective {
			t.Errorf("%s: account = %+v, want %q", tt.json, got.Account, wantName)
		}
	}
}

func TestAccountUnknownMoneyAccount(t *testing.T) {
	env := newAccountEnv(t)
	resp := env.call(ledgerpb.AccountServiceCreateAccountMethod, `{"code":"1","money_account":7}`)
	if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams || !strings.Contains(resp.Error.Message, "money_account") {
		t.Errorf("error = %+v", resp.Error)
	}
}
