package ledger

import (
	"reflect"
	"testing"
)

// Вид «С поставщиком»: операции, связи с главной книгой, напоминания только для поставки, предупреждения о виде счетов.
func TestVendorKindEnums(t *testing.T) {
	want := []ContractOperationID{ContractOpOpen, ContractOpClose, ContractOpAmend, ContractOpDelivery, ContractOpPayment,
		ContractOpRefund, ContractOpOtherPayment}
	if got := ContractKindVendor.Operations(); !reflect.DeepEqual(got, want) {
		t.Errorf("operations = %v", got)
	}
	links := map[ContractOperationID]OperationID{}
	for _, l := range ContractLedgerLinks() {
		if l.Kind == ContractKindVendor {
			links[l.Operation] = l.Ledger
		}
	}
	if !reflect.DeepEqual(links, map[ContractOperationID]OperationID{ContractOpDelivery: ContractVendorDelivery,
		ContractOpPayment: ContractVendorPayment, ContractOpRefund: ContractVendorRefund, ContractOpOtherPayment: ContractOtherPayment}) {
		t.Errorf("links = %v", links)
	}
	if !ContractKindVendor.Remindable(ContractOpDelivery) || ContractKindVendor.Remindable(ContractOpPayment) ||
		!ContractKindLoan.Remindable(ContractOpPayment) || ContractKindLoan.Remindable(ContractOpOpen) {
		t.Error("remindable operations are wrong")
	}
	vs := RemindRulesViolations(ContractKindVendor, []ContractRemindRuleInput{{Operation: ContractOpDelivery, Period: RemindMonth, DayNo: 5},
		{Operation: ContractOpRefund, Period: RemindMonth, DayNo: 5}})
	if got := contractKeys(vs); !reflect.DeepEqual(got, []string{"rules[1].operation_id=" + KeyRemindOperationInvalid}) {
		t.Errorf("remind violations = %v", got)
	}
	if !IsContractWarning(ContractVendorBalanceAccountKindInvalid(1)) || !IsContractWarning(ContractVendorExpenseAccountKindInvalid(1)) ||
		IsContractWarning(ContractAccountSameAsVendorBalance(FieldContractAccount, 1)) {
		t.Error("vendor warnings are wrong")
	}
	if !ContractOpDelivery.HasAmount() || !ContractOpRefund.HasAmount() || ContractOpDelivery.Plannable() != true {
		t.Error("delivery and refund must have an amount")
	}
}

// Реквизиты договора с поставщиком: обязательны у вида, счета выбраны, строки шаблона корректны.
func TestContractVendorInputViolations(t *testing.T) {
	base := func() ContractInput {
		return ContractInput{AnalyticSetID: 1, Kind: ContractKindVendor, Currency: "USD", Vendor: &ContractVendorInput{
			BalanceAccountID: 1, ExpenseAccountID: 2, Template: []ContractVendorLineInput{{ItemID: 1, Qty: 1, Amount: 10}}}}
	}
	cases := map[string]struct {
		change func(*ContractInput)
		want   []string
	}{
		"valid":      {func(*ContractInput) {}, nil},
		"other kind": {func(in *ContractInput) { in.Kind, in.Vendor = ContractKindWork, nil }, nil},
		"no details": {func(in *ContractInput) { in.Vendor = nil }, []string{"vendor=" + KeyContractVendorRequired}},
		"accounts": {func(in *ContractInput) { in.Vendor.BalanceAccountID, in.Vendor.ExpenseAccountID = 0, 0 },
			[]string{"vendor.balance_account_id=" + KeyContractVendorBalanceAccountRequired,
				"vendor.expense_account_id=" + KeyContractVendorExpenseAccountRequired}},
		"lines": {func(in *ContractInput) {
			in.Vendor.Template = []ContractVendorLineInput{{Qty: -1, Amount: -1}}
		}, []string{"vendor.template[0].item_id=" + KeyContractVendorLineItemRequired, "vendor.template[0].qty=" + KeyContractVendorLineQtyInvalid,
			"vendor.template[0].amount=" + KeyContractVendorLineAmountInvalid}},
	}
	for name, tt := range cases {
		in := base()
		tt.change(&in)
		if got := contractKeys(ContractVendorInputViolations(in)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tt.want)
		}
	}
	// Новые условия изменения проверяются так же (счет издержек и шаблон).
	c := Contract{Kind: ContractKind{ID: ContractKindVendor}}
	vs := ContractAmendInputViolations(c, 20260101100000, ContractTermsInput{Vendor: &ContractVendorTermsInput{
		Template: []ContractVendorLineInput{{ItemID: 1, Amount: -5}}}})
	if got := contractKeys(vs); !reflect.DeepEqual(got, []string{"vendor.expense_account_id=" + KeyContractVendorExpenseAccountRequired,
		"vendor.template[0].amount=" + KeyContractVendorLineAmountInvalid}) {
		t.Errorf("amend violations = %v", got)
	}
}

// Значения поставки и платежа: момент, сумма, счет, строки.
func TestContractVendorOperationInputViolations(t *testing.T) {
	line := ContractVendorLineInput{ItemID: 1, Qty: 1, Amount: 10}
	cases := map[string]struct {
		in   ContractVendorDeliveryInput
		want []string
	}{
		"valid":             {ContractVendorDeliveryInput{DateTime: 20260101100000, Lines: []ContractVendorLineInput{line}}, nil},
		"paid":              {ContractVendorDeliveryInput{DateTime: 20260101100000, Amount: 5, AccountID: 3, Lines: []ContractVendorLineInput{line}}, nil},
		"no account":        {ContractVendorDeliveryInput{DateTime: 20260101100000, Amount: 5, Lines: []ContractVendorLineInput{line}}, []string{"account_id=" + KeyContractAccountRequired}},
		"negative amount":   {ContractVendorDeliveryInput{DateTime: 20260101100000, Amount: -5, Lines: []ContractVendorLineInput{line}}, []string{"amount=" + KeyContractVendorAmountInvalid}},
		"no lines":          {ContractVendorDeliveryInput{DateTime: 20260101100000}, []string{"lines=" + KeyContractVendorLinesRequired}},
		"zero lines":        {ContractVendorDeliveryInput{DateTime: 20260101100000, Lines: []ContractVendorLineInput{{ItemID: 1, Qty: 1}}}, []string{"lines=" + KeyContractVendorLinesRequired}},
		"bad line and date": {ContractVendorDeliveryInput{DateTime: 1, Lines: []ContractVendorLineInput{line, {ItemID: 2, Qty: -1, Amount: 1}}}, []string{"date_time=" + KeyContractDateInvalid, "lines[1].qty=" + KeyContractVendorLineQtyInvalid}},
	}
	for name, tt := range cases {
		if got := contractKeys(ContractVendorDeliveryInputViolations(tt.in)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tt.want)
		}
	}
	vs := ContractVendorPaymentInputViolations(ContractVendorPaymentInput{DateTime: 20260101100000})
	if got := contractKeys(vs); !reflect.DeepEqual(got, []string{"amount=" + KeyContractAmountInvalid, "account_id=" + KeyContractAccountRequired}) {
		t.Errorf("payment violations = %v", got)
	}
}

// Строки платежа и возврата, проводки поставки (товар, товар «сразу в расход», услуга, нулевые суммы).
func TestContractVendorLines(t *testing.T) {
	v := ContractVendor{BalanceAccount: InventAccount{AccountRef: AccountRef{ID: 10}}, ExpenseAccount: InventAccount{AccountRef: AccountRef{ID: 20}}}
	if got := ContractVendorPaymentLines(v, ContractOpPayment, 5, 100); !reflect.DeepEqual(got, []ContractDepositLine{{10, 100}, {5, -100}}) {
		t.Errorf("payment lines = %v", got)
	}
	if got := ContractVendorPaymentLines(v, ContractOpRefund, 5, 100); !reflect.DeepEqual(got, []ContractDepositLine{{5, 100}, {10, -100}}) {
		t.Errorf("refund lines = %v", got)
	}
	goods := LineItem{ID: 1, Type: ItemType{ID: ItemTypeItem}}
	service := LineItem{ID: 2, Type: ItemType{ID: ItemTypeService}}
	c := Contract{AnalyticSet: AnalyticSetRef{ID: 7}, Vendor: &v}
	b := ContractBatch{Amount: 900, Location: LocationRef{ID: 3},
		Lines: []ContractLine{{Account: InventAccount{AccountRef: AccountRef{ID: 10}}, Amount: 900},
			{Account: InventAccount{AccountRef: AccountRef{ID: 5}}, Amount: -900}},
		VendorLines: []ContractVendorLine{{Item: goods, Qty: 2, Amount: 400}, {Item: goods, Qty: 1, Amount: 300, Expensed: true},
			{Item: service, Qty: 1, Amount: 200}, {Item: goods, Qty: 0, Amount: 0}, {Item: goods, Qty: 1, Amount: 0}}}
	// Набор аналитик договора - во всех проводках.
	got := ContractVendorDeliveryLines(c, b, 30)
	want := []BatchLineInput{{AccountID: 10, Amount: 900, AnalyticSetID: 7}, {AccountID: 5, Amount: -900, AnalyticSetID: 7},
		{AccountID: 30, Amount: 400, ItemID: 1, LocationID: 3, Qty: 2, AnalyticSetID: 7}, {AccountID: 10, Amount: -400, AnalyticSetID: 7},
		{AccountID: 30, Amount: 300, ItemID: 1, LocationID: 3, Qty: 1, AnalyticSetID: 7}, {AccountID: 10, Amount: -300, AnalyticSetID: 7},
		{AccountID: 20, Amount: 300, AnalyticSetID: 7}, {AccountID: 30, Amount: -300, ItemID: 1, LocationID: 3, Qty: -1, AnalyticSetID: 7},
		{AccountID: 20, Amount: 200, ItemID: 2, Qty: 1, AnalyticSetID: 7}, {AccountID: 10, Amount: -200, AnalyticSetID: 7},
		{AccountID: 30, Amount: 0, ItemID: 1, LocationID: 3, Qty: 1, AnalyticSetID: 7}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("delivery lines =\n%+v\nwant\n%+v", got, want)
	}
	var sum Amount
	for _, l := range got {
		sum += l.Amount
	}
	if sum != 0 {
		t.Errorf("delivery lines sum = %d", sum)
	}
}

// Проведение поставки: договор открыт, строки, счет оплаты, склад при товаре и его счет в валюте договора.
func TestContractVendorDeliveryPostViolations(t *testing.T) {
	goods := ContractVendorLine{Item: LineItem{ID: 1, Type: ItemType{ID: ItemTypeItem}}, Qty: 1, Amount: 10}
	service := ContractVendorLine{Item: LineItem{ID: 2, Type: ItemType{ID: ItemTypeService}}, Qty: 1, Amount: 10}
	c := Contract{ID: 1, State: ContractState{ID: ContractOpen}, Currency: Currency{ID: "USD"}}
	usd := InventAccount{AccountRef: AccountRef{ID: 3}, Currency: Currency{ID: "USD"}}
	eur := InventAccount{AccountRef: AccountRef{ID: 4}, Currency: Currency{ID: "EUR"}}
	cases := map[string]struct {
		b    ContractBatch
		acc  InventAccount
		want []string
	}{
		"service only":   {ContractBatch{VendorLines: []ContractVendorLine{service}}, InventAccount{}, nil},
		"goods":          {ContractBatch{VendorLines: []ContractVendorLine{goods}, Location: LocationRef{ID: 1}}, usd, nil},
		"no location":    {ContractBatch{VendorLines: []ContractVendorLine{goods}}, InventAccount{}, []string{"location_id=" + KeyContractVendorLocationRequired}},
		"no loc account": {ContractBatch{VendorLines: []ContractVendorLine{goods}, Location: LocationRef{ID: 1, Code: "W"}}, InventAccount{}, []string{"location_id=" + KeyLocationAccountRequired}},
		"currency":       {ContractBatch{VendorLines: []ContractVendorLine{goods}, Location: LocationRef{ID: 1}}, eur, []string{"location_id=" + KeyContractVendorLocationCurrency}},
		"unpaid amount":  {ContractBatch{Amount: 5, VendorLines: []ContractVendorLine{service}}, InventAccount{}, []string{"account_id=" + KeyContractAccountRequired}},
		"no lines":       {ContractBatch{}, InventAccount{}, []string{"lines=" + KeyContractVendorLinesRequired}},
	}
	for name, tt := range cases {
		if got := contractKeys(ContractVendorDeliveryPostViolations(c, tt.b, tt.acc)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tt.want)
		}
	}
}

// Баланс договора с поставщиком: любой знак допустим, закрытие - только при нулевом; долг и аванс по умолчанию.
func TestVendorBalance(t *testing.T) {
	c := Contract{Vendor: &ContractVendor{BalanceAccount: InventAccount{AccountRef: AccountRef{ID: 10}}}, Balance: -150}
	if vs := ContractBalanceViolations(c, -500); vs != nil {
		t.Errorf("negative vendor balance: %v", vs)
	}
	vs := ContractCloseViolations(c)
	if len(vs) != 1 || vs[0].Key != KeyContractVendorBalanceNotZero || vs[0].Params["balance"] != "-150" {
		t.Errorf("close violations = %+v", vs)
	}
	if d := VendorDefaultsOf(c, InventAccount{}); d.Debt != 150 || d.Advance != 0 {
		t.Errorf("defaults = %+v", d)
	}
	c.Balance = 70
	if d := VendorDefaultsOf(c, InventAccount{}); d.Debt != 0 || d.Advance != 70 {
		t.Errorf("defaults = %+v", d)
	}
	if c.BalanceAccount() != 10 || c.OtherPaymentDefaultAccount() != 0 {
		t.Error("vendor accounts are wrong")
	}
	if (ContractVendor{Template: []ContractVendorLine{{Amount: 10}, {Amount: 25}}}).AmountSum() != 35 {
		t.Error("amount sum is wrong")
	}
}

// Условия договора с поставщиком: текущие, совпадение, дополнение и запрет изменения после открытия.
func TestVendorTerms(t *testing.T) {
	item := LineItem{ID: 1}
	c := Contract{ID: 1, Kind: ContractKind{ID: ContractKindVendor}, State: ContractState{ID: ContractOpen},
		Vendor: &ContractVendor{BalanceAccount: InventAccount{AccountRef: AccountRef{ID: 10}}, ExpenseAccount: InventAccount{AccountRef: AccountRef{ID: 20}},
			Location: LocationRef{ID: 3}, Template: []ContractVendorLine{{Item: item, Qty: 1, Amount: 10}}}}
	terms := c.Terms()
	if !terms.Same(c.Terms()) || terms.Vendor.ExpenseAccount.ID != 20 || len(terms.Vendor.Template) != 1 {
		t.Errorf("terms = %+v", terms)
	}
	in := ContractTermsInput{}.Completed(c)
	if in.Vendor == nil || in.Vendor.LocationID != 3 || !reflect.DeepEqual(in.Vendor.Template, []ContractVendorLineInput{{ItemID: 1, Qty: 1, Amount: 10}}) {
		t.Errorf("completed = %+v", in.Vendor)
	}
	changed := ContractTerms{Vendor: &ContractVendorTerms{ExpenseAccount: terms.Vendor.ExpenseAccount, Location: terms.Vendor.Location,
		Template: []ContractVendorLine{{Item: item, Qty: 2, Amount: 10}}}}
	if changed.Same(terms) {
		t.Error("template change must differ")
	}
	full := c.Input().WithTerms(changed.Input())
	if full.Vendor.BalanceAccountID != 10 || full.Vendor.Template[0].Qty != 2 {
		t.Errorf("with terms = %+v", full.Vendor)
	}
	locked := c.Input()
	locked.Vendor.Template = nil
	locked.Vendor.BalanceAccountID = 11
	// Без разнесенных операций счет баланса открытого договора меняется.
	if got := contractKeys(LockedTermsViolations(c, locked)); !reflect.DeepEqual(got, []string{"vendor.template=" + KeyContractTermsLocked}) {
		t.Errorf("locked without posted operations = %v", got)
	}
	c.HasPostedLedgerOperations = true
	if got := contractKeys(LockedTermsViolations(c, locked)); !reflect.DeepEqual(got, []string{
		"vendor.balance_account_id=" + KeyContractTermsLocked, "vendor.template=" + KeyContractTermsLocked}) {
		t.Errorf("locked = %v", got)
	}
}
