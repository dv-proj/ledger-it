package database

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountEnv создает БД с тестовым планом счетов и тестовыми операциями и фиксирует текущее время.
func accountEnv(t *testing.T) *testEnv {
	t.Helper()
	fixNow(t, time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	env.create("a.ledgerit", p, Options{})
	return env
}

// freshAccounts создает новые счета (в порядке перечисления, родитель раньше потомка) в USD вне тестового
// плана: счета тестового плана участвуют в тестовых операциях, а тестам остатков нужны свободные.
func (e *testEnv) freshAccounts(fullCodes ...string) {
	e.t.Helper()
	for _, fc := range fullCodes {
		in := ledger.AccountInput{Name: "Fresh " + fc, Currency: "USD", Kind: ledger.KindAssets}
		parts := strings.Split(fc, ledger.FullCodeSeparator)
		in.Code = ledger.AccountCode(parts[len(parts)-1])
		if len(parts) > 1 {
			in.Parent = e.accountID(strings.Join(parts[:len(parts)-1], ledger.FullCodeSeparator))
		}
		e.createOK(in)
	}
}

// setAccount задает валюту и остаток счета с полным кодом fullCode в обход правил приложения. Валюта строк
// счета (в том числе проведенных) переписывается вместе с ней: проверка составного внешнего ключа
// откладывается до фиксации, а признак проведения на время правки снимается. Остаток пишется после возврата
// проведения (иначе триггер проведения прибавил бы к нему проводки) при обходе защиты остатка.
func (e *testEnv) setAccount(fullCode, currency string, balance int64) {
	e.t.Helper()
	acc := e.accountID(fullCode)
	e.inTx(func(tx *sql.Tx) {
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`PRAGMA defer_foreign_keys = ON`, nil},
			// Обход страховки запрета изменений (закрытие периода в тестовых данных).
			{`INSERT INTO ledger_auto_bypass (id) VALUES (1)`, nil},
			{`CREATE TEMP TABLE IF NOT EXISTS repost (id INTEGER PRIMARY KEY)`, nil},
			{`DELETE FROM repost`, nil},
			{`INSERT INTO repost SELECT DISTINCT b.id FROM ledger_batch b JOIN ledger_trans t ON t.ledger_batch_id = b.id
			  WHERE b.posted = 1 AND t.ledger_account_id = ?`, []any{int64(acc)}},
			{`UPDATE ledger_batch SET posted = 0 WHERE id IN (SELECT id FROM repost)`, nil},
			{`UPDATE ledger_trans SET currency_id = ? WHERE ledger_account_id = ?`, []any{currency, int64(acc)}},
			{`UPDATE ledger_accounts SET currency_id = ? WHERE id = ?`, []any{currency, int64(acc)}},
			{`UPDATE ledger_batch SET posted = 1 WHERE id IN (SELECT id FROM repost)`, nil},
			{`INSERT INTO ledger_balance_bypass (id) VALUES ('manual')`, nil},
			{`UPDATE ledger_accounts SET balance = ? WHERE id = ?`, []any{balance, int64(acc)}},
			{`DELETE FROM ledger_balance_bypass`, nil},
			{`DELETE FROM ledger_auto_bypass`, nil},
		} {
			if _, err := tx.ExecContext(e.ctx, q.sql, q.args...); err != nil {
				e.t.Fatalf("set account %s: %s: %v", fullCode, q.sql, err)
			}
		}
	})
}

// execBalance выполняет запрос в отдельной транзакции при обходе защиты остатков счетов (прямая правка остатка).
func (e *testEnv) execBalance(q string, args ...any) error {
	e.t.Helper()
	tx, err := e.svc.DB().BeginTx(e.ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if err = withBalanceBypass(e.ctx, tx, func() error {
		_, xerr := tx.ExecContext(e.ctx, q, args...)
		return xerr
	}); err != nil {
		return err
	}
	return tx.Commit()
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
	bank := acc[cBank]
	if bank.Name == "" || bank.Code != "BANK" {
		t.Errorf("bank name = %q, code = %q", bank.Name, bank.Code)
	}
	if bank.Level != 1 || !bank.HasChildren || bank.Kind != ledger.KindAssets || bank.KindName == "" ||
		bank.Currency != (ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}) {
		t.Errorf("bank = %+v", bank)
	}
	if bank.ParentID != acc[cAssets].ID || acc[cAssets].ParentID != 0 || acc[cChecking].ParentID != bank.ID {
		t.Errorf("parents: bank %d, root %d, leaf %d", bank.ParentID, acc[cAssets].ParentID, acc[cChecking].ParentID)
	}
	if acc[cChecking].HasChildren || acc[cCash].HasChildren || !acc[cExpenses].HasChildren {
		t.Errorf("has_children is wrong")
	}
	if want := env.queryStr("SELECT name FROM account_kind WHERE id = 'expenses'"); acc[cTransport].KindName != want {
		t.Errorf("kind name = %q, want %q", acc[cTransport].KindName, want)
	}
}

func TestListAccountsTotals(t *testing.T) {
	env := accountEnv(t)
	env.freshAccounts("6", "6~10", "6~20", "6~20~01", "6~20~02")
	env.setAccount("6", "USD", 1000)
	env.setAccount("6~10", "USD", 250)
	env.setAccount("6~20", "USD", 100)
	env.setAccount("6~20~01", "USD", 50)
	env.setAccount("6~20~02", "USD", -20)
	acc := env.accounts()
	for code, want := range map[string]struct{ balance, total int64 }{
		"6": {1000, 1380}, "6~10": {250, 250}, "6~20": {100, 130}, "6~20~01": {50, 50},
	} {
		if a := acc[code]; int64(a.Balance) != want.balance || int64(a.TotalBalance) != want.total || len(a.MissingRates) != 0 {
			t.Errorf("account %s: balance = %d, total = %d, missing = %v; want %d, %d", code,
				a.Balance, a.TotalBalance, a.MissingRates, want.balance, want.total)
		}
	}
}

func TestListAccountsConvertsBySavedRates(t *testing.T) {
	env := accountEnv(t)
	env.freshAccounts("6", "6~10", "6~30")
	// 1 USD = 0.9 CHF; 1 USD = 150 JPY; суммы курса - в минимальных единицах валют.
	env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260101000000, From: "CHF", To: "USD", FromAmount: 90, ToAmount: 100})
	env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260101000000, From: "JPY", To: "USD", FromAmount: 150, ToAmount: 100})
	env.setAccount("6", "USD", 100)
	env.setAccount("6~10", "CHF", 90)  // 100 минимальных USD
	env.setAccount("6~30", "JPY", 300) // 200 минимальных USD
	acc := env.accounts()
	if a := acc["6"]; a.TotalBalance != 400 || len(a.MissingRates) != 0 {
		t.Errorf("root: total = %d, missing = %v, want 400", a.TotalBalance, a.MissingRates)
	}
	// Счет в CHF: свой остаток 90 CHF, субсчетов нет.
	if a := acc["6~10"]; a.TotalBalance != 90 {
		t.Errorf("CHF account total = %d, want 90", a.TotalBalance)
	}
	// Корень в CHF: USD-группа (100) в CHF - обратное направление курса; JPY без прямого курса к CHF - кросс-курс
	// через валюту БД по умолчанию USD: 300 JPY = 200 USD = 180 CHF.
	env.setAccount("6", "CHF", 0)
	a := env.accounts()["6"]
	if a.TotalBalance != 270 || len(a.MissingRates) != 0 {
		t.Errorf("CHF root: total = %d, missing = %v; want 270 via the USD cross rate", a.TotalBalance, a.MissingRates)
	}
}

func TestListAccountsRateSelection(t *testing.T) {
	env := accountEnv(t) // текущее время - 2026-06-15 12:00:00 UTC
	env.freshAccounts("6", "6~10")
	env.setAccount("6", "USD", 0)
	env.setAccount("6~10", "CHF", 100)
	tests := []struct {
		name  string
		rates []int64 // date_time курсов CHF/USD; множитель курса задан в amounts
		want  int64
	}{
		{"future rate is ignored", []int64{20260615120001}, 0},
		{"rate at the current moment is used", []int64{20260615120000}, 100},
		{"latest rate wins", []int64{20260101000000, 20260301000000, 20260201000000}, 300},
		{"future is skipped, latest past wins", []int64{20260101000000, 20270101000000}, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := env.exec(`DELETE FROM exchange_rates WHERE from_currency_id = 'CHF'`); err != nil {
				t.Fatal(err)
			}
			// 1 минимальная единица CHF = amounts[dt] минимальных единиц USD.
			amounts := map[int64]ledger.Amount{20260101000000: 1, 20260201000000: 2, 20260301000000: 3,
				20260615120000: 1, 20260615120001: 7, 20270101000000: 9}
			for _, dt := range tt.rates {
				env.mustCreate(ledger.ExchangeRateInput{DateTime: dt, From: "CHF", To: "USD", FromAmount: 1, ToAmount: amounts[dt]})
			}
			a := env.accounts()["6"]
			if tt.want == 0 {
				if len(a.MissingRates) != 1 || a.TotalBalance != 0 {
					t.Errorf("total = %d, missing = %v; want a missing CHF->USD rate", a.TotalBalance, a.MissingRates)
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
	env.freshAccounts("6", "6~10", "6~20", "6~30")
	env.setAccount("6", "USD", 10)
	env.setAccount("6~10", "CHF", 5)
	env.setAccount("6~20", "CHF", 6)
	env.setAccount("6~30", "JPY", 0) // нулевой остаток курса не требует
	a := env.accounts()["6"]
	if a.TotalBalance != 10 || len(a.MissingRates) != 1 || a.MissingRates[0] != (ledger.CurrencyPair{From: "CHF", To: "USD"}) {
		t.Errorf("total = %d, missing = %v; want 10 and one CHF->USD pair", a.TotalBalance, a.MissingRates)
	}
	if a2 := env.accounts()["6~20"]; len(a2.MissingRates) != 0 {
		t.Errorf("leaf missing = %v, want none", a2.MissingRates)
	}
}

func TestListKindsOrderAndNames(t *testing.T) {
	env := accountEnv(t)
	if err := env.exec(`INSERT INTO account_kind (id, name, sort_order) VALUES ('zeta', 'Z', 1), ('alpha', 'A', 0)`); err != nil {
		t.Fatalf("insert kinds: %v", err)
	}
	got, err := env.svc.ListKinds(env.ctx)
	if err != nil {
		t.Fatalf("list kinds: %v", err)
	}
	var ids []string
	for _, k := range got {
		ids = append(ids, string(k.ID))
	}
	if want := "alpha,zeta,assets,liabilities,equity,income,expenses,trading"; strings.Join(ids, ",") != want {
		t.Errorf("order = %s, want %s", strings.Join(ids, ","), want)
	}
	if err = env.exec(`UPDATE account_kind SET sort_order = 999 WHERE id = 'alpha'`); err != nil {
		t.Fatal(err)
	}
	got, err = env.svc.ListKinds(env.ctx)
	if err != nil || got[len(got)-1].ID != "alpha" {
		t.Errorf("alpha must move last after sort_order change: %v %v", got, err)
	}
	if want := i18n.T("en_US", ledger.KindAssets.NameKey()); got[0].Name != want && got[1].Name != want {
		t.Errorf("name = %q, want %q", got[0].Name, want)
	}
}

func TestListKindsInvertSign(t *testing.T) {
	env := accountEnv(t)
	got, err := env.svc.ListKinds(env.ctx)
	if err != nil {
		t.Fatalf("list kinds: %v", err)
	}
	want := map[ledger.KindID]bool{ledger.KindAssets: false, ledger.KindLiabilities: true, ledger.KindEquity: true,
		ledger.KindIncome: true, ledger.KindExpenses: false, ledger.KindTrading: false}
	if len(got) != len(want) {
		t.Fatalf("kinds = %v", got)
	}
	for _, k := range got {
		if k.InvertSign != want[k.ID] {
			t.Errorf("kind %s: InvertSign = %v, want %v", k.ID, k.InvertSign, want[k.ID])
		}
	}
}

func TestListKindsNoDatabase(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.ListKinds(env.ctx); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("err = %v, want ErrNoDatabase", err)
	}
}
