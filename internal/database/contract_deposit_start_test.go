package database

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// createStarted создает вклад in с начальным взносом start (подтверждая предупреждения - confirm).
func (e *depositEnv) createStarted(in ledger.ContractInput, start ledger.ContractDepositStartInput,
	confirm bool) (ledger.Contract, []ledger.Violation) {
	e.t.Helper()
	c, vs, err := e.svc.CreateContractWithDepositStart(e.ctx, in, &start, confirm)
	if err != nil {
		e.t.Fatal(err)
	}
	return c, vs
}

// Вклад с начальным взносом: договор сохранен открытым, открытие и пополнение созданы и проведены в местную полночь
// даты начала, остатки вклада и счета списания изменились.
func TestCreateContractWithDepositStart(t *testing.T) {
	env := newDepositEnv(t)
	c, vs := env.createStarted(env.depIn(false), ledger.ContractDepositStartInput{Amount: 1000, AccountID: env.pay, Note: "initial"}, false)
	if len(vs) > 0 || c.ID == 0 {
		t.Fatalf("create: contract = %+v, violations = %+v", c, vs)
	}
	if c.State.ID != ledger.ContractOpen || c.Balance != 1000 || !c.HasOperations {
		t.Errorf("contract = %+v, want an open deposit with balance 1000", c)
	}
	list, err := env.svc.ListContractBatches(env.ctx, ledger.ContractBatchFilter{Contract: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("operations = %+v, want opening and top-up", list)
	}
	moment := ledger.LocalDateTimeUTC(20260101, 0, userLocation)
	ops := map[ledger.ContractOperationID]ledger.ContractBatch{}
	for _, b := range list {
		ops[b.Operation.ID] = b
		if !b.Posted || b.DateTime != moment {
			t.Errorf("%s: posted = %v, date-time = %d, want posted at %d", b.Operation.ID, b.Posted, b.DateTime, moment)
		}
	}
	top, ok := ops[ledger.ContractOpTopup]
	if _, open := ops[ledger.ContractOpOpen]; !open || !ok {
		t.Fatalf("operations = %+v, want opening and top-up", list)
	}
	if top.Amount != 1000 || top.Account.ID != env.pay || top.Note != "initial" || top.BatchID == 0 {
		t.Errorf("top-up = %+v", top)
	}
	if env.balance(env.dep) != 1000 || env.balance(env.pay) != -1000 {
		t.Errorf("balances: deposit = %d, debit-from = %d, want 1000 and -1000", env.balance(env.dep), env.balance(env.pay))
	}
}

// Нарушения начального взноса (вместе с нарушениями договора) возвращаются все сразу; ничего не сохраняется.
func TestCreateContractWithDepositStartViolations(t *testing.T) {
	env := newDepositEnv(t)
	eur := env.createOK(ledger.AccountInput{Code: "EURACC", Name: "EUR", Currency: "EUR", Kind: ledger.KindAssets}).ID
	ok := ledger.ContractDepositStartInput{Amount: 1000, AccountID: env.pay}
	dep := func() ledger.ContractInput { return env.depIn(false) }
	cases := map[string]struct {
		in    func() ledger.ContractInput
		start func(s *ledger.ContractDepositStartInput)
		want  []string
	}{
		"zero amount": {dep, func(s *ledger.ContractDepositStartInput) { s.Amount = 0 },
			[]string{"deposit_start.amount=" + ledger.KeyContractAmountInvalid}},
		"negative amount": {dep, func(s *ledger.ContractDepositStartInput) { s.Amount = -5 },
			[]string{"deposit_start.amount=" + ledger.KeyContractAmountInvalid}},
		"no account": {dep, func(s *ledger.ContractDepositStartInput) { s.AccountID = 0 },
			[]string{"deposit_start.account_id=" + ledger.KeyContractAccountRequired}},
		"unknown account": {dep, func(s *ledger.ContractDepositStartInput) { s.AccountID = 9999 },
			[]string{"deposit_start.account_id=" + ledger.KeyContractAccountUnknown}},
		"other currency": {dep, func(s *ledger.ContractDepositStartInput) { s.AccountID = eur },
			[]string{"deposit_start.account_id=" + ledger.KeyContractAccountCurrency}},
		"deposit account": {dep, func(s *ledger.ContractDepositStartInput) { s.AccountID = env.dep },
			[]string{"deposit_start.account_id=" + ledger.KeyContractAccountSameAsDeposit}},
		"work contract": {env.in, func(*ledger.ContractDepositStartInput) {},
			[]string{"deposit_start=" + ledger.KeyContractDepositStartKind}},
		"with contract violations": {func() ledger.ContractInput {
			in := dep()
			in.CounterpartyID = 0
			return in
		}, func(s *ledger.ContractDepositStartInput) { s.Amount, s.AccountID = 0, 0 },
			[]string{"counterparty_id=" + ledger.KeyContractCounterpartyRequired, "deposit_start.amount=" + ledger.KeyContractAmountInvalid,
				"deposit_start.account_id=" + ledger.KeyContractAccountRequired}},
	}
	before := env.contractDump()
	for name, x := range cases {
		start := ok
		x.start(&start)
		c, vs := env.createStarted(x.in(), start, true)
		if c.ID != 0 {
			t.Errorf("%s: contract saved", name)
		}
		wantKeys(t, name, vs, x.want...)
	}
	if env.contractDump() != before {
		t.Error("rejected creation changed data")
	}
}

// Нарушение при проведении пополнения откатывает все: нет ни договора, ни открытия, ни операций главной книги.
func TestCreateContractWithDepositStartPostingRollback(t *testing.T) {
	env := newDepositEnv(t)
	if err := env.exec(`UPDATE contract_kind_operation SET ledger_operation_id = NULL
		WHERE kind_id = 'deposit' AND operation_id = 'topup'`); err != nil {
		t.Fatal(err)
	}
	before := env.contractDump()
	c, vs := env.createStarted(env.depIn(false), ledger.ContractDepositStartInput{Amount: 1000, AccountID: env.pay}, false)
	if c.ID != 0 {
		t.Errorf("contract saved: %+v", c)
	}
	wantKeys(t, "top-up without ledger operation", vs, "deposit_start="+ledger.KeyContractNoLedgerOperation)
	if env.contractDump() != before {
		t.Error("rejected creation changed data")
	}
}

// Открытие запрещают и предупреждения: со взносом договор с ними не сохраняется даже с подтверждением.
func TestCreateContractWithDepositStartWarnings(t *testing.T) {
	env := newDepositEnv(t)
	in := env.depIn(false)
	in.DateStart, in.DateEnd = 20260601, 20260101
	before := env.contractDump()
	c, vs := env.createStarted(in, ledger.ContractDepositStartInput{Amount: 1000, AccountID: env.pay}, true)
	if c.ID != 0 {
		t.Errorf("contract saved: %+v", c)
	}
	wantKeys(t, "dates order", vs, "date_end="+ledger.KeyContractDatesOrder)
	if env.contractDump() != before {
		t.Error("rejected creation changed data")
	}
	// Без взноса тот же договор сохраняется после подтверждения.
	if c, vs, err := env.svc.CreateContractWithDepositStart(env.ctx, in, nil, true); err != nil || c.ID == 0 {
		t.Errorf("without deposit start: contract = %+v, violations = %+v, err = %v", c, vs, err)
	}
}
