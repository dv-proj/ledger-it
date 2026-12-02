package database

import (
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// postDT - дата и время операций в тестах проведения.
const postDT = 20260301101500

// postEnv создает БД с тестовым планом счетов, где касса (1~10) ведется в CHF, а расчеты (1~30) - в JPY.
func postEnv(t *testing.T) *testEnv {
	t.Helper()
	env := batchEnv(t)
	env.setAccount(cCash, "CHF", 0)
	env.setAccount(cReceivables, "JPY", 0)
	// Торговые счета CHF и JPY: тестовые данные создают их только для валюты по умолчанию и иностранных валют.
	env.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(env.ctx, tx, []ledger.CurrencyID{"CHF", "JPY"}); err != nil {
			t.Fatal(err)
		}
	})
	return env
}

// inTx выполняет fn в транзакции и фиксирует ее.
func (e *testEnv) inTx(fn func(tx *sql.Tx)) {
	e.t.Helper()
	tx, err := e.svc.DB().BeginTx(e.ctx, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	fn(tx)
	if err = tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

// line создает проводку по счету с полным кодом fullCode; по счету зарплаты - с набором аналитик работодателя.
func (e *testEnv) line(fullCode string, amount ledger.Amount) ledger.BatchLineInput {
	e.t.Helper()
	l := ledger.BatchLineInput{AccountID: e.accountID(fullCode), Amount: amount}
	if fullCode == cSalary {
		l.AnalyticSetID = e.analyticSetID(cpEmployer)
	}
	return l
}

// newBatch сохраняет непроведенную операцию на время postDT.
func (e *testEnv) newBatch(lines ...ledger.BatchLineInput) ledger.BatchID {
	e.t.Helper()
	return e.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: lines}).ID
}

// newExchange сохраняет непроведенную операцию на время postDT: покупка 100.00 CHF за 110.00 USD с проводками
// по торговым счетам обеих валют, обнуляющими сумму каждой валюты (курс CHF/USD 10/11).
func (e *testEnv) newExchange() ledger.BatchID {
	e.t.Helper()
	return e.newBatch(e.line(cChecking, -11000), e.line(cTradingOf("USD"), 11000),
		e.line(cCash, 10000), e.line(cTradingOf("CHF"), -10000))
}

// post проводит операцию и проверяет отсутствие нарушений и ошибки.
func (e *testEnv) post(id ledger.BatchID) ledger.Batch {
	e.t.Helper()
	b, vs, err := e.svc.PostBatch(e.ctx, id)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("post batch %d: violations = %+v, err = %v", id, vs, err)
	}
	if !b.Posted || b.ID != id {
		e.t.Fatalf("posted batch = %+v", b)
	}
	return b
}

// unpost снимает проведение и проверяет отсутствие нарушений и ошибки.
func (e *testEnv) unpost(id ledger.BatchID) ledger.Batch {
	e.t.Helper()
	b, vs, err := e.svc.UnpostBatch(e.ctx, id)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("unpost batch %d: violations = %+v, err = %v", id, vs, err)
	}
	if b.Posted || b.ID != id {
		e.t.Fatalf("unposted batch = %+v", b)
	}
	return b
}

// balance возвращает остаток счета с полным кодом fullCode.
func (e *testEnv) balance(fullCode string) int64 {
	e.t.Helper()
	return e.queryInt(`SELECT balance FROM ledger_accounts WHERE full_code = ?`, fullCode)
}

// snapshot возвращает остатки всех счетов по полному коду; вместе с moved позволяет сравнивать изменения
// остатков поверх тестовых операций.
func (e *testEnv) snapshot() map[string]int64 {
	e.t.Helper()
	rows, err := e.svc.DB().QueryContext(e.ctx, `SELECT full_code, balance FROM ledger_accounts`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	res := map[string]int64{}
	for rows.Next() {
		var code string
		var bal int64
		if err = rows.Scan(&code, &bal); err != nil {
			e.t.Fatal(err)
		}
		res[code] = bal
	}
	return res
}

// moved возвращает изменение остатка счета с полным кодом fullCode относительно снимка base.
func (e *testEnv) moved(base map[string]int64, fullCode string) int64 {
	e.t.Helper()
	return e.balance(fullCode) - base[fullCode]
}

// dump возвращает содержимое таблиц, которые меняет проведение: по нему проверяется полный откат.
func (e *testEnv) dump() string {
	e.t.Helper()
	return e.queryStr(`SELECT
	  (SELECT group_concat(x, ';') FROM (SELECT id || '|' || lft || '|' || rgt || '|' || level || '|' || full_code || '|' ||
	     name || '|' || currency_id || '|' || balance || '|' || ifnull((CASE WHEN account_kind_id = 'trading' AND is_virtual = 0 THEN currency_id END), '') AS x
	     FROM ledger_accounts ORDER BY id)) || '#' ||
	  ifnull((SELECT group_concat(x, ';') FROM (SELECT id || '|' || ledger_batch_id || '|' ||
	     ifnull(ledger_account_id, '') || '|' || amount AS x FROM ledger_trans ORDER BY id)), '') || '#' ||
	  ifnull((SELECT group_concat(x, ';') FROM (SELECT id || '|' || date_time || '|' || from_currency_id || '|' ||
	     to_currency_id || '|' || from_amount || '|' || to_amount AS x FROM exchange_rates ORDER BY id)), '') || '#' ||
	  (SELECT group_concat(x, ';') FROM (SELECT id || '|' || date_time || '|' || posted AS x FROM ledger_batch ORDER BY id)) ||
	  '#' || ifnull((SELECT group_concat(name || '=' || seq, ';') FROM sqlite_sequence), '')`)
}

// rates возвращает сохраненные курсы как строки "date_time from/to from_amount/to_amount".
func (e *testEnv) rates() []string {
	e.t.Helper()
	list, err := e.svc.ListExchangeRates(e.ctx, ledger.RateFilter{})
	if err != nil {
		e.t.Fatal(err)
	}
	var res []string
	for _, r := range list {
		res = append(res, itoa(r.DateTime)+" "+string(r.From.ID)+"/"+string(r.To.ID)+" "+
			itoa(int64(r.FromAmount))+"/"+itoa(int64(r.ToAmount)))
	}
	return res
}

// ratesSince возвращает курсы, которых нет в base (снимок env.rates() до действия): тестовые данные уже
// содержат курсы, выведенные при проведении тестовых операций.
func (e *testEnv) ratesSince(base []string) []string {
	e.t.Helper()
	var res []string
	for _, r := range e.rates() {
		if !slices.Contains(base, r) {
			res = append(res, r)
		}
	}
	return res
}

// tradingCount возвращает число торговых счетов.
func (e *testEnv) tradingCount() int64 {
	e.t.Helper()
	return e.queryInt(`SELECT count(*) FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0`)
}

// lineCodes возвращает проводки операции как пары "полный код счета: сумма".
func lineCodes(b ledger.Batch) []string {
	res := make([]string, len(b.Lines))
	for i, l := range b.Lines {
		res[i] = l.AccountFullCode + ": " + itoa(int64(l.Amount))
	}
	return res
}

// postViolations проводит операцию, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *testEnv) postViolations(id ledger.BatchID) []ledger.Violation {
	e.t.Helper()
	before := e.dump()
	b, vs, err := e.svc.PostBatch(e.ctx, id)
	if err != nil {
		e.t.Fatalf("post batch %d: err = %v", id, err)
	}
	if len(vs) == 0 || b.ID != 0 {
		e.t.Fatalf("post batch %d: batch = %+v, want violations", id, b)
	}
	if after := e.dump(); after != before {
		e.t.Errorf("database changed after rejected posting:\nbefore %s\nafter  %s", before, after)
	}
	return vs
}

func TestPostUnpostSameCurrency(t *testing.T) {
	env := postEnv(t)
	b0 := env.snapshot()
	trading, rates := env.tradingCount(), env.rates()
	id := env.newBatch(env.line(cChecking, 1500), env.line(cChecking, 500), env.line(cSalary, -2000))
	b := env.post(id)
	if got := lineCodes(b); !reflect.DeepEqual(got, []string{cChecking + ": 1500", cChecking + ": 500", cSalary + ": -2000"}) {
		t.Errorf("lines = %v", got)
	}
	if env.moved(b0, cChecking) != 2000 || env.moved(b0, cSalary) != -2000 {
		t.Errorf("balances = %d, %d", env.moved(b0, cChecking), env.moved(b0, cSalary))
	}
	if env.queryInt(`SELECT posted FROM ledger_batch WHERE id = ?`, int64(id)) != 1 {
		t.Error("batch must be stored as posted")
	}
	if got := env.tradingCount(); got != trading {
		t.Errorf("trading accounts = %d, want %d: one currency adds none", got, trading)
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("new rates = %v, want none", got)
	}
	// Остатки накапливаются операциями.
	env.post(env.newBatch(env.line(cChecking, -300), env.line(cFood, 300)))
	if env.moved(b0, cChecking) != 1700 || env.moved(b0, cFood) != 300 {
		t.Errorf("balances = %d, %d", env.moved(b0, cChecking), env.moved(b0, cFood))
	}
	u := env.unpost(id)
	if len(u.Lines) != 3 {
		t.Errorf("lines after unpost = %v", lineCodes(u))
	}
	if env.moved(b0, cChecking) != -300 || env.moved(b0, cSalary) != 0 || env.moved(b0, cFood) != 300 {
		t.Errorf("balances after unpost = %d, %d, %d", env.moved(b0, cChecking), env.moved(b0, cSalary), env.moved(b0, cFood))
	}
	// Повторное проведение после снятия.
	env.post(id)
	if env.moved(b0, cChecking) != 1700 {
		t.Errorf("balance after repost = %d", env.moved(b0, cChecking))
	}
}

func TestPostStateErrors(t *testing.T) {
	env := postEnv(t)
	id := env.newBatch(env.line(cChecking, 1), env.line(cSalary, -1))
	if _, vs, err := env.svc.UnpostBatch(env.ctx, id); err != nil ||
		!reflect.DeepEqual(violationKeys(vs), [][2]string{{"lines", "error.batch_not_posted"}}) {
		t.Errorf("unpost of an unposted batch: violations = %v, err = %v", vs, err)
	}
	env.post(id)
	if vs := env.postViolations(id); !reflect.DeepEqual(violationKeys(vs), [][2]string{{"lines", "error.batch_already_posted"}}) {
		t.Errorf("violations = %v", vs)
	}
	for _, unknown := range []ledger.BatchID{999, 0, -1} {
		if _, _, err := env.svc.PostBatch(env.ctx, unknown); !errors.Is(err, ErrBatchNotFound) {
			t.Errorf("post %d: err = %v", unknown, err)
		}
		if _, _, err := env.svc.UnpostBatch(env.ctx, unknown); !errors.Is(err, ErrBatchNotFound) {
			t.Errorf("unpost %d: err = %v", unknown, err)
		}
	}
	// Проведенную операцию нельзя изменить и удалить.
	want := []ledger.Violation{ledger.BatchPosted(id)}
	if _, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: id, Notes: "x"}); err != nil || !reflect.DeepEqual(vs, want) {
		t.Errorf("save posted: err = %v, violations = %v", err, vs)
	}
	if vs, err := env.svc.DeleteBatch(env.ctx, id); err != nil || !reflect.DeepEqual(vs, want) {
		t.Errorf("delete posted: err = %v, violations = %v", err, vs)
	}
	env.unpost(id)
	if _, err := env.svc.DeleteBatch(env.ctx, id); err != nil {
		t.Errorf("delete unposted: %v", err)
	}
}

// dropTradingAccounts удаляет группу торговых счетов и торговые счета (без проводок): новая БД создает их
// последним поддеревом, поэтому нумерация вложенных множеств остается сплошной.
func (e *testEnv) dropTradingAccounts() {
	e.t.Helper()
	if err := e.exec(`DELETE FROM ledger_accounts WHERE account_kind_id = 'trading'`); err != nil {
		e.t.Fatal(err)
	}
	assertNestedSet(e.t, e)
}

// putVirtualLine заменяет счет последней строки операции на виртуальный счет (группу торговых счетов) в обход проверки SaveBatch и триггеров БД.
func putVirtualLine(e *testEnv, id ledger.BatchID) {
	e.t.Helper()
	for _, q := range []string{`DROP TRIGGER ledger_trans_virtual_insert`, `DROP TRIGGER ledger_trans_virtual_update`} {
		if err := e.exec(q); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := e.exec(`UPDATE ledger_trans SET ledger_account_id = ? WHERE id = (SELECT max(id) FROM ledger_trans
	  WHERE ledger_batch_id = ?)`, int64(e.accountID(cTrading)), int64(id)); err != nil {
		e.t.Fatal(err)
	}
}

func TestPostViolations(t *testing.T) {
	unb := [2]string{"lines", "error.batch_unbalanced"}
	tests := []struct {
		name  string
		lines func(e *testEnv) []ledger.BatchLineInput
		// prepare меняет сохраненную операцию в обход SaveBatch.
		prepare func(e *testEnv, id ledger.BatchID)
		want    [][2]string
	}{
		{"one line", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5)}
		}, nil, [][2]string{{"lines", "error.batch_lines_required"}}},
		{"no lines", func(*testEnv) []ledger.BatchLineInput { return nil }, nil,
			[][2]string{{"lines", "error.batch_lines_required"}}},
		{"draft and zero lines with stored indexes", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{{}, e.line(cChecking, 5), {Amount: 7}, {}, e.line(cFood, 0), e.line(cBank, -5),
				e.line(cSalary, -7)}
		}, nil, [][2]string{{"lines[1].account_id", "error.batch_account_required"}}},
		{"one currency: unbalanced", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cSalary, -4)}
		}, nil, [][2]string{unb}},
		{"one currency: unbalanced with a trading line", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cTradingOf("USD"), -4)}
		}, nil, [][2]string{unb}},
		{"two currencies: unbalanced in each", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cCash, -5)}
		}, nil, [][2]string{unb, unb}},
		{"three currencies", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cCash, -5), e.line(cReceivables, 1)}
		}, nil, [][2]string{{"lines", "error.batch_max_currencies"}, unb, unb, unb}},
		{"three currencies, balanced in each", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cTradingOf("USD"), -5), e.line(cCash, 5),
				e.line(cTradingOf("CHF"), -5), e.line(cReceivables, 5), e.line(cTradingOf("JPY"), -5)}
		}, nil, [][2]string{{"lines", "error.batch_max_currencies"}}},
		{"two currencies: same signs of ordinary accounts", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, -5), e.line(cTradingOf("USD"), 5), e.line(cCash, -4),
				e.line(cTradingOf("CHF"), 4)}
		}, nil, [][2]string{{"lines", "error.batch_rate_sign"}}},
		{"two currencies: ordinary accounts sum to zero in a currency", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, -5), e.line(cChecking, 5), e.line(cCash, 4),
				e.line(cTradingOf("CHF"), -4)}
		}, nil, [][2]string{{"lines", "error.batch_rate_sign"}}},
		{"two currencies: unbalanced and same signs", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, -5), e.line(cCash, -4)}
		}, nil, [][2]string{unb, unb, {"lines", "error.batch_rate_sign"}}},
		{"virtual account in a line", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cSalary, -5)}
		}, putVirtualLine, [][2]string{{"lines[1].account_id", "error.batch_virtual_account"}}},
		{"invalid stored date", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cSalary, -5)}
		}, func(e *testEnv, id ledger.BatchID) {
			if err := e.exec(`UPDATE ledger_batch SET date_time = 20261340000000 WHERE id = ?`, int64(id)); err != nil {
				e.t.Fatal(err)
			}
		}, [][2]string{{"date_time", "error.batch_date_invalid"}}},
		{"operation without a handler", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cSalary, -5)}
		}, func(e *testEnv, id ledger.BatchID) {
			if err := e.exec(`INSERT INTO ledger_operation (id, label) VALUES ('future', 'Future')`); err != nil {
				e.t.Fatal(err)
			}
			if err := e.exec(`UPDATE ledger_batch SET ledger_operation_id = 'future' WHERE id = ?`, int64(id)); err != nil {
				e.t.Fatal(err)
			}
		}, [][2]string{{"operation_id", "error.batch_operation_unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := postEnv(t)
			id := env.newBatch(tt.lines(env)...)
			if tt.prepare != nil {
				tt.prepare(env, id)
			}
			vs := env.postViolations(id)
			if got := violationKeys(vs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("violations = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPostViolationParams(t *testing.T) {
	env := postEnv(t)
	vs := env.postViolations(env.newBatch(env.line(cChecking, 5), env.line(cCash, -4), env.line(cReceivables, 1)))
	if vs[0].Params["currencies"] != "CHF, JPY, USD" {
		t.Errorf("currencies params = %v", vs[0].Params)
	}
	vs = env.postViolations(env.newBatch(env.line(cChecking, -5), env.line(cTradingOf("USD"), 5), env.line(cCash, -4),
		env.line(cTradingOf("CHF"), 4)))
	if want := map[string]string{"from": "CHF", "to": "USD"}; !reflect.DeepEqual(vs[0].Params, want) {
		t.Errorf("rate sign params = %v, want %v", vs[0].Params, want)
	}
}

// Виртуальный счет в строке отклоняется уже при сохранении: нарушение по полю счета, БД не меняется.
func TestSaveBatchVirtualAccount(t *testing.T) {
	env := postEnv(t)
	before := env.dump()
	_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{DateTime: postDT, Lines: []ledger.BatchLineInput{
		env.line(cChecking, 5), {AccountID: env.accountID(cTrading), Amount: -5}}})
	if err != nil || !reflect.DeepEqual(violationKeys(vs), [][2]string{{"lines[1].account_id", "error.batch_virtual_account"}}) {
		t.Errorf("violations = %v, err = %v", vs, err)
	}
	if env.dump() != before {
		t.Error("database changed after a rejected save")
	}
}

// Общая операция в двух валютах: проводки остаются как введены (система ничего не добавляет), остатки меняются
// на суммы проводок, курс пары записывается на время операции.
func TestPostTwoCurrenciesWritesRate(t *testing.T) {
	env := postEnv(t)
	b0, rates := env.snapshot(), env.rates()
	accounts, trading := env.queryInt(`SELECT count(*) FROM ledger_accounts`), env.tradingCount()
	b := env.post(env.newExchange())
	want := []string{cChecking + ": -11000", cTradingOf("USD") + ": 11000", cCash + ": 10000", cTradingOf("CHF") + ": -10000"}
	if got := lineCodes(b); !reflect.DeepEqual(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 CHF/USD 10/11"}) {
		t.Errorf("new rates = %v", got)
	}
	for code, want := range map[string]int64{cChecking: -11000, cCash: 10000, cTradingOf("CHF"): -10000, cTradingOf("USD"): 11000} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	if env.queryInt(`SELECT count(*) FROM ledger_accounts`) != accounts || env.tradingCount() != trading {
		t.Error("posting must not create accounts")
	}
}

func TestPostDirectionWhenFirstCurrencySortsLater(t *testing.T) {
	env := postEnv(t)
	rates := env.rates()
	// Продано 1000 JPY (без дробной части) за 7.00 USD; первая строка - в USD, но курс JPY/USD.
	env.post(env.newBatch(env.line(cChecking, 700), env.line(cTradingOf("USD"), -700),
		env.line(cReceivables, -1000), env.line(cTradingOf("JPY"), 1000)))
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 JPY/USD 10/7"}) {
		t.Errorf("new rates = %v", got)
	}
}

// Курс берется только из строк по обычным счетам: суммы по торговым счетам на него не влияют.
func TestPostRateIgnoresTradingLines(t *testing.T) {
	env := postEnv(t)
	rates := env.rates()
	// Торговые строки распределены иначе (по несколько строк на валюту), итог по каждой валюте нулевой.
	env.post(env.newBatch(env.line(cChecking, -11000), env.line(cTradingOf("USD"), 5000), env.line(cTradingOf("USD"), 6000),
		env.line(cCash, 10000), env.line(cTradingOf("CHF"), -4000), env.line(cTradingOf("CHF"), -6000)))
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 CHF/USD 10/11"}) {
		t.Errorf("new rates = %v", got)
	}
}

// Операция в одной валюте (в том числе со строками по торговому счету) курса не пишет.
func TestPostSingleCurrencyWritesNoRate(t *testing.T) {
	env := postEnv(t)
	b0, rates := env.snapshot(), env.rates()
	env.post(env.newBatch(env.line(cCash, 700), env.line(cCash, -700)))
	env.post(env.newBatch(env.line(cChecking, 10000), env.line(cTradingOf("USD"), -10000)))
	if got := env.ratesSince(rates); len(got) != 0 || len(env.rates()) != len(rates) {
		t.Errorf("new rates = %v, want none", got)
	}
	if env.moved(b0, cChecking) != 10000 || env.moved(b0, cTradingOf("USD")) != -10000 {
		t.Errorf("balance changes = %d, %d", env.moved(b0, cChecking), env.moved(b0, cTradingOf("USD")))
	}
}

// Курс на то же время для той же пары перезаписывается (в том числе другой по значению); курсы на другое
// время и другие пары не меняются.
// Курс операции сохраняется, только если у пары нет курса с датой не позже момента операции: существующий курс на
// тот же момент не перезаписывается; курс на более поздний момент не мешает.
func TestPostKeepsExistingRate(t *testing.T) {
	env := postEnv(t)
	rates := env.rates()
	env.mustCreate(ledger.ExchangeRateInput{DateTime: postDT, From: "CHF", To: "USD", FromAmount: 9, ToAmount: 10})
	env.mustCreate(ledger.ExchangeRateInput{DateTime: postDT + 1, From: "CHF", To: "USD", FromAmount: 1, ToAmount: 2})
	env.mustCreate(ledger.ExchangeRateInput{DateTime: postDT, From: "JPY", To: "USD", FromAmount: 3, ToAmount: 4})
	env.post(env.newExchange())
	want := []string{"20260301101500 CHF/USD 9/10", "20260301101500 JPY/USD 3/4", "20260301101501 CHF/USD 1/2"}
	got := env.ratesSince(rates)
	slices.Sort(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("new rates = %v, want %v", got, want)
	}
	if n := env.queryInt(`SELECT count(*) FROM exchange_rates WHERE date_time = ? AND from_currency_id = 'CHF'`, postDT); n != 1 {
		t.Errorf("CHF rates at the same time = %d, want 1", n)
	}
	// Тот же курс повторно: дубликата нет.
	env.post(env.newExchange())
	if n := env.queryInt(`SELECT count(*) FROM exchange_rates WHERE date_time = ? AND from_currency_id = 'CHF'`, postDT); n != 1 {
		t.Errorf("CHF rates after the same rate = %d, want 1", n)
	}
}

func TestPostIsAtomic(t *testing.T) {
	env := postEnv(t)
	// Остаток счета переполнится на последнем шаге - после записи курса.
	if err := env.execBalance(`UPDATE ledger_accounts SET balance = ? WHERE full_code = `+q(cCash), int64(math.MaxInt64)); err != nil {
		t.Fatal(err)
	}
	rates := env.rates()
	id := env.newExchange()
	before := env.dump()
	b, vs, err := env.svc.PostBatch(env.ctx, id)
	if !errors.Is(err, ledger.ErrAmountOverflow) || len(vs) != 0 || b.ID != 0 {
		t.Fatalf("batch = %+v, violations = %v, err = %v, want an overflow", b, vs, err)
	}
	if after := env.dump(); after != before {
		t.Errorf("database changed after a failed posting:\nbefore %s\nafter  %s", before, after)
	}
	if got := env.ratesSince(rates); len(got) != 0 {
		t.Errorf("new rates = %v", got)
	}
}

// Снятие проведения возвращает остатки, оставляет строки и сохраненный проведением курс; повторное проведение дает
// тот же результат.
func TestUnpostKeepsLinesAndRate(t *testing.T) {
	env := postEnv(t)
	b0, rates := env.snapshot(), env.rates()
	id := env.newExchange()
	posted := env.post(id)
	u := env.unpost(id)
	if !reflect.DeepEqual(lineCodes(u), lineCodes(posted)) {
		t.Errorf("lines after unpost = %v, want %v", lineCodes(u), lineCodes(posted))
	}
	for _, code := range []string{cChecking, cCash, cTradingOf("CHF"), cTradingOf("USD")} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance of %s after unpost = %d", code, got)
		}
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 CHF/USD 10/11"}) {
		t.Errorf("rates after unpost = %v, want the posted rate kept", got)
	}
	for i := 0; i < 2; i++ {
		if again := env.post(id); !reflect.DeepEqual(lineCodes(again), lineCodes(posted)) {
			t.Errorf("lines after repost = %v, want %v", lineCodes(again), lineCodes(posted))
		}
		if env.moved(b0, cTradingOf("USD")) != 11000 || env.moved(b0, cCash) != 10000 {
			t.Errorf("balances after repost = %d, %d", env.moved(b0, cTradingOf("USD")), env.moved(b0, cCash))
		}
		env.unpost(id)
	}
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("new rates = %v", got)
	}
}

func TestInsertChildAccount(t *testing.T) {
	tests := []struct{ parent, code string }{
		{cAssets, "90"},    // корень с потомками: цифры меньше букв, новый счет - первый потомок
		{cAssets, "D"},     // по коду между потомками CASH и FOREIGN
		{cChecking, "A"},   // лист в глубине
		{cExpenses, "90"},  // корень в середине плана
		{cChecking, "B"},   // второй потомок бывшего листа - последним по коду
		{cCreditCard, "X"}, // лист в середине
	}
	env := postEnv(t)
	for _, tt := range tests {
		parentRgt := env.queryInt(`SELECT rgt FROM ledger_accounts WHERE full_code = ?`, tt.parent)
		parentLevel := env.queryInt(`SELECT level FROM ledger_accounts WHERE full_code = ?`, tt.parent)
		// Новый счет встает по коду: на место первого потомка с большим кодом или в конец родителя.
		wantLft := env.queryInt(`SELECT ifnull(min(c.lft), p.rgt) FROM ledger_accounts p
		  LEFT JOIN ledger_accounts c ON c.lft > p.lft AND c.rgt < p.rgt AND c.level = p.level + 1 AND c.code > ?
		  WHERE p.full_code = ?`, tt.code, tt.parent)
		count := env.queryInt(`SELECT count(*) FROM ledger_accounts`)
		var id ledger.AccountID
		parent := env.accountID(tt.parent)
		env.inTx(func(tx *sql.Tx) {
			var err error
			if id, err = insertChildAccount(env.ctx, tx, parent, newAccount{Code: ledger.AccountCode(tt.code),
				Name: "N", Currency: "CHF", Kind: ledger.KindAssets}); err != nil {
				t.Fatal(err)
			}
		})
		full := tt.parent + "~" + tt.code
		if got := env.accountID(full); got != id {
			t.Errorf("%s: id = %d, want %d", full, got, id)
		}
		if got := env.queryStr(`SELECT lft || '|' || rgt || '|' || level || '|' || code || '|' || balance || '|' ||
		  currency_id || '|' || ifnull((CASE WHEN account_kind_id = 'trading' AND is_virtual = 0 THEN currency_id END), '<null>') FROM ledger_accounts WHERE id = ?`, int64(id)); got !=
			itoa(wantLft)+"|"+itoa(wantLft+1)+"|"+itoa(parentLevel+1)+"|"+tt.code+"|0|CHF|<null>" {
			t.Errorf("%s: row = %s", full, got)
		}
		if got := env.queryInt(`SELECT rgt FROM ledger_accounts WHERE full_code = ?`, tt.parent); got != parentRgt+2 {
			t.Errorf("%s: parent rgt = %d, want %d", full, got, parentRgt+2)
		}
		if got := env.queryInt(`SELECT count(*) FROM ledger_accounts`); got != count+1 {
			t.Errorf("accounts = %d", got)
		}
		assertNestedSet(t, env)
	}
	// Дерево по-прежнему строится, у бывшего листа теперь есть субсчета.
	if a := env.accounts()[cChecking]; !a.HasChildren {
		t.Errorf("%s = %+v, want children", cChecking, a)
	}
	// Ошибки: неизвестный родитель и недопустимый код - транзакция откатывается вызывающим.
	assets := env.accountID(cAssets)
	env.inTx(func(tx *sql.Tx) {
		if _, err := insertChildAccount(env.ctx, tx, 99999, newAccount{Code: "Z", Name: "N", Currency: "CHF",
			Kind: ledger.KindAssets}); err == nil {
			t.Error("unknown parent: want an error")
		}
		if _, err := insertChildAccount(env.ctx, tx, assets, newAccount{Code: "a~b", Name: "N",
			Currency: "CHF", Kind: ledger.KindAssets}); err == nil {
			t.Error("invalid code: want an error")
		}
	})
}

// Проводки по счету с субсчетами допустимы: у группы свой остаток, а итог с субсчетами их складывает.
func TestPostOnGroupAccount(t *testing.T) {
	env := postEnv(t)
	b0 := env.snapshot()
	before := env.accounts()[cBank]
	env.post(env.newBatch(env.line(cBank, 700), env.line(cChecking, 300), env.line(cSalary, -1000)))
	if env.moved(b0, cBank) != 700 || env.moved(b0, cChecking) != 300 || env.moved(b0, cSalary) != -1000 {
		t.Errorf("balance changes = %d, %d, %d", env.moved(b0, cBank), env.moved(b0, cChecking), env.moved(b0, cSalary))
	}
	a := env.accounts()[cBank]
	if a.Balance-before.Balance != 700 || a.TotalBalance-before.TotalBalance != 1000 {
		t.Errorf("group balance +%d, total +%d, want +700 and +1000", a.Balance-before.Balance, a.TotalBalance-before.TotalBalance)
	}
}

// Общая проводка с нулевой строкой проводится: в базе остается строка с нулевой суммой.
func TestPostZeroAmountLine(t *testing.T) {
	env := postEnv(t)
	b := env.post(env.newBatch(env.line(cChecking, -5), env.line(cChecking, 5), env.line(cChecking, 0)))
	if !b.Posted || len(b.Lines) != 3 {
		t.Errorf("batch = %+v", b)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ? AND amount = 0`, int64(b.ID)); got != 1 {
		t.Errorf("zero lines = %d, want 1", got)
	}
}

// Курс сохраняется, если у пары есть только более поздние курсы, и не сохраняется, если есть более ранний.
func TestPostSavesRateOnlyWithoutEarlierRate(t *testing.T) {
	env := postEnv(t)
	rates := env.rates()
	env.mustCreate(ledger.ExchangeRateInput{DateTime: postDT + 1, From: "CHF", To: "USD", FromAmount: 1, ToAmount: 2})
	env.post(env.newExchange())
	want := []string{"20260301101500 CHF/USD 10/11", "20260301101501 CHF/USD 1/2"}
	got := env.ratesSince(rates)
	slices.Sort(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rates = %v, want %v", got, want)
	}

	env2 := postEnv(t)
	rates2 := env2.rates()
	env2.mustCreate(ledger.ExchangeRateInput{DateTime: postDT - 100, From: "CHF", To: "USD", FromAmount: 1, ToAmount: 2})
	env2.post(env2.newExchange())
	if got := env2.ratesSince(rates2); !reflect.DeepEqual(got, []string{"20260301101400 CHF/USD 1/2"}) {
		t.Errorf("rates with an earlier rate = %v, want only the earlier rate", got)
	}
}
