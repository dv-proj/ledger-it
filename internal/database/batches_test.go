package database

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// batchEnv создает БД с тестовым планом счетов; now фиксируется на 2026-06-15 12:00:00 UTC.
func batchEnv(t *testing.T) *testEnv {
	t.Helper()
	return accountEnv(t)
}

// batchCount возвращает число операций в БД (с учетом тестовых операций).
func (e *testEnv) batchCount() int64 {
	e.t.Helper()
	return e.queryInt(`SELECT count(*) FROM ledger_batch`)
}

// findBatch возвращает операцию списка с заданным id.
func findBatch(t *testing.T, list []ledger.Batch, id ledger.BatchID) ledger.Batch {
	t.Helper()
	for _, b := range list {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("batch %d not found in %d batches", id, len(list))
	return ledger.Batch{}
}

// accountID возвращает id счета по полному коду.
func (e *testEnv) accountID(fullCode string) ledger.AccountID {
	e.t.Helper()
	return ledger.AccountID(e.queryInt(`SELECT id FROM ledger_accounts WHERE full_code = ?`, fullCode))
}

// saveBatch сохраняет операцию и проверяет отсутствие нарушений и ошибки.
func (e *testEnv) saveBatch(in ledger.BatchInput) ledger.Batch {
	e.t.Helper()
	b, vs, err := e.svc.SaveBatch(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("save batch: violations = %+v, err = %v", vs, err)
	}
	return b
}

// setPosted помечает операцию проведенной напрямую в БД.
func (e *testEnv) setPosted(id ledger.BatchID) {
	e.t.Helper()
	if err := e.exec(`UPDATE ledger_batch SET posted = 1 WHERE id = ?`, int64(id)); err != nil {
		e.t.Fatalf("set posted: %v", err)
	}
}

// lineSummary возвращает проводки как пары счет/сумма.
func lineSummary(b ledger.Batch) [][2]int64 {
	res := make([][2]int64, len(b.Lines))
	for i, l := range b.Lines {
		res[i] = [2]int64{int64(l.AccountID), int64(l.Amount)}
	}
	return res
}

func TestLedgerSchema(t *testing.T) {
	env := batchEnv(t)
	for _, table := range []string{"ledger_operation", "ledger_batch", "ledger_trans"} {
		if got := env.queryInt("SELECT count(*) FROM pragma_table_list WHERE name = ? AND strict = 1", table); got != 1 {
			t.Errorf("%s must be a STRICT table", table)
		}
	}
	for table, want := range map[string]int64{"ledger_batch": 2, "ledger_trans": 6} {
		if got := env.queryInt("SELECT count(*) FROM pragma_index_list(?) WHERE origin = 'c'", table); got != want {
			t.Errorf("%s indexes = %d, want %d", table, got, want)
		}
	}
	if got := env.queryInt("SELECT count(*) FROM pragma_index_list('ledger_accounts') WHERE name = 'ledger_accounts_trading_uidx' AND \"unique\" = 1 AND partial = 1"); got != 1 {
		t.Error("partial unique index of trading accounts is missing")
	}
	if got := env.queryInt("SELECT count(*) FROM pragma_table_info('ledger_accounts') WHERE name = 'trading_currency_id'"); got != 0 {
		t.Error("ledger_accounts.trading_currency_id must not exist")
	}
	if got := env.queryInt("SELECT count(*) FROM pragma_table_info('ledger_trans') WHERE name = 'currency_id' AND \"notnull\" = 0"); got != 1 {
		t.Error("ledger_trans.currency_id must be a nullable column")
	}
	if got := env.queryInt("SELECT count(*) FROM sqlite_master WHERE type = 'trigger'"); got != 165 {
		t.Errorf("triggers = %d, want 165", got)
	}
}

func TestBatchConstraints(t *testing.T) {
	env := batchEnv(t)
	acc := env.accountID(cCash)
	draft := itoa(int64(env.saveBatch(ledger.BatchInput{Notes: "x", Lines: []ledger.BatchLineInput{{AccountID: acc, Amount: 1}}}).ID))
	tests := []struct {
		name    string
		sql     string
		wantErr string
	}{
		{"empty operation id", `INSERT INTO ledger_operation (id, label) VALUES ('', 'x')`, "CHECK"},
		{"empty operation label", `INSERT INTO ledger_operation (id, label) VALUES ('x', '')`, "CHECK"},
		{"duplicate operation label", `INSERT INTO ledger_operation (id, label) VALUES ('x', (SELECT label FROM ledger_operation))`, "UNIQUE"},
		{"unknown operation", `INSERT INTO ledger_batch (ledger_operation_id) VALUES ('nope')`, "FOREIGN KEY"},
		{"posted out of range", `INSERT INTO ledger_batch (ledger_operation_id, posted) VALUES ('general', 2)`, "CHECK"},
		{"text date", `INSERT INTO ledger_batch (date_time, ledger_operation_id) VALUES ('x', 'general')`, "cannot store"},
		{"unknown batch in line", `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (999, 1)`, "FOREIGN KEY"},
		{"unknown account in line", `INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount, currency_id) VALUES (` + draft + `, 99999, 1, 'USD')`, "FOREIGN KEY"},
		{"line without currency", `INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount) VALUES (` + draft + `, ` + itoa(int64(acc)) + `, 1)`, "CHECK"},
		{"currency without account", `INSERT INTO ledger_trans (ledger_batch_id, amount, currency_id) VALUES (` + draft + `, 1, 'USD')`, "CHECK"},
		{"line currency differs from account", `INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount, currency_id) VALUES (` + draft + `, ` + itoa(int64(acc)) + `, 1, 'EUR')`, "FOREIGN KEY"},
		{"account currency with lines is restricted", `UPDATE ledger_accounts SET currency_id = 'EUR' WHERE id = ` + itoa(int64(acc)), "FOREIGN KEY"},
		{"text amount", `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (` + draft + `, 'x')`, "cannot store"},
		{"account with lines is restricted", `DELETE FROM ledger_accounts WHERE id = ` + itoa(int64(acc)), "FOREIGN KEY"},
		{"operation with batches is restricted", `DELETE FROM ledger_operation`, "FOREIGN KEY"},
		{"is_virtual out of range", `UPDATE ledger_accounts SET is_virtual = 2 WHERE id = 1`, "CHECK"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := env.exec(tt.sql)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
	// Значения по умолчанию.
	if err := env.exec(`INSERT INTO ledger_batch (ledger_operation_id) VALUES ('general')`); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT notes || '|' || posted || '|' || length(date_time) FROM ledger_batch ORDER BY id DESC LIMIT 1`); got != "|0|14" {
		t.Errorf("defaults = %q", got)
	}
	if err := env.exec(`INSERT INTO ledger_trans (ledger_batch_id) VALUES (` + draft + `)`); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT amount || '|' || ifnull(ledger_account_id, '<null>') FROM ledger_trans ORDER BY id DESC LIMIT 1`); got != "0|<null>" {
		t.Errorf("line defaults = %q", got)
	}
}

// Торговый счет (вид trading, не виртуальный) - не более одного на валюту; виртуальных счетов может быть несколько.
func TestTradingAccountIsUnique(t *testing.T) {
	env := batchEnv(t)
	// Свободный субсчет без ссылок (счет верхнего уровня виртуальный и торговым счетом валюты не бывает).
	free := env.createOK(ledger.AccountInput{Parent: env.accountID(cAssets), Code: "FREE", Name: "Free", Currency: "USD"}).FullCode
	err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading', currency_id = 'EUR' WHERE full_code = ` + q(free))
	if err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Errorf("second trading account of EUR: err = %v, want UNIQUE violation", err)
	}
	if err = env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading', currency_id = 'CHF' WHERE full_code = ` + q(free)); err != nil {
		t.Errorf("trading account of CHF: %v", err)
	}
	if err = env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading', is_virtual = 1 WHERE full_code = ` + q(cLiabilities)); err != nil {
		t.Errorf("second virtual account: %v", err)
	}
}

func TestPostedBatchTriggers(t *testing.T) {
	env := batchEnv(t)
	acc := env.accountID(cCash)
	b := env.saveBatch(ledger.BatchInput{Notes: "n", Lines: []ledger.BatchLineInput{{AccountID: acc, Amount: 10}}})
	open := env.saveBatch(ledger.BatchInput{Notes: "open", Lines: []ledger.BatchLineInput{{AccountID: acc, Amount: 1}}})
	env.setPosted(b.ID)
	id := itoa(int64(b.ID))
	tests := []struct {
		name    string
		sql     string
		wantErr string
	}{
		{"insert line", `INSERT INTO ledger_trans (ledger_batch_id, amount) VALUES (` + id + `, 1)`, "posted batch"},
		{"update line", `UPDATE ledger_trans SET amount = 5 WHERE ledger_batch_id = ` + id, "posted batch"},
		{"move line out of the posted batch", `UPDATE ledger_trans SET ledger_batch_id = ` + itoa(int64(open.ID)) + ` WHERE ledger_batch_id = ` + id, "posted batch"},
		{"move line into the posted batch", `UPDATE ledger_trans SET ledger_batch_id = ` + id + ` WHERE ledger_batch_id = ` + itoa(int64(open.ID)), "posted batch"},
		{"delete line", `DELETE FROM ledger_trans WHERE ledger_batch_id = ` + id, "posted batch"},
		{"delete batch", `DELETE FROM ledger_batch WHERE id = ` + id, "posted batch"},
		{"change notes", `UPDATE ledger_batch SET notes = 'z' WHERE id = ` + id, "posted batch"},
		{"change date", `UPDATE ledger_batch SET date_time = 20260101000000 WHERE id = ` + id, "posted batch"},
		{"change operation and notes", `UPDATE ledger_batch SET ledger_operation_id = 'general', notes = 'q' WHERE id = ` + id, "posted batch"},
		{"unpost with other changes", `UPDATE ledger_batch SET posted = 0, notes = 'z' WHERE id = ` + id, "posted batch"},
		{"delete via cascade of the operation", `DELETE FROM ledger_operation`, "FOREIGN KEY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := env.exec(tt.sql)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ` + id); got != 1 {
		t.Errorf("lines of the posted batch = %d, want 1", got)
	}
	// Снятие и установка проведения меняют только posted.
	if err := env.exec(`UPDATE ledger_batch SET posted = 0 WHERE id = ?`, int64(b.ID)); err != nil {
		t.Errorf("unpost: %v", err)
	}
	if err := env.exec(`UPDATE ledger_batch SET posted = 1 WHERE id = ?`, int64(b.ID)); err != nil {
		t.Errorf("post: %v", err)
	}
	// Повторная установка того же значения posted при проведенной операции допустима (поля те же).
	if err := env.exec(`UPDATE ledger_batch SET posted = 1 WHERE id = ?`, int64(b.ID)); err != nil {
		t.Errorf("post again: %v", err)
	}
	if err := env.exec(`UPDATE ledger_batch SET posted = 0 WHERE id = ?`, int64(b.ID)); err != nil {
		t.Fatal(err)
	}
	// Непроведенная операция меняется, а каскадное удаление строк работает.
	if err := env.exec(`UPDATE ledger_batch SET notes = 'changed' WHERE id = ?`, int64(b.ID)); err != nil {
		t.Errorf("update unposted: %v", err)
	}
	if err := env.exec(`DELETE FROM ledger_batch WHERE id = ?`, int64(b.ID)); err != nil {
		t.Errorf("cascade delete of an unposted batch: %v", err)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ?`, int64(b.ID)); got != 0 {
		t.Errorf("lines left after the cascade: %d", got)
	}
}

func TestOperationsSeededOnCreate(t *testing.T) {
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		t.Run(string(lang), func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			p.Language = lang
			env.create("a.ledgerit", p, Options{})
			ops, err := env.svc.ListOperations(env.ctx)
			if err != nil {
				t.Fatal(err)
			}
			want := []ledger.Operation{{ID: ledger.General, Label: i18n.T(lang, "operation.general")},
				{ID: ledger.CurrencyExchange, Label: i18n.T(lang, "operation.currency_exchange"), IsAuto: true},
				{ID: ledger.InventIncome, Label: i18n.T(lang, "operation.invent_income"), IsAuto: true},
				{ID: ledger.InventTransfer, Label: i18n.T(lang, "operation.invent_transfer"), IsAuto: true},
				{ID: ledger.InventCorrection, Label: i18n.T(lang, "operation.invent_correction"), IsAuto: true},
				{ID: ledger.InventWriteoff, Label: i18n.T(lang, "operation.invent_writeoff"), IsAuto: true},
				{ID: ledger.Purch, Label: i18n.T(lang, "operation.purch"), IsAuto: true},
				{ID: ledger.Sales, Label: i18n.T(lang, "operation.sales"), IsAuto: true},
				{ID: ledger.ContractWorkPayout, Label: i18n.T(lang, "operation.contract_work_payout"), IsAuto: true},
				{ID: ledger.ContractDepositTopup, Label: i18n.T(lang, "operation.contract_deposit_topup"), IsAuto: true},
				{ID: ledger.ContractDepositWithdraw, Label: i18n.T(lang, "operation.contract_deposit_withdraw"), IsAuto: true},
				{ID: ledger.ContractDepositInterest, Label: i18n.T(lang, "operation.contract_deposit_interest"), IsAuto: true},
				{ID: ledger.ContractOtherPayment, Label: i18n.T(lang, "operation.contract_other_payment"), IsAuto: true},
				{ID: ledger.ContractLoanDrawdown, Label: i18n.T(lang, "operation.contract_loan_drawdown"), IsAuto: true},
				{ID: ledger.ContractLoanPayment, Label: i18n.T(lang, "operation.contract_loan_payment"), IsAuto: true},
				{ID: ledger.AccountMovement, Label: i18n.T(lang, "operation.account_movement"), IsAuto: true},
				{ID: ledger.PeriodClosing, Label: i18n.T(lang, "operation.period_close"), IsAuto: true},
				{ID: ledger.ContractVendorDelivery, Label: i18n.T(lang, "operation.contract_vendor_delivery"), IsAuto: true},
				{ID: ledger.ContractVendorPayment, Label: i18n.T(lang, "operation.contract_vendor_payment"), IsAuto: true},
				{ID: ledger.ContractVendorRefund, Label: i18n.T(lang, "operation.contract_vendor_refund"), IsAuto: true}}
			if !reflect.DeepEqual(ops, want) {
				t.Errorf("operations = %+v, want %+v", ops, want)
			}
			if want[0].Label == "operation.general" || want[1].Label == "operation.currency_exchange" ||
				want[2].Label == "operation.invent_income" || want[3].Label == "operation.invent_transfer" ||
				want[4].Label == "operation.invent_correction" || want[5].Label == "operation.invent_writeoff" ||
				want[6].Label == "operation.purch" || want[7].Label == "operation.sales" || want[8].Label == "operation.contract_work_payout" ||
				want[9].Label == "operation.contract_deposit_topup" || want[10].Label == "operation.contract_deposit_withdraw" ||
				want[11].Label == "operation.contract_deposit_interest" || want[12].Label == "operation.contract_other_payment" ||
				want[13].Label == "operation.contract_loan_drawdown" || want[14].Label == "operation.contract_loan_payment" ||
				want[15].Label == "operation.account_movement" || want[16].Label == "operation.period_close" {
				t.Error("operation label is not translated")
			}
			if got := env.queryStr(`SELECT group_concat(sort_order) FROM (SELECT sort_order FROM ledger_operation ORDER BY sort_order)`); got != "100,200,300,400,500,600,700,800,900,1000,1100,1200,1300,1400,1500,1600,1700,1800,1900,2000" {
				t.Errorf("sort orders = %s, want 100,200,...,2000", got)
			}
		})
	}
}

func TestFillOperationsOnOpenIsIdempotent(t *testing.T) {
	env := newTestEnv(t)
	path := env.create("a.ledgerit", env.params(), Options{})
	if err := env.exec(`UPDATE contract_kind_operation SET ledger_operation_id = NULL`); err != nil {
		t.Fatal(err)
	}
	if err := env.exec(`DELETE FROM ledger_operation`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
			t.Fatal(err)
		}
		if got := env.queryInt(`SELECT count(*) FROM ledger_operation`); got != 20 {
			t.Errorf("open %d: operations = %d, want 20", i, got)
		}
		if err := env.svc.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// Существующая строка не перезаписывается.
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if err := env.exec(`UPDATE ledger_operation SET label = 'Custom ' || id`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT group_concat(label, ';') FROM (SELECT label FROM ledger_operation ORDER BY sort_order)`); got !=
		"Custom general;Custom currency_exchange;Custom invent_income;Custom invent_transfer;Custom invent_correction;Custom invent_writeoff;Custom purch;Custom sales;Custom contract_work_payout;Custom contract_deposit_topup;Custom contract_deposit_withdraw;Custom contract_deposit_interest;Custom contract_other_payment;Custom contract_loan_drawdown;Custom contract_loan_payment;Custom account_movement;Custom period_close;Custom contract_vendor_delivery;Custom contract_vendor_payment;Custom contract_vendor_refund" {
		t.Errorf("labels = %q, want them untouched", got)
	}
}

// Недостающий тип операции добавляется при открытии БД; существующий тип не меняется.
func TestFillAddsMissingOperationToExistingDatabase(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.Language = "ru_RU"
	path := env.create("a.ledgerit", p, Options{})
	if err := env.exec(`DELETE FROM ledger_operation WHERE id = 'general'`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT label || '|' || sort_order FROM ledger_operation WHERE id = 'general'`); got !=
		i18n.T("ru_RU", "operation.general")+"|2100" { // новая строка встает после последней (2000)
		t.Errorf("general = %q", got)
	}
	if err := env.exec(`UPDATE ledger_operation SET label = 'Mine' WHERE id = 'general'`); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryStr(`SELECT label FROM ledger_operation WHERE id = 'general'`); got != "Mine" {
		t.Errorf("general label = %q, want it untouched", got)
	}
}

func TestOpenEmptyFileSkipsOperations(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("empty.ledgerit")
	if err := os.WriteFile(string(path), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_operation`); got != 0 {
		t.Errorf("operations = %d, want 0 without settings", got)
	}
}

func TestSaveBatchNew(t *testing.T) {
	env := batchEnv(t)
	cash, bank := env.accountID(cCash), env.accountID(cChecking)
	b := env.saveBatch(ledger.BatchInput{Notes: "salary", Lines: []ledger.BatchLineInput{
		{AccountID: bank, Amount: 1500}, {AccountID: cash, Amount: -1500}}})
	if b.ID == 0 || b.Posted || b.Notes != "salary" {
		t.Errorf("batch = %+v", b)
	}
	if b.DateTime != 20260615120000 {
		t.Errorf("date_time = %d, want the current moment", b.DateTime)
	}
	if b.Operation.ID != ledger.General || b.Operation.Label != i18n.T("en_US", "operation.general") {
		t.Errorf("operation = %+v", b.Operation)
	}
	if got := lineSummary(b); !reflect.DeepEqual(got, [][2]int64{{int64(bank), 1500}, {int64(cash), -1500}}) {
		t.Errorf("lines = %v", got)
	}
	l := b.Lines[0]
	if l.ID == 0 || l.AccountFullCode != cChecking || l.AccountName != i18n.T("en_US", "account.bank_checking") ||
		l.Currency.ID != "USD" || l.Currency.Denom != 100 || l.Currency.Symbol != "$" {
		t.Errorf("line = %+v", l)
	}
	if b.Lines[0].ID >= b.Lines[1].ID {
		t.Error("lines must be ordered by id")
	}
}

// AccountIsTrading истинно только для проводок по торговому счету валюты; черновая строка без счета - ложно.
func TestBatchLineAccountIsTrading(t *testing.T) {
	env := batchEnv(t)
	trading := env.accountID(env.tradingOf("USD"))
	bank := env.accountID(cChecking)
	b := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{
		{AccountID: bank, Amount: 5}, {AccountID: trading, Amount: -5}, {Amount: 1}}})
	got := []bool{b.Lines[0].AccountIsTrading, b.Lines[1].AccountIsTrading, b.Lines[2].AccountIsTrading}
	if !reflect.DeepEqual(got, []bool{false, true, false}) {
		t.Errorf("account_is_trading = %v, want [false true false]", got)
	}
}

func TestSaveBatchExplicitValues(t *testing.T) {
	env := batchEnv(t)
	b := env.saveBatch(ledger.BatchInput{DateTime: 20260101235959, OperationID: ledger.General})
	if b.DateTime != 20260101235959 || len(b.Lines) != 0 {
		t.Errorf("batch = %+v", b)
	}
}

func TestSaveBatchDraftLines(t *testing.T) {
	env := batchEnv(t)
	cash := env.accountID(cCash)
	nulls := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id IS NULL`)
	b := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{
		{AccountID: 0, Amount: 0},    // отбрасывается
		{AccountID: 0, Amount: 700},  // без счета: NULL
		{AccountID: cash, Amount: 0}, // счет без суммы
		{AccountID: 0, Amount: 0},    // отбрасывается
	}})
	if got := lineSummary(b); !reflect.DeepEqual(got, [][2]int64{{0, 700}, {int64(cash), 0}}) {
		t.Errorf("lines = %v", got)
	}
	if l := b.Lines[0]; l.AccountFullCode != "" || l.AccountName != "" || l.Currency != (ledger.Currency{}) {
		t.Errorf("draft line = %+v", l)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id IS NULL`); got != nulls+1 {
		t.Errorf("NULL accounts = %d, want %d", got, nulls+1)
	}
}

func TestSaveBatchUpdate(t *testing.T) {
	env := batchEnv(t)
	cash, bank := env.accountID(cCash), env.accountID(cChecking)
	total := env.batchCount()
	b := env.saveBatch(ledger.BatchInput{DateTime: 20260101000000, Notes: "a",
		Lines: []ledger.BatchLineInput{{AccountID: cash, Amount: 1}, {AccountID: bank, Amount: -1}}})
	other := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{{AccountID: cash, Amount: 9}}})

	got := env.saveBatch(ledger.BatchInput{ID: b.ID, DateTime: 20260202000000, Notes: "b",
		Lines: []ledger.BatchLineInput{{AccountID: bank, Amount: 5}}})
	if got.ID != b.ID || got.Notes != "b" || got.DateTime != 20260202000000 {
		t.Errorf("batch = %+v", got)
	}
	if s := lineSummary(got); !reflect.DeepEqual(s, [][2]int64{{int64(bank), 5}}) {
		t.Errorf("lines = %v, want a full replacement", s)
	}
	if n := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ?`, int64(b.ID)); n != 1 {
		t.Errorf("stored lines = %d, want 1", n)
	}
	// Чужая операция не затронута.
	list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if err != nil || int64(len(list)) != total+2 {
		t.Fatalf("batches = %d, want %d, err = %v", len(list), total+2, err)
	}
	if x := findBatch(t, list, other.ID); len(x.Lines) != 1 || x.Lines[0].Amount != 9 {
		t.Errorf("other batch = %+v", x)
	}
	// Нулевая дата при изменении - текущий момент.
	got = env.saveBatch(ledger.BatchInput{ID: b.ID})
	if got.DateTime != 20260615120000 || len(got.Lines) != 0 {
		t.Errorf("batch = %+v", got)
	}
}

func TestSaveBatchViolations(t *testing.T) {
	env := batchEnv(t)
	cash := env.accountID(cCash)
	total := env.batchCount()
	tests := []struct {
		name string
		in   ledger.BatchInput
		want [][2]string
	}{
		{"bad date", ledger.BatchInput{DateTime: 20261301000000}, [][2]string{{"date_time", "error.batch_date_invalid"}}},
		{"short date", ledger.BatchInput{DateTime: 20260101}, [][2]string{{"date_time", "error.batch_date_invalid"}}},
		{"unknown operation", ledger.BatchInput{OperationID: "nope"}, [][2]string{{"operation_id", "error.batch_operation_unknown"}}},
		{"unknown accounts use input indexes", ledger.BatchInput{Lines: []ledger.BatchLineInput{
			{}, {AccountID: cash, Amount: 1}, {AccountID: 99999, Amount: 1}, {}, {AccountID: -5}}},
			[][2]string{{"lines[2].account_id", "error.batch_account_unknown"}, {"lines[4].account_id", "error.batch_account_unknown"}}},
		{"all at once", ledger.BatchInput{DateTime: 1, OperationID: "nope", Lines: []ledger.BatchLineInput{{AccountID: 99999}}},
			[][2]string{{"date_time", "error.batch_date_invalid"}, {"operation_id", "error.batch_operation_unknown"},
				{"lines[0].account_id", "error.batch_account_unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, vs, err := env.svc.SaveBatch(env.ctx, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("violations = %v, want %v", violationKeys(vs), tt.want)
			}
			if b.ID != 0 {
				t.Errorf("batch = %+v, want none", b)
			}
			if n := env.queryInt(`SELECT count(*) FROM ledger_batch`); n != total {
				t.Errorf("batches stored = %d, want %d", n, total)
			}
		})
	}
	_, vs, _ := env.svc.SaveBatch(env.ctx, ledger.BatchInput{OperationID: "nope"})
	if vs[0].Params["id"] != "nope" {
		t.Errorf("params = %v", vs[0].Params)
	}
	_, vs, _ = env.svc.SaveBatch(env.ctx, ledger.BatchInput{Lines: []ledger.BatchLineInput{{AccountID: 99999, Amount: 1}}})
	if vs[0].Params["id"] != "99999" {
		t.Errorf("params = %v", vs[0].Params)
	}
}

func TestSaveBatchViolationsKeepStoredData(t *testing.T) {
	env := batchEnv(t)
	cash := env.accountID(cCash)
	b := env.saveBatch(ledger.BatchInput{Notes: "keep", Lines: []ledger.BatchLineInput{{AccountID: cash, Amount: 3}}})
	_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: b.ID, Notes: "new", DateTime: 5})
	if err != nil || len(vs) != 1 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	list, _ := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if got := findBatch(t, list, b.ID); got.Notes != "keep" || len(got.Lines) != 1 {
		t.Errorf("stored batch changed: %+v", got)
	}
}

func TestSaveBatchErrors(t *testing.T) {
	env := batchEnv(t)
	cash := env.accountID(cCash)
	b := env.saveBatch(ledger.BatchInput{Notes: "p", Lines: []ledger.BatchLineInput{{AccountID: cash, Amount: 3}}})
	env.setPosted(b.ID)
	// Проведенная операция - нарушение BatchPosted, без ошибки и без изменений.
	if _, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: b.ID, Notes: "x"}); err != nil ||
		!reflect.DeepEqual(vs, []ledger.Violation{ledger.BatchPosted(b.ID)}) {
		t.Errorf("posted: err = %v, violations = %v", err, vs)
	}
	for _, tt := range []struct {
		name string
		id   ledger.BatchID
	}{
		{"unknown id", 999},
		{"negative id", -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{ID: tt.id, Notes: "x"})
			if !errors.Is(err, ErrBatchNotFound) || len(vs) != 0 {
				t.Errorf("err = %v, violations = %v, want %v", err, vs, ErrBatchNotFound)
			}
		})
	}
	list, _ := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if got := findBatch(t, list, b.ID); got.Notes != "p" || len(got.Lines) != 1 {
		t.Errorf("posted batch changed: %+v", got)
	}
}

func TestListBatchesOrderAndFilters(t *testing.T) {
	env := batchEnv(t)
	seeded := ledger.BatchID(env.queryInt(`SELECT max(id) FROM ledger_batch`)) // тестовые операции созданы раньше
	cash, bank, exp := env.accountID(cCash), env.accountID(cChecking), env.accountID(cRent)
	save := func(dt int64, notes string, lines ...ledger.BatchLineInput) ledger.BatchID {
		return env.saveBatch(ledger.BatchInput{DateTime: dt, Notes: notes, Lines: lines}).ID
	}
	a := save(20260610000000, "a", ledger.BatchLineInput{AccountID: cash, Amount: 1}, ledger.BatchLineInput{AccountID: bank, Amount: -1})
	b := save(20260620000000, "b", ledger.BatchLineInput{AccountID: bank, Amount: 2}, ledger.BatchLineInput{AccountID: exp, Amount: -2})
	c := save(20260620000000, "c")
	d := save(20260630000000, "d", ledger.BatchLineInput{AccountID: exp, Amount: 3})

	ids := func(f ledger.BatchFilter) []ledger.BatchID {
		list, err := env.svc.ListBatches(env.ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var res []ledger.BatchID
		for _, x := range list {
			if x.ID > seeded { // тестовые операции в проверках не участвуют
				res = append(res, x.ID)
			}
		}
		return res
	}
	tests := []struct {
		name string
		f    ledger.BatchFilter
		want []ledger.BatchID
	}{
		{"all, newest first, ties by id desc", ledger.BatchFilter{}, []ledger.BatchID{d, c, b, a}},
		{"date from inclusive", ledger.BatchFilter{DateFrom: 20260620000000}, []ledger.BatchID{d, c, b}},
		{"date to inclusive", ledger.BatchFilter{DateTo: 20260620000000}, []ledger.BatchID{c, b, a}},
		{"date range", ledger.BatchFilter{DateFrom: 20260615000000, DateTo: 20260625000000}, []ledger.BatchID{c, b}},
		{"empty range", ledger.BatchFilter{DateFrom: 20270101000000}, nil},
		{"account", ledger.BatchFilter{Account: bank}, []ledger.BatchID{b, a}},
		{"account and dates", ledger.BatchFilter{Account: exp, DateTo: 20260625000000}, []ledger.BatchID{b}},
		{"group account includes its subaccounts", ledger.BatchFilter{Account: env.accountID(cAssets)}, []ledger.BatchID{b, a}},
		{"parent of a subaccount subtree", ledger.BatchFilter{Account: env.accountID(cBank)}, []ledger.BatchID{b, a}},
		{"expenses group", ledger.BatchFilter{Account: env.accountID(cExpenses), DateFrom: 20260620000000}, []ledger.BatchID{d, b}},
		{"leaf account without test batches", ledger.BatchFilter{Account: env.accountID(cTransport), DateFrom: 20260601000000}, nil},
		{"unknown account", ledger.BatchFilter{Account: 999999}, nil},
		{"number is a substring of the id", ledger.BatchFilter{Number: " " + itoa(int64(b)) + " "}, []ledger.BatchID{b}},
		{"number without digits matches nothing", ledger.BatchFilter{Number: "x"}, nil},
		{"operation", ledger.BatchFilter{Operations: []ledger.OperationID{ledger.General}}, []ledger.BatchID{d, c, b, a}},
		{"several operations", ledger.BatchFilter{Operations: []ledger.OperationID{ledger.Purch, ledger.General}, DateTo: 20260620000000},
			[]ledger.BatchID{c, b, a}},
		{"other operation", ledger.BatchFilter{Operations: []ledger.OperationID{ledger.Purch, ledger.Sales}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ids(tt.f); !reflect.DeepEqual(got, tt.want) && (len(got) != 0 || len(tt.want) != 0) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
		})
	}
	// Фильтр по счету возвращает операцию целиком, со всеми проводками.
	list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{Account: bank})
	if err != nil {
		t.Fatal(err)
	}
	// Новые операции датированы позже тестовых и идут первыми.
	if len(list) < 2 || list[0].ID != b || list[1].ID != a {
		t.Fatalf("list = %+v", list)
	}
	if got := lineSummary(list[0]); !reflect.DeepEqual(got, [][2]int64{{int64(bank), 2}, {int64(exp), -2}}) {
		t.Errorf("lines of b = %v", got)
	}
	if got := lineSummary(list[1]); !reflect.DeepEqual(got, [][2]int64{{int64(cash), 1}, {int64(bank), -1}}) {
		t.Errorf("lines of a = %v", got)
	}
	if list[0].Operation.ID != ledger.General || list[0].Lines[0].AccountFullCode != cChecking {
		t.Errorf("batch = %+v", list[0])
	}
	// Операция без проводок возвращается без них.
	all, _ := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if all[1].ID != c || len(all[1].Lines) != 0 {
		t.Errorf("empty batch = %+v", all[1])
	}
}

func TestListBatchesPostedFilter(t *testing.T) {
	env := batchEnv(t)
	cash, bank := env.accountID(cCash), env.accountID(cChecking)
	draft := env.saveBatch(ledger.BatchInput{DateTime: 20300610000000, Notes: "draft", Lines: []ledger.BatchLineInput{
		{AccountID: cash, Amount: 1}, {AccountID: bank, Amount: -1}}}).ID
	count := func(f ledger.BatchFilter) (n int64, hasDraft bool) {
		list, err := env.svc.ListBatches(env.ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range list {
			hasDraft = hasDraft || b.ID == draft
			if len(b.Lines) == 0 && b.ID == draft {
				t.Errorf("draft batch has no lines")
			}
		}
		return int64(len(list)), hasDraft
	}
	posted := env.queryInt(`SELECT count(*) FROM ledger_batch WHERE posted = 1`)
	unposted := env.queryInt(`SELECT count(*) FROM ledger_batch WHERE posted = 0`)
	if posted == 0 || unposted == 0 {
		t.Fatalf("seeded data needs both kinds: posted = %d, unposted = %d", posted, unposted)
	}
	if n, _ := count(ledger.BatchFilter{}); n != posted+unposted {
		t.Errorf("any = %d, want %d", n, posted+unposted)
	}
	if n, has := count(ledger.BatchFilter{Posted: ledger.PostedAny}); n != posted+unposted || !has {
		t.Errorf("explicit any = %d, want %d", n, posted+unposted)
	}
	if n, has := count(ledger.BatchFilter{Posted: ledger.PostedYes}); n != posted || has {
		t.Errorf("posted = %d (draft %v), want %d", n, has, posted)
	}
	if n, has := count(ledger.BatchFilter{Posted: ledger.PostedNo}); n != unposted || !has {
		t.Errorf("unposted = %d (draft %v), want %d", n, has, unposted)
	}
	// Сочетание с фильтрами по дате и счету.
	if n, has := count(ledger.BatchFilter{Posted: ledger.PostedNo, DateFrom: 20300101000000}); n != 1 || !has {
		t.Errorf("unposted from 2030 = %d, want 1", n)
	}
	if n, _ := count(ledger.BatchFilter{Posted: ledger.PostedYes, DateFrom: 20300101000000}); n != 0 {
		t.Errorf("posted from 2030 = %d, want 0", n)
	}
	if n, has := count(ledger.BatchFilter{Posted: ledger.PostedNo, Account: bank}); n < 1 || !has {
		t.Errorf("unposted by account = %d, want draft included", n)
	}
	if n, has := count(ledger.BatchFilter{Posted: ledger.PostedYes, Account: bank}); has || n > posted {
		t.Errorf("posted by account = %d (draft %v)", n, has)
	}
}

func TestDeleteBatch(t *testing.T) {
	env := batchEnv(t)
	cash := env.accountID(cCash)
	total := env.batchCount()
	a := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{{AccountID: cash, Amount: 1}, {Amount: 2}}})
	keep := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{{AccountID: cash, Amount: 7}}})
	posted := env.saveBatch(ledger.BatchInput{Lines: []ledger.BatchLineInput{{AccountID: cash, Amount: 8}}})
	env.setPosted(posted.ID)

	if vs, err := env.svc.DeleteBatch(env.ctx, a.ID); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_batch_id = ?`, int64(a.ID)); got != 0 {
		t.Errorf("lines left = %d", got)
	}
	if _, err := env.svc.DeleteBatch(env.ctx, a.ID); !errors.Is(err, ErrBatchNotFound) {
		t.Errorf("repeated delete: err = %v", err)
	}
	if _, err := env.svc.DeleteBatch(env.ctx, 12345); !errors.Is(err, ErrBatchNotFound) {
		t.Errorf("unknown id: err = %v", err)
	}
	if vs, err := env.svc.DeleteBatch(env.ctx, posted.ID); err != nil || !reflect.DeepEqual(vs, []ledger.Violation{ledger.BatchPosted(posted.ID)}) {
		t.Errorf("posted: err = %v, violations = %v", err, vs)
	}
	list, _ := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if int64(len(list)) != total+2 {
		t.Errorf("batches left = %d, want %d (+%v, %v)", len(list), total+2, keep.ID, posted.ID)
	}
}

func TestBatchesWithoutDatabase(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	checks := map[string]error{}
	_, err := env.svc.ListOperations(ctx)
	checks["ListOperations"] = err
	_, err = env.svc.ListBatches(ctx, ledger.BatchFilter{})
	checks["ListBatches"] = err
	_, _, err = env.svc.SaveBatch(ctx, ledger.BatchInput{})
	checks["SaveBatch"] = err
	_, _, err = env.svc.PostBatch(ctx, 1)
	checks["PostBatch"] = err
	_, _, err = env.svc.UnpostBatch(ctx, 1)
	checks["UnpostBatch"] = err
	_, err = env.svc.DeleteBatch(ctx, 1)
	checks["DeleteBatch"] = err
	for name, err := range checks {
		if !errors.Is(err, ErrNoDatabase) {
			t.Errorf("%s: err = %v, want ErrNoDatabase", name, err)
		}
	}
}

// Фильтр по набору аналитик: операция подходит, если набор хотя бы одной ее проводки содержит значения фильтра или их
// потомков; другие аналитики набора не мешают.
func TestListBatchesAnalyticSetFilter(t *testing.T) {
	env := batchEnv(t)
	seeded := ledger.BatchID(env.queryInt(`SELECT max(id) FROM ledger_batch`))
	zone, party := env.createAnalytic("ZONE", "Zone"), env.createAnalytic("PARTY", "Party")
	uz := env.createValue(zone.ID, 0, "UZ")
	uzCity := env.createValue(zone.ID, uz.ID, "TAS")
	ru := env.createValue(zone.ID, 0, "RU")
	mobile := env.createValue(party.ID, 0, "MOB")
	set := func(pairs ...ledger.AnalyticPair) ledger.AnalyticSetID {
		s, _ := env.addSet(pairs...)
		return s.ID
	}
	sUz := set(ledger.AnalyticPair{Analytic: zone.ID, Value: uz.ID})
	sRu := set(ledger.AnalyticPair{Analytic: zone.ID, Value: ru.ID})
	sMob := set(ledger.AnalyticPair{Analytic: party.ID, Value: mobile.ID})
	sUzMob := set(ledger.AnalyticPair{Analytic: zone.ID, Value: uz.ID}, ledger.AnalyticPair{Analytic: party.ID, Value: mobile.ID})
	sCity := set(ledger.AnalyticPair{Analytic: zone.ID, Value: uzCity.ID})

	cash, bank := env.accountID(cCash), env.accountID(cChecking)
	save := func(dt int64, s ledger.AnalyticSetID) ledger.BatchID {
		return env.saveBatch(ledger.BatchInput{DateTime: dt, Lines: []ledger.BatchLineInput{
			{AccountID: cash, Amount: 1, AnalyticSetID: s}, {AccountID: bank, Amount: -1}}}).ID
	}
	a := save(20260701000000, sUz)
	b := save(20260702000000, sUzMob)
	c := save(20260703000000, sCity)
	d := save(20260704000000, sRu)
	save(20260705000000, 0)

	ids := func(s ledger.AnalyticSetID) []ledger.BatchID {
		list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{AnalyticSet: s})
		if err != nil {
			t.Fatal(err)
		}
		var res []ledger.BatchID
		for _, x := range list {
			if x.ID > seeded {
				res = append(res, x.ID)
			}
		}
		return res
	}
	tests := []struct {
		name string
		set  ledger.AnalyticSetID
		want []ledger.BatchID
	}{
		{"value covers child values and sets with other analytics", sUz, []ledger.BatchID{c, b, a}},
		{"other analytic alone", sMob, []ledger.BatchID{b}},
		{"all values of the filter are required", sUzMob, []ledger.BatchID{b}},
		{"child value does not cover its parent", sCity, []ledger.BatchID{c}},
		{"other value", sRu, []ledger.BatchID{d}},
		{"unknown set", 999999, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ids(tt.set); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
		})
	}
}
