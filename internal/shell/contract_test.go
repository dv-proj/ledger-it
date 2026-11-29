package shell

import (
	"errors"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

func TestContractsWithoutDatabase(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := env.ctx
	sh := env.shell
	errs := map[string]error{}
	_, errs["kinds"] = sh.ListContractKinds(ctx)
	_, errs["states"] = sh.ListContractStates(ctx)
	_, errs["operations"] = sh.ListContractOperations(ctx, "")
	_, errs["list"] = sh.ListContracts(ctx, ledger.ContractFilter{})
	_, errs["get"] = sh.GetContract(ctx, 1)
	_, _, errs["create"] = sh.CreateContract(ctx, ledger.ContractInput{}, nil, false)
	_, _, errs["update"] = sh.UpdateContract(ctx, 1, ledger.ContractInput{}, false)
	_, errs["delete"] = sh.DeleteContract(ctx, 1)
	_, errs["batches"] = sh.ListContractBatches(ctx, ledger.ContractBatchFilter{})
	_, errs["batch"] = sh.GetContractBatch(ctx, 1)
	_, _, errs["create payout"] = sh.CreatePayout(ctx, ledger.ContractPayoutInput{})
	_, _, errs["update payout"] = sh.UpdatePayout(ctx, 1, ledger.ContractPayoutInput{})
	_, _, errs["create state operation"] = sh.CreateStateOperation(ctx, ledger.ContractStateOperationInput{})
	_, _, errs["update state operation"] = sh.UpdateStateOperation(ctx, 1, ledger.ContractStateOperationInput{})
	_, errs["delete batch"] = sh.DeleteContractBatch(ctx, 1)
	_, _, errs["post batch"] = sh.PostContractBatch(ctx, 1)
	_, _, errs["unpost batch"] = sh.UnpostContractBatch(ctx, 1)
	_, _, errs["create deposit operation"] = sh.CreateDepositOperation(ctx, ledger.ContractDepositOperationInput{})
	_, _, errs["update deposit operation"] = sh.UpdateDepositOperation(ctx, 1, ledger.ContractDepositOperationInput{})
	_, errs["remind rules"] = sh.ListContractRemindRules(ctx, 1)
	_, _, errs["replace remind rules"] = sh.ReplaceContractRemindRules(ctx, 1, nil)
	_, _, errs["remind drafts"] = sh.CreateRemindDrafts(ctx, ledger.RemindDraftsInput{})
	_, errs["salary list"] = sh.ListSalaryAccounts(ctx)
	_, errs["salary get"] = sh.GetSalaryAccount(ctx, 1)
	_, _, errs["salary create"] = sh.CreateSalaryAccount(ctx, ledger.SalaryAccountInput{})
	_, _, errs["salary update"] = sh.UpdateSalaryAccount(ctx, 1, ledger.SalaryAccountInput{})
	_, errs["salary delete"] = sh.DeleteSalaryAccount(ctx, 1)
	for name, err := range errs {
		if !errors.Is(err, database.ErrNoDatabase) {
			t.Errorf("%s without database: err = %v", name, err)
		}
	}
}

func TestContractsThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	env.createDB("Contracts")
	ctx := env.ctx
	sh := env.shell

	kinds, err := sh.ListContractKinds(ctx)
	if err != nil || len(kinds) != 4 || kinds[0].ID != ledger.ContractKindWork {
		t.Fatalf("kinds = %+v, err = %v", kinds, err)
	}
	if states, err := sh.ListContractStates(ctx); err != nil || len(states) != 3 {
		t.Fatalf("states = %+v, err = %v", states, err)
	}
	if ops, err := sh.ListContractOperations(ctx, ledger.ContractKindWork); err != nil || len(ops) != 4 {
		t.Fatalf("operations = %+v, err = %v", ops, err)
	}
	// Тестовые данные содержат черновой и открытый договоры.
	open, err := sh.ListContracts(ctx, ledger.ContractFilter{State: ledger.ContractOpen})
	if err != nil || len(open) == 0 {
		t.Fatalf("open contracts = %+v, err = %v", open, err)
	}
	salary, err := sh.ListSalaryAccounts(ctx)
	if err != nil || len(salary) == 0 {
		t.Fatalf("salary accounts = %+v, err = %v", salary, err)
	}

	// Справочник: добавление, изменение, получение, удаление.
	in := ledger.SalaryAccountInput{Name: "Test bonus", AccountID: salary[0].Account.ID, Direction: ledger.SalaryAccrual}
	sa, vs, err := sh.CreateSalaryAccount(ctx, in)
	if err != nil || len(vs) > 0 || sa.Name != "Test bonus" {
		t.Fatalf("create salary account: %+v, violations = %+v, err = %v", sa, vs, err)
	}
	in.Name = "Test bonus 2"
	if sa, vs, err = sh.UpdateSalaryAccount(ctx, sa.ID, in); err != nil || len(vs) > 0 || sa.Name != "Test bonus 2" {
		t.Fatalf("update salary account: %+v, violations = %+v, err = %v", sa, vs, err)
	}
	if got, err := sh.GetSalaryAccount(ctx, sa.ID); err != nil || got.ID != sa.ID {
		t.Errorf("get salary account: %+v, err = %v", got, err)
	}
	if vs, err = sh.DeleteSalaryAccount(ctx, sa.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete salary account: violations = %+v, err = %v", vs, err)
	}
	if _, err = sh.DeleteSalaryAccount(ctx, sa.ID); !errors.Is(err, database.ErrSalaryAccountNotFound) {
		t.Errorf("delete salary account again: err = %v", err)
	}

	// Договор: создание, изменение, открытие, выплата, разноска, отмена, закрытие.
	c0 := open[0]
	cin := ledger.ContractInput{CounterpartyID: c0.Counterparty.ID, Kind: ledger.ContractKindWork, Currency: c0.Currency.ID, Note: "new"}
	c, vs, err := sh.CreateContract(ctx, cin, nil, false)
	if err != nil || len(vs) > 0 || c.State.ID != ledger.ContractDraft {
		t.Fatalf("create contract: %+v, violations = %+v, err = %v", c, vs, err)
	}
	cin.Note = "changed"
	if c, vs, err = sh.UpdateContract(ctx, c.ID, cin, false); err != nil || len(vs) > 0 || c.Note != "changed" {
		t.Fatalf("update contract: %+v, violations = %+v, err = %v", c, vs, err)
	}
	if got, err := sh.GetContract(ctx, c.ID); err != nil || got.ID != c.ID {
		t.Errorf("get contract: %+v, err = %v", got, err)
	}
	// Открытие: операция создается, меняется и проводится; только проведение переводит договор в состояние «Открыт».
	opening, vs, err := sh.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: c.ID, Operation: ledger.ContractOpOpen})
	if err != nil || len(vs) > 0 || opening.Posted || opening.Operation.ID != ledger.ContractOpOpen {
		t.Fatalf("create opening: %+v, violations = %+v, err = %v", opening, vs, err)
	}
	if opening, vs, err = sh.UpdateStateOperation(ctx, opening.ID, ledger.ContractStateOperationInput{Note: "go"}); err != nil ||
		len(vs) > 0 || opening.Note != "go" {
		t.Fatalf("update opening: %+v, violations = %+v, err = %v", opening, vs, err)
	}
	if c, err = sh.GetContract(ctx, c.ID); err != nil || c.State.ID != ledger.ContractDraft || !c.HasOperations {
		t.Fatalf("contract before posting: %+v, err = %v", c, err)
	}
	if opening, vs, err = sh.PostContractBatch(ctx, opening.ID); err != nil || len(vs) > 0 || !opening.Posted {
		t.Fatalf("post opening: %+v, violations = %+v, err = %v", opening, vs, err)
	}
	if c, err = sh.GetContract(ctx, c.ID); err != nil || c.State.ID != ledger.ContractOpen {
		t.Fatalf("contract after posting: %+v, err = %v", c, err)
	}
	if vs, err = sh.DeleteContract(ctx, c.ID); err != nil || len(vs) == 0 {
		t.Errorf("delete contract with operations: violations = %+v, err = %v", vs, err)
	}

	var accrual ledger.SalaryAccount
	for _, a := range salary {
		if a.Direction == ledger.SalaryAccrual && a.Account.Currency.ID == c.Currency.ID {
			accrual = a
			break
		}
	}
	if accrual.ID == 0 {
		t.Skip("no accrual salary account in the contract currency")
	}
	pin := ledger.ContractPayoutInput{ContractID: c.ID, Lines: []ledger.ContractPayoutLineInput{{SalaryAccountID: accrual.ID, Amount: 1000}}}
	b, vs, err := sh.CreatePayout(ctx, pin)
	if err != nil || len(vs) > 0 || b.Posted || len(b.Lines) != 1 {
		t.Fatalf("create payout: %+v, violations = %+v, err = %v", b, vs, err)
	}
	// Счет выплаты не выбран - разнести нельзя.
	if _, vs, err = sh.PostContractBatch(ctx, b.ID); err != nil || len(vs) == 0 {
		t.Errorf("post payout without account: violations = %+v, err = %v", vs, err)
	}
	if list, err := sh.ListContractBatches(ctx, ledger.ContractBatchFilter{Contract: c.ID}); err != nil || len(list) != 2 {
		t.Errorf("batches = %+v, err = %v", list, err)
	}
	if got, err := sh.GetContractBatch(ctx, b.ID); err != nil || got.ID != b.ID {
		t.Errorf("get batch: %+v, err = %v", got, err)
	}
	pin.Note = "changed"
	if b, vs, err = sh.UpdatePayout(ctx, b.ID, pin); err != nil || len(vs) > 0 || b.Note != "changed" {
		t.Fatalf("update payout: %+v, violations = %+v, err = %v", b, vs, err)
	}
	if vs, err = sh.DeleteContractBatch(ctx, b.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete payout: violations = %+v, err = %v", vs, err)
	}
	if _, vs, err = sh.UnpostContractBatch(ctx, b.ID); err == nil && len(vs) == 0 {
		t.Error("unpost deleted payout: want an error or violations")
	}
	// Закрытие: создать, провести (договор закрыт), отменить проведение (договор снова открыт), удалить.
	closing, vs, err := sh.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: c.ID, Operation: ledger.ContractOpClose})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create closing: %+v, violations = %+v, err = %v", closing, vs, err)
	}
	if _, vs, err = sh.PostContractBatch(ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Fatalf("post closing: violations = %+v, err = %v", vs, err)
	}
	if c, err = sh.GetContract(ctx, c.ID); err != nil || c.State.ID != ledger.ContractClosed {
		t.Errorf("closed contract: %+v, err = %v", c, err)
	}
	if _, vs, err = sh.UnpostContractBatch(ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost closing: violations = %+v, err = %v", vs, err)
	}
	if c, err = sh.GetContract(ctx, c.ID); err != nil || c.State.ID != ledger.ContractOpen {
		t.Errorf("reopened contract: %+v, err = %v", c, err)
	}
	if vs, err = sh.DeleteContractBatch(ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete closing: violations = %+v, err = %v", vs, err)
	}
}

// Вклад через оболочку: операция вклада, правила напоминаний и черновики по ним.
func TestDepositsThroughShell(t *testing.T) {
	env := newTestEnv(t, nil)
	env.createDB("Deposits")
	ctx, sh := env.ctx, env.shell
	list, err := sh.ListContracts(ctx, ledger.ContractFilter{Kind: ledger.ContractKindDeposit, State: ledger.ContractOpen})
	if err != nil || len(list) != 1 || list[0].Deposit == nil || list[0].Balance <= 0 {
		t.Fatalf("open deposits = %+v, err = %v", list, err)
	}
	c := list[0]
	in := ledger.ContractDepositOperationInput{ContractID: c.ID, Operation: ledger.ContractOpTopup,
		DateTime: ledger.LocalDateTimeUTC(c.DateStart, 120000, time.Local), AccountID: c.Deposit.PayoutAccount.ID, Amount: 100}
	b, vs, err := sh.CreateDepositOperation(ctx, in)
	if err != nil || len(vs) > 0 || b.Amount != 100 {
		t.Fatalf("create top-up: %+v, violations = %+v, err = %v", b, vs, err)
	}
	in.Amount = 200
	if b, vs, err = sh.UpdateDepositOperation(ctx, b.ID, in); err != nil || len(vs) > 0 || b.Amount != 200 {
		t.Fatalf("update top-up: %+v, violations = %+v, err = %v", b, vs, err)
	}
	rules, vs, err := sh.ReplaceContractRemindRules(ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpTopup, Period: ledger.RemindMonth, DayNo: 15}})
	if err != nil || len(vs) > 0 || len(rules) != 1 {
		t.Fatalf("replace rules: %+v, violations = %+v, err = %v", rules, vs, err)
	}
	if got, err := sh.ListContractRemindRules(ctx, c.ID); err != nil || len(got) != 1 {
		t.Errorf("rules = %+v, err = %v", got, err)
	}
	res, vs, err := sh.CreateRemindDrafts(ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpTopup,
		Mode: ledger.RemindModeCount, From: c.DateStart, Count: 2, SampleID: b.ID})
	if err != nil || len(vs) > 0 || len(res.Created) != 2 {
		t.Errorf("drafts: %+v, violations = %+v, err = %v", res, vs, err)
	}
}
