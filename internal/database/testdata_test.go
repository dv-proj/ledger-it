package database

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// testDataEnv создает БД с тестовыми данными на заданный момент времени, языке и валюте по умолчанию
// (USD) с делителем denom.
func testDataEnv(t *testing.T, at time.Time, lang i18n.Lang, denom ledger.Denom) *testEnv {
	t.Helper()
	return testDataEnvCurrency(t, at, lang, ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: denom})
}

// testDataEnvCurrency создает БД с тестовыми данными с валютой по умолчанию cur.
func testDataEnvCurrency(t *testing.T, at time.Time, lang i18n.Lang, cur ledger.Currency) *testEnv {
	t.Helper()
	fixNow(t, at)
	env := newTestEnv(t)
	p := env.params()
	p.TestData, p.Language, p.Currency = true, lang, cur
	env.create("a.ledgerit", p, Options{})
	return env
}

// Число тестовых операций: проведенные и непроведенные.
const (
	testDataPosted   = 31
	testDataUnposted = 7
)

func TestTestDataOperations(t *testing.T) {
	moments := map[string]time.Time{
		"mid month":        time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		"first second":     time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		"last second":      time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC),
		"year boundary":    time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC),
		"leap february":    time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC),
		"month with 31":    time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC),
		"december to jan":  time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
		"local midnight-1": time.Date(2026, 4, 1, 0, 59, 0, 0, time.FixedZone("x", 3600)), // 2026-03-31 23:59 UTC
	}
	for name, at := range moments {
		for _, denom := range []ledger.Denom{1, 100, 1000} {
			t.Run(name+"/denom "+strconv.Itoa(int(denom)), func(t *testing.T) {
				env := testDataEnv(t, at, i18n.Default, denom)
				assertTestData(t, env, at, i18n.Default, "USD", denom)
			})
		}
	}
}

// Валюта по умолчанию может быть любой: иностранные валюты - первые две из EUR, USD, GBP, отличные от нее.
func TestTestDataDefaultCurrencies(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, cur := range []ledger.Currency{
		{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100},
		{ID: "EUR", Symbol: "€", Name: "Euro", Denom: 100},
		{ID: "GBP", Symbol: "£", Name: "Pound", Denom: 100},
		{ID: "JPY", Symbol: "¥", Name: "Yen", Denom: 1},
		{ID: "XYZ", Symbol: "#", Name: "My coin", Denom: 1000},
	} {
		for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
			t.Run(string(cur.ID)+"/"+string(lang), func(t *testing.T) {
				env := testDataEnvCurrency(t, at, lang, cur)
				assertTestData(t, env, at, lang, cur.ID, cur.Denom)
			})
		}
	}
}

func TestTestForeignCurrencies(t *testing.T) {
	for def, want := range map[ledger.CurrencyID][2]ledger.CurrencyID{
		"RUB": {"EUR", "USD"}, "EUR": {"USD", "GBP"}, "USD": {"EUR", "GBP"}, "GBP": {"EUR", "USD"}, "XYZ": {"EUR", "USD"},
	} {
		if got := ledger.TestForeignCurrencies(def); got != want {
			t.Errorf("foreign currencies for %s = %v, want %v", def, got, want)
		}
	}
}

// assertTestData проверяет тестовые данные: число и даты операций, примечания, остатки, торговые счета, курсы.
func assertTestData(t *testing.T, env *testEnv, at time.Time, lang i18n.Lang, def ledger.CurrencyID, denom ledger.Denom) {
	t.Helper()
	first := FormatDateTime(time.Date(at.UTC().Year(), at.UTC().Month(), 1, 0, 0, 0, 0, time.UTC))
	list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var posted, unposted int
	for _, b := range list {
		if b.DateTime >= first {
			t.Errorf("batch %d dated %d, want before %d", b.ID, b.DateTime, first)
		}
		if b.Posted {
			posted++
		} else {
			unposted++
		}
	}
	if posted != testDataPosted || unposted != testDataUnposted {
		t.Errorf("posted = %d, unposted = %d, want %d and %d", posted, unposted, testDataPosted, testDataUnposted)
	}
	// Самая ранняя операция - начальные остатки; все даты не раньше трех месяцев назад.
	earliest := list[len(list)-1]
	if earliest.Notes != i18n.T(lang, "testdata.initial_balances") {
		t.Errorf("earliest batch notes = %q", earliest.Notes)
	}
	foreign := ledger.TestForeignCurrencies(def)
	assertTestDataInvariants(t, env, list, lang, denom)
	assertTestDataForeign(t, env, list, lang, def, foreign)
}

// assertTestDataInvariants проверяет остатки и баланс проведенных тестовых операций.
func assertTestDataInvariants(t *testing.T, env *testEnv, list []ledger.Batch, lang i18n.Lang, denom ledger.Denom) {
	t.Helper()
	code := func(slugs ...string) string { return ledger.ChartFullCode(lang, slugs...) }
	sums := map[string]int64{}
	for _, b := range list {
		if b.Notes == "" {
			t.Errorf("batch %d has empty notes", b.ID)
		}
		perCurrency := map[ledger.CurrencyID]int64{}
		for _, l := range b.Lines {
			perCurrency[l.Currency.ID] += int64(l.Amount)
			if b.Posted {
				sums[l.AccountFullCode] += int64(l.Amount)
			}
		}
		trading := 0
		for _, l := range b.Lines {
			if strings.HasPrefix(l.AccountFullCode, code("trading")) {
				trading++
			}
		}
		switch b.Operation.ID {
		case ledger.MoneyMove:
			// Движение денег: одна валюта (включая иностранную) и никаких торговых проводок.
			if len(perCurrency) > 1 && b.Posted || trading != 0 {
				t.Errorf("money move %d: %d currencies, %d trading lines, want one currency and none", b.ID, len(perCurrency), trading)
			}
		case ledger.CurrencyExchange:
			// Проведенный обмен: две валюты и по одной торговой проводке на валюту; непроведенный - без торговых.
			if b.Posted && (len(perCurrency) != 2 || trading != 2) || !b.Posted && trading != 0 {
				t.Errorf("exchange %d: posted = %v, %d currencies, %d trading lines", b.ID, b.Posted, len(perCurrency), trading)
			}
		default:
			t.Errorf("batch %d has operation %q", b.ID, b.Operation.ID)
		}
		if !b.Posted {
			continue
		}
		// Проведенная операция сбалансирована в каждой валюте (с проводками по торговым счетам).
		for cur, sum := range perCurrency {
			if sum != 0 {
				t.Errorf("posted batch %d is unbalanced in %s: %d", b.ID, cur, sum)
			}
		}
	}
	// Остаток каждого счета равен сумме проведенных проводок; сумма остатков в каждой валюте равна нулю.
	rows, err := env.svc.DB().QueryContext(env.ctx, `SELECT full_code, balance, currency_id FROM ledger_accounts`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string]int64{}
	totals := map[string]int64{}
	for rows.Next() {
		var code, cur string
		var bal int64
		if err = rows.Scan(&code, &bal, &cur); err != nil {
			t.Fatal(err)
		}
		got[code] = bal
		totals[cur] += bal
		if bal != sums[code] {
			t.Errorf("balance of %s = %d, want %d", code, bal, sums[code])
		}
	}
	for cur, total := range totals {
		if total != 0 {
			t.Errorf("total of balances in %s = %d, want 0", cur, total)
		}
	}
	d := int64(denom)
	// Остаточный долг по займу, дебиторка и долг по карте.
	for acc, want := range map[string]int64{code("liabilities", "loans"): -1000 * d, code("assets", "receivables"): 200 * d,
		code("liabilities", "credit_card"): -620 * d} {
		if got[acc] != want {
			t.Errorf("balance of %s = %d, want %d", acc, got[acc], want)
		}
	}
	// Остатки иностранных счетов: в минимальных единицах иностранных валют (делитель 100).
	foreignA, foreignB := code("assets", "foreign", "foreign_first"), code("assets", "foreign", "foreign_second")
	if got[foreignA] != 1060*100 || got[foreignB] != 1850*100 {
		t.Errorf("foreign balances = %d, %d, want %d, %d", got[foreignA], got[foreignB], 1060*100, 1850*100)
	}
	abroad, freelance := code("expenses", "travel", "abroad"), code("income", "freelance")
	if got[abroad] != 385*100 || got[freelance] != -800*100 {
		t.Errorf("travel = %d, freelance = %d, want %d, %d", got[abroad], got[freelance], 385*100, -800*100)
	}
	cash, checking, savings := code("assets", "cash"), code("assets", "bank", "checking"), code("assets", "bank", "savings")
	if got[cash] <= 0 || got[checking] <= 0 || got[savings] <= 0 {
		t.Errorf("cash/bank balances must stay positive: %d %d %d", got[cash], got[checking], got[savings])
	}
	if n := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE account_kind_id = 'assets' AND balance < 0`); n != 0 {
		t.Errorf("%d asset accounts have a negative balance", n)
	}
	assertNestedSet(t, env)
}

// assertTestDataForeign проверяет иностранные счета, торговые счета, курсы и непроведенные операции с валютами.
func assertTestDataForeign(t *testing.T, env *testEnv, list []ledger.Batch, lang i18n.Lang, def ledger.CurrencyID,
	foreign [2]ledger.CurrencyID) {
	t.Helper()
	code := func(slugs ...string) string { return ledger.ChartFullCode(lang, slugs...) }
	for acc, cur := range map[string]ledger.CurrencyID{code("assets", "foreign"): def,
		code("assets", "foreign", "foreign_first"): foreign[0], code("assets", "foreign", "foreign_second"): foreign[1],
		code("income", "freelance"): foreign[1], code("expenses", "travel"): def,
		code("expenses", "travel", "abroad"): foreign[0], code("assets", "bank", "checking"): def} {
		if got := env.queryStr(`SELECT currency_id FROM ledger_accounts WHERE full_code = ?`, acc); got != string(cur) {
			t.Errorf("currency of %s = %s, want %s", acc, got, cur)
		}
	}
	if got := env.queryStr(`SELECT name FROM ledger_accounts WHERE full_code = ?`, code("assets", "foreign", "foreign_second")); got !=
		i18n.T(lang, "account.bank_foreign_account")+" "+string(foreign[1]) {
		t.Errorf("name of the second foreign account = %q", got)
	}
	// Торговые счета создаются проведением обменов: группа верхнего уровня вида trading и по одному счету на
	// валюту по умолчанию и обе иностранные.
	group := code("trading")
	if got := env.queryStr(`SELECT level || '|' || account_kind_id || '|' || ifnull(trading_currency_id, '') || '|' || name
	    FROM ledger_accounts WHERE full_code = ?`, group); got != "0|trading||"+i18n.T(lang, "account.trading") {
		t.Errorf("trading group = %q", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE level = 0 AND lft > (SELECT lft FROM ledger_accounts
	    WHERE full_code = ?)`, group); got != 0 {
		t.Errorf("%d roots after the trading group, want it to be the last root", got)
	}
	for _, cur := range []ledger.CurrencyID{def, foreign[0], foreign[1]} {
		if n := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE trading_currency_id = ? AND currency_id = ?
		    AND account_kind_id = 'trading' AND level = 1 AND full_code = ?`, string(cur), string(cur),
			group+ledger.FullCodeSeparator+string(cur)); n != 1 {
			t.Errorf("trading accounts of %s = %d, want 1", cur, n)
		}
	}
	if n := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE trading_currency_id IS NOT NULL`); n != 3 {
		t.Errorf("trading accounts = %d, want 3", n)
	}
	// Курсы: три покупки/продажи первой иностранной валюты и две - второй, все по разным курсам.
	for i, want := range []int64{3, 2} {
		n := env.queryInt(`SELECT count(*) FROM exchange_rates WHERE (from_currency_id = ? AND to_currency_id = ?)
		    OR (from_currency_id = ? AND to_currency_id = ?)`, string(foreign[i]), string(def), string(def), string(foreign[i]))
		if n != want {
			t.Errorf("rates of %s and %s = %d, want %d", foreign[i], def, n, want)
		}
		distinct := env.queryInt(`SELECT count(DISTINCT from_amount || '/' || to_amount) FROM exchange_rates
		    WHERE (from_currency_id = ? AND to_currency_id = ?) OR (from_currency_id = ? AND to_currency_id = ?)`,
			string(foreign[i]), string(def), string(def), string(foreign[i]))
		if distinct != want {
			t.Errorf("distinct rates of %s and %s = %d, want %d", foreign[i], def, distinct, want)
		}
	}
	// Курсы выводятся только из проведенных обменов: по одному на проведенный обмен (все они различны).
	exchanges := 0
	for _, b := range list {
		if b.Posted && b.Operation.ID == ledger.CurrencyExchange {
			exchanges++
		}
	}
	if n := env.queryInt(`SELECT count(*) FROM exchange_rates`); n != int64(exchanges) || exchanges != 5 {
		t.Errorf("rates = %d, posted exchanges = %d, want 5 each", n, exchanges)
	}
	// Непроведенные операции с валютами.
	byNote := map[string]ledger.Batch{}
	for _, b := range list {
		byNote[b.Notes] = b
	}
	currencies := func(b ledger.Batch) map[ledger.CurrencyID]bool {
		res := map[ledger.CurrencyID]bool{}
		for _, l := range b.Lines {
			res[l.Currency.ID] = true
		}
		return res
	}
	planned := byNote[i18n.T(lang, "testdata.fx_planned_purchase")]
	if planned.Posted || planned.Operation.ID != ledger.CurrencyExchange || len(planned.Lines) != 2 || len(currencies(planned)) != 2 {
		t.Errorf("planned purchase = %+v, want an unposted batch with 2 lines in 2 currencies", planned)
	}
	for _, l := range planned.Lines {
		if l.AccountFullCode == "" || l.Amount == 0 || strings.HasPrefix(l.AccountFullCode, code("trading")) {
			t.Errorf("planned purchase line = %+v", l)
		}
	}
	three := byNote[i18n.T(lang, "testdata.draft_three_currencies")]
	if three.Posted || three.Operation.ID != ledger.CurrencyExchange || len(currencies(three)) != 3 {
		t.Errorf("three-currency draft = %+v, want an unposted batch in 3 currencies", three)
	}
	incomplete := byNote[i18n.T(lang, "testdata.fx_draft_incomplete")]
	zero := 0
	for _, l := range incomplete.Lines {
		if l.Amount == 0 {
			zero++
		}
	}
	if incomplete.Posted || incomplete.Operation.ID != ledger.CurrencyExchange || zero != 1 || !currencies(incomplete)[foreign[1]] {
		t.Errorf("incomplete foreign draft = %+v, want an unposted batch with one zero line in %s", incomplete, foreign[1])
	}
	// Непроведенные операции не меняют остатки: торговых проводок в них нет.
	for _, b := range list {
		if b.Posted {
			continue
		}
		for _, l := range b.Lines {
			if strings.HasPrefix(l.AccountFullCode, code("trading")) {
				t.Errorf("unposted batch %d has a trading line %+v", b.ID, l)
			}
		}
	}
}

func TestTestDataNotesLocalized(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	en := testDataEnv(t, at, "en_US", 100)
	ru := testDataEnv(t, at, "ru_RU", 100)
	enList, _ := en.svc.ListBatches(en.ctx, ledger.BatchFilter{})
	ruList, _ := ru.svc.ListBatches(ru.ctx, ledger.BatchFilter{})
	if len(enList) != len(ruList) || len(enList) == 0 {
		t.Fatalf("batches: en = %d, ru = %d", len(enList), len(ruList))
	}
	for i := range enList {
		if enList[i].Notes == "" || ruList[i].Notes == "" || enList[i].Notes == ruList[i].Notes {
			t.Errorf("batch %d notes: en = %q, ru = %q", i, enList[i].Notes, ruList[i].Notes)
		}
	}
}

func TestTestDataKeysTranslated(t *testing.T) {
	for _, b := range testBatches() {
		for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
			if got := i18n.T(lang, b.noteKey); got == "" || got == b.noteKey {
				t.Errorf("%s: no translation of %s", lang, b.noteKey)
			}
		}
	}
}

func TestNoTestDataNoOperations(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.queryInt("SELECT count(*) FROM ledger_batch"); got != 0 {
		t.Errorf("batches = %d, want 0", got)
	}
}
