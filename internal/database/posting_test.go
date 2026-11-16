package database

import (
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// postDT - дата и время операций обмена в тестах проведения.
const postDT = 20260301101500

// postEnv создает БД с тестовым планом счетов, где касса (1~10) ведется в CHF, а расчеты (1~30) - в JPY.
func postEnv(t *testing.T) *testEnv {
	t.Helper()
	env := batchEnv(t)
	env.setAccount(cCash, "CHF", 0)
	env.setAccount(cReceivables, "JPY", 0)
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

// line создает проводку по счету с полным кодом fullCode.
func (e *testEnv) line(fullCode string, amount ledger.Amount) ledger.BatchLineInput {
	e.t.Helper()
	return ledger.BatchLineInput{AccountID: e.accountID(fullCode), Amount: amount}
}

// newBatch сохраняет непроведенную операцию на время postDT.
func (e *testEnv) newBatch(lines ...ledger.BatchLineInput) ledger.BatchID {
	e.t.Helper()
	return e.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: lines}).ID
}

// newExchange сохраняет непроведенный обмен валюты на время postDT.
func (e *testEnv) newExchange(lines ...ledger.BatchLineInput) ledger.BatchID {
	e.t.Helper()
	return e.saveBatch(ledger.BatchInput{DateTime: postDT, OperationID: ledger.CurrencyExchange, Lines: lines}).ID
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
	     name || '|' || currency_id || '|' || balance || '|' || ifnull(trading_currency_id, '') AS x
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
	return e.queryInt(`SELECT count(*) FROM ledger_accounts WHERE trading_currency_id IS NOT NULL`)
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
	if _, _, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: id, Notes: "x"}); !errors.Is(err, ErrBatchPosted) {
		t.Errorf("save posted: err = %v", err)
	}
	if err := env.svc.DeleteBatch(env.ctx, id); !errors.Is(err, ErrBatchPosted) {
		t.Errorf("delete posted: err = %v", err)
	}
	env.unpost(id)
	if err := env.svc.DeleteBatch(env.ctx, id); err != nil {
		t.Errorf("delete unposted: %v", err)
	}
}

// asExchange переводит сохраненную операцию в тип currency_exchange (в обход SaveBatch).
func asExchange(e *testEnv, id ledger.BatchID) {
	e.t.Helper()
	if err := e.exec(`UPDATE ledger_batch SET ledger_operation_id = 'currency_exchange' WHERE id = ?`, int64(id)); err != nil {
		e.t.Fatal(err)
	}
}

func TestPostViolations(t *testing.T) {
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
		}, nil, [][2]string{{"lines[1].account_id", "error.batch_account_required"}, {"lines[2].amount", "error.batch_amount_zero"}}},
		{"money move: two currencies", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cCash, -5)}
		}, nil, [][2]string{{"lines", "error.batch_single_currency"}}},
		{"money move: three currencies", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cCash, -5), e.line(cReceivables, 1)}
		}, nil, [][2]string{{"lines", "error.batch_single_currency"}}},
		{"money move: a trading line", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cTradingOf("USD"), -5)}
		}, nil, [][2]string{{"lines[1].account_id", "error.batch_trading_account_forbidden"}}},
		{"unbalanced", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cSalary, -4)}
		}, nil, [][2]string{{"lines", "error.batch_unbalanced"}}},
		{"exchange: one currency", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cSalary, -5)}
		}, asExchange, [][2]string{{"lines", "error.batch_exchange_currencies"}}},
		{"exchange: three currencies", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, 5), e.line(cCash, -5), e.line(cReceivables, 1)}
		}, asExchange, [][2]string{{"lines", "error.batch_exchange_currencies"}}},
		{"exchange: same signs of two currencies", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, -5), e.line(cCash, -4)}
		}, asExchange, [][2]string{{"lines", "error.batch_rate_sign"}}},
		{"exchange: a currency sums to zero", func(e *testEnv) []ledger.BatchLineInput {
			return []ledger.BatchLineInput{e.line(cChecking, -5), e.line(cChecking, 5), e.line(cCash, 4)}
		}, asExchange, [][2]string{{"lines", "error.batch_rate_sign"}}},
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
}

func TestPostTwoCurrenciesAddsTradingLinesAndRate(t *testing.T) {
	env := postEnv(t)
	b0, rates := env.snapshot(), env.rates()
	// Тестовые данные уже содержат группу торговых счетов - счет верхнего уровня (и счета USD, EUR, GBP):
	// добавляется только счет CHF, последним потомком группы.
	groupRgt := env.queryInt(`SELECT rgt FROM ledger_accounts WHERE full_code = ` + q(cTrading))
	equityRgt := env.queryInt(`SELECT rgt FROM ledger_accounts WHERE full_code = ` + q(cEquity))
	incomeLft := env.queryInt(`SELECT lft FROM ledger_accounts WHERE full_code = ` + q(cIncome))
	// Куплено 100.00 CHF за 110.00 USD: валюты по коду - CHF, затем USD.
	id := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000))
	b := env.post(id)
	want := []string{cChecking + ": -11000", cCash + ": 10000", cTradingOf("CHF") + ": -10000", cTradingOf("USD") + ": 11000"}
	if got := lineCodes(b); !reflect.DeepEqual(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	if b.Lines[2].Currency.ID != "CHF" || b.Lines[3].Currency.ID != "USD" ||
		b.Lines[2].AccountName != i18n.T("en_US", "account.trading_currency")+" CHF" {
		t.Errorf("trading lines = %+v", b.Lines[2:])
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 CHF/USD 10/11"}) {
		t.Errorf("new rates = %v", got)
	}
	for code, want := range map[string]int64{cChecking: -11000, cCash: 10000, cTradingOf("CHF"): -10000,
		cTradingOf("USD"): 11000, cTrading: 0} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	// Созданный счет - последний потомок существующей группы вида trading; группа растет на 2, остальные
	// корни не сдвигаются.
	var lft, rgt, level int64
	var name, cur, trade, kind string
	if err := env.svc.DB().QueryRowContext(env.ctx, `SELECT lft, rgt, level, name, currency_id,
	    ifnull(trading_currency_id, ''), account_kind_id FROM ledger_accounts WHERE full_code = ?`, cTradingOf("CHF")).
		Scan(&lft, &rgt, &level, &name, &cur, &trade, &kind); err != nil {
		t.Fatal(err)
	}
	if lft != groupRgt || rgt != groupRgt+1 || level != 1 || name != "Trading CHF" || cur != "CHF" || trade != "CHF" || kind != "trading" {
		t.Errorf("CHF account = %d %d %d %q %s %s %s, group rgt was %d", lft, rgt, level, name, cur, trade, kind, groupRgt)
	}
	if got := env.queryInt(`SELECT rgt FROM ledger_accounts WHERE full_code = ?`, cTrading); got != groupRgt+2 {
		t.Errorf("group rgt = %d, want %d", got, groupRgt+2)
	}
	if got := env.queryInt(`SELECT rgt FROM ledger_accounts WHERE full_code = ?`, cEquity); got != equityRgt {
		t.Errorf("equity rgt = %d, want %d (unchanged)", got, equityRgt)
	}
	if got := env.queryInt(`SELECT lft FROM ledger_accounts WHERE full_code = ?`, cIncome); got != incomeLft {
		t.Errorf("income lft = %d, want %d (unchanged)", got, incomeLft)
	}
	assertNestedSet(t, env)
	// Дерево счетов показывает новые счета под группой торговых счетов.
	tree := env.accounts()
	if a, ok := tree[cTradingOf("CHF")]; !ok || a.Balance != -10000 || a.ParentID != tree[cTrading].ID {
		t.Errorf("tree account = %+v, ok = %v", a, ok)
	}
}

// Группа и торговые счета создаются, если их еще нет: БД без тестовых данных (только корневые счета с
// числовыми кодами). Группа - счет верхнего уровня после последнего корня, вид trading; без equity-счета
// проведение не зависит от плана счетов. Вид trading при необходимости добавляется в справочник.
func TestPostCreatesTradingGroupAndAccounts(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	env.createOK(ledger.AccountInput{Parent: env.accountID("1"), Code: "10", Name: "Cash", Currency: "CHF"})
	env.createOK(ledger.AccountInput{Parent: env.accountID("1"), Code: "20", Name: "Bank", Currency: "USD"})
	if err := env.exec(`DELETE FROM account_kind WHERE id = 'trading'`); err != nil {
		t.Fatal(err)
	}
	// Счета вида equity нет вовсе: группа торговых счетов от него не зависит.
	if err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'assets' WHERE full_code = '3'`); err != nil {
		t.Fatal(err)
	}
	lastRgt := env.queryInt(`SELECT max(rgt) FROM ledger_accounts`)
	b := env.post(env.newExchange(env.line("1~20", -11000), env.line("1~10", 10000)))
	want := []string{"1~20: -11000", "1~10: 10000", "TRADING~CHF: -10000", "TRADING~USD: 11000"}
	if got := lineCodes(b); !reflect.DeepEqual(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	if got := env.queryStr(`SELECT name || '|' || sort_order || '|' || invert_sign FROM account_kind WHERE id = 'trading'`); got !=
		i18n.T("en_US", "account_kind.trading")+"|600|0" {
		t.Errorf("trading kind = %q", got)
	}
	type acc struct {
		lft, rgt, level int64
		code, name, cur string
		trade, kind     string
	}
	read := func(code string) acc {
		var a acc
		if err := env.svc.DB().QueryRowContext(env.ctx, `SELECT lft, rgt, level, code, name, currency_id,
		    ifnull(trading_currency_id, ''), account_kind_id FROM ledger_accounts WHERE full_code = ?`, code).
			Scan(&a.lft, &a.rgt, &a.level, &a.code, &a.name, &a.cur, &a.trade, &a.kind); err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		return a
	}
	// Группа - последний корень, счета валют - последние потомки группы.
	group, chf, usd := read("TRADING"), read("TRADING~CHF"), read("TRADING~USD")
	if want := (acc{lastRgt + 1, lastRgt + 6, 0, "TRADING", i18n.T("en_US", "account.trading"), "USD", "", "trading"}); group != want {
		t.Errorf("group = %+v, want %+v", group, want)
	}
	if want := (acc{lastRgt + 2, lastRgt + 3, 1, "CHF", "Trading CHF", "CHF", "CHF", "trading"}); chf != want {
		t.Errorf("CHF account = %+v, want %+v", chf, want)
	}
	if want := (acc{lastRgt + 4, lastRgt + 5, 1, "USD", "Trading USD", "USD", "USD", "trading"}); usd != want {
		t.Errorf("USD account = %+v, want %+v", usd, want)
	}
	assertNestedSet(t, env)
}

// Язык БД задает код группы торговых счетов: у русской БД группа называется по-русски.
func TestPostTradingGroupCodeFollowsLanguage(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.Language = "ru_RU"
	env.create("a.ledgerit", p, Options{})
	env.createOK(ledger.AccountInput{Parent: env.accountID("1"), Code: "10", Name: "Cash", Currency: "CHF"})
	env.createOK(ledger.AccountInput{Parent: env.accountID("1"), Code: "20", Name: "Bank", Currency: "USD"})
	b := env.post(env.newExchange(env.line("1~20", -11000), env.line("1~10", 10000)))
	group := i18n.T("ru_RU", "accountcode.trading")
	if got := lineCodes(b); !reflect.DeepEqual(got[2:], []string{group + "~CHF: -10000", group + "~USD: 11000"}) {
		t.Errorf("lines = %v", got)
	}
	if got := env.queryStr(`SELECT name FROM ledger_accounts WHERE full_code = ?`, group); got != i18n.T("ru_RU", "account.trading") {
		t.Errorf("group name = %q", got)
	}
}

func TestPostDirectionWhenFirstCurrencySortsLater(t *testing.T) {
	env := postEnv(t)
	rates := env.rates()
	// Продано 1000 JPY (без дробной части) за 7.00 USD; первая строка - в USD, но курс JPY/USD.
	b := env.post(env.newExchange(env.line(cChecking, 700), env.line(cReceivables, -1000)))
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 JPY/USD 10/7"}) {
		t.Errorf("new rates = %v", got)
	}
	want := []string{cChecking + ": 700", cReceivables + ": -1000", cTradingOf("JPY") + ": 1000", cTradingOf("USD") + ": -700"}
	if got := lineCodes(b); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}

func TestPostReusesTradingAccounts(t *testing.T) {
	env := postEnv(t)
	b0, trading := env.snapshot(), env.tradingCount()
	env.post(env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000)))
	accounts := env.queryInt(`SELECT count(*) FROM ledger_accounts`)
	// Тот же курс в другое время и та же пара: новых счетов нет.
	b := env.post(env.saveBatch(ledger.BatchInput{DateTime: postDT + 100, OperationID: ledger.CurrencyExchange, Lines: []ledger.BatchLineInput{
		env.line(cChecking, 2200), env.line(cCash, -2000)}}).ID)
	if got := lineCodes(b); !reflect.DeepEqual(got[2:], []string{cTradingOf("CHF") + ": 2000", cTradingOf("USD") + ": -2200"}) {
		t.Errorf("lines = %v", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts`); got != accounts {
		t.Errorf("accounts = %d, want %d", got, accounts)
	}
	if env.moved(b0, cTradingOf("CHF")) != -8000 || env.moved(b0, cTradingOf("USD")) != 8800 {
		t.Errorf("trading balance changes = %d, %d", env.moved(b0, cTradingOf("CHF")), env.moved(b0, cTradingOf("USD")))
	}
	// Новая валюта: группа используется прежняя, добавляется только счет JPY.
	env.post(env.newExchange(env.line(cChecking, 700), env.line(cReceivables, -1000)))
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts`); got != accounts+1 {
		t.Errorf("accounts = %d, want %d", got, accounts+1)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE full_code = ` + q(cTrading)); got != 1 {
		t.Errorf("groups = %d", got)
	}
	if got := env.tradingCount(); got != trading+2 {
		t.Errorf("trading accounts = %d, want %d (CHF and JPY added)", got, trading+2)
	}
	if got := env.queryInt(`SELECT count(DISTINCT full_code) = count(*) FROM ledger_accounts`); got != 1 {
		t.Error("full codes must be unique")
	}
	// Счет JPY - последний потомок группы.
	if got := env.queryInt(`SELECT g.rgt - j.rgt FROM ledger_accounts g, ledger_accounts j
	  WHERE g.full_code = ` + q(cTrading) + ` AND j.full_code = ` + q(cTradingOf("JPY"))); got != 1 {
		t.Errorf("JPY account is not the last child: rgt gap = %d", got)
	}
	assertNestedSet(t, env)
}

func TestPostUsesExistingTradingAccountAndGroup(t *testing.T) {
	env := postEnv(t)
	// Торговым счетом CHF пользователь пометил свой счет.
	mine := env.createOK(ledger.AccountInput{Parent: env.accountID(cEquity), Code: "90", Name: "Mine", Currency: "CHF",
		Kind: ledger.KindEquity})
	if err := env.exec(`UPDATE ledger_accounts SET trading_currency_id = 'CHF' WHERE id = ?`, int64(mine.ID)); err != nil {
		t.Fatal(err)
	}
	trading := env.tradingCount()
	b := env.post(env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000)))
	if got := lineCodes(b); !reflect.DeepEqual(got[2:], []string{cEquity + "~90: -10000", cTradingOf("USD") + ": 11000"}) {
		t.Errorf("lines = %v", got)
	}
	if got := env.tradingCount(); got != trading {
		t.Errorf("trading accounts = %d, want %d: none created", got, trading)
	}
	assertNestedSet(t, env)

	// Группу пользователь переименовал: она используется, а недостающий счет создается в ней.
	env2 := postEnv(t)
	if err := env2.exec(`UPDATE ledger_accounts SET name = 'Mine' WHERE full_code = ` + q(cTrading)); err != nil {
		t.Fatal(err)
	}
	children := env2.queryInt(`SELECT count(*) FROM ledger_accounts WHERE full_code LIKE ` + q(cTrading+"~%"))
	env2.post(env2.newExchange(env2.line(cChecking, -11000), env2.line(cCash, 10000)))
	if got := env2.queryStr(`SELECT name FROM ledger_accounts WHERE full_code = ` + q(cTrading)); got != "Mine" {
		t.Errorf("group name = %q, want the existing group", got)
	}
	if got := env2.queryInt(`SELECT count(*) FROM ledger_accounts WHERE full_code LIKE ` + q(cTrading+"~%")); got != children+1 {
		t.Errorf("currency accounts = %d, want %d", got, children+1)
	}
	assertNestedSet(t, env2)
}

func TestPostFailsOnUnmarkedTradingCode(t *testing.T) {
	env := postEnv(t)
	acc := newAccount{Code: "CHF", Name: "My CHF", Currency: "CHF", Kind: ledger.KindEquity}
	group := env.accountID(cTrading)
	env.inTx(func(tx *sql.Tx) {
		if _, err := insertChildAccount(env.ctx, tx, group, acc); err != nil {
			t.Fatal(err)
		}
	})
	id := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000))
	before := env.dump()
	_, vs, err := env.svc.PostBatch(env.ctx, id)
	if err == nil || !strings.Contains(err.Error(), "is not marked as the trading account") || len(vs) != 0 {
		t.Errorf("violations = %v, err = %v, want an error", vs, err)
	}
	if after := env.dump(); after != before {
		t.Errorf("database changed after a failed posting:\nbefore %s\nafter  %s", before, after)
	}
}

func TestPostIdenticalExistingRate(t *testing.T) {
	env := postEnv(t)
	rates := env.rates()
	env.mustCreate(ledger.ExchangeRateInput{DateTime: postDT, From: "USD", To: "CHF", FromAmount: 220, ToAmount: 200})
	env.post(env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000)))
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 CHF/USD 10/11"}) {
		t.Errorf("new rates = %v, want one", got)
	}
}

func TestPostRateConflict(t *testing.T) {
	env := postEnv(t)
	trading, rates := env.tradingCount(), env.rates()
	env.mustCreate(ledger.ExchangeRateInput{DateTime: postDT, From: "CHF", To: "USD", FromAmount: 9, ToAmount: 10})
	// Курс на другое время значения не имеет.
	env.mustCreate(ledger.ExchangeRateInput{DateTime: postDT + 1, From: "CHF", To: "USD", FromAmount: 1, ToAmount: 2})
	id := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000))
	vs := env.postViolations(id)
	if got := violationKeys(vs); !reflect.DeepEqual(got, [][2]string{{"lines", "error.batch_rate_conflict"}}) {
		t.Fatalf("violations = %v", got)
	}
	want := map[string]string{"from": "CHF", "to": "USD", "date_time": "20260301101500", "existing_from_amount": "9",
		"existing_to_amount": "10", "new_from_amount": "10", "new_to_amount": "11"}
	if !reflect.DeepEqual(vs[0].Params, want) {
		t.Errorf("params = %v, want %v", vs[0].Params, want)
	}
	// Полный откат: ни торговых счетов, ни строк, ни курса (проверено dump), счета не созданы.
	if got := env.tradingCount(); got != trading {
		t.Errorf("trading accounts = %d, want %d", got, trading)
	}
	// Другое время операции - другой курс сохраняется рядом с прежними.
	if err := env.exec(`UPDATE ledger_batch SET date_time = ? WHERE id = ?`, postDT+2, int64(id)); err != nil {
		t.Fatal(err)
	}
	env.post(id)
	if got := env.ratesSince(rates); len(got) != 3 || got[0] != "20260301101502 CHF/USD 10/11" {
		t.Errorf("new rates = %v", got)
	}
}

func TestPostIsAtomic(t *testing.T) {
	env := postEnv(t)
	// Остаток счета переполнится на последнем шаге - после создания счетов, строк и курса.
	if err := env.exec(`UPDATE ledger_accounts SET balance = ? WHERE full_code = `+q(cCash), int64(math.MaxInt64)); err != nil {
		t.Fatal(err)
	}
	rates := env.rates()
	id := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000))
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

func TestUnpostKeepsLinesAndRateAndRepostIsIdempotent(t *testing.T) {
	env := postEnv(t)
	b0, rates := env.snapshot(), env.rates()
	id := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000))
	posted := env.post(id)
	accounts := env.queryInt(`SELECT count(*) FROM ledger_accounts`)
	u := env.unpost(id)
	if !reflect.DeepEqual(lineCodes(u), lineCodes(posted)) {
		t.Errorf("lines after unpost = %v, want %v", lineCodes(u), lineCodes(posted))
	}
	for _, code := range []string{cChecking, cCash, cTradingOf("CHF"), cTradingOf("USD")} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance of %s after unpost = %d", code, got)
		}
	}
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("new rates after unpost = %v, want the rate kept", got)
	}
	for i := 0; i < 2; i++ {
		again := env.post(id)
		if !reflect.DeepEqual(lineCodes(again), lineCodes(posted)) {
			t.Errorf("lines after repost = %v, want %v", lineCodes(again), lineCodes(posted))
		}
		if env.moved(b0, cTradingOf("USD")) != 11000 || env.moved(b0, cCash) != 10000 {
			t.Errorf("balances after repost = %d, %d", env.moved(b0, cTradingOf("USD")), env.moved(b0, cCash))
		}
		env.unpost(id)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts`); got != accounts {
		t.Errorf("accounts = %d, want %d", got, accounts)
	}
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("new rates = %v", got)
	}
}

// linesInput превращает проводки операции обратно во входные строки (с проводками по торговым счетам).
func linesInput(b ledger.Batch) []ledger.BatchLineInput {
	lines := make([]ledger.BatchLineInput, len(b.Lines))
	for i, l := range b.Lines {
		lines[i] = ledger.BatchLineInput{AccountID: l.AccountID, Amount: l.Amount}
	}
	return lines
}

// Проводки по торговым счетам в обмене служебные: при проведении удаляются и создаются заново, поэтому
// после правки сумм и повторного проведения устаревших строк нет, а ручные строки не бывают ошибкой.
func TestPostExchangeReplacesStaleTradingLines(t *testing.T) {
	env := postEnv(t)
	b0, rates := env.snapshot(), env.rates()
	id := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000))
	posted := env.post(id)
	u := env.unpost(id)
	// Суммы обычных строк удвоены (курс тот же), а прежние строки по торговым счетам оставлены как есть.
	lines := linesInput(u)
	lines[0].Amount, lines[1].Amount = -22000, 20000
	env.saveBatch(ledger.BatchInput{ID: id, DateTime: postDT, OperationID: ledger.CurrencyExchange, Lines: lines})
	b := env.post(id)
	want := []string{cChecking + ": -22000", cCash + ": 20000", cTradingOf("CHF") + ": -20000", cTradingOf("USD") + ": 22000"}
	if got := lineCodes(b); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v (posted before: %v)", got, want, lineCodes(posted))
	}
	for code, want := range map[string]int64{cChecking: -22000, cCash: 20000, cTradingOf("CHF"): -20000, cTradingOf("USD"): 22000} {
		if got := env.moved(b0, code); got != want {
			t.Errorf("balance change of %s = %d, want %d", code, got, want)
		}
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 CHF/USD 10/11"}) {
		t.Errorf("rates = %v", got)
	}
	// Торговые строки, добавленные вручную (в том числе чужой валюты и несбалансированные), заменяются.
	lines = linesInput(env.unpost(id))
	lines = append(lines, env.line(cTradingOf("CHF"), 1), env.line(cTradingOf("EUR"), 7))
	env.saveBatch(ledger.BatchInput{ID: id, DateTime: postDT, OperationID: ledger.CurrencyExchange, Lines: lines})
	if got := env.post(id); !reflect.DeepEqual(lineCodes(got), want) {
		t.Errorf("lines after manual trading lines = %v, want %v", lineCodes(got), want)
	}
	if env.moved(b0, cTradingOf("EUR")) != 0 || env.moved(b0, cTradingOf("CHF")) != -20000 {
		t.Errorf("trading balances = %d, %d", env.moved(b0, cTradingOf("EUR")), env.moved(b0, cTradingOf("CHF")))
	}
	// Обмен, сохраненный сразу с ручными строками по торговым счетам.
	id2 := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000), env.line(cTradingOf("USD"), 5))
	if got := lineCodes(env.post(id2)); !reflect.DeepEqual(got, []string{cChecking + ": -11000", cCash + ": 10000",
		cTradingOf("CHF") + ": -10000", cTradingOf("USD") + ": 11000"}) {
		t.Errorf("lines = %v", got)
	}
}

// Правка сумм, меняющая курс, при повторном проведении на то же время дает конфликт курса: ничего не меняется.
func TestPostExchangeRateConflictAfterEdit(t *testing.T) {
	env := postEnv(t)
	id := env.newExchange(env.line(cChecking, -11000), env.line(cCash, 10000))
	u := env.unpost(env.post(id).ID)
	lines := linesInput(u)
	lines[1].Amount = 9000
	env.saveBatch(ledger.BatchInput{ID: id, DateTime: postDT, OperationID: ledger.CurrencyExchange, Lines: lines})
	vs := env.postViolations(id)
	if got := violationKeys(vs); !reflect.DeepEqual(got, [][2]string{{"lines", "error.batch_rate_conflict"}}) ||
		vs[0].Params["existing_from_amount"] != "10" || vs[0].Params["new_from_amount"] != "9" {
		t.Errorf("violations = %+v", vs)
	}
}

// Движение денег курса и торговых проводок не создает; проводки остаются как введены.
func TestPostMoneyMoveWritesNoRateAndNoTradingLines(t *testing.T) {
	env := postEnv(t)
	rates, trading := env.rates(), env.tradingCount()
	id := env.newBatch(env.line(cCash, 700), env.line(cCash, -700))
	b := env.post(id)
	if got := lineCodes(b); !reflect.DeepEqual(got, []string{cCash + ": 700", cCash + ": -700"}) {
		t.Errorf("lines = %v", got)
	}
	if got := env.ratesSince(rates); len(got) != 0 || len(env.rates()) != len(rates) {
		t.Errorf("new rates = %v, want none", got)
	}
	if got := env.tradingCount(); got != trading {
		t.Errorf("trading accounts = %d, want %d", got, trading)
	}
}

// Строка движения денег по торговому счету - нарушение, БД не меняется.
func TestPostMoneyMoveTradingAccountRejected(t *testing.T) {
	env := postEnv(t)
	id := env.newBatch(env.line(cChecking, 10000), env.line(cTradingOf("USD"), -10000))
	vs := env.postViolations(id)
	if got := violationKeys(vs); !reflect.DeepEqual(got, [][2]string{{"lines[1].account_id", "error.batch_trading_account_forbidden"}}) {
		t.Errorf("violations = %v", got)
	}
}

func TestInsertChildAccount(t *testing.T) {
	tests := []struct{ parent, code string }{
		{cAssets, "90"},    // корень с потомками
		{cChecking, "A"},   // лист в глубине
		{cExpenses, "90"},  // последний корень
		{cChecking, "B"},   // второй потомок бывшего листа
		{cCreditCard, "X"}, // лист в середине
	}
	env := postEnv(t)
	for _, tt := range tests {
		parentRgt := env.queryInt(`SELECT rgt FROM ledger_accounts WHERE full_code = ?`, tt.parent)
		parentLevel := env.queryInt(`SELECT level FROM ledger_accounts WHERE full_code = ?`, tt.parent)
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
		  currency_id || '|' || ifnull(trading_currency_id, '<null>') FROM ledger_accounts WHERE id = ?`, int64(id)); got !=
			itoa(parentRgt)+"|"+itoa(parentRgt+1)+"|"+itoa(parentLevel+1)+"|"+tt.code+"|0|CHF|<null>" {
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
