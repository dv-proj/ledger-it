package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // зона с переходом на летнее время в тестах не зависит от системы

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// depositEnv - БД договоров (contractEnv) с банком BNK и счетами USD: DEP (вклад, активы), INT (доход по процентам); счет
// зачисления - PAY.
type depositEnv struct {
	*contractEnv
	bank        ledger.AnalyticSetID
	dep, intAcc ledger.AccountID
}

func newDepositEnv(t *testing.T) *depositEnv {
	t.Helper()
	e := &depositEnv{contractEnv: newContractEnv(t)}
	e.bank = e.newAnalyticSet("BNK")
	e.dep = e.postableOK(ledger.AccountInput{Code: "DEP", Name: "DEP", Currency: "USD", Kind: ledger.KindAssets}).ID
	e.intAcc = e.postableOK(ledger.AccountInput{Code: "INT", Name: "INT", Currency: "USD", Kind: ledger.KindIncome}).ID
	return e
}

// depIn возвращает значения вклада в USD с банком BNK на 2026 год: ставка 10,50 %, счета DEP, INT и PAY.
func (e *depositEnv) depIn(capitalization bool) ledger.ContractInput {
	return ledger.ContractInput{AnalyticSetID: e.bank, Kind: ledger.ContractKindDeposit, Currency: "USD", DateStart: 20260101,
		DateEnd: 20261231, Note: "deposit", Deposit: &ledger.ContractDepositInput{Rate: 1050, Capitalization: capitalization,
			DepositAccountID: e.dep, InterestAccountID: e.intAcc, PayoutAccountID: e.pay}}
}

// openDep создает и открывает вклад.
func (e *depositEnv) openDep(capitalization bool) ledger.Contract {
	e.t.Helper()
	c, vs, err := e.svc.CreateContract(e.ctx, e.depIn(capitalization), false)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create deposit: violations = %+v, err = %v", vs, err)
	}
	return e.postOp(c, ledger.ContractOpOpen)
}

// depOp создает непроведенную операцию вклада на сумму amount со счетом account (0 - по умолчанию) 2026-03-01.
func (e *depositEnv) depOp(c ledger.Contract, op ledger.ContractOperationID, amount ledger.Amount,
	account ledger.AccountID) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.CreateDepositOperation(e.ctx, ledger.ContractDepositOperationInput{ContractID: c.ID, Operation: op,
		DateTime: inventDT, Note: string(op), AccountID: account, Amount: amount})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create %s: violations = %+v, err = %v", op, vs, err)
	}
	return b
}

// postDep создает и проводит операцию вклада.
func (e *depositEnv) postDep(c ledger.Contract, op ledger.ContractOperationID, amount ledger.Amount,
	account ledger.AccountID) ledger.ContractBatch {
	e.t.Helper()
	return e.postP(e.depOp(c, op, amount, account).ID)
}

func (e *depositEnv) balanceOf(c ledger.Contract) ledger.Amount {
	e.t.Helper()
	got, err := e.svc.GetContract(e.ctx, c.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return got.Balance
}

// Вклад: параметры сохраняются и читаются, при смене вида строка параметров удаляется, нарушения параметров.
func TestDepositContractSaveAndRead(t *testing.T) {
	env := newDepositEnv(t)
	c, vs, err := env.svc.CreateContract(env.ctx, env.depIn(true), false)
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: violations = %+v, err = %v", vs, err)
	}
	d := c.Deposit
	if d == nil || d.Rate != 1050 || !d.Capitalization || d.DepositAccount.ID != env.dep || d.InterestAccount.ID != env.intAcc ||
		d.PayoutAccount.ID != env.pay || d.DepositAccount.Currency.ID != "USD" || c.Balance != 0 || c.Kind.ID != ledger.ContractKindDeposit {
		t.Fatalf("deposit = %+v / %+v", c, d)
	}
	in := env.depIn(false)
	in.Deposit.Rate = 0
	if c, vs, err = env.svc.UpdateContract(env.ctx, c.ID, in, false); err != nil || len(vs) > 0 || c.Deposit.Capitalization || c.Deposit.Rate != 0 {
		t.Fatalf("update: %+v, violations = %+v, err = %v", c, vs, err)
	}
	// Смена вида на «Работа» удаляет параметры вклада и правила напоминаний.
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpInterest, Period: ledger.RemindMonth, DayNo: 1}}); err != nil || len(vs) > 0 {
		t.Fatalf("rules: violations = %+v, err = %v", vs, err)
	}
	work := env.in()
	if c, vs, err = env.svc.UpdateContract(env.ctx, c.ID, work, false); err != nil || len(vs) > 0 || c.Deposit != nil || len(c.RemindRules) != 0 {
		t.Fatalf("to work: %+v, violations = %+v, err = %v", c, vs, err)
	}
	if env.queryInt(`SELECT count(*) FROM contract_deposit`) != 0 {
		t.Error("deposit row must be deleted")
	}
	if c, vs, err = env.svc.UpdateContract(env.ctx, c.ID, env.depIn(true), false); err != nil || len(vs) > 0 || c.Deposit == nil {
		t.Fatalf("back to deposit: %+v, violations = %+v, err = %v", c, vs, err)
	}
	// Удаление договора удаляет параметры и правила.
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpInterest, Period: ledger.RemindDays, DayNo: 30}}); err != nil || len(vs) > 0 {
		t.Fatalf("rules: violations = %+v, err = %v", vs, err)
	}
	if vs, err = env.svc.DeleteContract(env.ctx, c.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: violations = %+v, err = %v", vs, err)
	}
	if env.queryInt(`SELECT count(*) FROM contract_deposit`)+env.queryInt(`SELECT count(*) FROM contract_remind_rule`) != 0 {
		t.Error("deposit and rules must be deleted with the contract")
	}
}

func TestDepositContractViolations(t *testing.T) {
	env := newDepositEnv(t)
	env.ensureEUR()
	eur := env.postableOK(ledger.AccountInput{Code: "EURDEP", Name: "EURDEP", Currency: "EUR", Kind: ledger.KindAssets}).ID
	cases := map[string]struct {
		change func(*ledger.ContractInput)
		want   []string
	}{
		"no parameters":     {func(in *ledger.ContractInput) { in.Deposit = nil }, []string{"deposit=" + ledger.KeyContractDepositRequired}},
		"negative rate":     {func(in *ledger.ContractInput) { in.Deposit.Rate = -1 }, []string{"deposit.rate=" + ledger.KeyContractDepositRateInvalid}},
		"no payout account": {func(in *ledger.ContractInput) { in.Deposit.PayoutAccountID = 0 }, []string{"deposit.payout_account_id=" + ledger.KeyContractDepositAccountRequired}},
		"unknown account": {func(in *ledger.ContractInput) { in.Deposit.InterestAccountID = 9999 },
			[]string{"deposit.interest_account_id=" + ledger.KeyContractDepositAccountUnknown}},
		"currency mismatch": {func(in *ledger.ContractInput) { in.Deposit.DepositAccountID = eur },
			[]string{"deposit.deposit_account_id=" + ledger.KeyContractAccountCurrency}},
		"virtual account": {func(in *ledger.ContractInput) { in.Deposit.DepositAccountID = ledger.AccountID(env.virtualAccount()) },
			[]string{"deposit.deposit_account_id=" + ledger.KeyContractAccountInvalid}},
	}
	for name, c := range cases {
		in := env.depIn(true)
		c.change(&in)
		_, vs, err := env.svc.CreateContract(env.ctx, in, false)
		if err != nil {
			t.Fatal(err)
		}
		wantKeys(t, name, vs, c.want...)
	}
	// Счет вклада нельзя менять, когда есть операции (непроведенное открытие: договор еще в черновике).
	c, vs, err := env.svc.CreateContract(env.ctx, env.depIn(true), false)
	if err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	env.newOp(c, ledger.ContractOpOpen)
	in := env.depIn(true)
	in.Deposit.DepositAccountID = env.pay2
	if _, vs, err = env.svc.UpdateContract(env.ctx, c.ID, in, false); err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "locked deposit account", vs, "deposit.deposit_account_id="+ledger.KeyContractHasOperations)
	in.Deposit.DepositAccountID, in.Deposit.Rate = env.dep, 2000
	if got, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in, false); err != nil || len(vs) > 0 || got.Deposit.Rate != 2000 {
		t.Errorf("change rate with operations: %+v, violations = %+v, err = %v", got, vs, err)
	}
}

// Ограничения БД: вид строки параметров, счета не виртуальные, диапазоны правил по виду периода, одно правило days.
func TestDepositDatabaseConstraints(t *testing.T) {
	env := newDepositEnv(t)
	work := env.newC()
	dep := env.openDep(true)
	ins := `INSERT INTO contract_deposit (contract_id, kind_id, currency_id, rate, capitalization, deposit_account_id,
	  interest_account_id, payout_account_id) VALUES (?, ?, 'USD', 0, 0, ?, ?, ?)`
	if err := env.exec(ins, int64(work.ID), "work", int64(env.dep), int64(env.intAcc), int64(env.pay)); err == nil {
		t.Error("deposit parameters of a work contract were accepted")
	}
	if err := env.exec(ins, int64(work.ID), "deposit", int64(env.dep), int64(env.intAcc), int64(env.pay)); err == nil {
		t.Error("deposit parameters with a wrong kind were accepted")
	}
	if err := env.exec(`UPDATE contract_deposit SET payout_account_id = ? WHERE contract_id = ?`, env.virtualAccount(),
		int64(dep.ID)); err == nil || !strings.Contains(err.Error(), "virtual or trading") {
		t.Errorf("virtual payout account: err = %v", err)
	}
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(env.intAcc)); err == nil {
		t.Error("an account of a deposit became virtual")
	}
	rule := `INSERT INTO contract_remind_rule (contract_id, kind_id, operation_id, period_kind, day_no) VALUES (?, 'deposit', ?, ?, ?)`
	for _, r := range []struct {
		op, period string
		day        int
		ok         bool
	}{
		{"interest", "days", 0, false}, {"interest", "days", 1000, true}, {"interest", "days", 7, false},
		{"interest", "week", 8, false}, {"interest", "week", 7, true}, {"interest", "month", 32, false}, {"interest", "month", 31, true},
		{"interest", "quarter", 93, false}, {"interest", "quarter", 92, true}, {"interest", "half_year", 185, false},
		{"interest", "half_year", 184, true}, {"interest", "year", 367, false}, {"interest", "year", 366, true},
		{"interest", "year", 366, false}, {"interest", "decade", 1, false}, {"open", "month", 1, false}, {"payout", "month", 1, false},
	} {
		err := env.exec(rule, int64(dep.ID), r.op, r.period, r.day)
		if (err == nil) != r.ok {
			t.Errorf("rule %s/%s/%d: err = %v, want ok = %v", r.op, r.period, r.day, err, r.ok)
		}
	}
}

// Пополнение, проценты с капитализацией и снятие: проводки, набор аналитик, остаток; остаток не уходит ниже нуля ни при
// проведении снятия, ни при отмене проведения пополнения.
func TestDepositOperationsPostingAndBalance(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(true)
	top := env.postDep(c, ledger.ContractOpTopup, 1000, env.pay)
	gl := env.batchOf(top.BatchID)
	if gl.Operation.ID != ledger.ContractDepositTopup || len(gl.Lines) != 2 || gl.Lines[0].AccountID != env.dep || gl.Lines[0].Amount != 1000 ||
		gl.Lines[1].AccountID != env.pay || gl.Lines[1].Amount != -1000 || top.Amount != 1000 || top.Net != 0 || top.Account.ID != env.pay {
		t.Fatalf("top-up = %+v, ledger = %+v", top, gl)
	}
	if got := env.balanceOf(c); got != 1000 {
		t.Errorf("balance = %d, want 1000", got)
	}
	// Проценты: счет по умолчанию - доход по процентам; набор аналитик договора (банк) - во всех проводках.
	interest := env.postDep(c, ledger.ContractOpInterest, 50, 0)
	if interest.Account.ID != env.intAcc || env.batchOf(interest.BatchID).Operation.ID != ledger.ContractDepositInterest {
		t.Errorf("interest = %+v", interest)
	}
	cps := env.glAnalyticSets(interest)
	if !reflect.DeepEqual(cps, map[ledger.AccountID][]ledger.AnalyticSetID{env.dep: {env.bank}, env.intAcc: {env.bank}}) {
		t.Errorf("interest analyticSets = %v", cps)
	}
	if got := env.balanceOf(c); got != 1050 || env.balance(env.dep) != 1050 {
		t.Errorf("balance = %d (ledger %d), want 1050", got, env.balance(env.dep))
	}
	// Снятие больше остатка - нарушение; ничего не меняется.
	big := env.depOp(c, ledger.ContractOpWithdraw, 1051, 0)
	before := env.contractDump()
	_, vs, err := env.svc.PostContractBatch(env.ctx, big.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "withdraw above the balance", vs, "id="+ledger.KeyContractDepositBalanceNegative)
	if env.contractDump() != before {
		t.Error("rejected posting changed data")
	}
	all := env.depOp(c, ledger.ContractOpWithdraw, 1050, 0)
	if all.Account.ID != env.pay {
		t.Errorf("withdraw account = %d, want the payout account", all.Account.ID)
	}
	env.postP(all.ID)
	if got := env.balanceOf(c); got != 0 {
		t.Errorf("balance = %d, want 0", got)
	}
	// Отмена пополнения увела бы остаток в минус.
	_, vs, err = env.svc.UnpostContractBatch(env.ctx, top.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "unpost top-up", vs, "id="+ledger.KeyContractDepositBalanceNegative)
	// После отмены снятия - можно.
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, all.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost withdraw: violations = %+v, err = %v", vs, err)
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, top.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost top-up: violations = %+v, err = %v", vs, err)
	}
	if got := env.balanceOf(c); got != 50 {
		t.Errorf("balance = %d, want 50", got)
	}
	// Отмена открытия запрещена, пока есть проведенные операции вклада.
	list, _ := env.svc.ListContractBatches(env.ctx, ledger.ContractBatchFilter{Contract: c.ID})
	for _, b := range list {
		if b.Operation.ID == ledger.ContractOpOpen {
			_, vs, _ = env.svc.UnpostContractBatch(env.ctx, b.ID)
			wantKeys(t, "unpost opening", vs, "id="+ledger.KeyContractHasPostedOperations)
		}
	}
}

// Проценты без капитализации идут на счет зачисления и остаток не меняют.
func TestDepositInterestWithoutCapitalization(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(false)
	b := env.postDep(c, ledger.ContractOpInterest, 30, 0)
	gl := env.batchOf(b.BatchID)
	if len(gl.Lines) != 2 || gl.Lines[0].AccountID != env.pay || gl.Lines[0].Amount != 30 || gl.Lines[1].AccountID != env.intAcc {
		t.Errorf("ledger lines = %+v", gl.Lines)
	}
	if got := env.balanceOf(c); got != 0 {
		t.Errorf("balance = %d, want 0", got)
	}
	// Изменение условий проведенную операцию не меняет: строки хранят счета на момент сохранения.
	terms := c.Terms().Input()
	terms.Deposit.Capitalization = true
	env.postAmend(c, 20260301120000, terms)
	if got, _ := env.svc.GetContractBatch(env.ctx, b.ID); got.Lines[0].Account.ID != env.pay {
		t.Errorf("lines changed: %+v", got.Lines)
	}
}

// Закрытие вклада требует нулевого остатка; у закрытого договора отменить проведение операции вклада нельзя.
func TestDepositCloseAndClosedUnpost(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(true)
	top := env.postDep(c, ledger.ContractOpTopup, 500, env.pay)
	closing := env.newOp(c, ledger.ContractOpClose)
	_, vs, err := env.svc.PostContractBatch(env.ctx, closing.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "close with a balance", vs, "id="+ledger.KeyContractDepositBalanceNotZero)
	if vs[0].Params["balance"] != "500" {
		t.Errorf("params = %v", vs[0].Params)
	}
	out := env.postDep(c, ledger.ContractOpWithdraw, 500, 0)
	if _, vs, err = env.svc.PostContractBatch(env.ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Fatalf("close: violations = %+v, err = %v", vs, err)
	}
	for _, id := range []ledger.ContractBatchID{top.ID, out.ID} {
		if _, vs, err = env.svc.UnpostContractBatch(env.ctx, id); err != nil {
			t.Fatal(err)
		}
		wantKeys(t, "unpost in a closed contract", vs, "id="+ledger.KeyContractClosed)
	}
	// Новые операции у закрытого договора не создаются.
	_, vs, _ = env.svc.CreateDepositOperation(env.ctx, ledger.ContractDepositOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpTopup, DateTime: inventDT, AccountID: env.pay, Amount: 1})
	wantKeys(t, "top-up of a closed contract", vs, "id="+ledger.KeyContractNotOpen)
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost close: violations = %+v, err = %v", vs, err)
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, out.ID); err != nil || len(vs) > 0 {
		t.Errorf("unpost withdraw after reopening: violations = %+v, err = %v", vs, err)
	}
	// Закрытие договора «Работа» остатка не требует.
	w := env.openC()
	if got := env.postOp(w, ledger.ContractOpClose); got.State.ID != ledger.ContractClosed {
		t.Errorf("work contract state = %s", got.State.ID)
	}
}

func TestDepositOperationViolations(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(true)
	create := func(in ledger.ContractDepositOperationInput) []ledger.Violation {
		t.Helper()
		_, vs, err := env.svc.CreateDepositOperation(env.ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}
	ok := ledger.ContractDepositOperationInput{ContractID: c.ID, Operation: ledger.ContractOpTopup, DateTime: inventDT,
		AccountID: env.pay, Amount: 100}
	cases := map[string]struct {
		change func(*ledger.ContractDepositOperationInput)
		want   []string
	}{
		"zero amount":     {func(in *ledger.ContractDepositOperationInput) { in.Amount = 0 }, []string{"amount=" + ledger.KeyContractAmountInvalid}},
		"no account":      {func(in *ledger.ContractDepositOperationInput) { in.AccountID = 0 }, []string{"account_id=" + ledger.KeyContractAccountRequired}},
		"deposit account": {func(in *ledger.ContractDepositOperationInput) { in.AccountID = env.dep }, []string{"account_id=" + ledger.KeyContractAccountSameAsDeposit}},
		"unknown account": {func(in *ledger.ContractDepositOperationInput) { in.AccountID = 9999 }, []string{"account_id=" + ledger.KeyContractAccountUnknown}},
		"payout":          {func(in *ledger.ContractDepositOperationInput) { in.Operation = ledger.ContractOpPayout }, []string{"operation_id=" + ledger.KeyContractNotDepositOperation}},
		"bad date":        {func(in *ledger.ContractDepositOperationInput) { in.DateTime = 20260230000000 }, []string{"date_time=" + ledger.KeyContractDateInvalid}},
		"out of range":    {func(in *ledger.ContractDepositOperationInput) { in.DateTime = 20270101000000 }, []string{"date_time=" + ledger.KeyContractDateOutOfRange}},
		"work contract":   {func(in *ledger.ContractDepositOperationInput) { in.ContractID = env.openC().ID }, []string{"kind_id=" + ledger.KeyContractOperationUnsupported}},
	}
	for name, x := range cases {
		in := ok
		x.change(&in)
		wantKeys(t, name, create(in), x.want...)
	}
	draft, _, _ := env.svc.CreateContract(env.ctx, env.depIn(true), false)
	in := ok
	in.ContractID = draft.ID
	wantKeys(t, "draft contract", create(in), "id="+ledger.KeyContractNotOpen)
	if _, _, err := env.svc.CreateDepositOperation(env.ctx, ledger.ContractDepositOperationInput{ContractID: 9999}); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("unknown contract: err = %v", err)
	}
	// Изменение: строки пересоздаются; проведенную менять нельзя; выплату так менять нельзя.
	b := env.depOp(c, ledger.ContractOpTopup, 100, env.pay)
	in = ok
	in.Amount, in.Note = 300, "changed"
	b, vs, err := env.svc.UpdateDepositOperation(env.ctx, b.ID, in)
	if err != nil || len(vs) > 0 || b.Amount != 300 || b.Note != "changed" || len(b.Lines) != 2 || b.Lines[0].Amount != 300 {
		t.Fatalf("update: %+v, violations = %+v, err = %v", b, vs, err)
	}
	env.postP(b.ID)
	_, vs, _ = env.svc.UpdateDepositOperation(env.ctx, b.ID, in)
	wantKeys(t, "update posted", vs, "id="+ledger.KeyContractPosted)
	w := env.openC()
	p := env.newP(env.payoutIn(w))
	_, vs, _ = env.svc.UpdateDepositOperation(env.ctx, p.ID, in)
	wantKeys(t, "update a payout", vs, "id="+ledger.KeyContractNotDepositOperation)
	if _, _, err = env.svc.UpdateDepositOperation(env.ctx, 0, in); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("update id 0: err = %v", err)
	}
	// Удаление непроведенной операции вклада - общим методом.
	d := env.depOp(c, ledger.ContractOpInterest, 5, 0)
	if vs, err = env.svc.DeleteContractBatch(env.ctx, d.ID); err != nil || len(vs) > 0 ||
		env.queryInt(`SELECT count(*) FROM contract_trans WHERE batch_id = ?`, int64(d.ID)) != 0 {
		t.Errorf("delete: violations = %+v, err = %v", vs, err)
	}
	// Строки вклада без расширения зарплаты; расширение у них не вставляется.
	if err = env.exec(`INSERT INTO contract_salary_trans (trans_id, salary_account_id) VALUES (?, ?)`,
		env.queryInt(`SELECT min(id) FROM contract_trans WHERE batch_id = ?`, int64(b.ID)), int64(env.wage)); err == nil {
		t.Error("a salary line of a deposit operation was accepted")
	}
}

// Границы действия договора: при сохранении и проведении, у закрытия - только нижняя граница.
func TestContractDateOutOfRange(t *testing.T) {
	env := newDepositEnv(t)
	c := env.newC() // 2026-01-01 .. 2026-12-31
	_, vs, err := env.svc.CreateStateOperation(env.ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpOpen, DateTime: 20251231235959})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "opening before the start", vs, "date_time="+ledger.KeyContractDateOutOfRange)
	c = env.postOp(c, ledger.ContractOpOpen)
	in := env.payoutIn(c)
	in.DateTime = 20270101000000
	_, vs, _ = env.svc.CreatePayout(env.ctx, in)
	wantKeys(t, "payout after the end", vs, "date_time="+ledger.KeyContractDateOutOfRange)
	// Закрытие после окончания допустимо.
	closing, vs, err := env.svc.CreateStateOperation(env.ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpClose, DateTime: 20270105000000})
	if err != nil || len(vs) > 0 {
		t.Fatalf("closing after the end: violations = %+v, err = %v", vs, err)
	}
	// Проведение проверяет границы еще раз: договор сократили изменением условий после сохранения выплаты.
	p := env.newP(env.payoutIn(c)) // 2026-03-01
	env.postAmend(c, 20260110120000, ledger.ContractTermsInput{DateEnd: 20260215})
	_, vs, _ = env.svc.PostContractBatch(env.ctx, p.ID)
	wantKeys(t, "post out of range", vs, "date_time="+ledger.KeyContractDateOutOfRange)
	if _, vs, err = env.svc.PostContractBatch(env.ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Errorf("post closing after the end: violations = %+v, err = %v", vs, err)
	}
}

func TestRemindRulesReplace(t *testing.T) {
	env := newDepositEnv(t)
	c := env.newC()
	rules := []ledger.ContractRemindRuleInput{{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 20},
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 5}}
	saved, vs, err := env.svc.ReplaceContractRemindRules(env.ctx, c.ID, rules)
	if err != nil || len(vs) > 0 || len(saved) != 2 || saved[0].DayNo != 20 || saved[1].DayNo != 5 || saved[0].ID == 0 {
		t.Fatalf("replace: %+v, violations = %+v, err = %v", saved, vs, err)
	}
	list, err := env.svc.ListContractRemindRules(env.ctx, c.ID)
	if err != nil || !reflect.DeepEqual(list, saved) {
		t.Errorf("list = %+v, err = %v", list, err)
	}
	before := env.queryStr(`SELECT group_concat(id || period_kind || day_no) FROM contract_remind_rule`)
	_, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpInterest, Period: ledger.RemindMonth, DayNo: 1}})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "deposit operation in a work contract", vs, "rules[0].operation_id="+ledger.KeyRemindOperationInvalid)
	if env.queryStr(`SELECT group_concat(id || period_kind || day_no) FROM contract_remind_rule`) != before {
		t.Error("rejected replace changed the rules")
	}
	if saved, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, nil); err != nil || len(vs) > 0 || len(saved) != 0 {
		t.Errorf("clear: %+v, violations = %+v, err = %v", saved, vs, err)
	}
	if _, _, err = env.svc.ReplaceContractRemindRules(env.ctx, 9999, nil); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("unknown contract: err = %v", err)
	}
	if _, err = env.svc.ListContractRemindRules(env.ctx, 9999); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("list of an unknown contract: err = %v", err)
	}
}

// remindEnv - открытый договор «Работа» (2026-01-10 .. 2026-12-31) с правилами выплаты 5-го и 20-го числа и
// образцом - выплатой от 2026-03-01.
func remindEnv(t *testing.T) (*depositEnv, ledger.Contract, ledger.ContractBatch) {
	t.Helper()
	env := newDepositEnv(t)
	in := env.in()
	in.DateStart = 20260110
	c, vs, err := env.svc.CreateContract(env.ctx, in, false)
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: violations = %+v, err = %v", vs, err)
	}
	opening, _, _ := env.svc.CreateStateOperation(env.ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpOpen, DateTime: 20260110090000})
	env.postP2(opening.ID)
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 5},
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 20}}); err != nil || len(vs) > 0 {
		t.Fatalf("rules: violations = %+v, err = %v", vs, err)
	}
	c, _ = env.svc.GetContract(env.ctx, c.ID)
	return env, c, env.newP(env.payoutIn(c))
}

// postP2 проводит операцию открытия или закрытия.
func (e *depositEnv) postP2(id ledger.ContractBatchID) {
	e.t.Helper()
	if _, vs, err := e.svc.PostContractBatch(e.ctx, id); err != nil || len(vs) > 0 {
		e.t.Fatalf("post %d: violations = %+v, err = %v", id, vs, err)
	}
}

// Черновики по правилам на период: даты вне границ и занятые даты пропускаются, содержимое копируется с образца.
func TestRemindDraftsPeriod(t *testing.T) {
	env, c, sample := remindEnv(t)
	// Уже есть выплата 2026-01-20: эта дата пропускается.
	busy := env.payoutIn(c)
	busy.DateTime = 20260120150000
	env.newP(busy)
	res, vs, err := env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpPayout,
		Mode: ledger.RemindModePeriod, From: 20260101, To: 20260305, SampleID: sample.ID, TimeOfDay: 93000})
	if err != nil || len(vs) > 0 {
		t.Fatalf("drafts: violations = %+v, err = %v", vs, err)
	}
	wantSkipped := []ledger.RemindDraftSkip{{Date: 20260105, Reason: ledger.RemindSkipOutOfRange}, {Date: 20260120, Reason: ledger.RemindSkipExists}}
	if !reflect.DeepEqual(res.Skipped, wantSkipped) || len(res.Created) != 3 {
		t.Fatalf("result = %+v", res)
	}
	var dates []int64
	for _, id := range res.Created {
		b, err := env.svc.GetContractBatch(env.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		dates = append(dates, b.DateTime)
		if b.Posted || b.Note != "Created by reminder rules" || b.Account.ID != sample.Account.ID || len(b.Lines) != len(sample.Lines) ||
			b.Net != sample.Net || b.Operation.ID != ledger.ContractOpPayout {
			t.Errorf("draft = %+v", b)
		}
		for i := range b.Lines {
			if b.Lines[i].Amount != sample.Lines[i].Amount || b.Lines[i].SalaryAccount.ID != sample.Lines[i].SalaryAccount.ID ||
				b.Lines[i].AnalyticSet.ID != sample.Lines[i].AnalyticSet.ID {
				t.Errorf("line %d = %+v, want %+v", i, b.Lines[i], sample.Lines[i])
			}
		}
	}
	if !reflect.DeepEqual(dates, []int64{20260205093000, 20260220093000, 20260305093000}) {
		t.Errorf("dates = %v", dates)
	}
	// Повторный запуск ничего не создает: все даты заняты.
	res, vs, err = env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpPayout,
		Mode: ledger.RemindModePeriod, From: 20260201, To: 20260305, SampleID: sample.ID})
	if err != nil || len(vs) > 0 || len(res.Created) != 0 || len(res.Skipped) != 3 {
		t.Errorf("repeat: %+v, violations = %+v, err = %v", res, vs, err)
	}
}

// N повторений, начиная с даты; черновики операций вклада копируют сумму и счет.
func TestRemindDraftsCountAndDeposit(t *testing.T) {
	env, c, sample := remindEnv(t)
	res, vs, err := env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpPayout,
		Mode: ledger.RemindModeCount, From: 20260406, Count: 3, SampleID: sample.ID})
	if err != nil || len(vs) > 0 || len(res.Created) != 3 || len(res.Skipped) != 0 {
		t.Fatalf("drafts: %+v, violations = %+v, err = %v", res, vs, err)
	}
	if last, _ := env.svc.GetContractBatch(env.ctx, res.Created[2]); last.DateTime != 20260520000000 {
		t.Errorf("last draft at %d, want 20260520000000", last.DateTime)
	}
	dep := env.openDep(false)
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, dep.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpInterest, Period: ledger.RemindDays, DayNo: 30}}); err != nil || len(vs) > 0 {
		t.Fatalf("rules: violations = %+v, err = %v", vs, err)
	}
	interest := env.depOp(dep, ledger.ContractOpInterest, 77, 0)
	res, vs, err = env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: dep.ID, Operation: ledger.ContractOpInterest,
		Mode: ledger.RemindModeCount, From: 20260101, Count: 2, SampleID: interest.ID})
	if err != nil || len(vs) > 0 || len(res.Created) != 2 {
		t.Fatalf("deposit drafts: %+v, violations = %+v, err = %v", res, vs, err)
	}
	b, _ := env.svc.GetContractBatch(env.ctx, res.Created[1])
	if b.DateTime != 20260302000000 || b.Amount != 77 || b.Account.ID != env.intAcc || b.Posted || len(b.Lines) != 2 {
		t.Errorf("deposit draft = %+v", b)
	}
}

func TestRemindDraftsViolations(t *testing.T) {
	env, c, sample := remindEnv(t)
	run := func(in ledger.RemindDraftsInput) []ledger.Violation {
		t.Helper()
		_, vs, err := env.svc.CreateRemindDrafts(env.ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}
	ok := ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpPayout, Mode: ledger.RemindModePeriod,
		From: 20260101, To: 20260331, SampleID: sample.ID}
	in := ok
	in.Operation = ledger.ContractOpOpen
	wantKeys(t, "opening", run(in), "operation_id="+ledger.KeyRemindOperationInvalid)
	in = ok
	in.Operation = ledger.ContractOpInterest
	wantKeys(t, "foreign operation", run(in), "kind_id="+ledger.KeyContractOperationUnsupported)
	other := env.newP(env.payoutIn(env.openC()))
	in = ok
	in.SampleID = other.ID
	wantKeys(t, "sample of another contract", run(in), "sample_id="+ledger.KeyRemindSampleInvalid)
	in = ok
	in.To = 20351231
	wantKeys(t, "too many dates", run(in), "date_to="+ledger.KeyDraftLimit)
	if _, _, err := env.svc.ReplaceContractRemindRules(env.ctx, c.ID, nil); err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "no rules", run(ok), "operation_id="+ledger.KeyRemindRulesMissing)
	// Правило days без даты начала договора.
	w := env.newC()
	cin := env.in()
	cin.DateStart = 0
	if _, vs, err := env.svc.UpdateContract(env.ctx, w.ID, cin, false); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	w = env.postOp(w, ledger.ContractOpOpen)
	if _, vs, err := env.svc.ReplaceContractRemindRules(env.ctx, w.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindDays, DayNo: 10}}); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	ws := env.newP(env.payoutIn(w))
	wantKeys(t, "days without start", run(ledger.RemindDraftsInput{ContractID: w.ID, Operation: ledger.ContractOpPayout,
		Mode: ledger.RemindModeCount, From: 20260101, Count: 2, SampleID: ws.ID}), "date_start="+ledger.KeyRemindStartRequired)
	if _, _, err := env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: 9999}); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("unknown contract: err = %v", err)
	}
}

// Создание черновиков - одна транзакция: ошибка на любой дате отменяет все; нарушение (договор закрыт) - тоже.
func TestRemindDraftsAtomic(t *testing.T) {
	env, c, sample := remindEnv(t)
	count := func() int64 { return env.queryInt(`SELECT count(*) FROM contract_batch`) }
	before := count()
	if err := env.exec(`CREATE TRIGGER fail_late_draft BEFORE INSERT ON contract_batch WHEN NEW.date_time >= 20260320000000
	  BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	in := ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpPayout, Mode: ledger.RemindModePeriod,
		From: 20260201, To: 20260331, SampleID: sample.ID}
	if _, _, err := env.svc.CreateRemindDrafts(env.ctx, in); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the trigger error", err)
	}
	if count() != before {
		t.Errorf("operations = %d, want %d: nothing must be created", count(), before)
	}
	if err := env.exec(`DROP TRIGGER fail_late_draft`); err != nil {
		t.Fatal(err)
	}
	closing, vs, err := env.svc.CreateStateOperation(env.ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpClose, DateTime: 20260401090000})
	if err != nil || len(vs) > 0 {
		t.Fatalf("closing: violations = %+v, err = %v", vs, err)
	}
	env.postP2(closing.ID)
	_, vs, err = env.svc.CreateRemindDrafts(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "closed contract", vs, "id="+ledger.KeyContractNotOpen)
	if count() != before+1 { // +1 - операция закрытия
		t.Errorf("operations = %d, want %d", count(), before+1)
	}
}

// Связь операций вклада с типами операций главной книги задана данными; открытие и закрытие проводок не создают.
func TestDepositKindOperationLedgerMapping(t *testing.T) {
	env := newDepositEnv(t)
	for op, want := range map[string]string{"topup": "contract_deposit_topup", "withdraw": "contract_deposit_withdraw",
		"interest": "contract_deposit_interest", "open": "", "close": ""} {
		got := env.queryStr(`SELECT coalesce(ledger_operation_id, '') FROM contract_kind_operation
			WHERE kind_id = 'deposit' AND operation_id = ?`, op)
		if got != want {
			t.Errorf("ledger operation of deposit/%s = %q, want %q", op, got, want)
		}
	}
}

// Ключи переводов вклада, правил напоминаний и общих нарушений есть в обоих языках.
func TestDepositTranslations(t *testing.T) {
	keys := []string{"contract_kind.deposit", "contract_operation.topup", "contract_operation.withdraw", "contract_operation.interest",
		"operation.contract_deposit_topup", "operation.contract_deposit_withdraw", "operation.contract_deposit_interest",
		remindNoteKey, "contract.remind_skip.out_of_range", "contract.remind_skip.exists",
		ledger.KeyContractDepositRequired, ledger.KeyContractDepositRateInvalid, ledger.KeyContractDepositAccountRequired,
		ledger.KeyContractDepositAccountUnknown, ledger.KeyContractAmountInvalid, ledger.KeyContractNotDepositOperation,
		ledger.KeyContractAccountSameAsDeposit, ledger.KeyContractDepositBalanceNegative, ledger.KeyContractDepositBalanceNotZero,
		ledger.KeyContractDateOutOfRange, ledger.KeyRemindOperationInvalid, ledger.KeyRemindPeriodInvalid, ledger.KeyRemindDayInvalid,
		ledger.KeyRemindDuplicate, ledger.KeyRemindDaysDuplicate, ledger.KeyRemindStartRequired, ledger.KeyRemindModeInvalid,
		ledger.KeyRemindRangeInvalid, ledger.KeyRemindCountInvalid, ledger.KeyRemindTimeInvalid, ledger.KeyRemindSampleRequired,
		ledger.KeyRemindSampleInvalid, ledger.KeyRemindRulesMissing, ledger.KeyDraftLimit, ledger.KeyContractDepositStartKind}
	for _, p := range ledger.RemindPeriods() {
		keys = append(keys, p.NameKey())
	}
	for _, lang := range i18n.Languages() {
		for _, k := range keys {
			if got := i18n.T(lang, k); got == k {
				t.Errorf("%s: key %q is not translated", lang, k)
			}
		}
	}
}

// Тестовые данные: вклад с капитализацией (открыт, пополнения и проценты, проведенные повышение ставки и прочий платеж,
// правило 28-го числа) и вклад без капитализации (черновик, правило «каждые 30 дней»); все проводки операций - с набором
// аналитик банка.
func TestTestDataDeposits(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		env := testDataEnv(t, at, lang, 100)
		list, err := env.svc.ListContracts(env.ctx, ledger.ContractFilter{Kind: ledger.ContractKindDeposit})
		if err != nil || len(list) != 3 {
			t.Fatalf("%s: deposits = %+v, err = %v", lang, list, err)
		}
		plain, short, capital := list[0], list[1], list[2]
		assertTestShortDeposit(t, env, lang, short)
		if capital.State.ID != ledger.ContractOpen || capital.Deposit == nil || !capital.Deposit.Capitalization ||
			capital.Deposit.Rate != 1100 || capital.Balance != 709000 || capital.AnalyticSet.Code != cpBank ||
			len(capital.RemindRules) != 1 || capital.RemindRules[0].Operation != ledger.ContractOpInterest || capital.RemindRules[0].DayNo != 28 {
			t.Errorf("%s: deposit with capitalization = %+v / %+v", lang, capital, capital.Deposit)
		}
		if plain.State.ID != ledger.ContractDraft || plain.HasOperations || plain.Deposit == nil || plain.Deposit.Capitalization ||
			len(plain.RemindRules) != 1 || plain.RemindRules[0].Period != ledger.RemindDays || plain.RemindRules[0].DayNo != 30 {
			t.Errorf("%s: deposit without capitalization = %+v / %+v", lang, plain, plain.Deposit)
		}
		batches, err := env.svc.ListContractBatches(env.ctx, ledger.ContractBatchFilter{Contract: capital.ID})
		if err != nil || len(batches) != 8 {
			t.Fatalf("%s: operations = %d, err = %v", lang, len(batches), err)
		}
		var posted, drafts int
		for _, b := range batches {
			switch {
			case b.Operation.ID == ledger.ContractOpOpen:
			case b.Operation.ID == ledger.ContractOpAmend:
				if !b.Posted || b.Amend.Old == nil || b.Amend.Old.Deposit.Rate != 1050 || b.Amend.New.Deposit.Rate != 1100 {
					t.Errorf("%s: rate amendment = %+v", lang, b.Amend)
				}
			case b.Posted:
				posted++
				// Набор аналитик договора (банк) - во всех проводках операции.
				for _, l := range env.batchOf(b.BatchID).Lines {
					if l.AnalyticSet.Code != cpBank {
						t.Errorf("%s: %s line on %s has analytic set %q, want %q", lang, b.Operation.ID, l.AccountFullCode,
							l.AnalyticSet.Code, cpBank)
					}
				}
			default:
				drafts++
			}
		}
		if posted != 5 || drafts != 1 {
			t.Errorf("%s: posted = %d, drafts = %d, want 5 and 1", lang, posted, drafts)
		}
	}
}

// assertTestShortDeposit проверяет краткосрочный вклад тестовых данных: закрыт с нулевым остатком; проведены пополнение,
// начисление процентов и два снятия (частичное и остатка), затем закрытие.
func assertTestShortDeposit(t *testing.T, env *testEnv, lang i18n.Lang, c ledger.Contract) {
	t.Helper()
	if c.State.ID != ledger.ContractClosed || c.Balance != 0 || !c.HasOperations {
		t.Errorf("%s: short deposit = %+v", lang, c)
	}
	batches, err := env.svc.ListContractBatches(env.ctx, ledger.ContractBatchFilter{Contract: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := map[ledger.ContractOperationID]int{}
	for _, b := range batches {
		if !b.Posted {
			t.Errorf("%s: short deposit operation %s is not posted", lang, b.Operation.ID)
		}
		got[b.Operation.ID]++
	}
	want := map[ledger.ContractOperationID]int{ledger.ContractOpOpen: 1, ledger.ContractOpTopup: 1, ledger.ContractOpInterest: 1,
		ledger.ContractOpWithdraw: 2, ledger.ContractOpClose: 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: short deposit operations = %v, want %v", lang, got, want)
	}
}

// Черновики в поясе UTC+3: дата и время суток - местные, момент сохраняется в UTC; границы договора и "операция на эту
// дату уже есть" сравниваются по местной дате.
func TestRemindDraftsLocalTime(t *testing.T) {
	env, c, sample := remindEnv(t)
	pinLocation(t, time.FixedZone("UTC+3", 3*3600))
	if _, vs, err := env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 10},
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 20}}); err != nil || len(vs) > 0 {
		t.Fatalf("rules: violations = %+v, err = %v", vs, err)
	}
	// 2026-01-19 22:00 UTC - это 2026-01-20 01:00 по местному времени.
	busy := env.payoutIn(c)
	busy.DateTime = 20260119220000
	env.newP(busy)
	res, vs, err := env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpPayout,
		Mode: ledger.RemindModePeriod, From: 20260101, To: 20260220, SampleID: sample.ID})
	if err != nil || len(vs) > 0 {
		t.Fatalf("drafts: violations = %+v, err = %v", vs, err)
	}
	if !reflect.DeepEqual(res.Skipped, []ledger.RemindDraftSkip{{Date: 20260120, Reason: ledger.RemindSkipExists}}) || len(res.Created) != 3 {
		t.Fatalf("result = %+v", res)
	}
	var stamps []int64
	for _, id := range res.Created {
		b, _ := env.svc.GetContractBatch(env.ctx, id)
		stamps = append(stamps, b.DateTime)
	}
	// Местная полночь 10 января (дата начала договора) - 9 января 21:00 UTC, и черновик в сроке.
	if !reflect.DeepEqual(stamps, []int64{20260109210000, 20260209210000, 20260219210000}) {
		t.Errorf("stamps = %v", stamps)
	}
	// Проверка границ при сохранении: местное 9 января (до начала) - нарушение, местное 10 января - нет.
	early := env.payoutIn(c)
	early.DateTime = 20260109205959
	_, vs, _ = env.svc.CreatePayout(env.ctx, early)
	wantKeys(t, "local 9th", vs, "date_time="+ledger.KeyContractDateOutOfRange)
}

// Черновики в поясе с переходом на летнее время: местное время суток одно, момент UTC сдвигается на час.
func TestRemindDraftsDST(t *testing.T) {
	env := newDepositEnv(t)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	pinLocation(t, berlin)
	in := env.in()
	in.DateStart = 20260326
	c, vs, err := env.svc.CreateContract(env.ctx, in, false)
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: violations = %+v, err = %v", vs, err)
	}
	opening, _, _ := env.svc.CreateStateOperation(env.ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpOpen, DateTime: 20260326090000})
	env.postP2(opening.ID)
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindDays, DayNo: 1}}); err != nil || len(vs) > 0 {
		t.Fatalf("rules: violations = %+v, err = %v", vs, err)
	}
	c, _ = env.svc.GetContract(env.ctx, c.ID)
	p := env.payoutIn(c)
	p.DateTime = 20260326120000
	sample := env.newP(p)
	res, vs, err := env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpPayout,
		Mode: ledger.RemindModeCount, From: 20260327, Count: 4, SampleID: sample.ID, TimeOfDay: 93000})
	if err != nil || len(vs) > 0 || len(res.Created) != 4 {
		t.Fatalf("drafts: %+v, violations = %+v, err = %v", res, vs, err)
	}
	var stamps []int64
	for _, id := range res.Created {
		b, _ := env.svc.GetContractBatch(env.ctx, id)
		stamps = append(stamps, b.DateTime)
	}
	if want := []int64{20260327083000, 20260328083000, 20260329073000, 20260330073000}; !reflect.DeepEqual(stamps, want) {
		t.Errorf("stamps = %v, want %v", stamps, want)
	}
}

// Тестовые данные создаются в любом часовом поясе: местные даты операций договоров не выходят за их сроки.
func TestTestDataContractsInExtremeZones(t *testing.T) {
	for _, offset := range []int{-12, -11, 13, 14} {
		env := newTestEnv(t)
		pinLocation(t, time.FixedZone("zone", offset*3600))
		p := env.params()
		p.TestData = true
		env.create("a.ledgerit", p, Options{})
		if list, err := env.svc.ListContracts(env.ctx, ledger.ContractFilter{}); err != nil || len(list) != 9 {
			t.Errorf("UTC%+d: contracts = %d, err = %v", offset, len(list), err)
		}
	}
}
