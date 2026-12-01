package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// tradingEnv создает БД без тестовых данных (USD, стандартный план) с добавленными валютами testExtraCurrencies.
func tradingEnv(t *testing.T) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	return env
}

// tradingOf возвращает полный код торгового счета валюты или пустую строку, если его нет.
func (e *testEnv) tradingOf(c ledger.CurrencyID) string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull((SELECT full_code FROM ledger_accounts
	  WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = ?), '')`, string(c))
}

// draftLine добавляет черновую операцию с одной строкой по счету fullCode (в валюте счета).
func (e *testEnv) draftLine(fullCode string) {
	e.t.Helper()
	e.saveBatch(ledger.BatchInput{Notes: "draft", Lines: []ledger.BatchLineInput{{AccountID: e.accountID(fullCode), Amount: 1}}})
}

// createRejected создает счет, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *testEnv) createRejected(in ledger.AccountInput) []ledger.Violation {
	e.t.Helper()
	before := e.accountDump()
	_, vs, err := e.svc.CreateAccount(e.ctx, in)
	if err != nil || len(vs) == 0 {
		e.t.Fatalf("create account: violations = %+v, err = %v, want violations", vs, err)
	}
	if after := e.accountDump(); after != before {
		e.t.Errorf("accounts changed after a rejected create:\nbefore %s\nafter  %s", before, after)
	}
	return vs
}

// Ограничения БД: виртуальный счет не используется в строках, валюту удаляет только ее торговый счет,
// ссылки из settings, exchange_rates и строки торгового счета удаление запрещают.
func TestTradingSchemaRules(t *testing.T) {
	group := "TRADING"
	tests := []struct {
		name    string
		prepare func(e *testEnv)
		query   string
		wantErr string
	}{
		{"virtual account in a new line", nil, `INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount, currency_id)
			SELECT id, (SELECT id FROM ledger_accounts WHERE full_code = '` + group + `'), 1, 'USD' FROM ledger_batch LIMIT 1`,
			"cannot use a virtual account in a line"},
		{"line moved to a virtual account", nil, `UPDATE ledger_trans SET ledger_account_id =
			(SELECT id FROM ledger_accounts WHERE full_code = '` + group + `')`, "cannot use a virtual account in a line"},
		{"account with lines made virtual", nil, `UPDATE ledger_accounts SET is_virtual = 1 WHERE full_code = '3~1'`,
			"cannot make an account with lines virtual"},
		{"account without lines made virtual", nil, `UPDATE ledger_accounts SET is_virtual = 1 WHERE full_code = '3~2'`, ""},
		{"currency with only its trading account", func(e *testEnv) {
			e.mustCreateCurrency(myCoin)
		}, `DELETE FROM currency WHERE id = 'XYZ'`, ""},
		{"currency of an ordinary account", func(e *testEnv) {
			e.createOK(ledger.AccountInput{Code: "9", Name: "CHF", Currency: "CHF", Kind: ledger.KindAssets})
		}, `DELETE FROM currency WHERE id = 'CHF'`, "cannot delete a currency used by accounts"},
		{"currency of a virtual group", func(e *testEnv) {
			if err := e.exec(`UPDATE ledger_accounts SET currency_id = 'CHF' WHERE full_code = '` + group + `'`); err != nil {
				e.t.Fatal(err)
			}
		}, `DELETE FROM currency WHERE id = 'CHF'`, "cannot delete a currency used by accounts"},
		{"currency of an exchange rate", func(e *testEnv) {
			e.mustCreate(ledger.ExchangeRateInput{DateTime: 20260101000000, From: "CHF", To: "JPY", FromAmount: 1, ToAmount: 2})
		}, `DELETE FROM currency WHERE id = 'CHF'`, "FOREIGN KEY"},
		{"default currency", nil, `DELETE FROM currency WHERE id = 'USD'`, "cannot delete a currency"},
		{"trading account with lines", func(e *testEnv) {
			e.mustCreateCurrency(myCoin)
			e.draftLine(e.tradingOf("XYZ"))
		}, `DELETE FROM currency WHERE id = 'XYZ'`, "FOREIGN KEY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := tradingEnv(t)
			env.draftLine("3~1")
			if tt.prepare != nil {
				tt.prepare(env)
			}
			err := env.exec(tt.query)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// CreateCurrency создает торговый счет валюты последним потомком группы; такая валюта не "используется".
func TestCreateCurrencyCreatesTradingAccount(t *testing.T) {
	env := tradingEnv(t)
	env.mustCreateCurrency(myCoin)
	a, ok := env.accounts()["TRADING~XYZ"]
	if !ok || !a.IsTrading || a.IsVirtual || a.Currency.ID != "XYZ" || a.Kind != ledger.KindTrading || a.Name != "Trading XYZ" {
		t.Fatalf("trading account = %+v (found %v)", a, ok)
	}
	if g := env.accounts()["TRADING"]; !g.IsVirtual || g.IsTrading || g.Rgt != a.Rgt+1 {
		t.Errorf("group = %+v", g)
	}
	assertNestedSet(t, env)
	if used := env.usedFlags(); !reflect.DeepEqual(used, []string{"USD"}) {
		t.Errorf("used = %v, want [USD]: own trading account is not a usage", used)
	}
	// Занятый код - нарушение в поле id, ничего не создается.
	before := env.accountDump()
	_, vs, err := env.svc.CreateCurrency(env.ctx, ledger.Currency{ID: "XYZ", Name: "Other coin", Denom: 100})
	if err != nil || !reflect.DeepEqual(violationKeys(vs), [][2]string{{"id", ledger.KeyCurrencyIDDuplicate}}) {
		t.Errorf("duplicate: violations = %+v, err = %v", vs, err)
	}
	if env.accountDump() != before {
		t.Error("accounts changed after a rejected create")
	}
}

// Смена кода неиспользуемой валюты пересоздает ее торговый счет под новым кодом.
func TestUpdateCurrencyCodeRecreatesTradingAccount(t *testing.T) {
	env := tradingEnv(t)
	env.mustCreateCurrency(myCoin)
	c := myCoin
	c.ID, c.Denom = "XYW", 1000
	if _, vs, err := env.svc.UpdateCurrency(env.ctx, "XYZ", c); err != nil || len(vs) > 0 {
		t.Fatalf("update: violations = %+v, err = %v", vs, err)
	}
	if got := env.tradingOf("XYW"); got != "TRADING~XYW" {
		t.Errorf("trading account of XYW = %q", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE full_code = 'TRADING~XYZ'`); got != 0 {
		t.Error("old trading account must be deleted")
	}
	assertNestedSet(t, env)
	// Строка по торговому счету делает валюту используемой: код не меняется.
	env.draftLine("TRADING~XYW")
	c.ID = "XYV"
	_, vs, err := env.svc.UpdateCurrency(env.ctx, "XYW", c)
	if err != nil || !reflect.DeepEqual(violationKeys(vs), [][2]string{{"id", ledger.KeyCurrencyUsed}}) {
		t.Errorf("used: violations = %+v, err = %v", vs, err)
	}
}

// DeleteCurrency удаляет торговый счет валюты вместе с ней и смыкает нумерацию вложенных множеств; группа
// торговых счетов остается.
func TestDeleteCurrencyCascadesTradingAccount(t *testing.T) {
	env := tradingEnv(t)
	env.mustCreateCurrency(myCoin)
	env.mustCreateCurrency(ledger.Currency{ID: "XYW", Name: "Another coin", Denom: 100})
	count := env.queryInt(`SELECT count(*) FROM ledger_accounts`)
	if vs, err := env.svc.DeleteCurrency(env.ctx, "XYZ"); err != nil || len(vs) > 0 {
		t.Fatalf("delete: violations = %+v, err = %v", vs, err)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts`); got != count-1 {
		t.Errorf("accounts = %d, want %d", got, count-1)
	}
	if env.tradingOf("XYZ") != "" || env.tradingOf("XYW") != "TRADING~XYW" {
		t.Error("only the trading account of XYZ must be deleted")
	}
	assertNestedSet(t, env)
	// Последний торговый счет: группа остается пустой.
	if vs, err := env.svc.DeleteCurrency(env.ctx, "XYW"); err != nil || len(vs) > 0 {
		t.Fatalf("delete: violations = %+v, err = %v", vs, err)
	}
	assertNestedSet(t, env)
	if g := env.accounts()["TRADING"]; !g.IsVirtual {
		t.Errorf("group = %+v, want it kept", g)
	}

	// Строки по торговому счету запрещают удаление: нарушение, ничего не меняется.
	env.mustCreateCurrency(myCoin)
	env.draftLine(env.tradingOf("XYZ"))
	before := env.accountDump()
	vs, err := env.svc.DeleteCurrency(env.ctx, "XYZ")
	if err != nil || !reflect.DeepEqual(violationKeys(vs), [][2]string{{"id", ledger.KeyCurrencyUsed}}) ||
		vs[0].Params["tables"] != tableAccounts {
		t.Errorf("with lines: violations = %+v, err = %v", vs, err)
	}
	if env.accountDump() != before {
		t.Error("accounts changed after a rejected delete")
	}
	if _, err = env.svc.DeleteCurrency(env.ctx, "QQQ"); !errors.Is(err, ErrCurrencyNotFound) {
		t.Errorf("unknown: err = %v", err)
	}
}

// Смена валюты по умолчанию переводит виртуальную группу торговых счетов в новую валюту.
func TestUpdateSettingsMovesTradingGroup(t *testing.T) {
	env, u := settingsEnv(t)
	u.DefaultCurrency = "EUR"
	if vs, err := env.svc.UpdateSettings(env.ctx, u); err != nil || len(vs) > 0 {
		t.Fatalf("update: violations = %+v, err = %v", vs, err)
	}
	if got := env.queryStr(`SELECT currency_id FROM ledger_accounts WHERE full_code = ` + q(cTrading)); got != "EUR" {
		t.Errorf("group currency = %s, want EUR", got)
	}
	// Торговые счета валют своих валют не меняют.
	if got := env.tradingOf("USD"); got != cTradingOf("USD") {
		t.Errorf("trading account of USD = %q", got)
	}
}

// Пользовательский счет вида trading - торговый счет своей валюты: второй на ту же валюту - нарушение.
func TestCreateTradingAccountDuplicate(t *testing.T) {
	env := tradingEnv(t)
	group := env.accountID("TRADING")
	vs := env.createRejected(ledger.AccountInput{Parent: group, Code: "MY", Name: "My USD", Currency: "USD"})
	if got := violationKeys(vs); !reflect.DeepEqual(got, [][2]string{{"currency_id", ledger.KeyAccountTradingDuplicate}}) ||
		vs[0].Params["currency_id"] != "USD" {
		t.Errorf("violations = %+v", vs)
	}
	if a := env.createOK(ledger.AccountInput{Parent: group, Code: "MY", Name: "My CHF", Currency: "CHF"}); !a.IsTrading {
		t.Errorf("CHF account = %+v, want a trading account", a)
	}
	// Смена вида корня на trading: валюта поддерева уже имеет торговый счет.
	// Счет верхнего уровня виртуальный: торговым счетом USD стал бы его субсчет.
	env.createOK(ledger.AccountInput{Parent: env.accountID("1"), Code: "A", Name: "USD", Currency: "USD"})
	in := env.input("1")
	in.Kind = ledger.KindTrading
	if got := violationKeys(env.updateRejected(env.accountID("1"), in)); !reflect.DeepEqual(got,
		[][2]string{{"kind_id", ledger.KeyAccountTradingDuplicate}}) {
		t.Errorf("kind change: violations = %v", got)
	}
}

func TestListStandardCurrencies(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.ListStandardCurrencies(env.ctx); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("without database: err = %v", err)
	}
	p := env.params()
	p.Language = "ru_RU"
	env.createPlain("a.ledgerit", p, Options{})
	list, err := env.svc.ListStandardCurrencies(env.ctx)
	if err != nil || !reflect.DeepEqual(list, ledger.ISOCurrencies("ru_RU")) {
		t.Errorf("list = %d currencies, err = %v; want the ISO list in ru_RU", len(list), err)
	}
}
