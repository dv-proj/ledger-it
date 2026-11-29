package database

import (
	"reflect"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

func notifyDays(n int) *int { return &n }

// Миграция 32: существующие правила получают диапазон уведомления 3 дня, Down убирает столбец без потери правил,
// повторный Up снова проходит.
func TestMigration32NotifyDaysDefault(t *testing.T) {
	env := newLoanEnv(t)
	c := env.openLoan(env.loanIn(ledger.RepaymentEqual))
	db := env.svc.DB()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 31); err != nil {
		t.Fatal(err)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('contract_remind_rule') WHERE name = 'notify_days'`); got != 0 {
		t.Errorf("notify_days column after Down: %d", got)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM contract_remind_rule WHERE contract_id = ?`, int64(c.ID)); got != 1 {
		t.Errorf("rules after Down = %d, want 1", got)
	}
	if _, err = p.UpTo(env.ctx, 32); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if got := queryInt(t, db, `SELECT notify_days FROM contract_remind_rule WHERE contract_id = ?`, int64(c.ID)); got != 3 {
		t.Errorf("notify_days of an existing rule = %d, want 3", got)
	}
	if err = env.exec(`UPDATE contract_remind_rule SET notify_days = 367`); err == nil {
		t.Error("notify_days 367 must be rejected")
	}
}

// Диапазон уведомления сохраняется и читается; у открытого кредита меняется даже у правила-условия «Платеж», а сам
// график - нет; изменение условий сохраняет диапазон уведомления правила платежа.
func TestContractRemindNotifyDaysRoundTrip(t *testing.T) {
	env := newLoanEnv(t)
	c := env.openLoan(env.loanIn(ledger.RepaymentEqual))
	if r := c.RemindRules; len(r) != 1 || r[0].NotifyDays != nil {
		t.Fatalf("rules = %+v, want one rule without notify days", r)
	}
	saved, vs, err := env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 15, NotifyDays: notifyDays(5)},
		{Operation: ledger.ContractOpOtherPayment, Period: ledger.RemindMonth, DayNo: 1}})
	if err != nil || len(vs) > 0 {
		t.Fatalf("notify days on an open loan: violations = %+v, err = %v", vs, err)
	}
	if len(saved) != 2 || saved[0].NotifyDays == nil || *saved[0].NotifyDays != 5 || saved[1].NotifyDays != nil {
		t.Fatalf("saved rules = %+v", saved)
	}
	_, vs, _ = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 16, NotifyDays: notifyDays(5)}})
	wantKeys(t, "payment day change", vs, "rules="+ledger.KeyContractTermsLocked)
	_, vs, _ = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 15, NotifyDays: notifyDays(367)}})
	wantKeys(t, "notify days out of range", vs, "rules[0].notify_days="+ledger.KeyRemindNotifyDaysInvalid)

	terms := env.contract(c.ID).Terms().Input()
	loan := *terms.Loan
	loan.PaymentRule = ledger.RemindRule{Period: ledger.RemindMonth, DayNo: 20}
	terms.Loan = &loan
	amend := env.postAmend(c, 20260301100000, terms)
	if rule := findRule(env.contract(c.ID), ledger.ContractOpPayment); rule.DayNo != 20 || rule.NotifyDays == nil || *rule.NotifyDays != 5 {
		t.Errorf("payment rule after amendment = %+v", rule)
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, amend.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost amendment: violations = %+v, err = %v", vs, err)
	}
	if rule := findRule(env.contract(c.ID), ledger.ContractOpPayment); rule.DayNo != 15 || rule.NotifyDays == nil || *rule.NotifyDays != 5 {
		t.Errorf("payment rule after unposting the amendment = %+v", rule)
	}
}

// findRule возвращает первое правило операции op договора c.
func findRule(c ledger.Contract, op ledger.ContractOperationID) ledger.ContractRemindRule {
	for _, r := range c.RemindRules {
		if r.Operation == op {
			return r
		}
	}
	return ledger.ContractRemindRule{}
}

// Отчет ближайших операций и дата уведомления договора: черновики не закрывают даты, порядок - по дате, затем по
// договору; notify_only оставляет договоры с датой в диапазоне уведомления.
func TestListNearestContractOperations(t *testing.T) {
	env := newLoanEnv(t)
	fixNow(t, time.Date(2026, 2, 12, 12, 0, 0, 0, time.UTC))
	// open создает кредит с правилом платежа day-го числа месяца с диапазоном уведомления notify и открывает его.
	open := func(day int, notify *int) ledger.Contract {
		t.Helper()
		c, vs, err := env.svc.CreateContract(env.ctx, env.loanIn(ledger.RepaymentEqual), false)
		if err != nil || len(vs) > 0 {
			t.Fatalf("create: violations = %+v, err = %v", vs, err)
		}
		if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
			{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: day, NotifyDays: notify}}); err != nil || len(vs) > 0 {
			t.Fatalf("rules: violations = %+v, err = %v", vs, err)
		}
		return env.postOp(c, ledger.ContractOpOpen)
	}
	// a: платежи 15-го, январский проведен, февральский - черновик: ближайшая 2026-02-15, в диапазоне 3 дней.
	a := open(15, notifyDays(3))
	env.drawdown(a, 20260105100000, 200000, true)
	env.payment(a, 20260115100000, 10000, 500, true)
	env.payment(a, 20260214100000, 10000, 500, false)
	// b: платежи 10-го, ни одного: ближайшая 2026-01-10 просрочена, уведомления нет (диапазон не задан).
	b := open(10, nil)
	// c: платежи 15-го без проведенных, диапазон 0: ближайшая 2026-01-15 просрочена и попадает в уведомление.
	c := open(15, notifyDays(0))
	// d: платежи 28-го, январский проведен: 2026-02-28 вне диапазона 3 дней.
	d := open(28, notifyDays(3))
	env.drawdown(d, 20260105100000, 200000, true)
	env.payment(d, 20260128100000, 10000, 500, true)
	// Черновик договора с правилами в отчет не попадает.
	draft, vs, err := env.svc.CreateContract(env.ctx, env.loanIn(ledger.RepaymentEqual), false)
	if err != nil || len(vs) > 0 {
		t.Fatalf("create draft: violations = %+v, err = %v", vs, err)
	}
	env.paymentRule(draft, 1)

	row := func(c ledger.Contract, date int64, overdue bool) ledger.NearestContractOperation {
		return ledger.NearestContractOperation{ContractID: c.ID, Kind: c.Kind, Counterparty: c.Counterparty, Note: c.Note,
			Operation: ledger.ContractOpPayment, Date: date, Overdue: overdue}
	}
	all, err := env.svc.ListNearestContractOperations(env.ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []ledger.NearestContractOperation{row(b, 20260110, true), row(c, 20260115, true), row(a, 20260215, false),
		row(d, 20260228, false)}
	if !reflect.DeepEqual(all, want) {
		t.Errorf("all = %+v\nwant %+v", all, want)
	}
	notify, err := env.svc.ListNearestContractOperations(env.ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if want = []ledger.NearestContractOperation{row(c, 20260115, true), row(a, 20260215, false)}; !reflect.DeepEqual(notify, want) {
		t.Errorf("notify only = %+v\nwant %+v", notify, want)
	}

	list, err := env.svc.ListContracts(env.ctx, ledger.ContractFilter{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[ledger.ContractID]string{}
	for _, x := range list {
		got[x.ID] = itoa(x.NotifyDate) + "/" + map[bool]string{true: "overdue", false: "-"}[x.NotifyOverdue] + "/" +
			string(x.NotifyOperation)
	}
	wantList := map[ledger.ContractID]string{a.ID: "20260215/-/payment", b.ID: "0/-/", c.ID: "20260115/overdue/payment", d.ID: "0/-/",
		draft.ID: "0/-/"}
	if !reflect.DeepEqual(got, wantList) {
		t.Errorf("list notify dates = %v, want %v", got, wantList)
	}
	if one, err := env.svc.GetContract(env.ctx, a.ID); err != nil || one.NotifyDate != 20260215 || one.NotifyOverdue {
		t.Errorf("get: notify = %d/%v, err = %v", one.NotifyDate, one.NotifyOverdue, err)
	}
}
