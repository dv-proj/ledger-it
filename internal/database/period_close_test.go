package database

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// pcNow - текущий момент тестов закрытия периода: закрытие по умолчанию - 31.10.2026.
var pcNow = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

// pcEnv - БД с планом счетов по умолчанию (счета результата USD - 3~1 и 3~2), счетами доходов и расходов в USD и EUR,
// счетами капитала EUR и двумя контрагентами.
type pcEnv struct {
	*testEnv
	salary, interest, food, cash, trip, eurCash, eurIncome, eurExpense, usdIncome, usdExpense ledger.AccountID
	cpA, cpB                                                                                  ledger.CounterpartyID
}

func newPCEnv(t *testing.T) *pcEnv {
	t.Helper()
	fixNow(t, pcNow)
	e := &pcEnv{testEnv: newTestEnv(t)}
	e.create("pc.ledgerit", e.params(), Options{})
	mk := func(parent, code string, cur ledger.CurrencyID, kind ledger.KindID) ledger.AccountID {
		return e.createOK(ledger.AccountInput{Parent: e.accountID(parent), Code: ledger.AccountCode(code), Name: code,
			Currency: cur, Kind: kind}).ID
	}
	e.salary, e.interest = mk("4", "SAL", "USD", ledger.KindIncome), mk("4", "INT", "USD", ledger.KindIncome)
	e.food, e.trip = mk("5", "FOOD", "USD", ledger.KindExpenses), mk("5", "TRIP", "EUR", ledger.KindExpenses)
	e.cash, e.eurCash = mk("1", "CASH", "USD", ledger.KindAssets), mk("1", "EURCASH", "EUR", ledger.KindAssets)
	e.eurIncome, e.eurExpense = mk("3", "EI", "EUR", ledger.KindEquity), mk("3", "EE", "EUR", ledger.KindEquity)
	e.usdIncome, e.usdExpense = e.accountID("3~1"), e.accountID("3~2")
	for i, code := range []ledger.CounterpartyCode{"A", "B"} {
		c, vs, err := e.svc.CreateCounterparty(e.ctx, ledger.CounterpartyInput{Code: code, Name: string(code)})
		if err != nil || len(vs) > 0 {
			t.Fatalf("create counterparty: %v, %v", vs, err)
		}
		if i == 0 {
			e.cpA = c.ID
		} else {
			e.cpB = c.ID
		}
	}
	return e
}

func pcLn(acc ledger.AccountID, amount ledger.Amount, cp ledger.CounterpartyID) ledger.BatchLineInput {
	return ledger.BatchLineInput{AccountID: acc, Amount: amount, CounterpartyID: cp}
}

// batchAt сохраняет операцию на момент dt и, если posted, проводит ее.
func (e *pcEnv) batchAt(dt int64, posted bool, lines ...ledger.BatchLineInput) ledger.BatchID {
	e.t.Helper()
	id := e.saveBatch(ledger.BatchInput{DateTime: dt, Lines: lines}).ID
	if posted {
		e.post(id)
	}
	return id
}

// october проводит операции октября 2026 (UTC) и одну операцию 1 ноября.
func (e *pcEnv) october() {
	e.t.Helper()
	e.batchAt(20261005100000, true, pcLn(e.cash, 1000, 0), pcLn(e.salary, -1000, e.cpA))
	e.batchAt(20261010100000, true, pcLn(e.cash, 500, 0), pcLn(e.salary, -500, e.cpB))
	e.batchAt(20261012100000, true, pcLn(e.cash, 30, 0), pcLn(e.interest, -30, 0))
	e.batchAt(20261015100000, true, pcLn(e.food, 200, 0), pcLn(e.cash, -200, 0))
	e.batchAt(20261020100000, true, pcLn(e.trip, 50, 0), pcLn(e.eurCash, -50, 0))
	e.batchAt(20261031235959, true, pcLn(e.food, 1, 0), pcLn(e.cash, -1, 0))
	e.batchAt(20261101000000, true, pcLn(e.food, 7, 0), pcLn(e.cash, -7, 0))
	// Черновик после границы закрытию не мешает.
	e.batchAt(20261105100000, false, pcLn(e.salary, -100, e.cpA), pcLn(e.cash, 100, 0))
}

// pcIn - вход закрытия на 31.10.2026 со счетом результата по расходам EUR.
func (e *pcEnv) pcIn() ledger.PeriodCloseInput {
	return ledger.PeriodCloseInput{CloseDate: 20261031, Note: "October",
		Accounts: []ledger.PeriodCloseAccountInput{{Currency: "EUR", Expense: e.eurExpense}}}
}

// closeOK закрывает период и проверяет отсутствие нарушений и ошибки.
func (e *pcEnv) closeOK(in ledger.PeriodCloseInput) ledger.PeriodClose {
	e.t.Helper()
	c, vs, err := e.svc.ClosePeriod(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("close period: violations = %+v, err = %v", vs, err)
	}
	return c
}

// pcState - снимок данных закрытия: остатки счетов, операции и строки закрытия.
func (e *pcEnv) pcState() string {
	e.t.Helper()
	return e.queryStr(`SELECT (SELECT group_concat(id || ':' || balance) FROM ledger_accounts) || '|' ||
		(SELECT count(*) || '/' || sum(posted) FROM ledger_batch) || '|' ||
		(SELECT count(*) FROM period_close) || '|' ||
		(SELECT ifnull(group_concat(currency_id || ':' || ifnull(income_account_id, '') || ':' || ifnull(expense_account_id, '')), '')
		 FROM period_close_account)`)
}

type pcLineKey struct {
	account ledger.AccountID
	cp      ledger.CounterpartyID
	amount  ledger.Amount
}

func pcLineKeys(lines []ledger.PeriodCloseLine) []pcLineKey {
	res := make([]pcLineKey, len(lines))
	for i, l := range lines {
		res[i] = pcLineKey{l.Account.ID, l.Counterparty.ID, l.Amount}
	}
	return res
}

func pcViolationKeys(vs []ledger.Violation) [][2]string {
	res := make([][2]string, len(vs))
	for i, v := range vs {
		res[i] = [2]string{v.Field, v.Key}
	}
	return res
}

// Новая БД: счета результата в валюте БД под капиталом и строка period_close_account для нее; удалить такой счет
// нельзя (нарушение), сменить валюту - тоже.
func TestPeriodCloseDefaultAccounts(t *testing.T) {
	e := newPCEnv(t)
	if got := e.queryStr(`SELECT currency_id || ':' || income_account_id || ':' || expense_account_id FROM period_close_account`); got !=
		"USD:"+itoa(int64(e.usdIncome))+":"+itoa(int64(e.usdExpense)) {
		t.Errorf("period close accounts = %q", got)
	}
	if got := e.queryStr(`SELECT group_concat(name || '/' || account_kind_id, ';') FROM (SELECT * FROM ledger_accounts
		WHERE full_code IN ('3~1', '3~2') ORDER BY full_code)`); got != "Result: income/equity;Result: expenses/equity" {
		t.Errorf("result accounts = %q", got)
	}
	vs, err := e.svc.DeleteAccount(e.ctx, e.usdIncome)
	if err != nil || !reflect.DeepEqual(pcViolationKeys(vs), [][2]string{{"id", ledger.KeyAccountPeriodClose}}) ||
		vs[0].Params["currency_id"] != "USD" {
		t.Errorf("delete: violations = %+v, err = %v", vs, err)
	}
	in := ledger.AccountInput{Parent: e.accountID("3"), Code: "2", Name: "R", Currency: "EUR", Kind: ledger.KindEquity}
	if _, vs, err = e.svc.UpdateAccount(e.ctx, e.usdExpense, in); err != nil ||
		!reflect.DeepEqual(pcViolationKeys(vs), [][2]string{{"currency_id", ledger.KeyAccountCurrencyLocked}}) {
		t.Errorf("change currency: violations = %+v, err = %v", vs, err)
	}
}

// Предпросмотр: обнуление в разрезе (счет, контрагент) по проведенным операциям до конца дня включительно, счета
// капитала раздельные по валютам, итог каждой валюты 0; счет капитала обязателен при ненулевом итоге.
func TestPreviewPeriodClose(t *testing.T) {
	e := newPCEnv(t)
	e.october()
	before := e.pcState()
	p, err := e.svc.PreviewPeriodClose(e.ctx, ledger.PeriodCloseInput{})
	if err != nil {
		t.Fatal(err)
	}
	if p.CloseDate != 20261031 {
		t.Errorf("default close date = %d", p.CloseDate)
	}
	// Строка EUR - первая: у нее нет счета результата по расходам.
	if !reflect.DeepEqual(pcViolationKeys(p.Violations), [][2]string{{"accounts[0].expense_account_id",
		ledger.KeyPeriodCloseAccountRequired}}) {
		t.Errorf("violations = %+v", p.Violations)
	}
	p, err = e.svc.PreviewPeriodClose(e.ctx, e.pcIn())
	if err != nil || len(p.Violations) > 0 {
		t.Fatalf("preview: %+v, %v", p.Violations, err)
	}
	want := []pcLineKey{{e.interest, 0, 30}, {e.salary, e.cpA, 1000}, {e.salary, e.cpB, 500}, {e.food, 0, -201},
		{e.trip, 0, -50}, {e.eurExpense, 0, 50}, {e.usdIncome, 0, -1530}, {e.usdExpense, 0, 201}}
	if got := pcLineKeys(p.Lines); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	sums := map[ledger.CurrencyID]ledger.Amount{}
	for _, l := range p.Lines {
		sums[l.Currency.ID] += l.Amount
	}
	if sums["USD"] != 0 || sums["EUR"] != 0 {
		t.Errorf("sums = %v", sums)
	}
	if len(p.Totals) != 2 || p.Totals[0].Currency.ID != "EUR" || p.Totals[0].Expense != 50 || p.Totals[0].Result != -50 ||
		p.Totals[1].Income != 1530 || p.Totals[1].Expense != 201 || p.Totals[1].Result != 1329 {
		t.Errorf("totals = %+v", p.Totals)
	}
	if len(p.Accounts) != 2 || p.Accounts[0].Expense.ID != e.eurExpense || p.Accounts[0].Income.ID != 0 ||
		p.Accounts[1].Income.ID != e.usdIncome || p.Accounts[1].Expense.FullCode != "3~2" {
		t.Errorf("accounts = %+v", p.Accounts)
	}
	if got := e.pcState(); got != before {
		t.Errorf("preview must not change the database: %q -> %q", before, got)
	}
	// Недопустимые счета: вида assets и в другой валюте.
	in := e.pcIn()
	in.Accounts = []ledger.PeriodCloseAccountInput{{Currency: "EUR", Income: e.eurCash, Expense: e.usdExpense}}
	if p, err = e.svc.PreviewPeriodClose(e.ctx, in); err != nil || !reflect.DeepEqual(pcViolationKeys(p.Violations),
		[][2]string{{"accounts[0].income_account_id", ledger.KeyPeriodCloseAccountInvalid},
			{"accounts[0].expense_account_id", ledger.KeyPeriodCloseAccountInvalid}}) {
		t.Errorf("invalid accounts: %+v, %v", p.Violations, err)
	}
}

// Граница дня - местная: операция в 23:30 по местному времени входит в закрытие, в 00:00 следующего дня - нет.
func TestPeriodCloseLocalDayBoundary(t *testing.T) {
	e := newPCEnv(t)
	pinLocation(t, time.FixedZone("UTC+3", 3*3600))
	e.batchAt(20261031203000, true, pcLn(e.food, 10, 0), pcLn(e.cash, -10, 0))
	e.batchAt(20261031210000, true, pcLn(e.food, 20, 0), pcLn(e.cash, -20, 0))
	p, err := e.svc.PreviewPeriodClose(e.ctx, ledger.PeriodCloseInput{CloseDate: 20261031})
	if err != nil || len(p.Violations) > 0 {
		t.Fatalf("preview: %+v, %v", p.Violations, err)
	}
	if got := pcLineKeys(p.Lines); !reflect.DeepEqual(got, []pcLineKey{{e.food, 0, -10}, {e.usdExpense, 0, 10}}) {
		t.Errorf("lines = %v", got)
	}
	c := e.closeOK(ledger.PeriodCloseInput{CloseDate: 20261031})
	if dt := e.queryInt(`SELECT date_time FROM ledger_batch WHERE id = ?`, int64(c.BatchID)); dt != 20261031205959 {
		t.Errorf("close batch date_time = %d, want the end of the local day", dt)
	}
}

// Закрытие: счета капитала сохраняются, операция period_close создана, проведена и обнулила доходы и расходы;
// список закрытий - с итогами и датой запрета.
func TestClosePeriod(t *testing.T) {
	e := newPCEnv(t)
	e.october()
	c := e.closeOK(e.pcIn())
	if c.CloseDate != 20261031 || c.Note != "October" || c.CreatedAt != FormatDateTime(pcNow) || len(c.Totals) != 2 {
		t.Errorf("close = %+v", c)
	}
	b := e.batchOf(c.BatchID)
	if !b.Posted || b.Operation.ID != ledger.PeriodClosing || !b.Operation.IsAuto || b.DateTime != 20261031235959 ||
		b.Notes != "October" || len(b.Lines) != 8 {
		t.Errorf("batch = %+v", b)
	}
	for acc, want := range map[ledger.AccountID]int64{e.salary: 0, e.interest: 0, e.food: 7, e.trip: 0, e.usdIncome: -1530,
		e.usdExpense: 201, e.eurExpense: 50, e.eurIncome: 0} {
		if got := e.queryInt(`SELECT balance FROM ledger_accounts WHERE id = ?`, int64(acc)); got != want {
			t.Errorf("balance of %d = %d, want %d", acc, got, want)
		}
	}
	if got := e.queryStr(`SELECT ifnull(income_account_id, '') || ':' || expense_account_id FROM period_close_account
		WHERE currency_id = 'EUR'`); got != ":"+itoa(int64(e.eurExpense)) {
		t.Errorf("saved EUR accounts = %q", got)
	}
	list, err := e.svc.ListPeriodCloses(e.ctx)
	if err != nil || list.ClosedThrough != 20261031 || len(list.Closes) != 1 || !reflect.DeepEqual(list.Closes[0], c) {
		t.Errorf("list = %+v, err = %v, want %+v", list, err, c)
	}
	// Операция закрытия - автоматическая: обычным API не снимается.
	if _, vs, uerr := e.svc.UnpostBatch(e.ctx, c.BatchID); uerr != nil || len(vs) != 1 || vs[0].Key != ledger.KeyBatchAutoReadonly {
		t.Errorf("unpost the close batch: %+v, %v", vs, uerr)
	}
	// Сохраненные счета используются следующим закрытием без ввода.
	p, err := e.svc.PreviewPeriodClose(e.ctx, ledger.PeriodCloseInput{CloseDate: 20261102})
	if err != nil || len(p.Violations) > 0 || len(p.Accounts) != 2 || p.Accounts[0].Expense.ID != e.eurExpense {
		t.Errorf("next preview = %+v, err = %v", p, err)
	}
}

// Закрытие без проводок допустимо: операция без строк, только запрет изменений.
func TestClosePeriodEmpty(t *testing.T) {
	e := newPCEnv(t)
	c := e.closeOK(ledger.PeriodCloseInput{})
	if c.CloseDate != 20261031 || len(c.Totals) != 0 {
		t.Errorf("close = %+v", c)
	}
	if n := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ?`, int64(c.BatchID)); n != 0 {
		t.Errorf("lines = %d", n)
	}
	if e.queryInt(`SELECT posted FROM ledger_batch WHERE id = ?`, int64(c.BatchID)) != 1 {
		t.Error("the close batch must be posted")
	}
}

// Проверки даты: корректная, не позже сегодняшней, строго позже последнего закрытия; при нарушениях ничего не меняется.
func TestClosePeriodDateRules(t *testing.T) {
	e := newPCEnv(t)
	e.closeOK(ledger.PeriodCloseInput{CloseDate: 20261015})
	before := e.pcState()
	for _, tt := range []struct {
		date int64
		want string
	}{
		{20261128, ledger.KeyPeriodCloseDateInFuture},
		{20261015, ledger.KeyPeriodCloseDateNotAfterLast},
		{20261001, ledger.KeyPeriodCloseDateNotAfterLast},
		{20261132, ledger.KeyPeriodCloseDateInvalid},
	} {
		_, vs, err := e.svc.ClosePeriod(e.ctx, ledger.PeriodCloseInput{CloseDate: tt.date})
		if err != nil || !reflect.DeepEqual(pcViolationKeys(vs), [][2]string{{"close_date", tt.want}}) {
			t.Errorf("%d: violations = %+v, err = %v", tt.date, vs, err)
		}
		if tt.want == ledger.KeyPeriodCloseDateNotAfterLast && vs[0].Params["date"] != "2026.10.15" {
			t.Errorf("%d: params = %v", tt.date, vs[0].Params)
		}
	}
	if got := e.pcState(); got != before {
		t.Errorf("violations must not change the database: %q -> %q", before, got)
	}
}

// Неразнесенные операции и документы с датой не позже конца дня закрытия блокируют закрытие (по нарушению на вид) и не
// попадают в остатки.
func TestClosePeriodBlockedByDrafts(t *testing.T) {
	e := newPCEnv(t)
	e.october()
	e.batchAt(20261020100000, false, pcLn(e.salary, -70, e.cpA), pcLn(e.cash, 70, 0))
	e.batchAt(20261021100000, false, pcLn(e.salary, -80, e.cpA), pcLn(e.cash, 80, 0))
	if _, vs, err := e.svc.CreateAccountMovement(e.ctx, ledger.AccountMovementInput{DateTime: 20261031120000, AccountID: e.cash,
		Lines: []ledger.AccountMovementLineInput{{AccountID: e.food, Amount: -5}}}); err != nil || len(vs) > 0 {
		t.Fatalf("create account movement: %+v, %v", vs, err)
	}
	p, err := e.svc.PreviewPeriodClose(e.ctx, e.pcIn())
	want := [][2]string{{"close_date", ledger.PeriodCloseDocBatch.DraftsKey()},
		{"close_date", ledger.PeriodCloseDocAccountMovement.DraftsKey()}}
	if err != nil || !reflect.DeepEqual(pcViolationKeys(p.Violations), want) || p.Violations[0].Params["count"] != "2" ||
		p.Violations[1].Params["count"] != "1" {
		t.Fatalf("violations = %+v, err = %v", p.Violations, err)
	}
	if len(p.Lines) != 8 || p.Lines[1].Amount != 1000 {
		t.Errorf("drafts must not change the balances: lines = %v", pcLineKeys(p.Lines))
	}
	before := e.pcState()
	if _, vs, cerr := e.svc.ClosePeriod(e.ctx, e.pcIn()); cerr != nil || !reflect.DeepEqual(pcViolationKeys(vs), want) {
		t.Errorf("close: violations = %+v, err = %v", vs, cerr)
	}
	if got := e.pcState(); got != before {
		t.Errorf("violations must not change the database: %q -> %q", before, got)
	}
}

// Запрет изменений: проведение и снятие проведения операции главной книги и документа «Движение по счету» с датой не
// позже границы - нарушение error.period_closed поля date_time; сохранение черновика разрешено; после границы - можно.
func TestPeriodLock(t *testing.T) {
	e := newPCEnv(t)
	e.october()
	am, vs, err := e.svc.CreateAccountMovement(e.ctx, ledger.AccountMovementInput{DateTime: 20261025100000, AccountID: e.cash,
		Lines: []ledger.AccountMovementLineInput{{AccountID: e.food, Amount: -5}}})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create account movement: %+v, %v", vs, err)
	}
	if _, vs, err = e.svc.PostAccountMovement(e.ctx, am.ID); err != nil || len(vs) > 0 {
		t.Fatalf("post account movement: %+v, %v", vs, err)
	}
	e.closeOK(e.pcIn())
	locked := [][2]string{{"date_time", ledger.KeyPeriodClosed}}
	check := func(what string, vs []ledger.Violation, err error) {
		t.Helper()
		if err != nil || !reflect.DeepEqual(pcViolationKeys(vs), locked) || vs[0].Params["date"] != "2026.10.31" {
			t.Errorf("%s: violations = %+v, err = %v", what, vs, err)
		}
	}
	before := e.balances()
	// Черновик в закрытом периоде сохраняется, но не проводится.
	draft := e.batchAt(20261031120000, false, pcLn(e.food, 3, 0), pcLn(e.cash, -3, 0))
	_, vs, err = e.svc.PostBatch(e.ctx, draft)
	check("post batch", vs, err)
	first := ledger.BatchID(e.queryInt(`SELECT id FROM ledger_batch WHERE date_time = 20261005100000`))
	_, vs, err = e.svc.UnpostBatch(e.ctx, first)
	check("unpost batch", vs, err)
	_, vs, err = e.svc.UnpostAccountMovement(e.ctx, am.ID)
	check("unpost account movement", vs, err)
	am2, vs, err := e.svc.CreateAccountMovement(e.ctx, ledger.AccountMovementInput{DateTime: 20261030100000, AccountID: e.cash,
		Lines: []ledger.AccountMovementLineInput{{AccountID: e.food, Amount: -6}}})
	if err != nil || len(vs) > 0 {
		t.Fatalf("save account movement draft: %+v, %v", vs, err)
	}
	_, vs, err = e.svc.PostAccountMovement(e.ctx, am2.ID)
	check("post account movement", vs, err)
	if got := e.balances(); got != before {
		t.Errorf("violations must not change the balances: %q -> %q", before, got)
	}
	// После границы - можно.
	e.unpost(ledger.BatchID(e.queryInt(`SELECT id FROM ledger_batch WHERE date_time = 20261101000000`)))
	e.post(e.batchAt(20261101000000, false, pcLn(e.food, 4, 0), pcLn(e.cash, -4, 0)))
}

// balances возвращает остатки всех счетов.
func (e *pcEnv) balances() string {
	return e.queryStr(`SELECT group_concat(id || ':' || balance) FROM ledger_accounts`)
}

// Отмена последнего закрытия: остатки возвращаются, операция и строка удаляются, запрет - по предыдущему закрытию;
// повторное закрытие той же даты; закрытий нет - нарушение.
func TestReopenLastPeriod(t *testing.T) {
	e := newPCEnv(t)
	if vs, err := e.svc.ReopenLastPeriod(e.ctx); err != nil || !reflect.DeepEqual(pcViolationKeys(vs),
		[][2]string{{"", ledger.KeyPeriodCloseNone}}) {
		t.Errorf("reopen without closes: %+v, %v", vs, err)
	}
	e.october()
	first := e.closeOK(ledger.PeriodCloseInput{CloseDate: 20261015})
	afterFirst := e.balances()
	second := e.closeOK(e.pcIn())
	// Второе закрытие обнуляет только то, что прибавилось после первого.
	if len(second.Totals) != 2 || second.Totals[1].Income != 0 || second.Totals[1].Expense != 1 {
		t.Errorf("second totals = %+v", second.Totals)
	}
	closedState := e.pcState()
	if vs, err := e.svc.ReopenLastPeriod(e.ctx); err != nil || len(vs) > 0 {
		t.Fatalf("reopen: %+v, %v", vs, err)
	}
	if got := e.balances(); got != afterFirst {
		t.Errorf("balances after reopen = %q, want %q", got, afterFirst)
	}
	if n := e.queryInt(`SELECT count(*) FROM ledger_batch WHERE id = ?`, int64(second.BatchID)); n != 0 {
		t.Error("the close batch must be deleted")
	}
	list, err := e.svc.ListPeriodCloses(e.ctx)
	if err != nil || list.ClosedThrough != 20261015 || len(list.Closes) != 1 || list.Closes[0].ID != first.ID {
		t.Errorf("list after reopen = %+v, %v", list, err)
	}
	// Запрет вернулся к 15.10: операцию 20.10 можно снять с проведения, 10.10 - нельзя.
	e.unpost(ledger.BatchID(e.queryInt(`SELECT id FROM ledger_batch WHERE date_time = 20261020100000`)))
	e.post(ledger.BatchID(e.queryInt(`SELECT id FROM ledger_batch WHERE date_time = 20261020100000`)))
	if _, vs, uerr := e.svc.UnpostBatch(e.ctx, ledger.BatchID(e.queryInt(`SELECT id FROM ledger_batch
		WHERE date_time = 20261010100000`))); uerr != nil || len(vs) != 1 || vs[0].Key != ledger.KeyPeriodClosed ||
		vs[0].Params["date"] != "2026.10.15" {
		t.Errorf("unpost before the previous close: %+v, %v", vs, uerr)
	}
	// Повторное закрытие той же даты.
	again := e.closeOK(e.pcIn())
	if again.CloseDate != 20261031 || !reflect.DeepEqual(again.Totals, second.Totals) {
		t.Errorf("close again = %+v, want totals %+v", again, second.Totals)
	}
	if got, want := e.balances(), closedState[:len(e.balances())]; got != want {
		t.Errorf("balances after closing again = %q, want %q", got, want)
	}
	// Отмена обоих закрытий возвращает исходные остатки.
	for range 2 {
		if vs, rerr := e.svc.ReopenLastPeriod(e.ctx); rerr != nil || len(vs) > 0 {
			t.Fatalf("reopen: %+v, %v", vs, rerr)
		}
	}
	if list, err = e.svc.ListPeriodCloses(e.ctx); err != nil || list.ClosedThrough != 0 || len(list.Closes) != 0 {
		t.Errorf("list = %+v, %v", list, err)
	}
	if got := e.queryInt(`SELECT balance FROM ledger_accounts WHERE id = ?`, int64(e.salary)); got != -1500 {
		t.Errorf("salary balance = %d, want -1500", got)
	}
}

// Страховка в БД: без признака обхода нельзя сменить признак проведения и вставить проведенную операцию с датой не
// позже границы; счета капитала закрытия - только вида equity и не виртуальные, в валюте строки.
func TestPeriodCloseTriggers(t *testing.T) {
	e := newPCEnv(t)
	e.october()
	e.closeOK(e.pcIn())
	first := e.queryInt(`SELECT id FROM ledger_batch WHERE date_time = 20261005100000`)
	virtual := e.createOK(ledger.AccountInput{Parent: e.accountID("3"), Code: "V", Name: "V", Currency: "USD",
		Kind: ledger.KindEquity}).ID
	if err := e.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(virtual)); err != nil {
		t.Fatal(err)
	}
	draft := e.batchAt(20261030100000, false, pcLn(e.food, 1, 0), pcLn(e.cash, -1, 0))
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE ledger_batch SET posted = 0 WHERE id = ?`, []any{first}},
		{`UPDATE ledger_batch SET posted = 1 WHERE id = ?`, []any{int64(draft)}},
		{`INSERT INTO ledger_batch (date_time, notes, ledger_operation_id, posted) VALUES (20261031235959, '', 'general', 1)`, nil},
		{`INSERT INTO period_close_account (currency_id, income_account_id) VALUES ('CHF', NULL)`, nil},
		{`UPDATE period_close_account SET income_account_id = ? WHERE currency_id = 'USD'`, []any{int64(e.cash)}},
		{`UPDATE period_close_account SET income_account_id = ? WHERE currency_id = 'USD'`, []any{int64(e.eurIncome)}},
		{`UPDATE period_close_account SET income_account_id = ? WHERE currency_id = 'USD'`, []any{int64(virtual)}},
	} {
		err := e.exec(q.sql, q.args...)
		if q.sql == `INSERT INTO period_close_account (currency_id, income_account_id) VALUES ('CHF', NULL)` {
			// Строка без счетов допустима; удаляется, чтобы не мешать.
			if err != nil {
				t.Errorf("%s: %v", q.sql, err)
			}
			_ = e.exec(`DELETE FROM period_close_account WHERE currency_id = 'CHF'`)
			continue
		}
		if err == nil {
			t.Errorf("%s %v: want an error", q.sql, q.args)
		}
	}
	if err := e.exec(`INSERT INTO period_close_account (currency_id, income_account_id) VALUES ('EUR', ?)
		ON CONFLICT (currency_id) DO UPDATE SET income_account_id = excluded.income_account_id`, int64(e.trip)); err == nil {
		t.Error("an expense account must not be a period close account")
	}
	// После границы и черновики - можно.
	if err := e.exec(`INSERT INTO ledger_batch (date_time, notes, ledger_operation_id, posted) VALUES (20261101000000, '', 'general', 1)`); err != nil {
		t.Errorf("insert after the boundary: %v", err)
	}
	if err := e.exec(`INSERT INTO ledger_batch (date_time, notes, ledger_operation_id) VALUES (20261001000000, '', 'general')`); err != nil {
		t.Errorf("insert a draft before the boundary: %v", err)
	}
}

// Запрет действует на разноску и отмену разноски всех документов: каждый возвращает нарушение error.period_closed, а не
// ошибку. Закрытие на конец прошлого месяца тестовых данных вставлено напрямую (черновики документов прошлого месяца
// обычное закрытие заблокировали бы).
func TestPeriodLockAllDocuments(t *testing.T) {
	fixNow(t, time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	env.create("a.ledgerit", p, Options{})
	env.inTx(func(tx *sql.Tx) {
		for _, q := range []string{`INSERT INTO ledger_auto_bypass (id) VALUES (1)`,
			`INSERT INTO ledger_batch (id, date_time, notes, ledger_operation_id, posted) VALUES (10000, 20260531235959, '', 'period_close', 1)`,
			`INSERT INTO period_close (close_date, ledger_batch_id, created_at) VALUES (20260531, 10000, 20260615120000)`,
			`DELETE FROM ledger_auto_bypass`} {
			if _, err := tx.ExecContext(env.ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	})
	id := func(q string) int64 {
		t.Helper()
		v := env.queryInt(q)
		if v == 0 {
			t.Fatalf("no document: %s", q)
		}
		return v
	}
	ctx, svc := env.ctx, env.svc
	for _, tt := range []struct {
		name string
		call func() ([]ledger.Violation, error)
	}{
		{"unpost batch", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostBatch(ctx, ledger.BatchID(id(`SELECT min(id) FROM ledger_batch WHERE posted = 1 AND ledger_operation_id = 'general'`)))
			return vs, err
		}},
		{"post batch", func() ([]ledger.Violation, error) {
			_, vs, err := svc.PostBatch(ctx, ledger.BatchID(id(`SELECT min(b.id) FROM ledger_batch b WHERE posted = 0 AND
				(SELECT count(*) FROM ledger_trans t WHERE t.ledger_batch_id = b.id AND t.ledger_account_id IS NULL) = 0`)))
			return vs, err
		}},
		{"unpost exchange", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostExchange(ctx, ledger.ExchangeID(id(`SELECT min(id) FROM exchange_table WHERE ledger_batch_id IS NOT NULL`)))
			return vs, err
		}},
		{"post exchange", func() ([]ledger.Violation, error) {
			_, vs, err := svc.PostExchange(ctx, ledger.ExchangeID(id(`SELECT min(id) FROM exchange_table WHERE ledger_batch_id IS NULL`)))
			return vs, err
		}},
		{"unpost invent", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostInventJournal(ctx, ledger.InventJournalID(id(`SELECT max(id) FROM invent_journal WHERE ledger_batch_id IS NOT NULL`)))
			return vs, err
		}},
		{"post invent", func() ([]ledger.Violation, error) {
			_, vs, err := svc.PostInventJournal(ctx, ledger.InventJournalID(id(`SELECT min(id) FROM invent_journal WHERE ledger_batch_id IS NULL`)))
			return vs, err
		}},
		{"unpost purch", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostPurchTable(ctx, ledger.PurchID(id(`SELECT max(id) FROM purch_table WHERE ledger_batch_id IS NOT NULL`)))
			return vs, err
		}},
		{"post purch", func() ([]ledger.Violation, error) {
			_, vs, err := svc.PostPurchTable(ctx, ledger.PurchID(id(`SELECT min(id) FROM purch_table WHERE ledger_batch_id IS NULL`)))
			return vs, err
		}},
		{"unpost sales", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostSalesTable(ctx, ledger.SalesID(id(`SELECT max(id) FROM sales_table WHERE ledger_batch_id IS NOT NULL`)))
			return vs, err
		}},
		{"post sales", func() ([]ledger.Violation, error) {
			_, vs, err := svc.PostSalesTable(ctx, ledger.SalesID(id(`SELECT min(id) FROM sales_table WHERE ledger_batch_id IS NULL`)))
			return vs, err
		}},
		{"unpost account movement", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostAccountMovement(ctx, ledger.AccountMovementID(id(`SELECT max(id) FROM account_movement_table
				WHERE ledger_batch_id IS NOT NULL`)))
			return vs, err
		}},
		{"post account movement", func() ([]ledger.Violation, error) {
			_, vs, err := svc.PostAccountMovement(ctx, ledger.AccountMovementID(id(`SELECT min(id) FROM account_movement_table
				WHERE ledger_batch_id IS NULL`)))
			return vs, err
		}},
		{"unpost contract payout", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostContractBatch(ctx, ledger.ContractBatchID(id(`SELECT max(id) FROM contract_batch
				WHERE posted = 1 AND ledger_batch_id IS NOT NULL`)))
			return vs, err
		}},
		{"post contract operation", func() ([]ledger.Violation, error) {
			_, vs, err := svc.PostContractBatch(ctx, ledger.ContractBatchID(id(`SELECT min(id) FROM contract_batch WHERE posted = 0`)))
			return vs, err
		}},
		{"unpost contract opening", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostContractBatch(ctx, ledger.ContractBatchID(id(`SELECT min(id) FROM contract_batch
				WHERE posted = 1 AND operation_id = 'open'`)))
			return vs, err
		}},
		{"unpost contract amend", func() ([]ledger.Violation, error) {
			_, vs, err := svc.UnpostContractBatch(ctx, ledger.ContractBatchID(id(`SELECT max(id) FROM contract_batch
				WHERE posted = 1 AND operation_id = 'amend'`)))
			return vs, err
		}},
	} {
		vs, err := tt.call()
		found := false
		for _, v := range vs {
			found = found || v.Key == ledger.KeyPeriodClosed && v.Field == "date_time" && v.Params["date"] == "2026.05.31"
		}
		if err != nil || !found {
			t.Errorf("%s: violations = %+v, err = %v, want %s", tt.name, vs, err, ledger.KeyPeriodClosed)
		}
	}
}

// Миграция 26 на БД с данными: данные сохраняются, новые таблицы пустые, тип операции period_close добавляется при
// открытии (автоматический); Down удаляет таблицы и триггеры, данные остаются, повторный Up проходит.
func TestMigration26OnExistingData(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("old.ledgerit")
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA application_id = "+itoa(ApplicationID))
	if _, err = p.UpTo(env.ctx, 25); err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA user_version = 25")
	mustExecDB(t, env, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(t, env, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'en_US', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(t, env, db, `INSERT INTO account_kind (id, name, sort_order) VALUES ('assets', 'Assets', 10), ('income', 'Income', 40)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_operation (id, label, sort_order) VALUES ('general', 'General', 100)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, balance,
	  account_kind_id) VALUES (1, 1, 2, 0, 'A', 'A', 'Cash', 'USD', 500, 'assets'), (2, 3, 4, 0, 'I', 'I', 'Income', 'USD', -500, 'income')`)
	mustExecDB(t, env, db, `INSERT INTO ledger_batch (id, date_time, notes, ledger_operation_id) VALUES (1, 20260105100000, 'x', 'general')`)
	mustExecDB(t, env, db, `INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount, currency_id)
	  VALUES (1, 1, 500, 'USD'), (1, 2, -500, 'USD')`)
	mustExecDB(t, env, db, `UPDATE ledger_batch SET posted = 1 WHERE id = 1`)
	dump := `SELECT (SELECT group_concat(id || '/' || full_code || '/' || balance, ';') FROM ledger_accounts) || '|' ||
	  (SELECT group_concat(id || '/' || date_time || '/' || posted, ';') FROM ledger_batch) || '|' ||
	  (SELECT group_concat(ledger_account_id || '/' || amount, ';') FROM ledger_trans)`
	var before string
	if err = db.QueryRowContext(env.ctx, dump).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(dump); got != before {
		t.Errorf("data after migration = %q, want %q", got, before)
	}
	if n := env.queryInt(`SELECT (SELECT count(*) FROM period_close) + (SELECT count(*) FROM period_close_account)`); n != 0 {
		t.Errorf("new tables must be empty: %d rows", n)
	}
	if got := env.queryInt(`SELECT is_auto FROM ledger_operation WHERE id = 'period_close'`); got != 1 {
		t.Errorf("period_close is_auto = %d", got)
	}
	// Существующая БД: счета капитала не заданы - закрытие с доходами требует их.
	fixNow(t, pcNow)
	pv, err := env.svc.PreviewPeriodClose(env.ctx, ledger.PeriodCloseInput{CloseDate: 20260131})
	if err != nil || !reflect.DeepEqual(pcViolationKeys(pv.Violations), [][2]string{{"accounts[0].income_account_id",
		ledger.KeyPeriodCloseAccountRequired}}) {
		t.Errorf("preview = %+v, %v", pv.Violations, err)
	}
	if err = env.svc.Close(); err != nil {
		t.Fatal(err)
	}

	if db, err = openSQL(env.ctx, string(path)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if p, err = newProvider(db); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 25); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE '%period_close%'`); n != 0 {
		t.Errorf("schema objects after Down: %d", n)
	}
	var after string
	if err = db.QueryRowContext(env.ctx, dump).Scan(&after); err != nil || after != before {
		t.Errorf("data after Down = %q, %v, want %q", after, err, before)
	}
	if _, err = p.UpTo(env.ctx, 26); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
