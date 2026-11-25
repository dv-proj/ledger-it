package ledger

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений продажи. Пути строк - "lines[i].xxx" (LineItemField, LineQtyField,
// LineAmountField, LineAccountField - счет дохода, LineStockAccountField, LineCostField), i - номер строки в
// отправленном списке.
const (
	FieldSalesID           = "id"
	FieldSalesDateTime     = "date_time"
	FieldSalesCounterparty = "counterparty_id"
	FieldSalesLocation     = "location_id"
	FieldSalesAccount      = "account_id"
	FieldSalesAmountSum    = "amount_sum"
	FieldSalesLines        = "lines"

	KeySalesDateInvalid            = "error.sales_date_invalid"
	KeySalesCounterpartyUnknown    = "error.sales_counterparty_unknown"
	KeySalesCounterpartyRequired   = "error.sales_counterparty_required"
	KeySalesLocationUnknown        = "error.sales_location_unknown"
	KeySalesLocationRequired       = "error.sales_location_required"
	KeySalesAccountUnknown         = "error.sales_account_unknown"
	KeySalesAccountInvalid         = "error.sales_account_invalid"
	KeySalesAccountRequired        = "error.sales_account_required"
	KeySalesLineAccountRequired    = "error.sales_line_account_required"
	KeySalesItemUnknown            = "error.sales_item_unknown"
	KeySalesPosted                 = "error.sales_posted"
	KeySalesAlreadyPosted          = "error.sales_already_posted"
	KeySalesNotPosted              = "error.sales_not_posted"
	KeySalesLinesRequired          = "error.sales_lines_required"
	KeySalesQtyInvalid             = "error.sales_qty_invalid"
	KeySalesQtyRequired            = "error.sales_qty_required"
	KeySalesAmountInvalid          = "error.sales_amount_invalid"
	KeySalesCostInvalid            = "error.sales_cost_invalid"
	KeySalesLinesCurrencyMixed     = "error.sales_lines_currency_mixed"
	KeySalesAmountSumRequired      = "error.sales_amount_sum_required"
	KeySalesAccountsSame           = "error.sales_accounts_same"
	KeySalesExpenseAccountRequired = "error.sales_expense_account_required"
	KeySalesServiceStock           = "error.sales_service_stock"
	KeySalesStockAccountRequired   = "error.sales_stock_account_required"

	// ParamSalesField - параметр нарушения разноски: поле продажи, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamSalesField = "sales_field"
)

// LineStockAccountField возвращает путь поля счета остатка строки продажи с номером i.
func LineStockAccountField(i int) string { return "lines[" + strconv.Itoa(i) + "].stock_account_id" }

// LineCostField возвращает путь поля себестоимости строки продажи с номером i.
func LineCostField(i int) string { return "lines[" + strconv.Itoa(i) + "].cost" }

// SalesID - идентификатор продажи (sales_table.id).
type SalesID int64

// SalesLine - строка продажи. Qty - в минимальных единицах единицы измерения номенклатуры, Amount (выручка) - в
// валюте счета дохода строки. Для товара Cost - себестоимость в валюте счета остатка StockAccount, с которого товар
// списывается; у услуги Cost = 0 и счета остатка нет.
type SalesLine struct {
	ID     int64
	Item   LineItem
	Qty    Quantity
	Amount Amount
	// Account - счет дохода строки (кредит).
	Account InventAccount
	Cost    Amount
	// StockAccount - счет остатка (товар); нулевой ID - не задан.
	StockAccount InventAccount
	// ExpenseAccount - действующий счет расходов группы номенклатуры (читается из БД, не вводится); нулевой ID - не
	// задан.
	ExpenseAccount InventAccount
}

// IsService сообщает, что строка - услуга: остатка у нее нет.
func (l SalesLine) IsService() bool { return l.Item.Type.ID == ItemTypeService }

// hasCostEntry сообщает, что у строки есть проводки себестоимости: товар с себестоимостью или количеством.
func (l SalesLine) hasCostEntry() bool { return !l.IsService() && (l.Cost > 0 || l.Qty > 0) }

// SalesTable - продажа (документ) со строками по порядку ввода (id). Счет шапки Account - дебет (откуда получаем, кто
// должен); Location - склад, с которого списываются товары.
type SalesTable struct {
	ID       SalesID
	DateTime int64
	Note     string
	// Counterparty - покупатель; нулевой ID - не задан.
	Counterparty CounterpartyRef
	// Location - склад; нулевой ID - не выбран.
	Location LocationRef
	// Account - счет расчетов шапки вместе с валютой; нулевой ID - не выбран.
	Account InventAccount
	// AmountSum - сумма документа в минимальных единицах валюты счета шапки.
	AmountSum Amount
	// BatchID - операция главной книги, созданная разноской; 0 - продажа не разнесена.
	BatchID BatchID
	// Posted - продажа разнесена (BatchID != 0).
	Posted bool
	Lines  []SalesLine
}

// hasGoods сообщает, что в продаже есть строка-товар (не услуга).
func (t SalesTable) hasGoods() bool {
	return slices.ContainsFunc(t.Lines, func(l SalesLine) bool { return !l.IsService() })
}

// SalesFilter - фильтр списка продаж; нулевые значения - без ограничения.
type SalesFilter struct {
	// DateFrom и DateTo - границы date_time включительно (YYYYMMDDhhmmss).
	DateFrom, DateTo int64
	// Counterparty - покупатель (или любой его подчиненный).
	Counterparty CounterpartyID
	// Location - склад.
	Location LocationID
	Posted   PostedFilter
	// Number - подстрока номера (id) документа; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// SalesLineInput - значения строки при сохранении. AccountID - счет дохода (0 - не задан, на черновике допустимо).
// StockAccountID = 0 у товара - подставить счет остатка по умолчанию; у услуги должен быть 0 (как и Cost).
type SalesLineInput struct {
	ItemID         ItemID
	Qty            Quantity
	Amount         Amount
	Cost           Amount
	AccountID      AccountID
	StockAccountID AccountID
}

// SalesInput - значения продажи при создании и изменении; строки заменяют прежние целиком. Нулевой DateTime
// заменяется текущим моментом. Пустой счет шапки (0) при заданном покупателе подставляется по умолчанию (действующий
// счет списания покупателя).
type SalesInput struct {
	DateTime       int64
	Note           string
	CounterpartyID CounterpartyID
	LocationID     LocationID
	AccountID      AccountID
	// AmountSum учитывается только при разных валютах счета шапки и счетов строк (иначе вычисляется как сумма выручки).
	AmountSum Amount
	Lines     []SalesLineInput
}

// SalesDefaultsItem - запрос значений по умолчанию для строки: номенклатура и количество (для подсказки себестоимости).
type SalesDefaultsItem struct {
	Item ItemID
	Qty  Quantity
}

// SalesItemDefault - значения строки по умолчанию для номенклатуры; нулевой ID счета - не задан. У услуги счета остатка
// и себестоимости нет.
type SalesItemDefault struct {
	Item ItemID
	// IncomeAccount - действующий счет дохода группы номенклатуры (начальное значение счета дохода строки); нулевой
	// ID - у группы и ее предков он не задан.
	IncomeAccount InventAccount
	// StockAccount - единственный счет остатка номенклатуры на складе, иначе счет учета по умолчанию группы.
	StockAccount InventAccount
	// Cost - подсказка себестоимости: средняя себестоимость остатка на счете StockAccount в складе, умноженная на
	// количество (не больше всего остатка); 0, если остатка нет.
	Cost Amount
}

// SalesDefaults - значения по умолчанию для ввода продажи.
type SalesDefaults struct {
	// Account - действующий счет списания покупателя (счет шапки); нулевой ID - не задан.
	Account InventAccount
	// Items - по одному элементу на каждую запрошенную номенклатуру, в порядке запроса.
	Items []SalesItemDefault
}

// SalesInputViolations проверяет значения продажи, не требующие БД: дату, суммы, себестоимость и количества (то, что
// иначе отклонили бы ограничения БД). Существование справочников и пригодность счетов проверяет слой БД.
func SalesInputViolations(in SalesInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, SalesDateInvalid(in.DateTime))
	}
	if in.AmountSum < 0 {
		vs = append(vs, SalesAmountInvalid(FieldSalesAmountSum, in.AmountSum))
	}
	for i, l := range in.Lines {
		if l.Qty < 0 {
			vs = append(vs, SalesQtyInvalid(i, l.Qty))
		}
		if l.Amount < 0 {
			vs = append(vs, SalesAmountInvalid(LineAmountField(i), l.Amount))
		}
		if l.Cost < 0 {
			vs = append(vs, SalesCostInvalid(i, l.Cost))
		}
	}
	return vs
}

// SalesServiceStockViolation возвращает нарушение «у услуги задана себестоимость или счет остатка» для строки i;
// ok = false, если строка не услуга или у нее нет ни себестоимости, ни счета остатка.
func SalesServiceStockViolation(i int, l SalesLine) (Violation, bool) {
	switch {
	case !l.IsService():
		return Violation{}, false
	case l.StockAccount.ID != 0:
		return SalesServiceStock(LineStockAccountField(i), i), true
	case l.Cost != 0:
		return SalesServiceStock(LineCostField(i), i), true
	}
	return Violation{}, false
}

// salesLineAccounts возвращает счета строки, валюта которых должна быть общей для всех строк: счет дохода, у товара
// счет остатка и (если есть проводки себестоимости) счет расходов группы.
func salesLineAccounts(l SalesLine) []InventAccount {
	accounts := []InventAccount{l.Account}
	if !l.IsService() {
		accounts = append(accounts, l.StockAccount)
	}
	if l.hasCostEntry() {
		accounts = append(accounts, l.ExpenseAccount)
	}
	return accounts
}

// salesLineCurrencies возвращает валюты счетов строк по возрастанию кода; ok = false, если у какой-то строки нужный
// счет не задан.
func salesLineCurrencies(lines []SalesLine) (currencies []CurrencyID, ok bool) {
	ok = true
	for _, l := range lines {
		for _, a := range salesLineAccounts(l) {
			switch {
			case a.ID == 0:
				ok = false
			case !slices.Contains(currencies, a.Currency.ID):
				currencies = append(currencies, a.Currency.ID)
			}
		}
	}
	slices.Sort(currencies)
	return currencies, ok
}

// SalesLinesSum возвращает сумму amount (выручки) строк; переполнение - ошибка.
func SalesLinesSum(lines []SalesLine) (Amount, error) {
	var sum Amount
	for _, l := range lines {
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			return 0, err
		}
	}
	return sum, nil
}

// SalesAmountSum возвращает значение amount_sum, которое сохраняется вместе с продажей: при одной валюте счета
// шапки и счетов строк (все счета заданы) - сумма amount (выручки) строк (введенное значение не учитывается), иначе -
// введенное.
func SalesAmountSum(header InventAccount, lines []SalesLine, input Amount) (Amount, error) {
	currencies, ok := salesLineCurrencies(lines)
	if !ok || header.ID == 0 || len(currencies) != 1 || currencies[0] != header.Currency.ID {
		return input, nil
	}
	return SalesLinesSum(lines)
}

// SalesPostPlan - итог проверки разноски: из чего строятся проводки операции главной книги.
type SalesPostPlan struct {
	// SameCurrency - валюта счета шапки и счетов строк совпадает (торговых проводок нет).
	SameCurrency bool
	// HeaderCurrency и LinesCurrency - валюты счета шапки и счетов строк.
	HeaderCurrency, LinesCurrency CurrencyID
	// LinesSum - сумма amount (выручки) строк (в валюте строк).
	LinesSum Amount
	// AmountSum - сумма шапки (в валюте счета шапки): сумма выручки при одной валюте, иначе сохраненное значение.
	AmountSum Amount
}

// SalesPostViolations проверяет продажу перед разноской: есть строки, выбраны покупатель, склад (если есть товар),
// счет шапки и счета дохода строк; у товара - счет остатка и (при себестоимости или количестве) действующий счет
// расходов группы, количество при ненулевой себестоимости; у услуги нет себестоимости и счета остатка; все счета
// строк (дохода, остатка, расходов) в одной валюте; при разных валютах с счетом шапки задан amount_sum (положительный,
// если выручка положительна), при одной валюте счет шапки не равен счету дохода строки. Нулевые количества и суммы
// допустимы. Возвращает план проводок и все найденные нарушения. Достаточность остатка проверяет проведение.
func SalesPostViolations(t SalesTable) (SalesPostPlan, []Violation) {
	var vs []Violation
	if len(t.Lines) == 0 {
		vs = append(vs, SalesLinesRequired())
	}
	if t.Counterparty.ID == 0 {
		vs = append(vs, SalesCounterpartyRequired())
	}
	if t.Location.ID == 0 && t.hasGoods() {
		// Склад нужен, только если есть строка-товар: у услуги остатка нет.
		vs = append(vs, SalesLocationRequired())
	}
	if t.Account.ID == 0 {
		vs = append(vs, SalesAccountRequired())
	}
	var sum Amount
	for i, l := range t.Lines {
		vs = append(vs, salesLineViolations(i, l)...)
		if l.Amount < 0 {
			continue
		}
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			vs = append(vs, SalesAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	plan := SalesPostPlan{HeaderCurrency: t.Account.Currency.ID, LinesSum: sum, AmountSum: t.AmountSum}
	currencies, _ := salesLineCurrencies(t.Lines)
	switch {
	case len(currencies) > 1:
		return plan, append(vs, SalesLinesCurrencyMixed(currencies))
	case len(currencies) == 0 || t.Account.ID == 0:
		return plan, vs
	}
	plan.LinesCurrency = currencies[0]
	if plan.HeaderCurrency != plan.LinesCurrency {
		if t.AmountSum <= 0 && sum > 0 {
			vs = append(vs, SalesAmountSumRequired())
		}
		return plan, vs
	}
	plan.SameCurrency, plan.AmountSum = true, sum
	for i, l := range t.Lines {
		if l.Account.ID == t.Account.ID {
			vs = append(vs, SalesAccountsSame(i, l.Account.ID))
		}
	}
	return plan, vs
}

// salesLineViolations проверяет строку i перед разноской.
func salesLineViolations(i int, l SalesLine) []Violation {
	var vs []Violation
	if l.Account.ID == 0 {
		vs = append(vs, SalesLineAccountRequired(i))
	}
	if l.Qty < 0 {
		vs = append(vs, SalesQtyInvalid(i, l.Qty))
	}
	if l.Amount < 0 {
		vs = append(vs, SalesAmountInvalid(LineAmountField(i), l.Amount))
	}
	if l.Cost < 0 {
		vs = append(vs, SalesCostInvalid(i, l.Cost))
	}
	if l.IsService() {
		if v, ok := SalesServiceStockViolation(i, l); ok {
			vs = append(vs, v)
		}
		return vs
	}
	if l.StockAccount.ID == 0 {
		vs = append(vs, SalesStockAccountRequired(i))
	}
	if l.Qty == 0 && l.Cost > 0 {
		// Себестоимость без количества недопустима.
		vs = append(vs, SalesQtyRequired(i))
	}
	if l.hasCostEntry() && l.ExpenseAccount.ID == 0 {
		vs = append(vs, SalesExpenseAccountRequired(i, l.Item.ID))
	}
	return vs
}

// salesEntryKind - назначение проводки продажи (см. salesEntries).
type salesEntryKind int

const (
	// salesEntryHeader - дебет счета шапки на сумму документа с покупателем.
	salesEntryHeader salesEntryKind = iota
	// salesEntryIncome - кредит счета дохода строки (выручка).
	salesEntryIncome
	// salesEntryExpense - дебет счета расходов группы (себестоимость товара).
	salesEntryExpense
	// salesEntryStockOut - кредит счета остатка (списание товара: номенклатура, склад, -qty).
	salesEntryStockOut
	// salesEntryTradingHeader и salesEntryTradingLines - торговые проводки валют счета шапки и счетов строк.
	salesEntryTradingHeader
	salesEntryTradingLines
)

// salesEntry - проводка продажи с указанием строки продажи, из которой она получена (-1 - у шапки и торговых).
type salesEntry struct {
	BatchLineInput
	kind salesEntryKind
	line int
}

// SalesPostAccounts - счета, нужные для построения проводок разноски продажи (см. SalesLines).
type SalesPostAccounts struct {
	// HeaderTrading и LinesTrading - торговые счета валют счета шапки и счетов строк (нужны только при разных валютах).
	HeaderTrading, LinesTrading AccountID
	// CounterpartyRequired - счета, которые ведутся по контрагентам (действующий признак счета): в проводку дохода по
	// такому счету ставится покупатель.
	CounterpartyRequired map[AccountID]bool
}

// salesEntries строит проводки продажи в порядке: 0 - шапка; 1..n - доход строки i (1+i); затем для каждой строки
// с себестоимостью (в порядке строк) две проводки - дебет счета расходов группы и кредит счета остатка; затем при
// разных валютах пара торговых проводок.
func salesEntries(t SalesTable, p SalesPostPlan, acc SalesPostAccounts) []salesEntry {
	loc := t.Location.ID
	entries := make([]salesEntry, 0, len(t.Lines)+3)
	entries = append(entries, salesEntry{kind: salesEntryHeader, line: -1, BatchLineInput: BatchLineInput{
		AccountID: t.Account.ID, Amount: p.AmountSum, CounterpartyID: t.Counterparty.ID}})
	for i, l := range t.Lines {
		in := BatchLineInput{AccountID: l.Account.ID, Amount: -l.Amount}
		if l.IsService() {
			// У услуги остатка нет: номенклатура и количество (со знаком кредита) из строки, места хранения нет, остатки
			// не меняются. У товара номенклатура и количество - в проводке списания остатка.
			in.ItemID, in.Qty = l.Item.ID, -l.Qty
		}
		if acc.CounterpartyRequired[l.Account.ID] {
			in.CounterpartyID = t.Counterparty.ID
		}
		entries = append(entries, salesEntry{BatchLineInput: in, kind: salesEntryIncome, line: i})
	}
	for i, l := range t.Lines {
		if !l.hasCostEntry() {
			continue
		}
		entries = append(entries,
			salesEntry{BatchLineInput: BatchLineInput{AccountID: l.ExpenseAccount.ID, Amount: l.Cost}, kind: salesEntryExpense, line: i},
			salesEntry{BatchLineInput: BatchLineInput{AccountID: l.StockAccount.ID, Amount: -l.Cost, ItemID: l.Item.ID, LocationID: loc,
				Qty: -l.Qty}, kind: salesEntryStockOut, line: i})
	}
	if !p.SameCurrency {
		entries = append(entries,
			salesEntry{BatchLineInput: BatchLineInput{AccountID: acc.HeaderTrading, Amount: -p.AmountSum}, kind: salesEntryTradingHeader, line: -1},
			salesEntry{BatchLineInput: BatchLineInput{AccountID: acc.LinesTrading, Amount: p.LinesSum}, kind: salesEntryTradingLines, line: -1})
	}
	return entries
}

// SalesLines строит проводки операции главной книги для разноски продажи. Дебет счета шапки на AmountSum с
// покупателем; на каждую строку кредит ее счета дохода на amount (у услуги с номенклатурой и количеством -qty, но без
// склада: остатки не меняются; покупатель - в проводке счета, который ведется по контрагентам); у товара с
// себестоимостью или количеством еще дебет счета расходов группы на cost и кредит счета остатка на -cost с
// номенклатурой, складом и количеством -qty; при разных валютах - кредит торгового счета валюты шапки на AmountSum и
// дебет торгового счета валюты строк на сумму выручки.
func SalesLines(t SalesTable, p SalesPostPlan, acc SalesPostAccounts) []BatchLineInput {
	entries := salesEntries(t, p, acc)
	lines := make([]BatchLineInput, len(entries))
	for i, e := range entries {
		lines[i] = e.BatchLineInput
	}
	return lines
}

// SalesFieldOf возвращает поле продажи, которое нужно исправить при нарушении проведения v ее операции (по пути
// поля проводки "lines[k].xxx", k - номер из SalesLines). Контрагент проводки шапки - покупатель, остальное в ней -
// счет шапки; счет, номенклатура и количество проводки дохода - поля самой строки; у проводки счета расходов группы -
// номенклатура строки (счет расходов задается в группе); у проводки списания остатка номенклатура, количество и место
// хранения - поля строки и склад, счет - счет остатка строки; торговые проводки - счет шапки и строки. Пусто, если
// поле неизвестно.
func SalesFieldOf(v Violation, t SalesTable) string {
	rest, ok := strings.CutPrefix(v.Field, "lines[")
	if !ok {
		return ""
	}
	num, suffix, ok := strings.Cut(rest, "].")
	if !ok {
		return ""
	}
	k, err := strconv.Atoi(num)
	// Раскладка с торговыми проводками (SameCurrency = false): их номера нарушение может содержать.
	entries := salesEntries(t, SalesPostPlan{}, SalesPostAccounts{})
	if err != nil || k < 0 || k >= len(entries) {
		return ""
	}
	e := entries[k]
	switch e.kind {
	case salesEntryHeader:
		if suffix == suffixCounterparty {
			return FieldSalesCounterparty
		}
		return FieldSalesAccount
	case salesEntryExpense:
		return LineItemField(e.line)
	case salesEntryTradingHeader:
		return FieldSalesAccount
	case salesEntryTradingLines:
		return FieldSalesLines
	}
	switch suffix {
	case suffixItem:
		return LineItemField(e.line)
	case suffixQty:
		return LineQtyField(e.line)
	case suffixLocation:
		return FieldSalesLocation
	}
	if e.kind == salesEntryStockOut {
		return LineStockAccountField(e.line)
	}
	return LineAccountField(e.line)
}

// SalesDateInvalid создает нарушение "некорректные дата и время продажи".
func SalesDateInvalid(v int64) Violation {
	return Violation{Field: FieldSalesDateTime, Key: KeySalesDateInvalid,
		Message: fmt.Sprintf("invalid sale date-time %d, want YYYYMMDDhhmmss", v)}
}

// SalesCounterpartyUnknown создает нарушение "покупателя продажи нет в БД".
func SalesCounterpartyUnknown(id CounterpartyID) Violation {
	return Violation{Field: FieldSalesCounterparty, Key: KeySalesCounterpartyUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown counterparty %d", id)}
}

// SalesCounterpartyRequired создает нарушение "покупатель продажи не выбран".
func SalesCounterpartyRequired() Violation {
	return Violation{Field: FieldSalesCounterparty, Key: KeySalesCounterpartyRequired, Message: "sale counterparty is required"}
}

// SalesLocationUnknown создает нарушение "склада продажи нет в БД".
func SalesLocationUnknown(id LocationID) Violation {
	return Violation{Field: FieldSalesLocation, Key: KeySalesLocationUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown location %d", id)}
}

// SalesLocationRequired создает нарушение "склад продажи не выбран".
func SalesLocationRequired() Violation {
	return Violation{Field: FieldSalesLocation, Key: KeySalesLocationRequired, Message: "sale location is required"}
}

// SalesAccountUnknown создает нарушение "счета продажи нет в БД" (field - путь поля счета).
func SalesAccountUnknown(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeySalesAccountUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown account %d", id)}
}

// SalesAccountInvalid создает нарушение "виртуальный или торговый счет в продаже не используется".
func SalesAccountInvalid(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeySalesAccountInvalid, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("account %d is virtual or trading", id)}
}

// SalesAccountRequired создает нарушение "счет шапки продажи не выбран".
func SalesAccountRequired() Violation {
	return Violation{Field: FieldSalesAccount, Key: KeySalesAccountRequired, Message: "sale account is required"}
}

// SalesLineAccountRequired создает нарушение "счет дохода строки продажи не выбран" (i - номер строки).
func SalesLineAccountRequired(i int) Violation {
	return Violation{Field: LineAccountField(i), Key: KeySalesLineAccountRequired,
		Message: fmt.Sprintf("line %d income account is required", i)}
}

// SalesItemUnknown создает нарушение "номенклатуры строки продажи нет в БД" (i - номер строки).
func SalesItemUnknown(i int, id ItemID) Violation {
	return Violation{Field: LineItemField(i), Key: KeySalesItemUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown item %d", id)}
}

// SalesPosted создает нарушение "продажа разнесена, менять и удалять нельзя".
func SalesPosted(id SalesID) Violation {
	return Violation{Field: FieldSalesID, Key: KeySalesPosted,
		Message: fmt.Sprintf("sale %d is posted: cancel the posting first", id)}
}

// SalesAlreadyPosted создает нарушение "продажа уже разнесена".
func SalesAlreadyPosted(id SalesID) Violation {
	return Violation{Field: FieldSalesID, Key: KeySalesAlreadyPosted, Message: fmt.Sprintf("sale %d is already posted", id)}
}

// SalesNotPosted создает нарушение "продажа не разнесена".
func SalesNotPosted(id SalesID) Violation {
	return Violation{Field: FieldSalesID, Key: KeySalesNotPosted, Message: fmt.Sprintf("sale %d is not posted", id)}
}

// SalesLinesRequired создает нарушение "в продаже нет строк".
func SalesLinesRequired() Violation {
	return Violation{Field: FieldSalesLines, Key: KeySalesLinesRequired, Message: "sale has no lines"}
}

// SalesQtyInvalid создает нарушение "количество строки отрицательно" (i - номер строки).
func SalesQtyInvalid(i int, v Quantity) Violation {
	return Violation{Field: LineQtyField(i), Key: KeySalesQtyInvalid, Message: fmt.Sprintf("line %d quantity %d must not be negative", i, v)}
}

// SalesQtyRequired создает нарушение "у товара с ненулевой себестоимостью нет количества" (i - номер строки).
func SalesQtyRequired(i int) Violation {
	return Violation{Field: LineQtyField(i), Key: KeySalesQtyRequired,
		Message: fmt.Sprintf("line %d has a cost but no quantity", i)}
}

// SalesAmountInvalid создает нарушение "сумма отрицательна" (field - путь поля суммы строки или amount_sum).
func SalesAmountInvalid(field string, v Amount) Violation {
	return Violation{Field: field, Key: KeySalesAmountInvalid, Message: fmt.Sprintf("amount %d of %s is invalid", v, field)}
}

// SalesCostInvalid создает нарушение "себестоимость отрицательна" (i - номер строки).
func SalesCostInvalid(i int, v Amount) Violation {
	return Violation{Field: LineCostField(i), Key: KeySalesCostInvalid, Message: fmt.Sprintf("line %d cost %d must not be negative", i, v)}
}

// SalesLinesCurrencyMixed создает нарушение "счета строк в разных валютах".
func SalesLinesCurrencyMixed(currencies []CurrencyID) Violation {
	return Violation{Field: FieldSalesLines, Key: KeySalesLinesCurrencyMixed,
		Params:  map[string]string{paramCurrencies: currencyList(currencies)},
		Message: fmt.Sprintf("line accounts have different currencies %s", currencyList(currencies))}
}

// SalesAmountSumRequired создает нарушение "при разных валютах нужна сумма шапки".
func SalesAmountSumRequired() Violation {
	return Violation{Field: FieldSalesAmountSum, Key: KeySalesAmountSumRequired,
		Message: "amount_sum must be positive when header and line account currencies differ"}
}

// SalesAccountsSame создает нарушение "счет шапки равен счету дохода строки при одной валюте" (i - номер строки).
func SalesAccountsSame(i int, id AccountID) Violation {
	return Violation{Field: LineAccountField(i), Key: KeySalesAccountsSame, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("header account %d equals the income account of line %d", id, i)}
}

// SalesExpenseAccountRequired создает нарушение "у группы товара не задан счет расходов для себестоимости" (i - номер
// строки).
func SalesExpenseAccountRequired(i int, item ItemID) Violation {
	return Violation{Field: LineItemField(i), Key: KeySalesExpenseAccountRequired, Params: inventIDParams(int64(item)),
		Message: fmt.Sprintf("the item group of item %d has no expense account for the cost of sales", item)}
}

// SalesServiceStock создает нарушение "у услуги заданы себестоимость или счет остатка" (field - путь поля, i - номер
// строки).
func SalesServiceStock(field string, i int) Violation {
	return Violation{Field: field, Key: KeySalesServiceStock,
		Message: fmt.Sprintf("line %d is a service: it has no cost and no stock account", i)}
}

// SalesStockAccountRequired создает нарушение "у товара не выбран счет остатка" (i - номер строки).
func SalesStockAccountRequired(i int) Violation {
	return Violation{Field: LineStockAccountField(i), Key: KeySalesStockAccountRequired,
		Message: fmt.Sprintf("line %d stock account is required", i)}
}
