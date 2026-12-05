package ledger

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
)

// Пути полей и ключи переводов нарушений договоров вида «С поставщиком». Поля реквизитов совпадают с полями диалога
// договора и новых значений изменения условий (vendor.*); строки шаблона - "vendor.template[i].xxx", строки поставки -
// "lines[i].xxx" (i - номер строки в отправленном списке).
const (
	FieldContractVendor               = "vendor"
	FieldContractVendorBalanceAccount = "vendor.balance_account_id"
	FieldContractVendorExpenseAccount = "vendor.expense_account_id"
	FieldContractVendorLocation       = "vendor.location_id"
	FieldContractVendorTemplate       = "vendor.template"
	FieldContractLocation             = "location_id"

	// KeyContractVendorRequired - реквизиты договора с поставщиком не заданы.
	KeyContractVendorRequired = "error.contract_vendor_required"
	// KeyContractVendorBalanceAccountRequired - счет баланса не выбран.
	KeyContractVendorBalanceAccountRequired = "error.contract_vendor_balance_account_required"
	// KeyContractVendorBalanceAccountKind - счет баланса не из разделов «Активы» и «Обязательства» (предупреждение).
	KeyContractVendorBalanceAccountKind = "error.contract_vendor_balance_account_kind"
	// KeyContractVendorExpenseAccountRequired - счет издержек не выбран.
	KeyContractVendorExpenseAccountRequired = "error.contract_vendor_expense_account_required"
	// KeyContractVendorExpenseAccountKind - счет издержек не из раздела «Издержки» (предупреждение).
	KeyContractVendorExpenseAccountKind = "error.contract_vendor_expense_account_kind"
	// KeyContractVendorLocationCurrency - валюта счета склада не равна валюте договора.
	KeyContractVendorLocationCurrency = "error.contract_vendor_location_currency"
	// KeyContractVendorLocationUnknown - склада нет в БД.
	KeyContractVendorLocationUnknown = "error.contract_vendor_location_unknown"
	// KeyContractVendorLocationRequired - склад не выбран, а в строках есть товар.
	KeyContractVendorLocationRequired = "error.contract_vendor_location_required"
	// KeyContractVendorLineItemRequired - номенклатура строки не выбрана.
	KeyContractVendorLineItemRequired = "error.contract_vendor_line_item_required"
	// KeyContractVendorLineItemUnknown - номенклатуры строки нет в БД.
	KeyContractVendorLineItemUnknown = "error.contract_vendor_line_item_unknown"
	// KeyContractVendorLineQtyInvalid - количество строки отрицательно.
	KeyContractVendorLineQtyInvalid = "error.contract_vendor_line_qty_invalid"
	// KeyContractVendorLineAmountInvalid - сумма строки отрицательна (или сумма строк переполняется).
	KeyContractVendorLineAmountInvalid = "error.contract_vendor_line_amount_invalid"
	// KeyContractVendorLineExpensedService - услуга с признаком «сразу в расход».
	KeyContractVendorLineExpensedService = "error.contract_vendor_line_expensed_service"
	// KeyContractVendorLinesRequired - в поставке нет строки с суммой больше нуля.
	KeyContractVendorLinesRequired = "error.contract_vendor_lines_required"
	// KeyContractVendorAmountInvalid - сумма оплаты поставки отрицательна.
	KeyContractVendorAmountInvalid = "error.contract_vendor_amount_invalid"
	// KeyContractVendorAccountSameAsBalance - счет совпадает со счетом баланса договора.
	KeyContractVendorAccountSameAsBalance = "error.contract_vendor_account_same_as_balance"
	// KeyContractVendorBalanceNotZero - баланс договора не равен нулю: закрыть нельзя.
	KeyContractVendorBalanceNotZero = "error.contract_vendor_balance_not_zero"
	// KeyContractNotVendorOperation - операция не операция договора с поставщиком (поставка, платеж, возврат).
	KeyContractNotVendorOperation = "error.contract_not_vendor_operation"

	paramBalance = "balance"
)

// ContractVendorLine - строка шаблона или поставки договора с поставщиком. Qty - в минимальных единицах единицы
// измерения номенклатуры, Amount - в минимальных единицах валюты договора; Expensed - товар сразу списывается в расход
// (у услуги всегда false).
type ContractVendorLine struct {
	ID       int64
	Item     LineItem
	Qty      Quantity
	Amount   Amount
	Expensed bool
}

// IsService сообщает, что строка - услуга: остатка у нее нет, ее сумма идет на счет издержек.
func (l ContractVendorLine) IsService() bool { return l.Item.Type.ID == ItemTypeService }

// Input возвращает строку как значения ввода.
func (l ContractVendorLine) Input() ContractVendorLineInput {
	return ContractVendorLineInput{ItemID: l.Item.ID, Qty: l.Qty, Amount: l.Amount, Expensed: l.Expensed}
}

// ContractVendorLineInput - значения строки шаблона или поставки при сохранении: номенклатура обязательна, количество
// и сумма не меньше 0, у услуги нет признака «сразу в расход».
type ContractVendorLineInput struct {
	ItemID   ItemID
	Qty      Quantity
	Amount   Amount
	Expensed bool
}

// ContractVendor - реквизиты договора вида «С поставщиком» (contract_vendor). Счета вместе с валютой (в валюте
// договора).
type ContractVendor struct {
	// BalanceAccount - счет баланса (расчеты с поставщиком): не меняется, когда он заблокирован
	// (Contract.VendorBalanceAccountLocked).
	BalanceAccount InventAccount
	// ExpenseAccount - счет издержек: расходы услуг и товаров «сразу в расход», счет расхода прочего платежа по
	// умолчанию.
	ExpenseAccount InventAccount
	// Location - склад получения по умолчанию; нулевой ID - не задан.
	Location LocationRef
	// Template - шаблон строк поставки по порядку ввода.
	Template []ContractVendorLine
}

// AmountSum возвращает ожидаемые затраты одной поставки - сумму строк шаблона (переполнение при сохранении
// запрещено, поэтому ошибки здесь нет).
func (v ContractVendor) AmountSum() Amount {
	sum, _ := vendorLinesSum(v.Template)
	return sum
}

// ContractVendorInput - значения реквизитов договора с поставщиком при сохранении договора.
type ContractVendorInput struct {
	BalanceAccountID AccountID
	ExpenseAccountID AccountID
	// LocationID - склад получения по умолчанию; 0 - не задан.
	LocationID LocationID
	Template   []ContractVendorLineInput
}

// ContractVendorTerms - условия договора с поставщиком, меняемые изменением условий: все реквизиты, кроме счета баланса.
type ContractVendorTerms struct {
	ExpenseAccount InventAccount
	Location       LocationRef
	Template       []ContractVendorLine
}

// ContractVendorTermsInput - новые условия договора с поставщиком при сохранении изменения условий.
type ContractVendorTermsInput struct {
	ExpenseAccountID AccountID
	LocationID       LocationID
	Template         []ContractVendorLineInput
}

// same сообщает, что новые условия t и u совпадают.
func (t ContractVendorTermsInput) same(u ContractVendorTermsInput) bool {
	return t.ExpenseAccountID == u.ExpenseAccountID && t.LocationID == u.LocationID && slices.Equal(t.Template, u.Template)
}

// ContractVendorDeliveryInput - значения поставки при создании и изменении; строки заменяют прежние целиком.
// ContractID нужен только при создании. Нулевой DateTime заменяется текущим моментом. LocationID - склад получения
// (обязателен, если в строках есть товар); AccountID - счет оплаты (обязателен при Amount > 0); Amount - сумма оплаты,
// не меньше 0 (0 - отложенная оплата).
type ContractVendorDeliveryInput struct {
	ContractID ContractID
	DateTime   int64
	Note       string
	LocationID LocationID
	AccountID  AccountID
	Amount     Amount
	Lines      []ContractVendorLineInput
}

// ContractVendorPaymentInput - значения платежа поставщику или возврата средств от него при создании и изменении.
// ContractID и Operation (payment или refund) нужны только при создании. Нулевой DateTime заменяется текущим моментом.
// Amount - больше нуля; AccountID - обязателен (счет-источник платежа или счет зачисления возврата).
type ContractVendorPaymentInput struct {
	ContractID ContractID
	Operation  ContractOperationID
	DateTime   int64
	Note       string
	AccountID  AccountID
	Amount     Amount
}

// VendorDefaults - значения по умолчанию новых операций договора с поставщиком: счет оплаты последней по дате поставки
// (с заданным счетом) или платежа (нулевой ID - таких нет), долг (сумма платежа по умолчанию) и аванс (сумма возврата
// по умолчанию).
type VendorDefaults struct {
	PaymentAccount InventAccount
	Debt, Advance  Amount
}

// VendorDefaultsOf возвращает долг и аванс договора с поставщиком c по его балансу: отрицательный баланс - долг,
// положительный - аванс.
func VendorDefaultsOf(c Contract, payment InventAccount) VendorDefaults {
	d := VendorDefaults{PaymentAccount: payment}
	switch {
	case c.Balance < 0:
		d.Debt = -c.Balance
	case c.Balance > 0:
		d.Advance = c.Balance
	}
	return d
}

// IsVendorPayment сообщает, что операция - платеж или возврат средств (операции договора с поставщиком с одной суммой).
func (o ContractOperationID) IsVendorPayment() bool {
	return o == ContractOpPayment || o == ContractOpRefund
}

// Remindable сообщает, что операцию o договора вида k можно планировать правилами напоминаний: операция со строками,
// допустимая для вида; у договора с поставщиком - только поставка (contractKindSpec.remindable).
func (k ContractKindID) Remindable(o ContractOperationID) bool {
	if spec := contractKindOf(k); spec != nil && spec.remindable != nil {
		return spec.remindable(o)
	}
	return o.Plannable() && k.AllowsOperation(o)
}

// vendorLinesSum возвращает сумму строк; переполнение - ошибка.
func vendorLinesSum(lines []ContractVendorLine) (Amount, error) {
	var sum Amount
	for _, l := range lines {
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			return 0, err
		}
	}
	return sum, nil
}

// VendorLineField возвращает путь поля name строки i списка prefix ("lines" или "vendor.template").
func VendorLineField(prefix string, i int, name string) string {
	return prefix + "[" + strconv.Itoa(i) + "]." + name
}

// vendorLinesViolations проверяет строки шаблона или поставки списка prefix, не требующие БД: номенклатура выбрана,
// количество и сумма не отрицательны, сумма строк не переполняется. Возвращает и признак "есть строка с суммой больше
// нуля".
func vendorLinesViolations(prefix string, lines []ContractVendorLineInput) (positive bool, vs []Violation) {
	var sum Amount
	for i, l := range lines {
		if l.ItemID == 0 {
			vs = append(vs, contractViolation(VendorLineField(prefix, i, "item_id"), KeyContractVendorLineItemRequired,
				fmt.Sprintf("line %d item is required", i), nil))
		}
		if l.Qty < 0 {
			vs = append(vs, contractViolation(VendorLineField(prefix, i, "qty"), KeyContractVendorLineQtyInvalid,
				fmt.Sprintf("line %d quantity %d must not be negative", i, l.Qty), nil))
		}
		var err error
		if sum, err = AddAmounts(sum, l.Amount); l.Amount < 0 || err != nil {
			vs = append(vs, contractViolation(VendorLineField(prefix, i, "amount"), KeyContractVendorLineAmountInvalid,
				fmt.Sprintf("line %d amount %d must not be negative and the lines sum must fit the amount range", i, l.Amount), nil))
		}
		positive = positive || l.Amount > 0
	}
	return positive, vs
}

// ContractVendorInputViolations проверяет реквизиты договора с поставщиком, не требующие БД: они обязательны у вида
// «С поставщиком», счета баланса и издержек выбраны, строки шаблона корректны. Существование счетов, склада и
// номенклатуры, их пригодность, вид и валюту проверяет слой БД.
func ContractVendorInputViolations(in ContractInput) []Violation {
	if in.Kind != ContractKindVendor {
		return nil
	}
	if in.Vendor == nil {
		return []Violation{contractViolation(FieldContractVendor, KeyContractVendorRequired, "vendor contract details are required", nil)}
	}
	var vs []Violation
	if in.Vendor.BalanceAccountID == 0 {
		vs = append(vs, ContractVendorBalanceAccountRequired())
	}
	return append(vs, vendorTermsViolations(in.Vendor.ExpenseAccountID, in.Vendor.Template)...)
}

// vendorTermsViolations проверяет счет издержек (выбран) и строки шаблона договора с поставщиком.
func vendorTermsViolations(expense AccountID, template []ContractVendorLineInput) []Violation {
	var vs []Violation
	if expense == 0 {
		vs = append(vs, contractViolation(FieldContractVendorExpenseAccount, KeyContractVendorExpenseAccountRequired,
			"vendor expense account is required", nil))
	}
	_, lineVs := vendorLinesViolations(FieldContractVendorTemplate, template)
	return append(vs, lineVs...)
}

// ContractVendorDeliveryInputViolations проверяет значения поставки, не требующие БД: момент, сумма оплаты не
// отрицательна, счет оплаты выбран при сумме больше нуля, строки корректны и хотя бы у одной сумма больше нуля.
// Номенклатуру, склад и счет проверяет слой БД.
func ContractVendorDeliveryInputViolations(in ContractVendorDeliveryInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, in.DateTime))
	}
	if in.Amount < 0 {
		vs = append(vs, contractViolation(FieldContractAmount, KeyContractVendorAmountInvalid,
			fmt.Sprintf("payment amount %d must not be negative", in.Amount), nil))
	}
	if in.Amount > 0 && in.AccountID == 0 {
		vs = append(vs, ContractAccountRequired())
	}
	positive, lineVs := vendorLinesViolations(FieldContractLines, in.Lines)
	vs = append(vs, lineVs...)
	if !positive {
		vs = append(vs, ContractVendorLinesRequired())
	}
	return vs
}

// ContractVendorPaymentInputViolations проверяет значения платежа или возврата, не требующие БД: момент, сумма больше
// нуля, счет выбран.
func ContractVendorPaymentInputViolations(in ContractVendorPaymentInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, in.DateTime))
	}
	if in.Amount <= 0 {
		vs = append(vs, ContractAmountInvalid(in.Amount))
	}
	if in.AccountID == 0 {
		vs = append(vs, ContractAccountRequired())
	}
	return vs
}

// ContractVendorPaymentLines строит строки платежа (Дт счет баланса / Кт счет account) или возврата (Дт счет account /
// Кт счет баланса) договора с поставщиком v на сумму amount (больше нуля).
func ContractVendorPaymentLines(v ContractVendor, op ContractOperationID, account AccountID, amount Amount) []ContractDepositLine {
	if op == ContractOpRefund {
		return []ContractDepositLine{{account, amount}, {v.BalanceAccount.ID, -amount}}
	}
	return []ContractDepositLine{{v.BalanceAccount.ID, amount}, {account, -amount}}
}

// ContractVendorDeliveryPostViolations проверяет поставку b договора c перед разноской: договор открыт, есть строки, при
// оплате выбран счет оплаты, при товаре в строках выбран склад со счетом в валюте договора (location - счет склада,
// нулевой ID - склада нет или у него нет счета).
func ContractVendorDeliveryPostViolations(c Contract, b ContractBatch, location InventAccount) []Violation {
	var vs []Violation
	if c.State.ID != ContractOpen {
		vs = append(vs, ContractNotOpen(c.ID))
	}
	if !slices.ContainsFunc(b.VendorLines, func(l ContractVendorLine) bool { return l.Amount > 0 }) {
		vs = append(vs, ContractVendorLinesRequired())
	}
	if b.Amount > 0 && b.Account.ID == 0 {
		vs = append(vs, ContractAccountRequired())
	}
	if !slices.ContainsFunc(b.VendorLines, func(l ContractVendorLine) bool { return !l.IsService() }) {
		return vs
	}
	return append(vs, VendorLocationViolations(FieldContractLocation, b.Location, location, c.Currency.ID, true)...)
}

// VendorLocationViolations проверяет склад loc со счетом acc (нулевой ID - у склада нет счета) для поля field: склад
// выбран, если он нужен (required - в строках есть товар); у выбранного склада есть счет в валюте договора currency.
func VendorLocationViolations(field string, loc LocationRef, acc InventAccount, currency CurrencyID, required bool) []Violation {
	switch {
	case loc.ID == 0 && required:
		return []Violation{contractViolation(field, KeyContractVendorLocationRequired,
			"a receiving location is required: the lines contain goods", nil)}
	case loc.ID == 0:
		return nil
	case acc.ID == 0:
		return []Violation{LocationAccountRequired(field, loc.Code)}
	case acc.Currency.ID != currency:
		return []Violation{contractViolation(field, KeyContractVendorLocationCurrency,
			fmt.Sprintf("location account currency %s differs from the contract currency %s", acc.Currency.ID, currency),
			map[string]string{paramAccountCurrency: string(acc.Currency.ID), paramContractCurrency: string(currency)})}
	}
	return nil
}

// ContractVendorDeliveryLines строит проводки операции главной книги для разноски поставки b договора c: сначала
// проводки оплаты (строки операции: Дт счет баланса / Кт счет оплаты), затем по строкам - товар: Дт счет склада
// location с номенклатурой, складом и количеством / Кт счет баланса, у товара «сразу в расход» еще Дт счет издержек /
// Кт счет склада с обратным количеством; услуга: Дт счет издержек с номенклатурой и количеством / Кт счет баланса.
// Строка без количества и суммы проводок не дает, нулевые суммы встречных проводок пропускаются. Набор аналитик
// договора ставится во все проводки (у строк оплаты - набор строки, если он сохранен).
func ContractVendorDeliveryLines(c Contract, b ContractBatch, location AccountID) []BatchLineInput {
	lines := ContractDepositLinesForLedger(c, b)
	v := c.Vendor
	add := func(in BatchLineInput) {
		in.AnalyticSetID = c.AnalyticSet.ID
		lines = append(lines, in)
	}
	credit := func(amount Amount) {
		if amount != 0 {
			add(BatchLineInput{AccountID: v.BalanceAccount.ID, Amount: -amount})
		}
	}
	for _, l := range b.VendorLines {
		if l.Qty == 0 && l.Amount == 0 {
			continue
		}
		if l.IsService() {
			add(BatchLineInput{AccountID: v.ExpenseAccount.ID, Amount: l.Amount, ItemID: l.Item.ID, Qty: l.Qty})
			credit(l.Amount)
			continue
		}
		add(BatchLineInput{AccountID: location, Amount: l.Amount, ItemID: l.Item.ID, LocationID: b.Location.ID, Qty: l.Qty})
		credit(l.Amount)
		if l.Expensed {
			if l.Amount != 0 {
				add(BatchLineInput{AccountID: v.ExpenseAccount.ID, Amount: l.Amount})
			}
			add(BatchLineInput{AccountID: location, Amount: -l.Amount, ItemID: l.Item.ID, LocationID: b.Location.ID, Qty: -l.Qty})
		}
	}
	return lines
}

// ContractVendorLinesRequired создает нарушение "в поставке нет строки с суммой больше нуля".
func ContractVendorLinesRequired() Violation {
	return contractViolation(FieldContractLines, KeyContractVendorLinesRequired, "delivery has no line with a positive amount", nil)
}

// ContractVendorLineItemUnknown создает нарушение "номенклатуры строки нет в БД" (field - путь поля номенклатуры).
func ContractVendorLineItemUnknown(field string, id ItemID) Violation {
	return idViolation(field, KeyContractVendorLineItemUnknown, int64(id), fmt.Sprintf("unknown item %d", id))
}

// ContractVendorLineExpensedService создает нарушение "услугу нельзя списать сразу в расход" (field - путь поля признака).
func ContractVendorLineExpensedService(field string, id ItemID) Violation {
	return contractViolation(field, KeyContractVendorLineExpensedService, fmt.Sprintf("service %d cannot be expensed", id),
		idParams(int64(id)))
}

// ContractVendorLocationUnknown создает нарушение "склада нет в БД" (field - путь поля склада).
func ContractVendorLocationUnknown(field string, id LocationID) Violation {
	return idViolation(field, KeyContractVendorLocationUnknown, int64(id), fmt.Sprintf("unknown location %d", id))
}

// ContractVendorBalanceAccountRequired создает нарушение "счет баланса не выбран".
func ContractVendorBalanceAccountRequired() Violation {
	return contractViolation(FieldContractVendorBalanceAccount, KeyContractVendorBalanceAccountRequired,
		"vendor balance account is required", nil)
}

// ContractVendorBalanceAccountKindInvalid создает предупреждение "счет баланса не из разделов «Активы» и «Обязательства»".
func ContractVendorBalanceAccountKindInvalid(id AccountID) Violation {
	return idViolation(FieldContractVendorBalanceAccount, KeyContractVendorBalanceAccountKind, int64(id),
		fmt.Sprintf("vendor balance account %d is not an assets or liabilities account", id))
}

// ContractVendorExpenseAccountKindInvalid создает предупреждение "счет издержек не из раздела «Издержки»".
func ContractVendorExpenseAccountKindInvalid(id AccountID) Violation {
	return idViolation(FieldContractVendorExpenseAccount, KeyContractVendorExpenseAccountKind, int64(id),
		fmt.Sprintf("vendor expense account %d is not an expenses account", id))
}

// ContractAccountSameAsVendorBalance создает нарушение "счет совпадает со счетом баланса договора" для поля field.
func ContractAccountSameAsVendorBalance(field string, id AccountID) Violation {
	return idViolation(field, KeyContractVendorAccountSameAsBalance, int64(id),
		fmt.Sprintf("account %d is the balance account of the contract", id))
}

// ContractNotVendorOperation создает нарушение "операция не операция договора с поставщиком" (field - поле операции или
// FieldContractID у существующей операции).
func ContractNotVendorOperation(field string, op ContractOperationID) Violation {
	return contractViolation(field, KeyContractNotVendorOperation,
		fmt.Sprintf("operation %q is not a vendor contract operation", op), map[string]string{FieldBatchOperationID: string(op)})
}

// contractVendorBalanceNotZero создает нарушение "баланс договора с поставщиком не равен нулю: закрыть нельзя".
func contractVendorBalanceNotZero(balance Amount) Violation {
	return contractViolation(FieldContractID, KeyContractVendorBalanceNotZero, fmt.Sprintf("vendor contract balance %d is not zero", balance),
		map[string]string{paramBalance: strconv.FormatInt(int64(balance), 10)})
}

// vendorTermsOf возвращает условия договора с поставщиком v (все реквизиты, кроме счета баланса).
func vendorTermsOf(v ContractVendor) *ContractVendorTerms {
	return &ContractVendorTerms{ExpenseAccount: v.ExpenseAccount, Location: v.Location, Template: slices.Clone(v.Template)}
}

// vendorLineInputs возвращает строки как значения ввода.
func vendorLineInputs(lines []ContractVendorLine) []ContractVendorLineInput {
	if len(lines) == 0 {
		return nil
	}
	res := make([]ContractVendorLineInput, len(lines))
	for i, l := range lines {
		res[i] = l.Input()
	}
	return res
}

// VendorBalanceAccountLocked сообщает, что счет баланса договора с поставщиком менять нельзя: у договора есть
// разнесенные операции с проводками или он закрыт.
func (c Contract) VendorBalanceAccountLocked() bool {
	return c.HasPostedLedgerOperations || c.State.ID == ContractClosed
}

// vendorKindSpec - поведение вида «С поставщиком» (см. contractKindSpec).
var vendorKindSpec = contractKindSpec{
	id: ContractKindVendor,
	operations: []ContractLedgerLink{
		{ContractKindVendor, ContractOpDelivery, ContractVendorDelivery},
		{ContractKindVendor, ContractOpPayment, ContractVendorPayment},
		{ContractKindVendor, ContractOpRefund, ContractVendorRefund},
		{ContractKindVendor, ContractOpOtherPayment, ContractOtherPayment},
	},
	remindable: func(o ContractOperationID) bool { return o == ContractOpDelivery },
	has:        func(c Contract) bool { return c.Vendor != nil },
	input: func(c Contract, in *ContractInput) {
		if v := c.Vendor; v != nil {
			in.Vendor = &ContractVendorInput{BalanceAccountID: v.BalanceAccount.ID, ExpenseAccountID: v.ExpenseAccount.ID,
				LocationID: v.Location.ID, Template: vendorLineInputs(v.Template)}
		}
	},
	inputViolations: ContractVendorInputViolations,
	// Баланс договора с поставщиком считается по счету баланса: с разнесенными операциями его менять нельзя.
	lockedFieldViolations: func(cur Contract, in ContractInput) []Violation {
		if cur.Vendor == nil || in.Vendor == nil || !cur.VendorBalanceAccountLocked() {
			return nil
		}
		return balanceAccountLocked(cur.ID, FieldContractVendorBalanceAccount, cur.Vendor.BalanceAccount.ID, in.Vendor.BalanceAccountID)
	},
	lockTerms: func(cur Contract, in ContractInput, lock func(changed bool, field string)) {
		v, c := in.Vendor, cur.Vendor
		if v == nil || c == nil {
			return
		}
		lock(v.BalanceAccountID != c.BalanceAccount.ID && cur.VendorBalanceAccountLocked(), FieldContractVendorBalanceAccount)
		lock(v.ExpenseAccountID != c.ExpenseAccount.ID, FieldContractVendorExpenseAccount)
		lock(v.LocationID != c.Location.ID, FieldContractVendorLocation)
		lock(!slices.Equal(v.Template, vendorLineInputs(c.Template)), FieldContractVendorTemplate)
	},
	withTerms: func(in ContractInput, t ContractTermsInput, res *ContractInput) {
		if v := t.Vendor; v != nil && in.Vendor != nil {
			cp := *in.Vendor
			cp.ExpenseAccountID, cp.LocationID, cp.Template = v.ExpenseAccountID, v.LocationID, slices.Clone(v.Template)
			res.Vendor = &cp
		}
	},
	terms: func(c Contract, t *ContractTerms) {
		if v := c.Vendor; v != nil {
			t.Vendor = vendorTermsOf(*v)
		}
	},
	termsInput: func(t ContractTerms, in *ContractTermsInput) {
		if v := t.Vendor; v != nil {
			in.Vendor = &ContractVendorTermsInput{ExpenseAccountID: v.ExpenseAccount.ID, LocationID: v.Location.ID,
				Template: vendorLineInputs(v.Template)}
		}
	},
	sameTerms: func(a, b ContractTermsInput) bool {
		return (a.Vendor == nil) == (b.Vendor == nil) && (a.Vendor == nil || a.Vendor.same(*b.Vendor))
	},
	completeTerms: func(t, cur ContractTermsInput, res *ContractTermsInput) { res.Vendor = cmp.Or(t.Vendor, cur.Vendor) },
	termsViolations: func(_ Contract, t ContractTermsInput) []Violation {
		if v := t.Vendor; v != nil {
			return vendorTermsViolations(v.ExpenseAccountID, v.Template)
		}
		return nil
	},
	balance: &contractBalanceSpec{
		account: func(c Contract) AccountID { return c.Vendor.BalanceAccount.ID },
		notZero: contractVendorBalanceNotZero,
		sameAs:  ContractAccountSameAsVendorBalance,
	},
	otherPaymentExpense: func(c Contract) AccountID { return c.Vendor.ExpenseAccount.ID },
}
