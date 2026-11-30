package ledger

import (
	"fmt"
	"slices"
)

// Пути полей и ключи переводов нарушений закупки. Пути строк - "lines[i].xxx" (LineItemField, LineQtyField,
// LineAmountField), i - номер строки в отправленном списке.
const (
	FieldPurchID             = "id"
	FieldPurchDateTime       = "date_time"
	FieldPurchAnalyticSet    = "analytic_set_id"
	FieldPurchLocation       = "location_id"
	FieldPurchAccount        = "account_id"
	FieldPurchLocationAmount = FieldDocLocationAmount
	FieldPurchLines          = "lines"

	KeyPurchDateInvalid            = "error.purch_date_invalid"
	KeyPurchAnalyticSetUnknown     = "error.purch_analytic_set_unknown"
	KeyPurchAnalyticSetRequired    = "error.purch_analytic_set_required"
	KeyPurchLocationUnknown        = "error.purch_location_unknown"
	KeyPurchLocationRequired       = "error.purch_location_required"
	KeyPurchAccountUnknown         = "error.purch_account_unknown"
	KeyPurchAccountInvalid         = "error.purch_account_invalid"
	KeyPurchAccountRequired        = "error.purch_account_required"
	KeyPurchItemUnknown            = "error.purch_item_unknown"
	KeyPurchPosted                 = "error.purch_posted"
	KeyPurchAlreadyPosted          = "error.purch_already_posted"
	KeyPurchNotPosted              = "error.purch_not_posted"
	KeyPurchLinesRequired          = "error.purch_lines_required"
	KeyPurchQtyInvalid             = "error.purch_qty_invalid"
	KeyPurchQtyRequired            = "error.purch_qty_required"
	KeyPurchAmountInvalid          = "error.purch_amount_invalid"
	KeyPurchLocationAmountInvalid  = "error.purch_location_amount_invalid"
	KeyPurchCurrenciesTooMany      = "error.purch_currencies_too_many"
	KeyPurchAccountsSame           = "error.purch_accounts_same"
	KeyPurchExpenseAccountRequired = "error.purch_expense_account_required"
	KeyPurchLineAnalyticSetUnknown = "error.purch_line_analytic_set_unknown"

	// ParamPurchField - параметр нарушения разноски: поле закупки, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamPurchField = "purch_field"
)

// PurchID - идентификатор закупки (purch_table.id).
type PurchID int64

// PurchLine - строка закупки. Qty - в минимальных единицах единицы измерения номенклатуры, Amount - в валюте счета
// шапки. Счета строки не хранятся: они вычисляются при чтении (см. слой БД) и при разноске.
type PurchLine struct {
	ID     int64
	Item   LineItem
	Qty    Quantity
	Amount Amount
	// Account - счет строки (дебет): у товара - счет склада, у услуги - подобранный счет расходов группы; нулевой ID -
	// не определен.
	Account InventAccount
	// Expensed - признак строки "сразу в расход": при разноске товар строки сразу списывается на счет расходов
	// группы (хранится в строке; у услуги всегда false).
	Expensed bool
	// ExpenseAccount - счет расходов группы, подобранный по валюте ExpensePrefer (у услуги и товара «сразу в расход»);
	// нулевой ID - не найден. ExpenseBase - действующий счет расходов группы, из которого он подобран (нулевой ID - у
	// группы и ее предков не задан).
	ExpenseAccount, ExpenseBase InventAccount
	// AnalyticSet - аналитика строки; нулевой ID - не задана. Проводки строки получают объединение набора шапки и
	// набора строки (MergeAnalyticSets).
	AnalyticSet AnalyticSetRef
}

// IsService сообщает, что строка - услуга: остатка у нее нет.
func (l PurchLine) IsService() bool { return l.Item.Type.ID == ItemTypeService }

// writesOff сообщает, что поступивший товар строки сразу списывается в расход.
func (l PurchLine) writesOff() bool { return !l.IsService() && l.Expensed }

// NeedsExpense сообщает, что строке нужен счет расходов группы: услуга или товар «сразу в расход».
func (l PurchLine) NeedsExpense() bool { return l.IsService() || l.writesOff() }

// PurchTable - закупка (документ) со строками по порядку ввода (id). Счет шапки Account - кредит (чем платим,
// кому должны); Location - склад поступления.
type PurchTable struct {
	ID       PurchID
	DateTime int64
	Note     string
	// AnalyticSet - поставщик; нулевой ID - не задан.
	AnalyticSet AnalyticSetRef
	// Location - склад; нулевой ID - не выбран.
	Location LocationRef
	// LocationAccount - счет склада с валютой W; нулевой ID - склад не выбран или у него нет счета.
	LocationAccount InventAccount
	// Account - счет расчетов шапки вместе с валютой H (валюта сумм строк); нулевой ID - не выбран.
	Account InventAccount
	// AmountSum - сумма строк в минимальных единицах валюты счета шапки (вычисляется).
	AmountSum Amount
	// LocationAmount - сумма документа в валюте счета склада; при одной валюте шапки и склада равна AmountSum.
	LocationAmount Amount
	// BatchID - операция главной книги, созданная разноской; 0 - закупка не разнесена.
	BatchID BatchID
	// Posted - закупка разнесена (BatchID != 0).
	Posted bool
	Lines  []PurchLine
}

// hasGoods сообщает, что в закупке есть строка-товар (не услуга).
func (t PurchTable) hasGoods() bool {
	return slices.ContainsFunc(t.Lines, func(l PurchLine) bool { return !l.IsService() })
}

// ExpensePrefer возвращает порядок валют подбора счетов расходов строк: валюта шапки, затем склада.
func (t PurchTable) ExpensePrefer() []CurrencyID {
	return ExpensePrefer(t.Account.Currency.ID, t.LocationAccount.Currency.ID)
}

// PurchFilter - фильтр списка закупок; нулевые значения - без ограничения.
type PurchFilter struct {
	// DateFrom и DateTo - границы date_time включительно (YYYYMMDDhhmmss).
	DateFrom, DateTo int64
	// AnalyticSet - фильтр по набору аналитик закупки: набор со значениями фильтра или их потомками (другие аналитики
	// набора не мешают); 0 - любой.
	AnalyticSet AnalyticSetID
	// Location - склад.
	Location LocationID
	Posted   PostedFilter
	// Number - подстрока номера (id) документа; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// PurchLineInput - значения строки при сохранении: номенклатура, количество, сумма в валюте счета шапки.
type PurchLineInput struct {
	ItemID ItemID
	Qty    Quantity
	Amount Amount
	// Expensed - товар строки сразу списывается в расход при разноске; у услуги значение игнорируется (false).
	// Интерфейс подставляет начальное значение из PurchItemDefault.ExpenseOnPurchase.
	Expensed bool
	// AnalyticSetID - аналитика строки; 0 - не задана.
	AnalyticSetID AnalyticSetID
}

// PurchInput - значения закупки при создании и изменении; строки заменяют прежние целиком. Нулевой DateTime
// заменяется текущим моментом. Пустой счет шапки (0) остается пустым (его отсутствие сообщает разноска).
type PurchInput struct {
	DateTime      int64
	Note          string
	AnalyticSetID AnalyticSetID
	LocationID    LocationID
	AccountID     AccountID
	// LocationAmount учитывается только при разных валютах счета шапки и счета склада (иначе равна сумме строк).
	LocationAmount Amount
	Lines          []PurchLineInput
}

// LineAmounts возвращает суммы строк по порядку.
func (in PurchInput) LineAmounts() []Amount {
	res := make([]Amount, len(in.Lines))
	for i, l := range in.Lines {
		res[i] = l.Amount
	}
	return res
}

// PurchItemDefault - значения строки по умолчанию для номенклатуры.
type PurchItemDefault struct {
	Item ItemID
	// ExpenseOnPurchase - действующий признак группы номенклатуры "сразу в расход": начальное значение
	// PurchLineInput.Expensed; у услуги и неизвестной номенклатуры - false.
	ExpenseOnPurchase bool
}

// PurchDefaults - значения по умолчанию для ввода закупки.
type PurchDefaults struct {
	// Items - по одному элементу на каждую запрошенную номенклатуру, в порядке запроса.
	Items []PurchItemDefault
}

// PurchInputViolations проверяет значения закупки, не требующие БД: дату, суммы и количества (то, что иначе
// отклонили бы ограничения БД). Существование справочников и пригодность счетов проверяет слой БД.
func PurchInputViolations(in PurchInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, PurchDateInvalid(in.DateTime))
	}
	if in.LocationAmount < 0 {
		vs = append(vs, PurchAmountInvalid(FieldPurchLocationAmount, in.LocationAmount))
	}
	for i, l := range in.Lines {
		if l.Qty < 0 {
			vs = append(vs, PurchQtyInvalid(i, l.Qty))
		}
		if l.Amount < 0 {
			vs = append(vs, PurchAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	if len(vs) == 0 {
		if _, err := SumAmounts(in.LineAmounts()); err != nil {
			vs = append(vs, PurchAmountInvalid(FieldPurchLines, 0))
		}
	}
	return vs
}

// PurchPostPlan - итог проверки разноски: суммы шапки (приведенные к правилам) и проводки операции главной книги.
type PurchPostPlan struct {
	// HeaderCurrency и LocationCurrency - валюты счета шапки H и счета склада W (пусто - склада или счета нет).
	HeaderCurrency, LocationCurrency CurrencyID
	// AmountSum - сумма строк; LocationAmount - сумма в W (при одной валюте - AmountSum).
	AmountSum, LocationAmount Amount
	// Trading - в проводках есть пара торговых проводок (нужны торговые счета валют H и W).
	Trading     bool
	entries     []docEntry
	analyticSet AnalyticSetID
	// lineSets - собственные наборы аналитик строк закупки (нулевой - не задан).
	lineSets []AnalyticSetID
}

// PurchPostViolations проверяет закупку перед разноской и строит ее проводки. Правила: есть строки; выбраны поставщик,
// счет шапки, склад (если есть товар) и у склада есть счет; у товара с суммой есть количество; у услуги и товара
// «сразу в расход» подобран счет расходов группы (нет счета группы или субсчета нужной валюты - нарушение); сумма
// строк и сумма в валюте склада обе нулевые или обе положительные; в проводках не больше двух валют; счет шапки не
// равен счету строки. Нулевые количества и суммы допустимы. Возвращает план и все найденные нарушения.
func PurchPostViolations(t PurchTable) (PurchPostPlan, []Violation) {
	h, w := t.Account.Currency.ID, t.LocationAccount.Currency.ID
	plan := PurchPostPlan{HeaderCurrency: h, LocationCurrency: w, analyticSet: t.AnalyticSet.ID,
		lineSets: PurchLineAnalyticSets(t)}
	vs := purchHeaderViolations(t)
	prefer := t.ExpensePrefer()
	amounts := make([]Amount, len(t.Lines))
	for i, l := range t.Lines {
		vs = append(vs, purchLineViolations(i, l, prefer)...)
		amounts[i] = l.Amount
	}
	sum, err := SumAmounts(amounts)
	if err != nil {
		vs = append(vs, PurchAmountInvalid(FieldPurchLines, 0))
	}
	plan.AmountSum = sum
	plan.LocationAmount = DocLocationAmount(h, w, sum, t.LocationAmount)
	if h != "" && !docSumsValid(plan.AmountSum, plan.LocationAmount) {
		// Без счета шапки (уже нарушение) валюта документа неизвестна: суммы не проверяются.
		vs = append(vs, DocLocationAmountInvalid(KeyPurchLocationAmountInvalid, plan.AmountSum, plan.LocationAmount))
	}
	if len(vs) > 0 {
		return plan, vs
	}
	shares, err := docShares(h, w, plan.LocationAmount, amounts)
	if err != nil {
		return plan, []Violation{PurchAmountInvalid(FieldPurchLocationAmount, plan.LocationAmount)}
	}
	entries := purchEntries(t, plan, shares)
	if cur := docEntryCurrencies(entries); len(cur) > MaxBatchCurrencies {
		return plan, []Violation{DocCurrenciesTooMany(KeyPurchCurrenciesTooMany, cur)}
	}
	if vs = purchSameAccountViolations(t); len(vs) > 0 {
		return plan, vs
	}
	if plan.entries, err = docTrading(entries, h, w); err != nil {
		return plan, []Violation{PurchAmountInvalid(FieldPurchLocationAmount, plan.LocationAmount)}
	}
	plan.Trading = len(plan.entries) > len(entries)
	return plan, nil
}

// purchHeaderViolations проверяет шапку закупки перед разноской: строки, поставщик, склад (если есть товар) и его
// счет, счет шапки.
func purchHeaderViolations(t PurchTable) []Violation {
	var vs []Violation
	if len(t.Lines) == 0 {
		vs = append(vs, PurchLinesRequired())
	}
	if t.AnalyticSet.ID == 0 {
		vs = append(vs, PurchAnalyticSetRequired())
	}
	goods := t.hasGoods()
	switch {
	case t.Location.ID == 0 && goods:
		// Склад нужен, только если есть строка-товар: у услуги остатка нет.
		vs = append(vs, PurchLocationRequired())
	case t.Location.ID != 0 && goods && t.LocationAccount.ID == 0:
		vs = append(vs, LocationAccountRequired(FieldPurchLocation, t.Location.Code))
	}
	if t.Account.ID == 0 {
		vs = append(vs, PurchAccountRequired())
	}
	return vs
}

// purchSameAccountViolations возвращает нарушения "счет строки равен счету шапки": у товара - на поле склада, у услуги
// - на поле номенклатуры строки.
func purchSameAccountViolations(t PurchTable) []Violation {
	var vs []Violation
	for i, l := range t.Lines {
		if l.Account.ID == t.Account.ID {
			field := LineItemField(i)
			if !l.IsService() {
				field = FieldPurchLocation
			}
			vs = append(vs, PurchAccountsSame(field, l.Account.ID))
		}
	}
	return vs
}

// purchLineViolations проверяет строку i перед разноской; prefer - валюты подбора счета расходов.
func purchLineViolations(i int, l PurchLine, prefer []CurrencyID) []Violation {
	var vs []Violation
	if l.Qty < 0 {
		vs = append(vs, PurchQtyInvalid(i, l.Qty))
	}
	if l.Amount < 0 {
		vs = append(vs, PurchAmountInvalid(LineAmountField(i), l.Amount))
	}
	if !l.IsService() && l.Qty == 0 && l.Amount > 0 {
		// Сумма остатка без количества недопустима.
		vs = append(vs, PurchQtyRequired(i))
	}
	if l.NeedsExpense() {
		picked := pickedAccount{Base: l.ExpenseBase, Account: l.ExpenseAccount}
		if v, bad := picked.violation(i, prefer, func() Violation { return PurchExpenseAccountRequired(i, l.Item.ID) }); bad {
			vs = append(vs, v)
		}
	}
	return vs
}

// purchEntries строит проводки закупки в порядке: 0 - кредит счета шапки на сумму строк с поставщиком; 1..n - дебет
// счета строки i (1+i): у товара счета склада с номенклатурой, складом и количеством, у услуги счета расходов с
// номенклатурой и количеством без склада; затем для каждой строки «сразу в расход» (в порядке строк) дебет счета
// расходов и кредит счета склада с -qty. Проводка по счету в валюте склада получает долю location_amount (shares).
func purchEntries(t PurchTable, p PurchPostPlan, shares []Amount) []docEntry {
	h, w, loc := p.HeaderCurrency, p.LocationCurrency, t.Location.ID
	entries := make([]docEntry, 0, len(t.Lines)+3)
	entries = append(entries, docEntry{kind: docEntryHeader, line: -1, currency: h, BatchLineInput: BatchLineInput{
		AccountID: t.Account.ID, Amount: -p.AmountSum, AnalyticSetID: t.AnalyticSet.ID}})
	for i, l := range t.Lines {
		cur := l.Account.Currency.ID
		in := BatchLineInput{AccountID: l.Account.ID, Amount: docLineAmount(shares, i, cur, w, l.Amount), ItemID: l.Item.ID, Qty: l.Qty}
		if !l.IsService() {
			in.LocationID = loc
		}
		entries = append(entries, docEntry{BatchLineInput: in, currency: cur, kind: docEntryLine, line: i, service: l.IsService()})
	}
	for i, l := range t.Lines {
		if !l.writesOff() {
			continue
		}
		exp, stock := l.ExpenseAccount.Currency.ID, l.Account.Currency.ID
		stockAmount := docLineAmount(shares, i, stock, w, l.Amount)
		entries = append(entries,
			docEntry{BatchLineInput: BatchLineInput{AccountID: l.ExpenseAccount.ID, Amount: docLineAmount(shares, i, exp, w, l.Amount)},
				currency: exp, kind: docEntryExpense, line: i},
			docEntry{BatchLineInput: BatchLineInput{AccountID: l.Account.ID, Amount: -stockAmount, ItemID: l.Item.ID, LocationID: loc,
				Qty: -l.Qty}, currency: stock, kind: docEntryStockOut, line: i})
	}
	return entries
}

// PurchLineAnalyticSets возвращает собственные наборы аналитик строк закупки t по порядку (0 - не задан).
func PurchLineAnalyticSets(t PurchTable) []AnalyticSetID {
	res := make([]AnalyticSetID, len(t.Lines))
	for i, l := range t.Lines {
		res[i] = l.AnalyticSet.ID
	}
	return res
}

// PurchLines возвращает проводки операции главной книги для разноски закупки по плану p (см. purchEntries) и
// пару торговых проводок по счетам acc, если она нужна. Проводка счета шапки и торговые проводки получают набор
// аналитик закупки, проводки строки i (дебет счета строки, у товара «сразу в расход» еще расходы и списание со
// склада) - lineSets[i]: объединение набора закупки и набора строки (MergeAnalyticSets), по одному на строку.
func PurchLines(p PurchPostPlan, acc DocPostAccounts, lineSets []AnalyticSetID) []BatchLineInput {
	return docBatchLines(p.entries, acc, p.analyticSet, lineSets)
}

// PurchFieldOf возвращает поле закупки, которое нужно исправить при нарушении проведения v ее операции (по пути
// поля проводки "lines[k].xxx", k - номер из PurchLines плана p). Пусто, если поле неизвестно.
func PurchFieldOf(v Violation, p PurchPostPlan) string {
	return docFieldOf(v, p.entries, docFields{analyticSet: FieldPurchAnalyticSet, account: FieldPurchAccount,
		location: FieldPurchLocation, lineSets: p.lineSets})
}

// PurchDateInvalid создает нарушение "некорректные дата и время закупки".
func PurchDateInvalid(v int64) Violation {
	return Violation{Field: FieldPurchDateTime, Key: KeyPurchDateInvalid,
		Message: fmt.Sprintf("invalid purchase date-time %d, want YYYYMMDDhhmmss", v)}
}

// PurchAnalyticSetUnknown создает нарушение "поставщика закупки нет в БД".
func PurchAnalyticSetUnknown(id AnalyticSetID) Violation {
	return idViolation(FieldPurchAnalyticSet, KeyPurchAnalyticSetUnknown, int64(id), fmt.Sprintf("unknown analytic set %d", id))
}

// PurchAnalyticSetRequired создает нарушение "поставщик закупки не выбран".
func PurchAnalyticSetRequired() Violation {
	return Violation{Field: FieldPurchAnalyticSet, Key: KeyPurchAnalyticSetRequired, Message: "purchase analytic set is required"}
}

// PurchLineAnalyticSetUnknown создает нарушение "набора аналитик строки закупки нет в БД" (i - номер строки).
func PurchLineAnalyticSetUnknown(i int, id AnalyticSetID) Violation {
	return idViolation(LineAnalyticSetField(i), KeyPurchLineAnalyticSetUnknown, int64(id),
		fmt.Sprintf("line %d: unknown analytic set %d", i, id))
}

// PurchLocationUnknown создает нарушение "склада закупки нет в БД".
func PurchLocationUnknown(id LocationID) Violation {
	return idViolation(FieldPurchLocation, KeyPurchLocationUnknown, int64(id), fmt.Sprintf("unknown location %d", id))
}

// PurchLocationRequired создает нарушение "склад закупки не выбран".
func PurchLocationRequired() Violation {
	return Violation{Field: FieldPurchLocation, Key: KeyPurchLocationRequired, Message: "purchase location is required"}
}

// PurchAccountUnknown создает нарушение "счета закупки нет в БД" (field - путь поля счета).
func PurchAccountUnknown(field string, id AccountID) Violation {
	return idViolation(field, KeyPurchAccountUnknown, int64(id), fmt.Sprintf("unknown account %d", id))
}

// PurchAccountInvalid создает нарушение "виртуальный или торговый счет в закупке не используется".
func PurchAccountInvalid(field string, id AccountID) Violation {
	return idViolation(field, KeyPurchAccountInvalid, int64(id), fmt.Sprintf("account %d is virtual or trading", id))
}

// PurchAccountRequired создает нарушение "счет шапки закупки не выбран".
func PurchAccountRequired() Violation {
	return Violation{Field: FieldPurchAccount, Key: KeyPurchAccountRequired, Message: "purchase account is required"}
}

// PurchItemUnknown создает нарушение "номенклатуры строки закупки нет в БД" (i - номер строки).
func PurchItemUnknown(i int, id ItemID) Violation {
	return idViolation(LineItemField(i), KeyPurchItemUnknown, int64(id), fmt.Sprintf("unknown item %d", id))
}

// PurchPosted создает нарушение "закупка разнесена, менять и удалять нельзя".
func PurchPosted(id PurchID) Violation {
	return Violation{Field: FieldPurchID, Key: KeyPurchPosted,
		Message: fmt.Sprintf("purchase %d is posted: cancel the posting first", id)}
}

// PurchAlreadyPosted создает нарушение "закупка уже разнесена".
func PurchAlreadyPosted(id PurchID) Violation {
	return Violation{Field: FieldPurchID, Key: KeyPurchAlreadyPosted, Message: fmt.Sprintf("purchase %d is already posted", id)}
}

// PurchNotPosted создает нарушение "закупка не разнесена".
func PurchNotPosted(id PurchID) Violation {
	return Violation{Field: FieldPurchID, Key: KeyPurchNotPosted, Message: fmt.Sprintf("purchase %d is not posted", id)}
}

// PurchLinesRequired создает нарушение "в закупке нет строк".
func PurchLinesRequired() Violation {
	return Violation{Field: FieldPurchLines, Key: KeyPurchLinesRequired, Message: "purchase has no lines"}
}

// PurchQtyInvalid создает нарушение "количество строки отрицательно" (i - номер строки).
func PurchQtyInvalid(i int, v Quantity) Violation {
	return Violation{Field: LineQtyField(i), Key: KeyPurchQtyInvalid, Message: fmt.Sprintf("line %d quantity %d must not be negative", i, v)}
}

// PurchQtyRequired создает нарушение "у товара с ненулевой суммой нет количества" (i - номер строки).
func PurchQtyRequired(i int) Violation {
	return Violation{Field: LineQtyField(i), Key: KeyPurchQtyRequired,
		Message: fmt.Sprintf("line %d has an amount but no quantity", i)}
}

// PurchAmountInvalid создает нарушение "сумма отрицательна или слишком велика" (field - путь поля суммы строки,
// location_amount или lines).
func PurchAmountInvalid(field string, v Amount) Violation {
	return Violation{Field: field, Key: KeyPurchAmountInvalid, Message: fmt.Sprintf("amount %d of %s is invalid", v, field)}
}

// PurchAccountsSame создает нарушение "счет шапки равен счету строки" (field - склад у товара или номенклатура строки у
// услуги).
func PurchAccountsSame(field string, id AccountID) Violation {
	return idViolation(field, KeyPurchAccountsSame, int64(id), fmt.Sprintf("header account %d equals the line account (%s)", id, field))
}

// PurchExpenseAccountRequired создает нарушение "у группы товара «сразу в расход» не задан счет расходов" (i - номер
// строки).
func PurchExpenseAccountRequired(i int, item ItemID) Violation {
	return idViolation(LineItemField(i), KeyPurchExpenseAccountRequired, int64(item),
		fmt.Sprintf("the item group of item %d is expensed on purchase but has no expense account", item))
}
