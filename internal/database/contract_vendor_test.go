package database

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// vendorEnv - БД договоров (contractEnv) с поставщиком SUPV и счетами USD: VBAL (обязательства, "вести по
// контрагентам") - счет баланса, VEXP и VEXP2 (издержки) - счета издержек, VSTOCK (активы) - счет склада MAIN; товары
// goods и expGoods, услуга service (inventEnv); счет оплаты - PAY.
type vendorEnv struct {
	*contractEnv
	supplier                  ledger.CounterpartyID
	vbal, vexp, vexp2, vstock ledger.AccountID
	location                  ledger.LocationID
	goods, expGoods           ledger.ItemID
}

func newVendorEnv(t *testing.T) *vendorEnv {
	t.Helper()
	e := &vendorEnv{contractEnv: newContractEnv(t)}
	acc := func(code string, kind ledger.KindID, required ledger.InheritedFlag) ledger.AccountID {
		return e.createOK(ledger.AccountInput{Code: ledger.AccountCode(code), Name: code, Currency: "USD", Kind: kind,
			CounterpartyRequired: required}).ID
	}
	e.supplier = e.newCounterparty("SUPV")
	e.vbal = acc("VBAL", ledger.KindLiabilities, ledger.FlagYes)
	e.vexp = acc("VEXP", ledger.KindExpenses, ledger.FlagInherit)
	e.vexp2 = acc("VEXP2", ledger.KindExpenses, ledger.FlagInherit)
	e.vstock = acc("VSTOCK", ledger.KindAssets, ledger.FlagInherit)
	e.location = e.mainLocation()
	if _, vs, err := e.svc.UpdateLocation(e.ctx, e.location, ledger.LocationInput{Code: "MAIN", Name: "Main",
		Account: e.vstock}); err != nil || len(vs) > 0 {
		t.Fatalf("set location account: %v, %v", vs, err)
	}
	g := e.createGroup("VG")
	e.goods = e.item
	e.expGoods = e.contractEnv.goods(g.ID, "Paper").ID
	return e
}

// vendorIn возвращает значения договора с поставщиком SUPV в USD на 2026 год: счета VBAL и VEXP, склад MAIN, шаблон -
// товар 2 шт. на 1 000, товар «сразу в расход» 1 шт. на 300 и услуга на 500 (ожидаемые затраты 1 800).
func (e *vendorEnv) vendorIn() ledger.ContractInput {
	return ledger.ContractInput{CounterpartyID: e.supplier, Kind: ledger.ContractKindVendor, Currency: "USD", DateStart: 20260101,
		DateEnd: 20261231, Note: "vendor", Vendor: &ledger.ContractVendorInput{BalanceAccountID: e.vbal, ExpenseAccountID: e.vexp,
			LocationID: e.location, Template: e.template()}}
}

func (e *vendorEnv) template() []ledger.ContractVendorLineInput {
	return []ledger.ContractVendorLineInput{{ItemID: e.goods, Qty: 2, Amount: 1000}, {ItemID: e.expGoods, Qty: 1, Amount: 300, Expensed: true},
		{ItemID: e.service, Qty: 1, Amount: 500}}
}

// openVendor создает договор с поставщиком и открывает его.
func (e *vendorEnv) openVendor() ledger.Contract {
	e.t.Helper()
	c, vs, err := e.svc.CreateContract(e.ctx, e.vendorIn(), false)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create vendor contract: violations = %+v, err = %v", vs, err)
	}
	return e.postOp(c, ledger.ContractOpOpen)
}

// delivery создает поставку по договору c со строками шаблона и суммой оплаты amount (счет оплаты PAY, если amount > 0)
// и (если post) проводит ее.
func (e *vendorEnv) delivery(c ledger.Contract, amount ledger.Amount, post bool) ledger.ContractBatch {
	e.t.Helper()
	in := ledger.ContractVendorDeliveryInput{ContractID: c.ID, DateTime: 20260105100000, LocationID: e.location, Amount: amount,
		Lines: e.template()}
	if amount > 0 {
		in.AccountID = e.pay
	}
	b, vs, err := e.svc.CreateVendorDelivery(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create delivery: violations = %+v, err = %v", vs, err)
	}
	if post {
		return e.postP(b.ID)
	}
	return b
}

// payment создает платеж или возврат op на сумму amount со счетом PAY и (если post) проводит его.
func (e *vendorEnv) payment(c ledger.Contract, op ledger.ContractOperationID, amount ledger.Amount, post bool) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.CreateVendorPayment(e.ctx, ledger.ContractVendorPaymentInput{ContractID: c.ID, Operation: op,
		DateTime: 20260106100000, AccountID: e.pay, Amount: amount})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create %s: violations = %+v, err = %v", op, vs, err)
	}
	if post {
		return e.postP(b.ID)
	}
	return b
}

func (e *vendorEnv) contract(id ledger.ContractID) ledger.Contract {
	e.t.Helper()
	c, err := e.svc.GetContract(e.ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// stocks возвращает остатки склада MAIN "товар:количество/сумма" по возрастанию товара.
func (e *vendorEnv) stocks() string {
	return e.queryStr(`SELECT ifnull(group_concat(item_id || ':' || qty || '/' || amount, ','), '') FROM
	  (SELECT * FROM item_stocks WHERE location_id = ? ORDER BY item_id)`, int64(e.location))
}

// Реквизиты договора с поставщиком сохраняются и читаются; нарушения и предупреждения реквизитов; при смене вида строка
// реквизитов удаляется.
func TestVendorContractSaveAndRead(t *testing.T) {
	env := newVendorEnv(t)
	c, vs, err := env.svc.CreateContract(env.ctx, env.vendorIn(), false)
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: violations = %+v, err = %v", vs, err)
	}
	v := c.Vendor
	if v == nil || v.BalanceAccount.ID != env.vbal || v.ExpenseAccount.ID != env.vexp || v.Location.ID != env.location ||
		v.Location.Code != "MAIN" || len(v.Template) != 3 || v.AmountSum() != 1800 || c.Balance != 0 {
		t.Fatalf("vendor = %+v / %+v", c, v)
	}
	if l := v.Template[1]; l.Item.ID != env.expGoods || l.Qty != 1 || l.Amount != 300 || !l.Expensed || l.Item.Unit.Code != "pcs" {
		t.Errorf("template line = %+v", l)
	}
	if c, vs, err = env.svc.UpdateContract(env.ctx, c.ID, env.in(), false); err != nil || len(vs) > 0 || c.Vendor != nil {
		t.Fatalf("to work: %+v, violations = %+v, err = %v", c, vs, err)
	}
	if env.queryInt(`SELECT count(*) FROM contract_vendor`)+env.queryInt(`SELECT count(*) FROM contract_vendor_template`) != 0 {
		t.Error("vendor rows must be deleted")
	}
	env.ensureEUR()
	eur := env.createOK(ledger.AccountInput{Code: "EUREXP", Name: "EUREXP", Currency: "EUR", Kind: ledger.KindExpenses}).ID
	eurStock := env.createOK(ledger.AccountInput{Code: "EURSTK", Name: "EURSTK", Currency: "EUR", Kind: ledger.KindAssets}).ID
	eurLoc, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "EURW", Name: "EURW", Account: eurStock})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create location: %v, %v", vs, err)
	}
	cases := map[string]struct {
		change func(*ledger.ContractInput)
		want   []string
	}{
		"no details":        {func(in *ledger.ContractInput) { in.Vendor = nil }, []string{"vendor=" + ledger.KeyContractVendorRequired}},
		"currency":          {func(in *ledger.ContractInput) { in.Vendor.ExpenseAccountID = eur }, []string{"vendor.expense_account_id=" + ledger.KeyContractAccountCurrency}},
		"same as balance":   {func(in *ledger.ContractInput) { in.Vendor.ExpenseAccountID = env.vbal }, []string{"vendor.expense_account_id=" + ledger.KeyContractVendorExpenseAccountKind, "vendor.expense_account_id=" + ledger.KeyContractVendorAccountSameAsBalance}},
		"balance kind":      {func(in *ledger.ContractInput) { in.Vendor.BalanceAccountID = env.vexp2 }, []string{"vendor.balance_account_id=" + ledger.KeyContractVendorBalanceAccountKind}},
		"unknown location":  {func(in *ledger.ContractInput) { in.Vendor.LocationID = 9999 }, []string{"vendor.location_id=" + ledger.KeyContractVendorLocationUnknown}},
		"location currency": {func(in *ledger.ContractInput) { in.Vendor.LocationID = eurLoc.ID }, []string{"vendor.location_id=" + ledger.KeyContractVendorLocationCurrency}},
		"expensed service":  {func(in *ledger.ContractInput) { in.Vendor.Template[2].Expensed = true }, []string{"vendor.template[2].expensed=" + ledger.KeyContractVendorLineExpensedService}},
		"unknown item":      {func(in *ledger.ContractInput) { in.Vendor.Template[0].ItemID = 9999 }, []string{"vendor.template[0].item_id=" + ledger.KeyContractVendorLineItemUnknown}},
		"virtual account":   {func(in *ledger.ContractInput) { in.Vendor.BalanceAccountID = ledger.AccountID(env.virtualAccount()) }, []string{"vendor.balance_account_id=" + ledger.KeyContractAccountInvalid}},
	}
	for name, tt := range cases {
		in := env.vendorIn()
		tt.change(&in)
		_, vs, err := env.svc.CreateContract(env.ctx, in, false)
		if err != nil {
			t.Fatal(err)
		}
		wantKeys(t, name, vs, tt.want...)
	}
	// Счет баланса из раздела «Активы» допустим; предупреждение о виде счета издержек снимается подтверждением.
	in := env.vendorIn()
	in.Vendor.BalanceAccountID = env.pay
	saved, warnings, err := env.svc.CreateContract(env.ctx, in, false)
	if err != nil || saved.ID == 0 || len(warnings) != 0 {
		t.Fatalf("assets balance: %+v, %v, %v", saved, warnings, err)
	}
	in.Vendor.ExpenseAccountID = env.pay2
	if saved, warnings, err = env.svc.CreateContract(env.ctx, in, false); err != nil || saved.ID != 0 {
		t.Fatalf("unconfirmed warning: %+v, %v, %v", saved, warnings, err)
	}
	wantKeys(t, "unconfirmed warning", warnings, "vendor.expense_account_id="+ledger.KeyContractVendorExpenseAccountKind)
	if saved, warnings, err = env.svc.CreateContract(env.ctx, in, true); err != nil || saved.ID == 0 {
		t.Fatalf("confirmed warning: %+v, %v, %v", saved, warnings, err)
	}
	wantKeys(t, "confirmed warning", warnings, "vendor.expense_account_id="+ledger.KeyContractVendorExpenseAccountKind)
}

// После открытия реквизиты меняются только изменением условий; счет баланса не меняется, когда есть операции.
func TestVendorContractLocked(t *testing.T) {
	env := newVendorEnv(t)
	c, _, _ := env.svc.CreateContract(env.ctx, env.vendorIn(), false)
	env.newOp(c, ledger.ContractOpOpen)
	in := env.vendorIn()
	in.Vendor.BalanceAccountID = env.pay
	_, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in, true)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "draft with operations", vs, "vendor.balance_account_id="+ledger.KeyContractHasOperations)
	c = env.postOp(c, ledger.ContractOpOpen)
	in = env.vendorIn()
	in.Vendor.Template = in.Vendor.Template[:1]
	_, vs, err = env.svc.UpdateContract(env.ctx, c.ID, in, false)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "open", vs, "vendor.template="+ledger.KeyContractTermsLocked)
	// Напоминания - только для поставки и меняются в любом состоянии.
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpDelivery, Period: ledger.RemindMonth, DayNo: 10}}); err != nil || len(vs) > 0 {
		t.Fatalf("delivery rule: %v, %v", vs, err)
	}
	_, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 10}})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "payment rule", vs, "rules[0].operation_id="+ledger.KeyRemindOperationInvalid)
}

// Поставка с оплатой равной сумме строк: товар на склад, товар «сразу в расход» - приход и списание на счет издержек,
// услуга - на счет издержек; баланс нулевой; контрагент - в проводках по счету баланса. Отмена возвращает остатки.
func TestVendorDeliveryPostAndUnpost(t *testing.T) {
	env := newVendorEnv(t)
	c := env.openVendor()
	b := env.delivery(c, 1800, false)
	if b.Amount != 1800 || b.Account.ID != env.pay || b.Location.ID != env.location || len(b.VendorLines) != 3 ||
		b.VendorLines[2].Item.ID != env.service || b.Body != 0 || b.Interest != 0 {
		t.Fatalf("delivery = %+v", b)
	}
	b = env.postP(b.ID)
	if got := [4]int64{env.balance(env.vbal), env.balance(env.vstock), env.balance(env.vexp), env.balance(env.pay)}; got != [4]int64{0, 1000, 800, -1800} {
		t.Errorf("balances = %v", got)
	}
	if got, want := env.stocks(), itoa(int64(env.goods))+":2/1000"; got != want {
		t.Errorf("stocks = %q, want %q", got, want)
	}
	for _, cp := range env.glCounterparties(b)[env.vbal] {
		if cp != env.supplier {
			t.Errorf("balance account counterparty = %d", cp)
		}
	}
	if got := env.contract(c.ID).Balance; got != 0 {
		t.Errorf("contract balance = %d", got)
	}
	if env.batchOf(b.BatchID).Operation.ID != ledger.ContractVendorDelivery {
		t.Error("wrong ledger operation")
	}
	// Проведенную поставку не изменить и не удалить, ее строки защищены триггерами.
	if _, vs, err := env.svc.UpdateVendorDelivery(env.ctx, b.ID, ledger.ContractVendorDeliveryInput{Lines: env.template()}); err != nil ||
		len(vs) != 1 || vs[0].Key != ledger.KeyContractPosted {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	if err := env.exec(`UPDATE contract_vendor_line SET qty = 5 WHERE batch_id = ?`, int64(b.ID)); err == nil ||
		!strings.Contains(err.Error(), "posted contract delivery") {
		t.Errorf("posted line update: %v", err)
	}
	if _, vs, err := env.svc.UnpostContractBatch(env.ctx, b.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost: %v, %v", vs, err)
	}
	if got := [3]int64{env.balance(env.vbal), env.balance(env.vstock), env.balance(env.pay)}; got != [3]int64{0, 0, 0} {
		t.Errorf("balances after unpost = %v", got)
	}
	if got := env.stocks(); got != itoa(int64(env.goods))+":0/0" && got != "" {
		t.Errorf("stocks after unpost = %q", got)
	}
}

// Отложенная оплата дает долг: платеж гасит его; оплата больше суммы строк дает аванс: возврат его возвращает;
// закрытие - только при нулевом балансе. Значения по умолчанию - долг, аванс и счет последней оплаты.
func TestVendorBalanceDebtAndAdvance(t *testing.T) {
	env := newVendorEnv(t)
	c := env.openVendor()
	d, err := env.svc.GetVendorDefaults(env.ctx, c.ID)
	if err != nil || d.PaymentAccount.ID != 0 || d.Debt != 0 || d.Advance != 0 {
		t.Fatalf("empty defaults = %+v, %v", d, err)
	}
	b := env.delivery(c, 0, true)
	if b.Amount != 0 || len(b.Lines) != 0 {
		t.Errorf("unpaid delivery = %+v", b)
	}
	c = env.contract(c.ID)
	if c.Balance != -1800 {
		t.Fatalf("debt balance = %d", c.Balance)
	}
	closing := env.newOp(c, ledger.ContractOpClose)
	_, vs, err := env.svc.PostContractBatch(env.ctx, closing.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "close with debt", vs, "id="+ledger.KeyContractVendorBalanceNotZero)
	if len(vs) == 1 && vs[0].Params["balance"] != "-1800" {
		t.Errorf("balance param = %q", vs[0].Params["balance"])
	}
	if d, err = env.svc.GetVendorDefaults(env.ctx, c.ID); err != nil || d.Debt != 1800 || d.Advance != 0 || d.PaymentAccount.ID != 0 {
		t.Errorf("debt defaults = %+v, %v", d, err)
	}
	p := env.payment(c, ledger.ContractOpPayment, 1800, true)
	if p.Amount != 1800 || p.Body != 0 || p.Interest != 0 || env.batchOf(p.BatchID).Operation.ID != ledger.ContractVendorPayment {
		t.Errorf("payment = %+v", p)
	}
	if got := env.contract(c.ID).Balance; got != 0 {
		t.Errorf("balance after payment = %d", got)
	}
	if d, err = env.svc.GetVendorDefaults(env.ctx, c.ID); err != nil || d.PaymentAccount.ID != env.pay || d.Debt != 0 {
		t.Errorf("defaults after payment = %+v, %v", d, err)
	}
	// Оплата больше суммы строк: разница - аванс.
	env.delivery(c, 2000, true)
	if got := env.contract(c.ID).Balance; got != 200 {
		t.Fatalf("advance balance = %d", got)
	}
	if d, err = env.svc.GetVendorDefaults(env.ctx, c.ID); err != nil || d.Advance != 200 || d.Debt != 0 {
		t.Errorf("advance defaults = %+v, %v", d, err)
	}
	r := env.payment(c, ledger.ContractOpRefund, 200, true)
	if env.batchOf(r.BatchID).Operation.ID != ledger.ContractVendorRefund || env.contract(c.ID).Balance != 0 {
		t.Errorf("refund = %+v, balance = %d", r, env.contract(c.ID).Balance)
	}
	if _, vs, err = env.svc.PostContractBatch(env.ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Errorf("close with zero balance: %v, %v", vs, err)
	}
	// Платеж по закрытому договору не отменить.
	_, vs, err = env.svc.UnpostContractBatch(env.ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "unpost after close", vs, "id="+ledger.KeyContractClosed)
	if _, err = env.svc.GetVendorDefaults(env.ctx, env.openC().ID); err == nil {
		t.Error("defaults of a work contract must fail")
	}
}

// Нарушения сохранения поставки и платежа.
func TestVendorOperationViolations(t *testing.T) {
	env := newVendorEnv(t)
	c := env.openVendor()
	bare, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "BARE", Name: "Bare"})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create location: %v, %v", vs, err)
	}
	cases := map[string]struct {
		change func(*ledger.ContractVendorDeliveryInput)
		want   []string
	}{
		"no location":         {func(in *ledger.ContractVendorDeliveryInput) { in.LocationID = 0 }, []string{"location_id=" + ledger.KeyContractVendorLocationRequired}},
		"no location account": {func(in *ledger.ContractVendorDeliveryInput) { in.LocationID = bare.ID }, []string{"location_id=" + ledger.KeyLocationAccountRequired}},
		"service only":        {func(in *ledger.ContractVendorDeliveryInput) { in.LocationID, in.Lines = 0, in.Lines[2:] }, nil},
		"no account":          {func(in *ledger.ContractVendorDeliveryInput) { in.AccountID = 0 }, []string{"account_id=" + ledger.KeyContractAccountRequired}},
		"balance account":     {func(in *ledger.ContractVendorDeliveryInput) { in.AccountID = env.vbal }, []string{"account_id=" + ledger.KeyContractVendorAccountSameAsBalance}},
		"zero lines": {func(in *ledger.ContractVendorDeliveryInput) {
			in.Lines = []ledger.ContractVendorLineInput{{ItemID: env.goods, Qty: 1}}
		}, []string{"lines=" + ledger.KeyContractVendorLinesRequired}},
		"qty required":     {func(in *ledger.ContractVendorDeliveryInput) { in.Lines[0].Qty = 0 }, []string{"lines[0].qty=" + ledger.KeyPurchQtyRequired}},
		"expensed service": {func(in *ledger.ContractVendorDeliveryInput) { in.Lines[2].Expensed = true }, []string{"lines[2].expensed=" + ledger.KeyContractVendorLineExpensedService}},
		"out of range":     {func(in *ledger.ContractVendorDeliveryInput) { in.DateTime = 20270105100000 }, []string{"date_time=" + ledger.KeyContractDateOutOfRange}},
	}
	for name, tt := range cases {
		in := ledger.ContractVendorDeliveryInput{ContractID: c.ID, DateTime: 20260105100000, LocationID: env.location, AccountID: env.pay,
			Amount: 100, Lines: env.template()}
		tt.change(&in)
		_, vs, err := env.svc.CreateVendorDelivery(env.ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		wantKeys(t, name, vs, tt.want...)
	}
	_, vs, err = env.svc.CreateVendorPayment(env.ctx, ledger.ContractVendorPaymentInput{ContractID: c.ID, Operation: ledger.ContractOpDelivery,
		AccountID: env.pay, Amount: 1})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "delivery as payment", vs, "operation_id="+ledger.KeyContractNotVendorOperation)
	_, vs, err = env.svc.CreateVendorPayment(env.ctx, ledger.ContractVendorPaymentInput{ContractID: c.ID, Operation: ledger.ContractOpRefund,
		AccountID: env.vbal})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "refund", vs, "amount="+ledger.KeyContractAmountInvalid, "account_id="+ledger.KeyContractVendorAccountSameAsBalance)
	// Поставка по договору другого вида не создается; платеж не меняется методом поставки.
	_, vs, err = env.svc.CreateVendorDelivery(env.ctx, ledger.ContractVendorDeliveryInput{ContractID: env.openC().ID, Lines: env.template()})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "work contract", vs, "kind_id="+ledger.KeyContractOperationUnsupported)
	p := env.payment(c, ledger.ContractOpPayment, 10, false)
	_, vs, err = env.svc.UpdateVendorDelivery(env.ctx, p.ID, ledger.ContractVendorDeliveryInput{Lines: env.template()})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "payment as delivery", vs, "id="+ledger.KeyContractNotVendorOperation)
	if p, vs, err = env.svc.UpdateVendorPayment(env.ctx, p.ID, ledger.ContractVendorPaymentInput{DateTime: 20260107100000,
		AccountID: env.pay2, Amount: 25}); err != nil || len(vs) > 0 || p.Amount != 25 || p.Account.ID != env.pay2 ||
		p.Operation.ID != ledger.ContractOpPayment {
		t.Errorf("update payment: %+v, %v, %v", p, vs, err)
	}
	// Прочий платеж: счет расхода по умолчанию - счет издержек, счет оплаты обязателен.
	o, vs, err := env.svc.CreateOtherPayment(env.ctx, ledger.ContractOtherPaymentInput{ContractID: c.ID, DateTime: 20260105100000,
		AccountID: env.pay, Amount: 50})
	if err != nil || len(vs) > 0 || o.ExpenseAccount.ID != env.vexp {
		t.Errorf("other payment: %+v, %v, %v", o, vs, err)
	}
	_, vs, err = env.svc.CreateOtherPayment(env.ctx, ledger.ContractOtherPaymentInput{ContractID: c.ID, DateTime: 20260105100000, Amount: 50})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "other payment without account", vs, "account_id="+ledger.KeyContractAccountRequired)
	// Поставка: черновики по правилу напоминаний копируют образец.
	sample := env.delivery(c, 100, false)
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpDelivery, Period: ledger.RemindMonth, DayNo: 20}}); err != nil || len(vs) > 0 {
		t.Fatalf("rules: %v, %v", vs, err)
	}
	res, vs, err := env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpDelivery,
		Mode: ledger.RemindModeCount, From: 20260201, Count: 2, SampleID: sample.ID, TimeOfDay: 100000})
	if err != nil || len(vs) > 0 || len(res.Created) != 2 {
		t.Fatalf("drafts: %+v, %v, %v", res, vs, err)
	}
	draft, err := env.svc.GetContractBatch(env.ctx, res.Created[0])
	if err != nil || len(draft.VendorLines) != 3 || draft.Amount != 100 || draft.Location.ID != env.location {
		t.Errorf("draft = %+v, %v", draft, err)
	}
}

// Изменение условий договора с поставщиком: проведение заменяет счет издержек, склад и шаблон и запоминает прежние,
// отмена возвращает их.
func TestVendorAmendPostAndUnpost(t *testing.T) {
	env := newVendorEnv(t)
	c := env.openVendor()
	newTerms := &ledger.ContractVendorTermsInput{ExpenseAccountID: env.vexp2,
		Template: []ledger.ContractVendorLineInput{{ItemID: env.service, Qty: 3, Amount: 900}}}
	a, vs, err := env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: c.ID, DateTime: 20260110100000,
		Terms: ledger.ContractTermsInput{DateEnd: 20261231, Vendor: newTerms}})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create amend: %v, %v", vs, err)
	}
	if n := a.Amend.New.Vendor; n == nil || n.ExpenseAccount.ID != env.vexp2 || n.Location.ID != 0 || len(n.Template) != 1 ||
		n.Template[0].Item.ID != env.service || a.Amend.Old != nil {
		t.Fatalf("amend = %+v", a.Amend)
	}
	a = env.postP2(a.ID)
	got := env.contract(c.ID).Vendor
	if got.ExpenseAccount.ID != env.vexp2 || got.Location.ID != 0 || len(got.Template) != 1 || got.AmountSum() != 900 ||
		got.BalanceAccount.ID != env.vbal {
		t.Errorf("amended terms = %+v", got)
	}
	if o := a.Amend.Old; o == nil || o.Vendor == nil || o.Vendor.ExpenseAccount.ID != env.vexp || o.Vendor.Location.ID != env.location ||
		len(o.Vendor.Template) != 3 {
		t.Errorf("old terms = %+v", a.Amend.Old)
	}
	if err = env.exec(`DELETE FROM contract_vendor_amend_line WHERE batch_id = ?`, int64(a.ID)); err == nil {
		t.Error("lines of a posted amendment must be protected")
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, a.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost amend: %v, %v", vs, err)
	}
	got = env.contract(c.ID).Vendor
	if got.ExpenseAccount.ID != env.vexp || got.Location.ID != env.location || len(got.Template) != 3 || got.AmountSum() != 1800 {
		t.Errorf("restored terms = %+v", got)
	}
	if n := env.queryInt(`SELECT count(*) FROM contract_vendor_amend_line WHERE side = 'old'`); n != 0 {
		t.Errorf("old lines after unpost = %d", n)
	}
	// Без изменений - нарушение; неверная строка нового шаблона - нарушение поля шаблона.
	same, _, _ := env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: c.ID, DateTime: 20260111100000,
		Terms: ledger.ContractTermsInput{DateEnd: 20261231}})
	_, vs, err = env.svc.PostContractBatch(env.ctx, same.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "no changes", vs, "id="+ledger.KeyContractAmendNoChanges)
	_, vs, err = env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: c.ID, DateTime: 20260111100000,
		Terms: ledger.ContractTermsInput{DateEnd: 20261231, Vendor: &ledger.ContractVendorTermsInput{ExpenseAccountID: env.vexp,
			Template: []ledger.ContractVendorLineInput{{ItemID: env.service, Expensed: true}}}}})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "expensed service", vs, "vendor.template[0].expensed="+ledger.KeyContractVendorLineExpensedService)
}

// postP2 проводит операцию без проводок главной книги (изменение условий) и возвращает ее.
func (e *vendorEnv) postP2(id ledger.ContractBatchID) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.PostContractBatch(e.ctx, id)
	if err != nil || len(vs) > 0 || !b.Posted {
		e.t.Fatalf("post %d: %+v, violations = %+v, err = %v", id, b, vs, err)
	}
	return b
}

// Баланс договора с поставщиком учитывает все проведенные проводки счета баланса по контрагенту договора: проводка с
// другим контрагентом не учитывается.
func TestVendorBalanceByCounterparty(t *testing.T) {
	env := newVendorEnv(t)
	c := env.openVendor()
	other := env.newCounterparty("OTHER")
	for _, cp := range []ledger.CounterpartyID{env.supplier, other} {
		id := env.newBatch(ledger.BatchLineInput{AccountID: env.vbal, Amount: 70, CounterpartyID: cp},
			ledger.BatchLineInput{AccountID: env.pay, Amount: -70})
		if _, vs, err := env.svc.PostBatch(env.ctx, id); err != nil || len(vs) > 0 {
			t.Fatalf("post batch: %v, %v", vs, err)
		}
	}
	if got := env.contract(c.ID).Balance; got != 70 {
		t.Errorf("balance = %d, want 70", got)
	}
}

// Миграция 30 на БД с данными (схема 29 с тестовыми данными, без строк вида «С поставщиком»): данные сохраняются, при
// открытии код добавляет вид, операции поставки и возврата, допустимые операции вида и типы операций главной книги;
// Down убирает таблицы вида, повторный Up проходит.
func TestMigration30OnExistingData(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	path := env.create("old.ledgerit", p, Options{})
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	prov, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = prov.DownTo(env.ctx, 29); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DELETE FROM contract_kind_operation WHERE kind_id = 'vendor'`, `DELETE FROM contract_kind WHERE id = 'vendor'`,
		`DELETE FROM contract_operation WHERE id IN ('delivery', 'refund')`,
		`DELETE FROM ledger_operation WHERE id IN ('contract_vendor_delivery', 'contract_vendor_payment', 'contract_vendor_refund')`,
		`PRAGMA user_version = 29`} {
		mustExecDB(t, env, db, q)
	}
	data := `SELECT (SELECT count(*) FROM contract_table) || '|' || (SELECT count(*) FROM contract_batch) || '|' ||
	  (SELECT count(*) || '/' || ifnull(sum(amount), 0) FROM ledger_trans) || '|' || (SELECT count(*) FROM item_stocks)`
	before := queryDBStr(t, db, data)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(data); got != before || env.queryInt(`SELECT count(*) FROM contract_table`) == 0 {
		t.Errorf("data = %q, want %q", got, before)
	}
	if got := env.queryStr(`SELECT label FROM contract_kind WHERE id = 'vendor'`); got != "With vendor" {
		t.Errorf("vendor kind label = %q", got)
	}
	if got := env.queryStr(`SELECT group_concat(operation_id || '=' || ifnull(ledger_operation_id, ''), ',') FROM
	  (SELECT * FROM contract_kind_operation WHERE kind_id = 'vendor' ORDER BY rowid)`); got !=
		"open=,close=,amend=,delivery=contract_vendor_delivery,payment=contract_vendor_payment,refund=contract_vendor_refund,"+
			"other_payment=contract_other_payment" {
		t.Errorf("vendor operations = %q", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_operation WHERE id LIKE 'contract_vendor_%' AND is_auto = 1`); got != 3 {
		t.Errorf("vendor ledger operations = %d", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM contract_vendor`); got != 0 {
		t.Errorf("contract_vendor rows = %d", got)
	}
	if err = env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if prov, err = newProvider(db); err != nil {
		t.Fatal(err)
	}
	if _, err = prov.DownTo(env.ctx, 29); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE 'contract_vendor%'`); got != 0 {
		t.Errorf("vendor objects after down = %d", got)
	}
	if _, err = prov.UpTo(env.ctx, 30); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if got := queryDBStr(t, db, data); got != before {
		t.Errorf("data after down and up = %q, want %q", got, before)
	}
}

// queryDBStr выполняет запрос с одним текстовым значением на соединении db.
func queryDBStr(t *testing.T, db *sql.DB, q string) string {
	t.Helper()
	var s string
	if err := db.QueryRow(q).Scan(&s); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return s
}
