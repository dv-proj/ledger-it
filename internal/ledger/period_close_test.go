package ledger

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"testing"
	"time"
)

var (
	pcUSD = Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}
	pcEUR = Currency{ID: "EUR", Symbol: "€", Name: "Euro", Denom: 100}
)

// pcBal создает остаток счета доходов или расходов по контрагенту cp (0 - без контрагента).
func pcBal(id AccountID, code string, kind KindID, cur Currency, cp CounterpartyID, amount Amount) PeriodCloseBalance {
	b := PeriodCloseBalance{Account: AccountRef{ID: id, FullCode: code, Name: code}, Kind: kind, Currency: cur, Amount: amount}
	if cp != 0 {
		b.Counterparty = CounterpartyRef{ID: cp, FullCode: "CP" + string(rune('0'+cp)), Name: "cp"}
	}
	return b
}

// pcInfo возвращает сведения о счете капитала id в USD с полным кодом code.
func pcInfo(id AccountID, code string) PeriodCloseAccountInfo {
	return PeriodCloseAccountInfo{Ref: AccountRef{ID: id, FullCode: code, Name: "eq"}, Kind: KindEquity, Currency: "USD"}
}

// pcData - данные расчета: доходы USD по двум контрагентам и без него (в том числе две строки одного разреза), расходы
// USD и EUR; счет итога доходов 1 (3~1) - с субсчетом USD (5), счет итога расходов 2 (3~2) - без субсчетов.
func pcData() PeriodCloseData {
	return PeriodCloseData{
		Balances: []PeriodCloseBalance{
			pcBal(10, "4~SALARY", KindIncome, pcUSD, 2, -3000),
			pcBal(10, "4~SALARY", KindIncome, pcUSD, 1, -1000),
			pcBal(10, "4~SALARY", KindIncome, pcUSD, 1, -500),
			pcBal(11, "4~INTEREST", KindIncome, pcUSD, 0, -25),
			pcBal(20, "5~FOOD", KindExpenses, pcUSD, 0, 700),
			pcBal(21, "5~ZERO", KindExpenses, pcUSD, 0, 0),
			pcBal(22, "5~TRAVEL", KindExpenses, pcEUR, 0, 300),
		},
		Setting: PeriodCloseSetting{Income: 1, Expense: 2},
		Accounts: map[AccountID]PeriodCloseTotalAccount{
			1: {PeriodCloseAccountInfo: pcInfo(1, "3~1"),
				Children: map[AccountCode]PeriodCloseAccountInfo{"USD": pcInfo(5, "3~1~USD")}},
			2: {PeriodCloseAccountInfo: pcInfo(2, "3~2")},
		},
	}
}

// pcLine - проводка закрытия в виде (счет, контрагент, сумма).
type pcLine struct {
	account      AccountID
	counterparty CounterpartyID
	amount       Amount
}

func pcLines(p PeriodClosePreview) []pcLine {
	res := make([]pcLine, len(p.Lines))
	for i, l := range p.Lines {
		res[i] = pcLine{l.Account.ID, l.Counterparty.ID, l.Amount}
	}
	return res
}

func pcKeys(vs []Violation) [][2]string {
	res := make([][2]string, len(vs))
	for i, v := range vs {
		res[i] = [2]string{v.Field, v.Key}
	}
	return res
}

// Обнуление в разрезе (счет, контрагент), по полному коду счета, затем контрагенту; проводки субсчетов валют - в
// конце, по коду валюты (доходы, затем расходы); итог каждой валюты 0. Существующий субсчет используется,
// недостающие - будущие (NewAccount, нулевой ID), по одному на полный код, даже если валюта совпадает с валютой
// счета итога.
func TestBuildPeriodCloseLines(t *testing.T) {
	p, err := BuildPeriodClose(pcData())
	if err != nil || len(p.Violations) > 0 {
		t.Fatalf("violations = %v, err = %v", pcKeys(p.Violations), err)
	}
	want := []pcLine{{11, 0, 25}, {10, 1, 1500}, {10, 2, 3000}, {20, 0, -700}, {22, 0, -300}, {0, 0, 300}, {5, 0, -4525},
		{0, 0, 700}}
	if got := pcLines(p); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	if l := p.Lines[5]; !l.NewAccount || l.Account.FullCode != "3~2~EUR" || l.Account.Name != "EUR" || l.Currency.ID != "EUR" {
		t.Errorf("new EUR line = %+v", l)
	}
	if l := p.Lines[6]; l.NewAccount || l.Account.FullCode != "3~1~USD" {
		t.Errorf("existing USD line = %+v", l)
	}
	if l := p.Lines[7]; !l.NewAccount || l.Account.FullCode != "3~2~USD" {
		t.Errorf("new USD line = %+v", l)
	}
	wantNew := []PeriodCloseNewAccount{{Parent: 2, Code: "EUR", FullCode: "3~2~EUR", Currency: "EUR"},
		{Parent: 2, Code: "USD", FullCode: "3~2~USD", Currency: "USD"}}
	if !reflect.DeepEqual(p.NewAccounts, wantNew) {
		t.Errorf("new accounts = %+v, want %+v", p.NewAccounts, wantNew)
	}
	sums := map[CurrencyID]Amount{}
	for _, l := range p.Lines {
		sums[l.Currency.ID] += l.Amount
	}
	if sums["USD"] != 0 || sums["EUR"] != 0 {
		t.Errorf("sums = %v, want 0 in each currency", sums)
	}
	wantTotals := []PeriodCloseTotal{{Currency: pcEUR, Expense: 300, Result: -300},
		{Currency: pcUSD, Income: 4525, Expense: 700, Result: 3825}}
	if !reflect.DeepEqual(p.Totals, wantTotals) {
		t.Errorf("totals = %+v, want %+v", p.Totals, wantTotals)
	}
	if p.IncomeAccount.ID != 1 || p.IncomeAccount.FullCode != "3~1" || p.ExpenseAccount.ID != 2 {
		t.Errorf("accounts = %+v, %+v", p.IncomeAccount, p.ExpenseAccount)
	}
}

// Один счет итога для доходов и расходов: обе проводки валюты - на один субсчет, создаваемый один раз; виртуальный
// счет итога в другой валюте допустим.
func TestBuildPeriodCloseSharedTotal(t *testing.T) {
	d := pcData()
	total := d.Accounts[2]
	total.Virtual, total.Currency = true, "EUR"
	d.Accounts = map[AccountID]PeriodCloseTotalAccount{2: total}
	d.Setting = PeriodCloseSetting{Income: 2, Expense: 2}
	p, err := BuildPeriodClose(d)
	if err != nil || len(p.Violations) > 0 {
		t.Fatalf("violations = %v, err = %v", pcKeys(p.Violations), err)
	}
	var equity []string
	for _, l := range p.Lines[5:] {
		equity = append(equity, l.Account.FullCode+"="+strconv.FormatInt(int64(l.Amount), 10))
	}
	if want := []string{"3~2~EUR=300", "3~2~USD=-4525", "3~2~USD=700"}; !reflect.DeepEqual(equity, want) {
		t.Errorf("equity lines = %v, want %v", equity, want)
	}
	if len(p.NewAccounts) != 2 || p.NewAccounts[0].FullCode != "3~2~EUR" || p.NewAccounts[1].FullCode != "3~2~USD" {
		t.Errorf("new accounts = %+v", p.NewAccounts)
	}
}

// Счет итога обязателен только при ненулевой сумме своей стороны; заданный проверяется всегда (известен, вида equity);
// существующий субсчет нужной валюты - вида equity, не виртуальный, в своей валюте.
func TestBuildPeriodCloseAccountViolations(t *testing.T) {
	d := pcData()
	d.Setting = PeriodCloseSetting{}
	p, err := BuildPeriodClose(d)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"income_account_id", KeyPeriodCloseAccountRequired}, {"expense_account_id", KeyPeriodCloseAccountRequired}}
	if got := pcKeys(p.Violations); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if got := pcLines(p); len(got) != 5 {
		t.Errorf("lines without total accounts = %v", got)
	}
	// Только расходы: счет итога доходов не нужен, но заданный неизвестный или не вида equity - нарушение.
	d = pcData()
	d.Balances = d.Balances[4:]
	d.Setting = PeriodCloseSetting{Expense: 2}
	if p, err = BuildPeriodClose(d); err != nil || len(p.Violations) > 0 {
		t.Errorf("expenses only: violations = %v, err = %v", pcKeys(p.Violations), err)
	}
	d.Accounts[3] = PeriodCloseTotalAccount{PeriodCloseAccountInfo: PeriodCloseAccountInfo{Ref: AccountRef{ID: 3}, Kind: KindAssets}}
	for _, id := range []AccountID{3, 99} {
		d.Setting.Income = id
		p, _ = BuildPeriodClose(d)
		if got := pcKeys(p.Violations); !reflect.DeepEqual(got, [][2]string{{"income_account_id", KeyPeriodCloseAccountInvalid}}) ||
			p.Violations[0].Params["id"] != strconv.FormatInt(int64(id), 10) || p.IncomeAccount.ID != id {
			t.Errorf("income %d: violations = %+v, income = %+v", id, p.Violations, p.IncomeAccount)
		}
	}
	// Непригодные субсчета: не вида equity, виртуальный, в другой валюте; субсчет валюты без сумм не проверяется.
	for name, child := range map[string]PeriodCloseAccountInfo{
		"kind":     {Ref: AccountRef{ID: 7, FullCode: "3~2~EUR"}, Kind: KindAssets, Currency: "EUR"},
		"virtual":  {Ref: AccountRef{ID: 7, FullCode: "3~2~EUR"}, Kind: KindEquity, Virtual: true, Currency: "EUR"},
		"currency": {Ref: AccountRef{ID: 7, FullCode: "3~2~EUR"}, Kind: KindEquity, Currency: "USD"},
	} {
		d = pcData()
		d.Accounts[2] = PeriodCloseTotalAccount{PeriodCloseAccountInfo: pcInfo(2, "3~2"),
			Children: map[AccountCode]PeriodCloseAccountInfo{"EUR": child, "GBP": {Kind: KindAssets}}}
		p, _ = BuildPeriodClose(d)
		if got := pcKeys(p.Violations); !reflect.DeepEqual(got, [][2]string{{"expense_account_id", KeyPeriodCloseSubaccountInvalid}}) ||
			p.Violations[0].Params["full_code"] != "3~2~EUR" || p.Violations[0].Params["currency_id"] != "EUR" {
			t.Errorf("%s: violations = %+v", name, p.Violations)
		}
	}
	// Нулевой итог: счет не нужен.
	d = PeriodCloseData{Balances: []PeriodCloseBalance{pcBal(10, "4~A", KindIncome, pcEUR, 1, -5), pcBal(10, "4~A", KindIncome, pcEUR, 2, 5)}}
	p, err = BuildPeriodClose(d)
	if err != nil || len(p.Violations) > 0 || len(p.Lines) != 2 || len(p.NewAccounts) != 0 || len(p.Totals) != 1 ||
		p.Totals[0].Result != 0 {
		t.Errorf("zero total: preview = %+v, err = %v", p, err)
	}
}

func TestBuildPeriodCloseEmptyAndOverflow(t *testing.T) {
	p, err := BuildPeriodClose(PeriodCloseData{})
	if err != nil || len(p.Lines) != 0 || len(p.NewAccounts) != 0 || len(p.Totals) != 0 || len(p.Violations) != 0 {
		t.Errorf("empty = %+v, err = %v", p, err)
	}
	d := PeriodCloseData{Balances: []PeriodCloseBalance{pcBal(10, "4~A", KindIncome, pcUSD, 0, math.MaxInt64),
		pcBal(10, "4~A", KindIncome, pcUSD, 0, 1)}}
	if _, err = BuildPeriodClose(d); !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("err = %v, want overflow", err)
	}
	d.Balances = []PeriodCloseBalance{pcBal(10, "4~A", KindIncome, pcUSD, 0, math.MinInt64)}
	if _, err = BuildPeriodClose(d); !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("negate: err = %v, want overflow", err)
	}
	// Сумма обнуления стороны в валюте переполняется.
	d = pcData()
	d.Balances = []PeriodCloseBalance{pcBal(10, "4~A", KindIncome, pcUSD, 0, -math.MaxInt64),
		pcBal(11, "4~B", KindIncome, pcUSD, 0, -2)}
	if _, err = BuildPeriodClose(d); !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("sum: err = %v, want overflow", err)
	}
}

// Действующие счета итога: из входа, незаданные - сохраненные.
func TestPeriodCloseInputAccounts(t *testing.T) {
	saved := PeriodCloseSetting{Income: 1, Expense: 2}
	for in, want := range map[PeriodCloseInput]PeriodCloseSetting{
		{}:                                    saved,
		{IncomeAccount: 5}:                    {Income: 5, Expense: 2},
		{IncomeAccount: 5, ExpenseAccount: 5}: {Income: 5, Expense: 5},
	} {
		if got := in.Accounts(saved); got != want {
			t.Errorf("%+v: %+v, want %+v", in, got, want)
		}
	}
}

// Примечание операции закрытия: заголовок с датой в формате БД и примечание закрытия через ". ", если оно не пусто.
func TestPeriodCloseBatchNotes(t *testing.T) {
	const title = "Закрытие периода по {date}"
	if got := PeriodCloseBatchNotes(title, 20261031, "DD.MM.YYYY", ""); got != "Закрытие периода по 31.10.2026" {
		t.Errorf("without note = %q", got)
	}
	if got := PeriodCloseBatchNotes(title, 20261031, "YYYY-MM-DD", "Октябрь"); got != "Закрытие периода по 2026-10-31. Октябрь" {
		t.Errorf("with note = %q", got)
	}
}

func TestPeriodCloseTotalsOf(t *testing.T) {
	lines := []PeriodCloseLine{{Currency: pcUSD, Amount: 100}, {Currency: pcUSD, Amount: -40}, {Currency: pcUSD, Amount: -60},
		{Currency: pcEUR, Amount: -7}, {Currency: pcEUR, Amount: 7}}
	got, err := PeriodCloseTotalsOf(lines, []KindID{KindIncome, KindExpenses, KindEquity, KindExpenses, KindEquity})
	want := []PeriodCloseTotal{{Currency: pcEUR, Expense: 7, Result: -7}, {Currency: pcUSD, Income: 100, Expense: 40, Result: 60}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("totals = %+v, err = %v, want %+v", got, err, want)
	}
}

func TestPeriodCloseDates(t *testing.T) {
	for today, want := range map[int64]int64{20261127: 20261031, 20260115: 20251231, 20260301: 20260228, 20280331: 20280229} {
		if got := DefaultPeriodCloseDate(today); got != want {
			t.Errorf("default for %d = %d, want %d", today, got, want)
		}
	}
	if got := LocalDayEnd(20261031, time.UTC); got != 20261031235959 {
		t.Errorf("UTC day end = %d", got)
	}
	if got := LocalDayEnd(20261031, time.FixedZone("x", 3*3600)); got != 20261031205959 {
		t.Errorf("UTC+3 day end = %d", got)
	}
	for _, tt := range []struct {
		date, last int64
		want       [][2]string
	}{
		{20261031, 0, [][2]string{}},
		{20261127, 20261031, [][2]string{}},
		{20261128, 0, [][2]string{{"close_date", KeyPeriodCloseDateInFuture}}},
		{20261031, 20261031, [][2]string{{"close_date", KeyPeriodCloseDateNotAfterLast}}},
		{20261231, 20261231, [][2]string{{"close_date", KeyPeriodCloseDateInFuture}, {"close_date", KeyPeriodCloseDateNotAfterLast}}},
		{20261332, 0, [][2]string{{"close_date", KeyPeriodCloseDateInvalid}}},
		{0, 0, [][2]string{{"close_date", KeyPeriodCloseDateInvalid}}},
	} {
		if got := pcKeys(PeriodCloseDateViolations(tt.date, 20261127, tt.last, "DD.MM.YYYY")); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%d after %d: violations = %v, want %v", tt.date, tt.last, got, tt.want)
		}
	}
	if v := PeriodCloseDateViolations(20261031, 20261127, 20261031, "DD.MM.YYYY"); v[0].Params["date"] != "31.10.2026" {
		t.Errorf("params = %v", v[0].Params)
	}
}

func TestPeriodCloseViolationConstructors(t *testing.T) {
	if v := PeriodClosed(20261031, "YYYY-MM-DD"); v.Field != "date_time" || v.Key != "error.period_closed" ||
		v.Params["date"] != "2026-10-31" {
		t.Errorf("period closed = %+v", v)
	}
	if v := PeriodCloseNone(); v.Field != "" || v.Key != "error.period_close_none" {
		t.Errorf("none = %+v", v)
	}
	keys := map[string]bool{}
	for _, k := range PeriodCloseDocKinds() {
		v := PeriodCloseDrafts(k, 3)
		if v.Field != "close_date" || v.Params["count"] != "3" {
			t.Errorf("drafts %s = %+v", k, v)
		}
		keys[v.Key] = true
	}
	for _, k := range []string{"error.period_close_drafts_batch", "error.period_close_drafts_account_movement",
		"error.period_close_drafts_exchange", "error.period_close_drafts_invent", "error.period_close_drafts_purch",
		"error.period_close_drafts_sales", "error.period_close_drafts_contract"} {
		if !keys[k] {
			t.Errorf("missing drafts key %s", k)
		}
	}
}

func TestFormatDate(t *testing.T) {
	for format, want := range map[string]string{"YYYY-MM-DD": "2026-03-05", "DD.MM.YY": "05.03.26", "MM/DD/YYYY": "03/05/2026",
		"DD «MM» YYYY": "05 «03» 2026"} {
		if got := FormatDate(20260305, format); got != want {
			t.Errorf("%q: %q, want %q", format, got, want)
		}
	}
}

// Операция закрытия периода: допустима без строк, контрагент строк не проверяется, валют сколько угодно, сумма каждой
// валюты - 0.
func TestPlanPostingPeriodClosing(t *testing.T) {
	if !PeriodClosing.IsAuto() || PeriodClosing.NameKey() != "operation.period_close" {
		t.Error("period_close must be an automatic operation")
	}
	if _, vs, err := PlanPosting(PeriodClosing, 20261031235959, nil); err != nil || len(vs) > 0 {
		t.Errorf("empty: violations = %v, err = %v", pcKeys(vs), err)
	}
	cur := func(id CurrencyID) Currency { return Currency{ID: id, Denom: 100} }
	lines := []PostingLine{
		{Index: 0, Account: 1, Currency: cur("USD"), Amount: 5, CounterpartyRequired: true},
		{Index: 1, Account: 2, Currency: cur("USD"), Amount: -5},
		{Index: 2, Account: 3, Currency: cur("EUR"), Amount: 1},
		{Index: 3, Account: 4, Currency: cur("EUR"), Amount: -1},
		{Index: 4, Account: 5, Currency: cur("GBP"), Amount: 2},
		{Index: 5, Account: 6, Currency: cur("GBP"), Amount: -2},
	}
	if plan, vs, err := PlanPosting(PeriodClosing, 20261031235959, lines); err != nil || len(vs) > 0 || plan.Rate != nil {
		t.Errorf("three currencies: plan = %+v, violations = %v, err = %v", plan, pcKeys(vs), err)
	}
	lines[5].Amount = -1
	if _, vs, _ := PlanPosting(PeriodClosing, 20261031235959, lines); !reflect.DeepEqual(pcKeys(vs),
		[][2]string{{"lines", KeyBatchUnbalanced}}) {
		t.Errorf("unbalanced: violations = %v", pcKeys(vs))
	}
}
