package database

import (
	"reflect"
	"slices"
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
	env.createClosed("a.ledgerit", p, Options{})
	return env
}

// Число тестовых операций: проведенные и непроведенные.
const (
	testDataPosted   = 76 // закрытие периода, 31 общая операция, 3 от обменов, 5 от складских журналов, 3 от закупок, 2 от продаж, 12 по номенклатуре FIFO (2 закупки, 4 журнала, продажа, поставка, платеж и возврат по договору с поставщиком, 2 ручные операции с партиями), 4 от операций краткосрочного вклада (пополнение, проценты, 2 снятия), 2 от выплат, 4 от операций вклада, 2 от прочих платежей (вклад и кредит), 1 от получения кредита, 2 от платежей по кредиту 1 от платежа по кредитной карте и 3 от движений по счету (погашение карты с расчетного счета и 2 по карте)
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
	assertTestDataPeriodClose(t, env, at)
	foreign := ledger.TestForeignCurrencies(def)
	assertTestDataInvariants(t, env, list, lang, denom)
	assertTestDataForeign(t, env, list, lang, def, foreign)
}

// assertTestDataPeriodClose проверяет закрытие периода тестовых данных: одно, на последний день позапрошлого месяца
// (по UTC-месяцам тестовых данных), с итогами в валюте БД и обеих иностранных.
func assertTestDataPeriodClose(t *testing.T, env *testEnv, at time.Time) {
	t.Helper()
	first := time.Date(at.UTC().Year(), at.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	want := tdYMD(first.AddDate(0, -1, -1))
	list, err := env.svc.ListPeriodCloses(env.ctx)
	if err != nil || len(list.Closes) != 1 || list.ClosedThrough != want || list.Closes[0].CloseDate != want {
		t.Fatalf("period closes = %+v, err = %v, want one through %d", list, err, want)
	}
	if n := len(list.Closes[0].Totals); n != 3 {
		t.Errorf("period close totals = %+v, want 3 currencies", list.Closes[0].Totals)
	}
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
		case ledger.General, ledger.CurrencyExchange, ledger.InventIncome, ledger.InventWriteoff, ledger.InventTransfer,
			ledger.InventCorrection, ledger.Purch, ledger.Sales, ledger.ContractWorkPayout,
			ledger.ContractDepositTopup, ledger.ContractDepositInterest, ledger.ContractOtherPayment, ledger.ContractLoanDrawdown,
			ledger.ContractLoanPayment, ledger.AccountMovement, ledger.ContractVendorDelivery, ledger.ContractVendorPayment,
			ledger.ContractVendorRefund, ledger.ContractDepositWithdraw:
		case ledger.PeriodClosing:
			// Закрытие периода: проводки во всех валютах счетов доходов и расходов, без торговых.
			if trading != 0 {
				t.Errorf("period close batch %d has %d trading lines", b.ID, trading)
			}
		default:
			t.Errorf("batch %d has operation %q", b.ID, b.Operation.ID)
		}
		// Проведенная операция - в одной валюте без торговых проводок либо обмен: две валюты и по две торговые
		// проводки (по одной на валюту); обычные операции в иностранной валюте целиком - одна валюта.
		if b.Posted && b.Operation.ID != ledger.PeriodClosing && (len(perCurrency) > 2 || len(perCurrency) == 2 && trading != 2 || len(perCurrency) == 1 && trading != 0) {
			t.Errorf("posted batch %d: %d currencies, %d trading lines", b.ID, len(perCurrency), trading)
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
	// Остаточный долг по займу, дебиторка и долг по карте (620 покупок минус платеж 200 по договору кредитной карты, затем
	// движения по карте: переводы на карту 450, покупки и аренда 275, перевод с карты 100).
	for acc, want := range map[string]int64{code("liabilities", "loans"): -1000 * d, code("assets", "receivables"): 200 * d,
		code("liabilities", "credit_card"): -345 * d} {
		if got[acc] != want {
			t.Errorf("balance of %s = %d, want %d", acc, got[acc], want)
		}
	}
	// Остатки иностранных счетов: в минимальных единицах иностранных валют (делитель 100).
	foreignA, foreignB := code("assets", "foreign", "foreign_first"), code("assets", "foreign", "foreign_second")
	if got[foreignA] != 1349*100 || got[foreignB] != 1650*100 {
		t.Errorf("foreign balances = %d, %d, want %d, %d", got[foreignA], got[foreignB], 1349*100, 1650*100)
	}
	// Поездки за границу и внештатный доход - в позапрошлом месяце: закрытие периода перенесло их на созданные им субсчета
	// своих валют счетов итога.
	abroad, freelance := code("expenses", "travel", "abroad"), code("income", "freelance")
	if got[abroad] != 0 || got[freelance] != 0 {
		t.Errorf("travel = %d, freelance = %d, want 0 after the period close", got[abroad], got[freelance])
	}
	foreign := ledger.TestForeignCurrencies(ledger.CurrencyID(env.queryStr(`SELECT default_currency_id FROM settings`)))
	resultExpenseA := code("equity", "retained_expenses") + ledger.FullCodeSeparator + string(foreign[0])
	resultIncomeB := code("equity", "retained_income") + ledger.FullCodeSeparator + string(foreign[1])
	if got[resultExpenseA] != 385*100 || got[resultIncomeB] != -800*100 {
		t.Errorf("results = %d, %d, want %d, %d", got[resultExpenseA], got[resultIncomeB], 385*100, -800*100)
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
	// Торговые счета создаются вместе с валютами: группа верхнего уровня вида trading и по одному счету на
	// валюту по умолчанию и обе иностранные.
	group := code("trading")
	if got := env.queryStr(`SELECT level || '|' || account_kind_id || '|' || ifnull((CASE WHEN account_kind_id = 'trading' AND is_virtual = 0 THEN currency_id END), '') || '|' || name
	    FROM ledger_accounts WHERE full_code = ?`, group); got != "0|trading||"+i18n.T(lang, "account.trading") {
		t.Errorf("trading group = %q", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE level = 0 AND lft > (SELECT lft FROM ledger_accounts
	    WHERE full_code = ?)`, group); got != 0 {
		t.Errorf("%d roots after the trading group, want it to be the last root", got)
	}
	for _, cur := range []ledger.CurrencyID{def, foreign[0], foreign[1]} {
		if n := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = ? AND currency_id = ?
		    AND account_kind_id = 'trading' AND level = 1 AND full_code = ?`, string(cur), string(cur),
			group+ledger.FullCodeSeparator+string(cur)); n != 1 {
			t.Errorf("trading accounts of %s = %d, want 1", cur, n)
		}
	}
	if n := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0`); n != 3 {
		t.Errorf("trading accounts = %d, want 3", n)
	}
	// Курсы: проведение сохраняет курс операции, только если у пары еще нет курса на ее дату или раньше, поэтому у
	// каждой пары валют тестовых данных ровно один курс - от самой ранней операции.
	for i, want := range []int64{1, 1} {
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
	// Курсы выводятся только из проведенных операций в двух валютах: по одному на пару валют (первая проведенная
	// операция пары; более поздние курс не сохраняют).
	exchanges := 0
	pairs := map[string]bool{}
	for _, b := range list {
		if cs := batchCurrencies(b); b.Posted && len(cs) == 2 {
			exchanges++
			var ids []string
			for c := range cs {
				ids = append(ids, string(c))
			}
			slices.Sort(ids)
			pairs[strings.Join(ids, "/")] = true
		}
	}
	if n := env.queryInt(`SELECT count(*) FROM exchange_rates`); n != int64(len(pairs)) || exchanges != 10 {
		t.Errorf("rates = %d, currency pairs = %d, posted exchanges = %d, want one rate per pair and 10 exchanges", n,
			len(pairs), exchanges)
	}
	// Непроведенные операции с валютами.
	byNote := map[string]ledger.Batch{}
	for _, b := range list {
		byNote[b.Notes] = b
	}
	currencies := batchCurrencies
	planned := byNote[i18n.T(lang, "testdata.fx_planned_purchase")]
	if planned.Posted || len(planned.Lines) != 4 || len(currencies(planned)) != 2 {
		t.Errorf("planned purchase = %+v, want an unposted batch with 4 lines in 2 currencies", planned)
	}
	for _, l := range planned.Lines {
		if l.AccountFullCode == "" || l.Amount == 0 {
			t.Errorf("planned purchase line = %+v", l)
		}
	}
	three := byNote[i18n.T(lang, "testdata.draft_three_currencies")]
	if three.Posted || len(currencies(three)) != 3 {
		t.Errorf("three-currency draft = %+v, want an unposted batch in 3 currencies", three)
	}
	incomplete := byNote[i18n.T(lang, "testdata.fx_draft_incomplete")]
	zero := 0
	for _, l := range incomplete.Lines {
		if l.Amount == 0 {
			zero++
		}
	}
	if incomplete.Posted || zero != 1 || !currencies(incomplete)[foreign[1]] {
		t.Errorf("incomplete foreign draft = %+v, want an unposted batch with one zero line in %s", incomplete, foreign[1])
	}
}

// batchCurrencies возвращает множество валют проводок операции.
func batchCurrencies(b ledger.Batch) map[ledger.CurrencyID]bool {
	res := map[ledger.CurrencyID]bool{}
	for _, l := range b.Lines {
		res[l.Currency.ID] = true
	}
	return res
}

// Тестовые обмены валюты (exchange_table): три разнесенных и один черновик; разнесенные связаны с
// автоматическими операциями главной книги, их торговые счета сходятся в ноль по каждой валюте.
func TestTestDataExchanges(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		env := testDataEnv(t, at, lang, 100)
		first := FormatDateTime(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
		list, err := env.svc.ListExchanges(env.ctx, ledger.ExchangeFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != len(testExchanges()) {
			t.Fatalf("exchanges = %d, want %d", len(list), len(testExchanges()))
		}
		var posted, drafts int
		for _, x := range list {
			if x.DateTime >= first || x.Note == "" || x.FromAmount <= 0 || x.ToAmount <= 0 {
				t.Errorf("exchange %d = %+v", x.ID, x)
			}
			if !x.Posted {
				drafts++
				if x.BatchID != 0 {
					t.Errorf("draft exchange %d has batch %d", x.ID, x.BatchID)
				}
				continue
			}
			posted++
			if n := env.queryInt(`SELECT count(*) FROM ledger_batch WHERE id = ? AND ledger_operation_id = 'currency_exchange'
			    AND (SELECT is_auto FROM ledger_operation WHERE id = ledger_operation_id) = 1 AND posted = 1 AND (SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ?) = 4`,
				int64(x.BatchID), int64(x.BatchID)); n != 1 {
				t.Errorf("exchange %d: batch %d is not a posted automatic currency exchange with 4 lines", x.ID, x.BatchID)
			}
		}
		if posted != 3 || drafts != 1 {
			t.Errorf("%s: posted = %d, drafts = %d, want 3 and 1", lang, posted, drafts)
		}
		// Проводки каждой автоматической операции обмена, включая торговые счета, сбалансированы в каждой валюте.
		if bad := env.queryInt(`SELECT count(*) FROM (SELECT t.ledger_batch_id, a.currency_id FROM ledger_trans t
		    JOIN ledger_accounts a ON a.id = t.ledger_account_id JOIN ledger_batch b ON b.id = t.ledger_batch_id
		    WHERE b.ledger_operation_id = 'currency_exchange' GROUP BY t.ledger_batch_id, a.currency_id HAVING sum(t.amount) <> 0)`); bad != 0 {
			t.Errorf("%d unbalanced currencies in exchange batches", bad)
		}
	}
}

// Ключи примечаний тестовых обменов переведены на оба языка.
func TestTestDataExchangeKeysTranslated(t *testing.T) {
	for _, x := range testExchanges() {
		for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
			if got := i18n.T(lang, x.noteKey); got == "" || got == x.noteKey {
				t.Errorf("%s: no translation of %s", lang, x.noteKey)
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
	if got := env.queryInt("SELECT count(*) FROM exchange_table"); got != 0 {
		t.Errorf("exchanges = %d, want 0", got)
	}
}

// Тестовые складские журналы: число по типам операций, проведенные и черновики, даты, примечания, справочники
// (счета набора аналитик и складов) и остатки номенклатуры.
func TestTestDataInvent(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		env := testDataEnv(t, at, lang, 100)
		first := FormatDateTime(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
		list, err := env.svc.ListInventJournals(env.ctx, ledger.InventFilter{})
		if err != nil {
			t.Fatal(err)
		}
		fifoInvents, _, _ := testFIFOCounts()
		if len(list) != len(testInvents())+fifoInvents {
			t.Fatalf("%s: invent journals = %d, want %d", lang, len(list), len(testInvents())+fifoInvents)
		}
		type key struct {
			op     ledger.InventOperationID
			posted bool
		}
		got := map[key]int{}
		for _, j := range list {
			got[key{j.Operation.ID, j.Posted}]++
			if j.DateTime >= first || j.Note == "" || len(j.Lines) == 0 || j.Posted != (j.BatchID != 0) {
				t.Errorf("%s: journal %d = %+v", lang, j.ID, j)
			}
		}
		want := map[key]int{}
		for _, op := range ledger.InventOperations() {
			want[key{op, true}], want[key{op, false}] = 1, 1
		}
		// Плюс разнесенные журналы FIFO: поступление, перемещение, списание и корректировка.
		for _, op := range ledger.InventOperations() {
			want[key{op, true}]++
		}
		want[key{ledger.InventIncomeOperation, true}] = 3
		delete(want, key{ledger.InventIncomeOperation, false})
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: journals by operation and posting = %v, want %v", lang, got, want)
		}
		// Поступление с парным счетом в иностранной валюте проведено с торговыми проводками.
		foreignIncome := env.queryInt(`SELECT count(*) FROM invent_journal j JOIN ledger_trans t ON t.ledger_batch_id = j.ledger_batch_id
		  WHERE j.note = ? AND t.ledger_account_id IN (SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading')`,
			i18n.T(lang, "testdata.invent_income_foreign"))
		if foreignIncome != 2 {
			t.Errorf("%s: trading lines of the foreign receipt = %d, want 2", lang, foreignIncome)
		}
		// Справочники: счета складов заданы, остатки неотрицательны, перемещение дало остаток на втором складе.
		if n := env.queryInt(`SELECT count(*) FROM location WHERE account_id IS NOT NULL`); n != 2 {
			t.Errorf("%s: locations with an account = %d, want 2", lang, n)
		}
		if n := env.queryInt(`SELECT count(DISTINCT location_id) FROM item_stocks WHERE qty > 0`); n != 2 {
			t.Errorf("%s: locations with stock = %d, want 2", lang, n)
		}
		if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE qty < 0`); n != 0 {
			t.Errorf("%s: negative stocks = %d, want 0", lang, n)
		}
	}
}

func TestTestDataPurchSales(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		env := testDataEnv(t, at, lang, 100)
		first := FormatDateTime(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
		purch, err := env.svc.ListPurchTables(env.ctx, ledger.PurchFilter{})
		if err != nil {
			t.Fatal(err)
		}
		sales, err := env.svc.ListSalesTables(env.ctx, ledger.SalesFilter{})
		if err != nil {
			t.Fatal(err)
		}
		_, fifoPurch, fifoSales := testFIFOCounts()
		if len(purch) != len(testPurchases())+fifoPurch || len(sales) != len(testSales())+fifoSales {
			t.Fatalf("%s: purchases = %d, sales = %d", lang, len(purch), len(sales))
		}
		postedP, postedS := 0, 0
		for _, p := range purch {
			if p.DateTime >= first || p.Note == "" || len(p.Lines) == 0 || p.Posted != (p.BatchID != 0) {
				t.Errorf("%s: purchase %d = %+v", lang, p.ID, p)
			}
			if p.Posted {
				postedP++
			}
		}
		for _, s := range sales {
			if s.DateTime >= first || s.Note == "" || len(s.Lines) == 0 || s.Posted != (s.BatchID != 0) {
				t.Errorf("%s: sale %d = %+v", lang, s.ID, s)
			}
			if s.Posted {
				postedS++
			}
		}
		// Закупки: 3 обычных и 2 FIFO разнесены, один черновик; продажи: 2 обычных и одна FIFO разнесены, два черновика.
		if postedP != 5 || len(purch)-postedP != 1 || postedS != 3 || len(sales)-postedS != 2 {
			t.Errorf("%s: posted purchases %d of %d, posted sales %d of %d", lang, postedP, len(purch), postedS, len(sales))
		}
		if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE qty < 0`); n != 0 {
			t.Errorf("%s: negative stocks = %d, want 0", lang, n)
		}
		// Закупка с иностранного счета разнесена с торговыми проводками.
		trading := env.queryInt(`SELECT count(*) FROM purch_table d JOIN ledger_trans t ON t.ledger_batch_id = d.ledger_batch_id
		  WHERE d.note = ? AND t.ledger_account_id IN (SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading')`,
			i18n.T(lang, "testdata.purch_foreign"))
		if trading != 2 {
			t.Errorf("%s: trading lines of the foreign purchase = %d, want 2", lang, trading)
		}
		// Материалы списаны в расход при закупке: у группы задан признак, у строки есть счет расходов.
		expensed := 0
		for _, p := range purch {
			for _, l := range p.Lines {
				if l.Expensed && l.ExpenseAccount.ID != 0 {
					expensed++
				}
			}
		}
		if expensed != 1 {
			t.Errorf("%s: expensed purchase lines = %d, want 1", lang, expensed)
		}
	}
}

// Тестовые движения по счету: погашение карты с расчетного счета, два разнесенных по кредитной карте и черновик,
// даты раньше текущего месяца, примечания строк копируются в проводки, набор аналитик по умолчанию счета аренды
// попадает в проводку; приходов с денежных счетов нет (переводы введены у отправителя).
func TestTestDataAccountMovements(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		env := testDataEnv(t, at, lang, 100)
		first := FormatDateTime(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
		list, err := env.svc.ListAccountMovements(env.ctx, ledger.AccountMovementFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != len(testAccountMovements()) {
			t.Fatalf("%s: account movements = %d, want %d", lang, len(list), len(testAccountMovements()))
		}
		card, checking := ledger.ChartFullCode(lang, tdCreditCard...), ledger.ChartFullCode(lang, tdChecking...)
		posted, fromChecking := 0, 0
		for _, d := range list {
			if d.DateTime >= first || d.Note == "" || len(d.Lines) == 0 || d.Posted != (d.BatchID != 0) ||
				(d.Account.FullCode != card && d.Account.FullCode != checking) {
				t.Errorf("%s: account movement %d = %+v", lang, d.ID, d)
			}
			if d.Posted {
				posted++
			}
			if d.Account.FullCode == checking {
				fromChecking++
			}
			for i, l := range d.Lines {
				if l.Amount > 0 && (l.Account.FullCode == checking || l.Account.FullCode == card) {
					t.Errorf("%s: account movement %d line %d is an income from a money account", lang, d.ID, i)
				}
			}
		}
		if posted != 3 || fromChecking != 1 {
			t.Errorf("%s: posted account movements = %d, from checking = %d, want 3 and 1", lang, posted, fromChecking)
		}
		if n := env.queryInt(`SELECT count(*) FROM ledger_trans t JOIN account_movement_table d ON d.ledger_batch_id = t.ledger_batch_id
		  WHERE t.note = ?`, i18n.T(lang, "testdata.loan_card_payment")); n != 4 {
			t.Errorf("%s: GL lines with the line note = %d, want 4", lang, n)
		}
		// Набор аналитик строки (арендодатель) - в обеих проводках пары.
		landlord := int64(env.analyticSetID(tdLandlord))
		if n := env.queryInt(`SELECT count(*) FROM ledger_trans t JOIN account_movement_table d ON d.ledger_batch_id = t.ledger_batch_id
		  WHERE t.analytic_set_id = ?`, landlord); n != 2 {
			t.Errorf("%s: GL lines with the landlord analytic set = %d, want 2", lang, n)
		}
	}
}

// testFIFOCounts возвращает число складских журналов, закупок и продаж среди testFIFOSteps.
func testFIFOCounts() (invents, purch, sales int) {
	for _, s := range testFIFOSteps() {
		switch {
		case s.purch != nil:
			purch++
		case s.sale != nil:
			sales++
		default:
			invents++
		}
	}
	return invents, purch, sales
}

// Тестовые данные FIFO: группа с собственным способом FIFO, партии кофе и чая (закупки, поступление и поставка по
// договору с поставщиком), расход по партиям (продажа, перемещение, списание, недостача) и открытые остатки партий;
// договор с поставщиком открыт, поставка, платеж и возврат переплаты проведены, черновик поставки не проведен, счет
// расчетов с поставщиками закрыт в ноль.
func TestTestDataFIFO(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		env := testDataEnv(t, at, lang, 100)
		if got := env.queryStr(`SELECT ifnull(cost_method_id, '') FROM item_group WHERE code = ?`, tdGroupFIFO); got != string(ledger.CostFIFO) {
			t.Errorf("%s: cost method of the FIFO group = %q", lang, got)
		}
		// Партии в очереди FIFO: номенклатура, номер партии в очереди, склад, остаток (целые единицы) и стоимость.
		got := env.queryStr(`SELECT ifnull(group_concat(x, ','), '') FROM (SELECT
		    CASE i.name WHEN ? THEN 'coffee' ELSE 'tea' END || ':' ||
		    (SELECT count(*) FROM item_lot p JOIN ledger_batch pb ON pb.id = p.ledger_batch_id
		      WHERE p.item_id = l.item_id AND (pb.date_time, p.id) <= (lb.date_time, l.id)) || ':' ||
		    loc.code || ':' || (s.qty / u.denom) || '/' || (s.amount / 100) AS x
		  FROM item_lot l JOIN ledger_batch lb ON lb.id = l.ledger_batch_id JOIN item i ON i.id = l.item_id JOIN unit u ON u.id = i.unit_id
		  JOIN item_stocks s ON s.item_lot_id = l.id AND s.item_id = l.item_id AND s.qty <> 0 JOIN location loc ON loc.id = s.location_id
		  ORDER BY i.name = ? DESC, lb.date_time, l.id, loc.code)`, i18n.T(lang, tdCoffeeKey), i18n.T(lang, tdCoffeeKey))
		want := "coffee:2:MAIN:3/36,coffee:2:" + tdLocationSecond + ":3/36,coffee:3:MAIN:5/65,coffee:4:MAIN:4/52,coffee:5:MAIN:6/90,tea:2:MAIN:8/20"
		if got != want {
			t.Errorf("%s: open FIFO lots = %q, want %q", lang, got, want)
		}
		if n := env.queryInt(`SELECT count(*) FROM item_lot`); n != 7 {
			t.Errorf("%s: item lots = %d, want 7", lang, n)
		}
		// Ручные операции: приход в партию, созданную пользователем (партия принадлежит этой операции, дата партии - дата
		// операции, строка ссылается на нее), и списание из существующей партии другой операции.
		if got := env.queryStr(`SELECT ifnull(group_concat(x, ','), '') FROM (SELECT o.id || ':' || (l.ledger_batch_id = t.ledger_batch_id) || ':' || (t.qty / u.denom) AS x
		    FROM ledger_trans t JOIN ledger_batch o ON o.id = t.ledger_batch_id JOIN item_lot l ON l.id = t.item_lot_id
		    JOIN item i ON i.id = t.item_id JOIN unit u ON u.id = i.unit_id
		    WHERE o.ledger_operation_id = 'general' AND o.posted = 1 AND t.location_id IS NOT NULL ORDER BY o.date_time)`); strings.Count(got, ",") != 1 ||
			!strings.HasSuffix(strings.Split(got, ",")[0], ":1:6") || !strings.HasSuffix(strings.Split(got, ",")[1], ":0:-1") {
			t.Errorf("%s: manual FIFO lines = %q, want a receipt into an own lot (6) and an expense of another batch's lot (-1)", lang, got)
		}
		// Проводки по номенклатуре FIFO со складом ссылаются на партию; у остальной номенклатуры партии нет.
		if n := env.queryInt(`SELECT count(*) FROM ledger_trans t JOIN item i ON i.id = t.item_id JOIN item_group g ON g.id = i.item_group_id
		    WHERE t.location_id IS NOT NULL AND (t.item_lot_id IS NULL) = (g.code = ?)`, tdGroupFIFO); n != 0 {
			t.Errorf("%s: stock lines with a wrong lot reference = %d", lang, n)
		}
		// Продажа взяла кофе из двух партий и чай из одной; списание чая - из двух.
		for note, wantLots := range map[string]int64{"testdata.fifo_sale": 3, "testdata.fifo_writeoff": 2} {
			if n := env.queryInt(`SELECT count(DISTINCT t.item_lot_id) FROM ledger_trans t
			    JOIN (SELECT ledger_batch_id, note FROM sales_table UNION ALL SELECT ledger_batch_id, note FROM invent_journal) d
			      ON d.ledger_batch_id = t.ledger_batch_id
			    WHERE d.note = ? AND t.item_lot_id IS NOT NULL AND t.qty < 0`, i18n.T(lang, note)); n != wantLots {
				t.Errorf("%s: lots consumed by %s = %d, want %d", lang, note, n, wantLots)
			}
		}
		// Договор с поставщиком: поставка, платеж с переплатой и возврат переплаты проведены, черновик поставки нет; расчеты
		// закрыты - остаток счета расчетов нулевой.
		if got := env.queryStr(`SELECT group_concat(x, ',') FROM (SELECT b.operation_id || ':' || b.posted AS x
		    FROM contract_batch b WHERE b.kind_id = 'vendor' ORDER BY b.date_time)`); got !=
			"open:1,delivery:1,payment:1,refund:1,delivery:0" {
			t.Errorf("%s: vendor contract operations = %q", lang, got)
		}
		if bal := env.queryInt(`SELECT balance FROM ledger_accounts WHERE full_code = ?`, ledger.ChartFullCode(lang, tdPayables...)); bal != 0 {
			t.Errorf("%s: payables balance = %d, want 0", lang, bal)
		}
	}
}
