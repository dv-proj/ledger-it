package database

import (
	"errors"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountEnv создает БД с тестовым планом счетов (нулевые остатки) и фиксирует текущее время.
func accountEnv(t *testing.T) *testEnv {
	t.Helper()
	fixNow(t, time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	env.create("a.ledgerit", p, Options{})
	return env
}

// setAccount задает валюту и остаток счета с полным кодом fullCode.
func (e *testEnv) setAccount(fullCode, currency string, balance int64) {
	e.t.Helper()
	if err := e.exec(`UPDATE ledger_accounts SET currency_id = ?, balance = ? WHERE full_code = ?`,
		currency, balance, fullCode); err != nil {
		e.t.Fatalf("set account %s: %v", fullCode, err)
	}
}

// accounts возвращает счета по полному коду (код сегмента и родитель - из ответа).
func (e *testEnv) accounts() map[string]ledger.Account {
	e.t.Helper()
	list, err := e.svc.ListAccounts(e.ctx)
	if err != nil {
		e.t.Fatalf("list accounts: %v", err)
	}
	byID := map[ledger.AccountID]ledger.Account{}
	for _, a := range list {
		byID[a.ID] = a
	}
	res := map[string]ledger.Account{}
	for _, a := range list {
		full := string(a.Code)
		for p := a.ParentID; p != 0; p = byID[p].ParentID {
			full = string(byID[p].Code) + ledger.FullCodeSeparator + full
		}
		res[full] = a
	}
	return res
}

func TestListAccountsNoDatabase(t *testing.T) {
	if _, err := New().ListAccounts(t.Context()); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("err = %v, want ErrNoDatabase", err)
	}
}

func TestListAccountsTreeOrderAndFields(t *testing.T) {
	env := accountEnv(t)
	list, err := env.svc.ListAccounts(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := int(env.queryInt("SELECT count(*) FROM ledger_accounts")); len(list) != want {
		t.Fatalf("accounts = %d, want %d", len(list), want)
	}
	for i := 1; i < len(list); i++ {
		if list[i].Lft <= list[i-1].Lft {
			t.Fatalf("accounts are not ordered by lft at %d", i)
		}
	}
	acc := env.accounts()
	bank := acc["1~20"]
	if bank.Name == "" || bank.Code != "20" {
		t.Errorf("bank name = %q, code = %q", bank.Name, bank.Code)
	}
	if bank.Level != 1 || !bank.HasChildren || bank.Kind != ledger.KindAssets || bank.KindName == "" ||
		bank.Currency != (ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}) {
		t.Errorf("bank = %+v", bank)
	}
	if bank.ParentID != acc["1"].ID || acc["1"].ParentID != 0 || acc["1~20~01"].ParentID != bank.ID {
		t.Errorf("parents: bank %d, root %d, leaf %d", bank.ParentID, acc["1"].ParentID, acc["1~20~01"].ParentID)
	}
	if acc["1~20~01"].HasChildren || acc["1~10"].HasChildren || !acc["5"].HasChildren {
		t.Errorf("has_children is wrong")
	}
	if want := env.queryStr("SELECT name FROM ledger_kind WHERE id = 'expenses'"); acc["5~30"].KindName != want {
		t.Errorf("kind name = %q, want %q", acc["5~30"].KindName, want)
	}
}

func TestListAccountsTotals(t *testing.T) {
	env := accountEnv(t)
	env.setAccount("1", "USD", 1000)
	env.setAccount("1~10", "USD", 250)
	env.setAccount("1~20", "USD", 100)
	env.setAccount("1~20~01", "USD", 50)
	env.setAccount("1~20~02", "USD", -20)
	acc := env.accounts()
	for code, want := range map[string]struct{ balance, total int64 }{
		"1": {1000, 1380}, "1~10": {250, 250}, "1~20": {100, 130}, "1~20~01": {50, 50}, "2": {0, 0},
	} {
		if a := acc[code]; int64(a.Balance) != want.balance || int64(a.TotalBalance) != want.total || len(a.MissingRates) != 0 {
			t.Errorf("account %s: balance = %d, total = %d, missing = %v; want %d, %d", code,
				a.Balance, a.TotalBalance, a.MissingRates, want.balance, want.total)
		}
	}
}

func TestListAccountsConvertsBySavedRates(t *testing.T) {
	env := accountEnv(t)
	// 1 USD = 0.9 EUR; 1 USD = 150 JPY; суммы курса - в минимальных единицах валют.
	env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260101000000, From: "EUR", To: "USD", FromAmount: 90, ToAmount: 100})
	env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260101000000, From: "JPY", To: "USD", FromAmount: 150, ToAmount: 100})
	env.setAccount("1", "USD", 100)
	env.setAccount("1~10", "EUR", 90)  // 100 минимальных USD
	env.setAccount("1~30", "JPY", 300) // 200 минимальных USD
	acc := env.accounts()
	if a := acc["1"]; a.TotalBalance != 400 || len(a.MissingRates) != 0 {
		t.Errorf("root: total = %d, missing = %v, want 400", a.TotalBalance, a.MissingRates)
	}
	// Счет в EUR: свой остаток 90 EUR, субсчетов нет.
	if a := acc["1~10"]; a.TotalBalance != 90 {
		t.Errorf("EUR account total = %d, want 90", a.TotalBalance)
	}
	// Корень в EUR: USD-группа (100) в EUR - обратное направление курса, JPY нет прямого курса к EUR.
	env.setAccount("1", "EUR", 0)
	a := env.accounts()["1"]
	if a.TotalBalance != 90 || len(a.MissingRates) != 1 || a.MissingRates[0] != (ledger.CurrencyPair{From: "JPY", To: "EUR"}) {
		t.Errorf("EUR root: total = %d, missing = %v; want 90 and JPY->EUR missing", a.TotalBalance, a.MissingRates)
	}
}

func TestListAccountsRateSelection(t *testing.T) {
	env := accountEnv(t) // текущее время - 2026-06-15 12:00:00 UTC
	env.setAccount("1", "USD", 0)
	env.setAccount("1~10", "EUR", 100)
	tests := []struct {
		name  string
		rates []int64 // date_time курсов EUR/USD; множитель курса задан в amounts
		want  int64
	}{
		{"future rate is ignored", []int64{20260615120001}, 0},
		{"rate at the current moment is used", []int64{20260615120000}, 100},
		{"latest rate wins", []int64{20260101000000, 20260301000000, 20260201000000}, 300},
		{"future is skipped, latest past wins", []int64{20260101000000, 20270101000000}, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := env.exec(`DELETE FROM exchange_rates`); err != nil {
				t.Fatal(err)
			}
			// 1 минимальная единица EUR = amounts[dt] минимальных единиц USD.
			amounts := map[int64]ledger.Amount{20260101000000: 1, 20260201000000: 2, 20260301000000: 3,
				20260615120000: 1, 20260615120001: 7, 20270101000000: 9}
			for _, dt := range tt.rates {
				env.mustCreate(ledger.ExchangeRateInput{DateTime: dt, From: "EUR", To: "USD", FromAmount: 1, ToAmount: amounts[dt]})
			}
			a := env.accounts()["1"]
			if tt.want == 0 {
				if len(a.MissingRates) != 1 || a.TotalBalance != 0 {
					t.Errorf("total = %d, missing = %v; want a missing EUR->USD rate", a.TotalBalance, a.MissingRates)
				}
				return
			}
			if a.TotalBalance != ledger.Amount(tt.want) || len(a.MissingRates) != 0 {
				t.Errorf("total = %d, missing = %v, want %d", a.TotalBalance, a.MissingRates, tt.want)
			}
		})
	}
}

func TestListAccountsMissingRates(t *testing.T) {
	env := accountEnv(t)
	env.setAccount("1", "USD", 10)
	env.setAccount("1~10", "EUR", 5)
	env.setAccount("1~20", "EUR", 6)
	env.setAccount("1~30", "JPY", 0) // нулевой остаток курса не требует
	a := env.accounts()["1"]
	if a.TotalBalance != 10 || len(a.MissingRates) != 1 || a.MissingRates[0] != (ledger.CurrencyPair{From: "EUR", To: "USD"}) {
		t.Errorf("total = %d, missing = %v; want 10 and one EUR->USD pair", a.TotalBalance, a.MissingRates)
	}
	if a2 := env.accounts()["1~20"]; len(a2.MissingRates) != 0 {
		t.Errorf("leaf missing = %v, want none", a2.MissingRates)
	}
}
