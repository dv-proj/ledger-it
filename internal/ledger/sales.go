package ledger

import (
	"fmt"
	"slices"
)

// Пути полей и ключи переводов нарушений продажи. Пути строк - "lines[i].xxx" (LineItemField, LineQtyField,
// LineAmountField), i - номер строки в отправленном списке.
const (
	FieldSalesID             = "id"
	FieldSalesDateTime       = "date_time"
	FieldSalesAnalyticSet    = "analytic_set_id"
	FieldSalesLocation       = "location_id"
	FieldSalesAccount        = "account_id"
	FieldSalesLocationAmount = FieldDocLocationAmount
	FieldSalesLines          = "lines"

	KeySalesDateInvalid           = "error.sales_date_invalid"
	KeySalesAnalyticSetUnknown    = "error.sales_analytic_set_unknown"
	KeySalesAnalyticSetRequired   = "error.sales_analytic_set_required"
	KeySalesLocationUnknown       = "error.sales_location_unknown"
	KeySalesLocationRequired      = "error.sales_location_required"
	KeySalesAccountUnknown        = "error.sales_account_unknown"
	KeySalesAccountInvalid        = "error.sales_account_invalid"
	KeySalesAccountRequired       = "error.sales_account_required"
	KeySalesLineAccountRequired   = "error.sales_line_account_required"
	KeySalesItemUnknown           = "error.sales_item_unknown"
	KeySalesPosted                = "error.sales_posted"
	KeySalesAlreadyPosted         = "error.sales_already_posted"
	KeySalesNotPosted             = "error.sales_not_posted"
	KeySalesLinesRequired         = "error.sales_lines_required"
	KeySalesQtyInvalid            = "error.sales_qty_invalid"
	KeySalesQtyRequired           = "error.sales_qty_required"
	KeySalesAmountInvalid         = "error.sales_amount_invalid"
	KeySalesLocationAmountInvalid = "error.sales_location_amount_invalid"
	KeySalesCurrenciesTooMany     = "error.sales_currencies_too_many"
	KeySalesAccountsSame          = "error.sales_accounts_same"
	KeySalesCostAccountRequired   = "error.sales_cost_account_required"

	// ParamSalesField - параметр нарушения разноски: поле продажи, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamSalesField = "sales_field"
)

// SalesID - идентификатор продажи (sales_table.id).
type SalesID int64

// SalesLine - строка продажи. Qty - в минимальных единицах единицы измерения номенклатуры, Amount (выручка) - в
// валюте счета шапки. Счета строки не хранятся: они вычисляются при чтении (см. слой БД) и при разноске.
type SalesLine struct {
	ID     int64
	Item   LineItem
	Qty    Quantity
	Amount Amount
	// Account - счет дохода группы, подобранный по валюте ExpensePrefer (кредит); нулевой ID - не найден. IncomeBase -
	// действующий счет дохода группы, из которого он подобран (нулевой ID - не задан).
	Account, IncomeBase InventAccount
	// Cost - себестоимость товара в валюте счета склада: вычисляется разноской (средняя по остатку склада), до
	// разноски и у услуги 0.
	Cost Amount
	// Lots - части себестоимости по партиям FIFO (вычисляет разноска; сумма их Amount равна Cost); пусто - средняя:
	// одна проводка списания на Cost.
	Lots []LotPart
	// StockAccount - счет склада (у товара); нулевой ID - у услуги и если у склада нет счета.
	StockAccount InventAccount
	// CostAccount - счет себестоимости группы, подобранный по валюте CostPrefer (у товара); нулевой ID - не найден.
	// CostBase - действующий счет себестоимости группы (нулевой ID - не задан).
	CostAccount, CostBase InventAccount
}

// IsService сообщает, что строка - услуга: остатка у нее нет.
func (l SalesLine) IsService() bool { return l.Item.Type.ID == ItemTypeService }

// costParts возвращает части списания строки: части по партиям FIFO или одна часть без партии на Cost (средняя).
func (l SalesLine) costParts() []LotPart {
	if len(l.Lots) > 0 {
		return l.Lots
	}
	return []LotPart{{Qty: l.Qty, Amount: l.Cost}}
}

// hasCostEntry сообщает, что у строки есть проводки себестоимости: товар с количеством или себестоимостью.
func (l SalesLine) hasCostEntry() bool { return !l.IsService() && (l.Cost > 0 || l.Qty > 0) }

// SalesTable - продажа (документ) со строками по порядку ввода (id). Счет шапки Account - дебет (откуда получаем, кто
// должен); Location - склад, с которого списываются товары.
type SalesTable struct {
	ID       SalesID
	DateTime int64
	Note     string
	// AnalyticSet - покупатель; нулевой ID - не задан.
	AnalyticSet AnalyticSetRef
	// Location - склад; нулевой ID - не выбран.
	Location LocationRef
	// LocationAccount - счет склада с валютой W; нулевой ID - склад не выбран или у него нет счета.
	LocationAccount InventAccount
	// Account - счет расчетов шапки вместе с валютой H (валюта выручки); нулевой ID - не выбран.
	Account InventAccount
	// AmountSum - сумма выручки строк в минимальных единицах валюты счета шапки (вычисляется).
	AmountSum Amount
	// LocationAmount - сумма документа в валюте счета склада; при одной валюте шапки и склада равна AmountSum.
	LocationAmount Amount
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

// IncomePrefer возвращает порядок валют подбора счетов дохода строк: валюта шапки, затем склада.
func (t SalesTable) IncomePrefer() []CurrencyID {
	return ExpensePrefer(t.Account.Currency.ID, t.LocationAccount.Currency.ID)
}

// CostPrefer возвращает порядок валют подбора счетов себестоимости строк: валюта склада, затем шапки.
func (t SalesTable) CostPrefer() []CurrencyID {
	return CostPrefer(t.Account.Currency.ID, t.LocationAccount.Currency.ID)
}

// SalesFilter - фильтр списка продаж; нулевые значения - без ограничения.
type SalesFilter struct {
	// DateFrom и DateTo - границы date_time включительно (YYYYMMDDhhmmss).
	DateFrom, DateTo int64
	// AnalyticSet - фильтр по набору аналитик продажи: набор со значениями фильтра или их потомками (другие аналитики
	// набора не мешают); 0 - любой.
	AnalyticSet AnalyticSetID
	// Location - склад.
	Location LocationID
	Posted   PostedFilter
	// Number - подстрока номера (id) документа; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// SalesLineInput - значения строки при сохранении: номенклатура, количество и выручка в валюте счета шапки.
type SalesLineInput struct {
	ItemID ItemID
	Qty    Quantity
	Amount Amount
}

// SalesInput - значения продажи при создании и изменении; строки заменяют прежние целиком. Нулевой DateTime
// заменяется текущим моментом. Пустой счет шапки (0) остается пустым (его отсутствие сообщает разноска).
type SalesInput struct {
	DateTime      int64
	Note          string
	AnalyticSetID AnalyticSetID
	LocationID    LocationID
	AccountID     AccountID
	// LocationAmount учитывается только при разных валютах счета шапки и счета склада (иначе равна сумме выручки).
	LocationAmount Amount
	Lines          []SalesLineInput
}

// LineAmounts возвращает выручку строк по порядку.
func (in SalesInput) LineAmounts() []Amount {
	res := make([]Amount, len(in.Lines))
	for i, l := range in.Lines {
		res[i] = l.Amount
	}
	return res
}

// SalesInputViolations проверяет значения продажи, не требующие БД: дату, суммы и количества (то, что иначе отклонили
// бы ограничения БД). Существование справочников и пригодность счетов проверяет слой БД.
func SalesInputViolations(in SalesInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, SalesDateInvalid(in.DateTime))
	}
	if in.LocationAmount < 0 {
		vs = append(vs, SalesAmountInvalid(FieldSalesLocationAmount, in.LocationAmount))
	}
	for i, l := range in.Lines {
		if l.Qty < 0 {
			vs = append(vs, SalesQtyInvalid(i, l.Qty))
		}
		if l.Amount < 0 {
			vs = append(vs, SalesAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	if len(vs) == 0 {
		if _, err := SumAmounts(in.LineAmounts()); err != nil {
			vs = append(vs, SalesAmountInvalid(FieldSalesLines, 0))
		}
	}
	return vs
}

// StockBalance - остаток номенклатуры на складе: количество и сумма в валюте счета склада.
type StockBalance struct {
	Qty    Quantity
	Amount Amount
}

// AverageStockCost возвращает себестоимость qty единиц по средней остатка s: s.Amount * qty / s.Qty с округлением от
// нуля при .5; при списании всего остатка - вся его сумма. Остатка нет (s.Qty <= 0) или qty <= 0 - 0.
func AverageStockCost(s StockBalance, qty Quantity) (Amount, error) {
	switch {
	case qty <= 0 || s.Qty <= 0:
		return 0, nil
	case qty == s.Qty:
		return s.Amount, nil
	}
	cost, _, err := ConvertByRate(s.Amount, Amount(s.Qty), Amount(qty))
	return cost, err
}

// SalesCosts вычисляет себестоимость строк продажи по остаткам склада stocks (по номенклатуре): у товара - средняя
// по остатку (AverageStockCost), строки одной номенклатуры списывают остаток по очереди (остаток уменьшается на
// количество и себестоимость предыдущих строк); у услуги - 0.
func SalesCosts(lines []SalesLine, stocks map[ItemID]StockBalance) ([]Amount, error) {
	left := make(map[ItemID]StockBalance, len(stocks))
	for k, v := range stocks {
		left[k] = v
	}
	res := make([]Amount, len(lines))
	for i, l := range lines {
		if l.IsService() {
			continue
		}
		s := left[l.Item.ID]
		cost, err := AverageStockCost(s, l.Qty)
		if err != nil {
			return nil, err
		}
		res[i] = cost
		left[l.Item.ID] = StockBalance{Qty: s.Qty - l.Qty, Amount: s.Amount - cost}
	}
	return res, nil
}

// SalesPostPlan - итог проверки разноски: суммы шапки (приведенные к правилам) и проводки операции главной книги.
type SalesPostPlan struct {
	// HeaderCurrency и LocationCurrency - валюты счета шапки H и счета склада W (пусто - склада или счета нет).
	HeaderCurrency, LocationCurrency CurrencyID
	// AmountSum - сумма выручки; LocationAmount - сумма в W (при одной валюте - AmountSum).
	AmountSum, LocationAmount Amount
	// Trading - в проводках есть пара торговых проводок (нужны торговые счета валют H и W).
	Trading     bool
	entries     []docEntry
	analyticSet AnalyticSetID
}

// SalesPostViolations проверяет продажу перед разноской и строит ее проводки; себестоимость строк (Cost) уже
// вычислена. Правила: есть строки; выбраны покупатель, счет шапки, склад (если есть товар) и у склада есть счет; у
// товара с выручкой есть количество; подобраны счет дохода группы и (у товара) счет себестоимости группы (нет счета
// группы или субсчета нужной валюты - нарушение); сумма выручки и сумма в валюте склада обе нулевые или обе
// положительные (и ненулевые, если себестоимость пересчитывается по курсу документа); в проводках не больше двух
// валют; счет шапки не равен счету дохода. Возвращает план и все найденные нарушения. Достаточность остатка проверяет
// проведение.
func SalesPostViolations(t SalesTable) (SalesPostPlan, []Violation) {
	h, w := t.Account.Currency.ID, t.LocationAccount.Currency.ID
	plan := SalesPostPlan{HeaderCurrency: h, LocationCurrency: w, analyticSet: t.AnalyticSet.ID}
	var vs []Violation
	if len(t.Lines) == 0 {
		vs = append(vs, SalesLinesRequired())
	}
	if t.AnalyticSet.ID == 0 {
		vs = append(vs, SalesAnalyticSetRequired())
	}
	goods := t.hasGoods()
	switch {
	case t.Location.ID == 0 && goods:
		// Склад нужен, только если есть строка-товар: у услуги остатка нет.
		vs = append(vs, SalesLocationRequired())
	case t.Location.ID != 0 && goods && t.LocationAccount.ID == 0:
		vs = append(vs, LocationAccountRequired(FieldSalesLocation, t.Location.Code))
	}
	if t.Account.ID == 0 {
		vs = append(vs, SalesAccountRequired())
	}
	income, cost := t.IncomePrefer(), t.CostPrefer()
	amounts := make([]Amount, len(t.Lines))
	for i, l := range t.Lines {
		vs = append(vs, salesLineViolations(i, l, income, cost)...)
		amounts[i] = l.Amount
	}
	sum, err := SumAmounts(amounts)
	if err != nil {
		vs = append(vs, SalesAmountInvalid(FieldSalesLines, 0))
	}
	plan.AmountSum = sum
	plan.LocationAmount = DocLocationAmount(h, w, sum, t.LocationAmount)
	if h != "" && !docSumsValid(plan.AmountSum, plan.LocationAmount) {
		// Без счета шапки (уже нарушение) валюта документа неизвестна: суммы не проверяются.
		vs = append(vs, DocLocationAmountInvalid(KeySalesLocationAmountInvalid, plan.AmountSum, plan.LocationAmount))
	}
	if len(vs) > 0 {
		return plan, vs
	}
	shares, err := docShares(h, w, plan.LocationAmount, amounts)
	if err != nil {
		return plan, []Violation{SalesAmountInvalid(FieldSalesLocationAmount, plan.LocationAmount)}
	}
	entries, ok, err := salesEntries(t, plan, shares)
	switch {
	case err != nil:
		return plan, []Violation{SalesAmountInvalid(FieldSalesLocationAmount, plan.LocationAmount)}
	case !ok:
		return plan, []Violation{DocLocationAmountInvalid(KeySalesLocationAmountInvalid, plan.AmountSum, plan.LocationAmount)}
	}
	if cur := docEntryCurrencies(entries); len(cur) > MaxBatchCurrencies {
		return plan, []Violation{DocCurrenciesTooMany(KeySalesCurrenciesTooMany, cur)}
	}
	for i, l := range t.Lines {
		if l.Account.ID == t.Account.ID {
			vs = append(vs, SalesAccountsSame(i, l.Account.ID))
		}
	}
	if len(vs) > 0 {
		return plan, vs
	}
	if plan.entries, err = docTrading(entries, h, w); err != nil {
		return plan, []Violation{SalesAmountInvalid(FieldSalesLocationAmount, plan.LocationAmount)}
	}
	plan.Trading = len(plan.entries) > len(entries)
	return plan, nil
}

// salesLineViolations проверяет строку i перед разноской; income и cost - валюты подбора счетов дохода и
// себестоимости.
func salesLineViolations(i int, l SalesLine, income, cost []CurrencyID) []Violation {
	var vs []Violation
	if l.Qty < 0 {
		vs = append(vs, SalesQtyInvalid(i, l.Qty))
	}
	if l.Amount < 0 {
		vs = append(vs, SalesAmountInvalid(LineAmountField(i), l.Amount))
	}
	picked := pickedAccount{Base: l.IncomeBase, Account: l.Account}
	if v, bad := picked.violation(i, income, func() Violation { return SalesLineAccountRequired(i) }); bad {
		vs = append(vs, v)
	}
	if l.IsService() {
		return vs
	}
	if l.Qty == 0 && l.Amount > 0 {
		// Выручка за товар без количества недопустима.
		vs = append(vs, SalesQtyRequired(i))
	}
	if l.hasCostEntry() {
		picked = pickedAccount{Base: l.CostBase, Account: l.CostAccount}
		if v, bad := picked.violation(i, cost, func() Violation { return SalesCostAccountRequired(i, l.Item.ID) }); bad {
			vs = append(vs, v)
		}
	}
	return vs
}

// salesEntries строит проводки продажи в порядке: 0 - дебет счета шапки на сумму выручки с покупателем; 1..n - кредит
// счета дохода строки i (1+i; у услуги с номенклатурой и количеством -qty без склада); затем для каждой строки-товара с
// количеством или себестоимостью (в порядке строк) дебет счета себестоимости и кредит счета склада на себестоимость с
// номенклатурой, складом и -qty (у FIFO - такая пара на каждую часть по партиям Lots с партией, количеством и суммой
// части). Доход по счету в валюте склада получает долю location_amount (shares); себестоимость
// по счету в валюте шапки пересчитывается по курсу документа (ok = false - пересчет невозможен: нулевые суммы).
func salesEntries(t SalesTable, p SalesPostPlan, shares []Amount) (_ []docEntry, ok bool, err error) {
	h, w, loc := p.HeaderCurrency, p.LocationCurrency, t.Location.ID
	entries := make([]docEntry, 0, len(t.Lines)+3)
	entries = append(entries, docEntry{kind: docEntryHeader, line: -1, currency: h, BatchLineInput: BatchLineInput{
		AccountID: t.Account.ID, Amount: p.AmountSum, AnalyticSetID: t.AnalyticSet.ID}})
	for i, l := range t.Lines {
		cur := l.Account.Currency.ID
		in := BatchLineInput{AccountID: l.Account.ID, Amount: -docLineAmount(shares, i, cur, w, l.Amount)}
		if l.IsService() {
			// У услуги остатка нет: номенклатура и количество (со знаком кредита) из строки, места хранения нет, остатки
			// не меняются. У товара номенклатура и количество - в проводке списания со склада.
			in.ItemID, in.Qty = l.Item.ID, -l.Qty
		}
		entries = append(entries, docEntry{BatchLineInput: in, currency: cur, kind: docEntryLine, line: i, service: true})
	}
	for i, l := range t.Lines {
		if !l.hasCostEntry() {
			continue
		}
		costCur := l.CostAccount.Currency.ID
		for _, part := range l.costParts() {
			debit := part.Amount
			if costCur != l.StockAccount.Currency.ID {
				// Счет себестоимости в валюте шапки: себестоимость по курсу документа amount_sum / location_amount.
				if debit, ok, err = ConvertByRate(part.Amount, p.LocationAmount, p.AmountSum); err != nil || !ok {
					return nil, ok, err
				}
			}
			entries = append(entries,
				docEntry{BatchLineInput: BatchLineInput{AccountID: l.CostAccount.ID, Amount: debit}, currency: costCur,
					kind: docEntryCost, line: i},
				docEntry{BatchLineInput: BatchLineInput{AccountID: l.StockAccount.ID, Amount: -part.Amount, ItemID: l.Item.ID,
					LocationID: loc, Qty: -part.Qty, LotID: part.Lot}, currency: l.StockAccount.Currency.ID,
					kind: docEntryStockOut, line: i})
		}
	}
	return entries, true, nil
}

// SalesLines возвращает проводки операции главной книги для разноски продажи по плану p (см. salesEntries) и пару
// торговых проводок по счетам acc, если она нужна; набор аналитик продажи ставится во все проводки (итоговую
// аналитику каждой проводки, EntryAnalytics, ставит слой БД).
func SalesLines(p SalesPostPlan, acc DocPostAccounts) []BatchLineInput {
	return docBatchLines(p.entries, acc, p.analyticSet)
}

// SalesFieldOf возвращает поле продажи, которое нужно исправить при нарушении проведения v ее операции (по пути поля
// проводки "lines[k].xxx", k - номер из SalesLines плана p). Пусто, если поле неизвестно.
func SalesFieldOf(v Violation, p SalesPostPlan) string {
	return docFieldOf(v, p.entries, docFields{analyticSet: FieldSalesAnalyticSet, account: FieldSalesAccount,
		location: FieldSalesLocation})
}

// SalesDateInvalid создает нарушение "некорректные дата и время продажи".
func SalesDateInvalid(v int64) Violation {
	return Violation{Field: FieldSalesDateTime, Key: KeySalesDateInvalid,
		Message: fmt.Sprintf("invalid sale date-time %d, want YYYYMMDDhhmmss", v)}
}

// SalesAnalyticSetUnknown создает нарушение "покупателя продажи нет в БД".
func SalesAnalyticSetUnknown(id AnalyticSetID) Violation {
	return idViolation(FieldSalesAnalyticSet, KeySalesAnalyticSetUnknown, int64(id), fmt.Sprintf("unknown analytic set %d", id))
}

// SalesAnalyticSetRequired создает нарушение "покупатель продажи не выбран".
func SalesAnalyticSetRequired() Violation {
	return Violation{Field: FieldSalesAnalyticSet, Key: KeySalesAnalyticSetRequired, Message: "sale analytic set is required"}
}

// SalesLocationUnknown создает нарушение "склада продажи нет в БД".
func SalesLocationUnknown(id LocationID) Violation {
	return idViolation(FieldSalesLocation, KeySalesLocationUnknown, int64(id), fmt.Sprintf("unknown location %d", id))
}

// SalesLocationRequired создает нарушение "склад продажи не выбран".
func SalesLocationRequired() Violation {
	return Violation{Field: FieldSalesLocation, Key: KeySalesLocationRequired, Message: "sale location is required"}
}

// SalesAccountUnknown создает нарушение "счета продажи нет в БД" (field - путь поля счета).
func SalesAccountUnknown(field string, id AccountID) Violation {
	return idViolation(field, KeySalesAccountUnknown, int64(id), fmt.Sprintf("unknown account %d", id))
}

// SalesAccountInvalid создает нарушение "виртуальный или торговый счет в продаже не используется".
func SalesAccountInvalid(field string, id AccountID) Violation {
	return idViolation(field, KeySalesAccountInvalid, int64(id), fmt.Sprintf("account %d is virtual or trading", id))
}

// SalesAccountRequired создает нарушение "счет шапки продажи не выбран".
func SalesAccountRequired() Violation {
	return Violation{Field: FieldSalesAccount, Key: KeySalesAccountRequired, Message: "sale account is required"}
}

// SalesLineAccountRequired создает нарушение "у группы номенклатуры строки нет счета дохода" (i - номер строки).
func SalesLineAccountRequired(i int) Violation {
	return Violation{Field: LineItemField(i), Key: KeySalesLineAccountRequired,
		Message: fmt.Sprintf("the item group of line %d has no income account", i)}
}

// SalesItemUnknown создает нарушение "номенклатуры строки продажи нет в БД" (i - номер строки).
func SalesItemUnknown(i int, id ItemID) Violation {
	return idViolation(LineItemField(i), KeySalesItemUnknown, int64(id), fmt.Sprintf("unknown item %d", id))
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

// SalesQtyRequired создает нарушение "у товара с выручкой нет количества" (i - номер строки).
func SalesQtyRequired(i int) Violation {
	return Violation{Field: LineQtyField(i), Key: KeySalesQtyRequired,
		Message: fmt.Sprintf("line %d has an amount but no quantity", i)}
}

// SalesAmountInvalid создает нарушение "сумма отрицательна или слишком велика" (field - путь поля суммы строки,
// location_amount или lines).
func SalesAmountInvalid(field string, v Amount) Violation {
	return Violation{Field: field, Key: KeySalesAmountInvalid, Message: fmt.Sprintf("amount %d of %s is invalid", v, field)}
}

// SalesAccountsSame создает нарушение "счет шапки равен счету дохода строки при одной валюте" (i - номер строки).
func SalesAccountsSame(i int, id AccountID) Violation {
	return idViolation(LineItemField(i), KeySalesAccountsSame, int64(id),
		fmt.Sprintf("header account %d equals the income account of line %d", id, i))
}

// SalesCostAccountRequired создает нарушение "у группы товара не задан счет себестоимости" (i - номер
// строки).
func SalesCostAccountRequired(i int, item ItemID) Violation {
	return idViolation(LineItemField(i), KeySalesCostAccountRequired, int64(item),
		fmt.Sprintf("the item group of item %d has no cost of sales account", item))
}
