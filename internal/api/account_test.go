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
