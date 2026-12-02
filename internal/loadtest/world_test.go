//go:build loadtest

package loadtest

import (
	"context"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// denom - делитель валюты БД (USD): суммы в минимальных единицах - центах.
const denom = 100

// worldConfig - параметры мира нагрузочного теста.
type worldConfig struct {
	dbPath database.Path
	seed   int64
	start  time.Time
	wal    bool
	cost   string
}

// accounts - счета плана счетов нагрузочного теста.
type accounts struct {
	checking, wallet, deposit, realEstate, goods, household, garage ledger.AccountID
	card, mortgage, payables                                        ledger.AccountID
	opening                                                         ledger.AccountID
	salary, depositInterest, sales, invGain                         ledger.AccountID
	food, householdExp, cogs, utilities, mobile, internet           ledger.AccountID
	taxes, loanInterest, invLoss                                    ledger.AccountID
	euro, retained                                                  ledger.AccountID
}

// locations - места хранения.
type locations struct {
	main, home, garage ledger.LocationID
}

// product - продукт фиксированного набора: единица измерения, базовая цена за единицу в центах.
type product struct {
	id    ledger.ItemID
	denom int64
	price int64
}

// serviceLine - строка счета за услуги: услуга, делитель ее единицы, диапазон потребления и цены за единицу (в центах).
type serviceLine struct {
	item             ledger.ItemID
	denom            int64
	qtyLo, qtyHi     float64
	priceLo, priceHi float64
}

// vendor - договор с поставщиком услуг: счет приходит раз в месяц в день day.
type vendor struct {
	id    ledger.ContractID
	name  string
	day   int
	lines []serviceLine
}

// world - состояние нагрузочного теста: сервис БД, справочники, договоры и накопленные суммы.
type world struct {
	t    *testing.T
	ctx  context.Context
	svc  *database.Service
	rec  *recorder
	rnd  *rand.Rand
	cfg  worldConfig
	cur  ledger.Currency
	acc  accounts
	loc  locations
	cost ledger.CostMethod

	groupFood, groupHousehold, groupServices ledger.ItemGroupID
	unitPcs                                  ledger.Unit
	products                                 []product
	household                                []product
	shops, buyers                            []ledger.AnalyticSetID
	employer, bank                           ledger.AnalyticSetID
	cpAnalytic                               ledger.AnalyticID

	work, depositC, mortgageC, cardC       ledger.ContractID
	wage, bonus, tax, union                ledger.SalaryAccountID
	vendors                                []vendor
	depositBalance, mortgageDebt, cardOwed int64
	monthStart                             time.Time
	newItemNo                              int
	viewDocs                               map[string]viewDoc
}

// check завершает тест, если подготовка справочников не удалась: ошибка или нарушение.
func check(t *testing.T, what string, vs []ledger.Violation, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("setup %s: %v", what, err)
	}
	if len(vs) > 0 {
		t.Fatalf("setup %s: violation %s (%s): %s", what, vs[0].Key, vs[0].Field, vs[0].Message)
	}
}

// ymd возвращает дату YYYYMMDD момента t.
func ymd(t time.Time) int64 { return int64(t.Year()*10000 + int(t.Month())*100 + t.Day()) }

// dt возвращает момент t в формате YYYYMMDDhhmmss (UTC).
func dt(t time.Time) int64 { return database.FormatDateTime(t) }

// newWorld создает БД и справочники, договоры и начальные остатки. Подготовка не замеряется; ошибка завершает тест.
func newWorld(ctx context.Context, t *testing.T, rec *recorder, cfg worldConfig) *world {
	t.Helper()
	w := &world{t: t, ctx: ctx, rec: rec, rnd: rand.New(rand.NewSource(cfg.seed)), cfg: cfg, svc: database.New(),
		cur: ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: denom}}
	switch cfg.cost {
	case "fifo":
		w.cost = ledger.CostFIFO
	case "average":
		w.cost = ledger.CostAverage
	default:
		t.Fatalf("unknown household cost method %q: want fifo or average", cfg.cost)
	}
	params := database.CreateParams{Title: "Load test", Language: i18n.Default, Currency: w.cur, CodeSeparator: ":",
		DateFormat: "YYYY-MM-DD", TimeFormat: "hh:mm:ss", DecimalSeparator: "."}
	vs, err := w.svc.Create(ctx, cfg.dbPath, params, database.Options{WAL: cfg.wal})
	check(t, "create database", vs, err)
	w.setupAccounts()
	w.setupEuro()
	w.setupCounterparties()
	w.setupItems()
	w.setupContracts()
	w.setupOpening()
	return w
}

// setupAccounts создает счета под корневыми счетами плана по умолчанию.
func (w *world) setupAccounts() {
	all, err := w.svc.ListAccounts(w.ctx)
	check(w.t, "list accounts", nil, err)
	roots := map[ledger.KindID]ledger.AccountID{}
	for _, a := range all {
		if a.ParentID == 0 && !a.IsTrading && roots[a.Kind] == 0 {
			roots[a.Kind] = a.ID
		}
	}
	mk := func(kind ledger.KindID, code, name string, money bool) ledger.AccountID {
		in := ledger.AccountInput{Parent: roots[kind], Code: ledger.AccountCode(code), Name: name, Currency: w.cur.ID}
		if money {
			in.MoneyAccount = ledger.FlagYes
		}
		a, vs, cerr := w.svc.CreateAccount(w.ctx, in)
		check(w.t, "create account "+code, vs, cerr)
		return a.ID
	}
	a := &w.acc
	a.checking = mk(ledger.KindAssets, "checking", "Checking account", true)
	a.wallet = mk(ledger.KindAssets, "wallet", "Wallet", true)
	a.deposit = mk(ledger.KindAssets, "deposit", "Deposit", false)
	a.realEstate = mk(ledger.KindAssets, "realty", "Real estate", false)
	a.goods = mk(ledger.KindAssets, "goods", "Inventory: groceries", false)
	a.household = mk(ledger.KindAssets, "household", "Inventory: household", false)
	a.garage = mk(ledger.KindAssets, "garage", "Inventory: garage", false)
	a.card = mk(ledger.KindLiabilities, "card", "Credit card", false)
	a.mortgage = mk(ledger.KindLiabilities, "mortgage", "Mortgage", false)
	a.payables = mk(ledger.KindLiabilities, "payables", "Payables", false)
	a.opening = mk(ledger.KindEquity, "opening", "Opening balances", false)
	a.salary = mk(ledger.KindIncome, "salary", "Salary", false)
	a.depositInterest = mk(ledger.KindIncome, "depint", "Deposit interest", false)
	a.sales = mk(ledger.KindIncome, "sales", "Sales", false)
	a.invGain = mk(ledger.KindIncome, "invgain", "Inventory surplus", false)
	a.food = mk(ledger.KindExpenses, "food", "Groceries", false)
	a.householdExp = mk(ledger.KindExpenses, "hhexp", "Household goods", false)
	a.cogs = mk(ledger.KindExpenses, "cogs", "Cost of goods sold", false)
	a.utilities = mk(ledger.KindExpenses, "utilities", "Utilities", false)
	a.mobile = mk(ledger.KindExpenses, "mobile", "Mobile", false)
	a.internet = mk(ledger.KindExpenses, "internet", "Internet", false)
	a.taxes = mk(ledger.KindExpenses, "taxes", "Taxes and fees", false)
	a.loanInterest = mk(ledger.KindExpenses, "loanint", "Loan interest", false)
	a.invLoss = mk(ledger.KindExpenses, "invloss", "Inventory shortage", false)
}

// counterparty создает значение аналитики контрагентов и набор из него.
func (w *world) counterparty(analytic ledger.AnalyticID, code, name string) ledger.AnalyticSetID {
	v, vs, err := w.svc.CreateAnalyticValue(w.ctx, ledger.AnalyticValueInput{Analytic: analytic,
		Code: ledger.AnalyticValueCode(code), Name: name})
	check(w.t, "create counterparty "+code, vs, err)
	set, _, vs, err := w.svc.AddAnalyticSet(w.ctx, []ledger.AnalyticPair{{Analytic: analytic, Value: v.ID}})
	check(w.t, "create analytic set "+code, vs, err)
	return set.ID
}

// setupCounterparties создает контрагентов: магазины, покупателей, работодателя и банк.
func (w *world) setupCounterparties() {
	all, err := w.svc.ListAnalytics(w.ctx)
	check(w.t, "list analytics", nil, err)
	var analytic ledger.AnalyticID
	for _, a := range all {
		if a.Code == ledger.CounterpartyAnalyticCode {
			analytic = a.ID
		}
	}
	if analytic == 0 {
		w.t.Fatal("setup: counterparty analytic not found")
	}
	w.cpAnalytic = analytic
	for i := 1; i <= 4; i++ {
		w.shops = append(w.shops, w.counterparty(analytic, fmt.Sprintf("SHOP%d", i), fmt.Sprintf("Shop %d", i)))
	}
	for i := 1; i <= 3; i++ {
		w.buyers = append(w.buyers, w.counterparty(analytic, fmt.Sprintf("BUYER%d", i), fmt.Sprintf("Buyer %d", i)))
	}
	w.employer = w.counterparty(analytic, "EMPLOYER", "Employer")
	w.bank = w.counterparty(analytic, "BANK", "Bank")
}

// unitsByCode возвращает единицы измерения по коду.
func (w *world) unitsByCode() map[string]ledger.Unit {
	units, err := w.svc.ListUnits(w.ctx)
	check(w.t, "list units", nil, err)
	res := map[string]ledger.Unit{}
	for _, u := range units {
		res[u.Code] = u
	}
	return res
}

// setupItems создает единицы, группы, места хранения, продукты и услуги.
func (w *world) setupItems() {
	for _, u := range []ledger.UnitInput{{Code: "kwh", Name: "kWh", Denom: 100}, {Code: "m3", Name: "Cubic meter", Denom: 1000}} {
		_, vs, err := w.svc.CreateUnit(w.ctx, u)
		check(w.t, "create unit "+u.Code, vs, err)
	}
	units := w.unitsByCode()
	w.unitPcs = units["pcs"]

	group := func(in ledger.ItemGroupInput) ledger.ItemGroupID {
		g, vs, err := w.svc.CreateItemGroup(w.ctx, in)
		check(w.t, "create item group "+string(in.Code), vs, err)
		return g.ID
	}
	a := w.acc
	w.groupFood = group(ledger.ItemGroupInput{Code: "FOOD", Name: "Groceries", ExpenseOnPurchase: ledger.ExpenseYes,
		ExpenseAccount: a.food, IncomeAccount: a.sales, CostAccount: a.cogs})
	w.groupHousehold = group(ledger.ItemGroupInput{Code: "HOUSEHOLD", Name: "Household goods", ExpenseOnPurchase: ledger.ExpenseNo,
		ExpenseAccount: a.householdExp, IncomeAccount: a.sales, CostAccount: a.cogs, CostMethod: w.cost})
	w.groupServices = group(ledger.ItemGroupInput{Code: "SERVICES", Name: "Services", ExpenseAccount: a.utilities,
		IncomeAccount: a.sales, CostAccount: a.utilities})

	locs, err := w.svc.ListLocations(w.ctx)
	check(w.t, "list locations", nil, err)
	for _, l := range locs {
		if l.Code == ledger.DefaultLocationCode {
			w.loc.main = l.ID
			_, vs, uerr := w.svc.UpdateLocation(w.ctx, l.ID, ledger.LocationInput{Code: l.Code, Name: l.Name, Account: a.goods})
			check(w.t, "set main location account", vs, uerr)
		}
	}
	mkLoc := func(code, name string, acc ledger.AccountID) ledger.LocationID {
		l, vs, lerr := w.svc.CreateLocation(w.ctx, ledger.LocationInput{Code: code, Name: name, Account: acc})
		check(w.t, "create location "+code, vs, lerr)
		return l.ID
	}
	w.loc.home = mkLoc("HOME", "Home storage", a.household)
	w.loc.garage = mkLoc("GARAGE", "Garage", a.garage)

	// Продукты: фиксированный набор около 100 позиций, поштучные и на вес.
	for i := 1; i <= 100; i++ {
		unit := units["pcs"]
		price := int64(50 + w.rnd.Intn(700))
		if i%5 < 2 {
			unit, price = units["kg"], int64(200+w.rnd.Intn(2300))
		}
		it, vs, cerr := w.svc.CreateItem(w.ctx, ledger.ItemInput{Group: w.groupFood, Name: fmt.Sprintf("Product %03d", i),
			Type: ledger.ItemTypeItem, Unit: unit.ID})
		check(w.t, "create product", vs, cerr)
		w.products = append(w.products, product{id: it.ID, denom: int64(unit.Denom), price: price})
	}
	// Хозтовары: стартовый набор; новые номенклатуры добавляются каждый месяц.
	for i := 0; i < 8; i++ {
		w.newHouseholdItem()
	}
}

// newHouseholdItem создает новую номенклатуру хозтоваров (вне замеров, при подготовке).
func (w *world) newHouseholdItem() {
	it, vs, err := w.svc.CreateItem(w.ctx, w.householdItemInput())
	check(w.t, "create household item", vs, err)
	w.household = append(w.household, product{id: it.ID, denom: int64(w.unitPcs.Denom), price: int64(200 + w.rnd.Intn(6000))})
}

// householdItemInput возвращает значения новой номенклатуры хозтоваров с очередным номером.
func (w *world) householdItemInput() ledger.ItemInput {
	w.newItemNo++
	return ledger.ItemInput{Group: w.groupHousehold, Name: fmt.Sprintf("Household item %03d", w.newItemNo),
		Type: ledger.ItemTypeItem, Unit: w.unitPcs.ID}
}

// setupContracts создает договоры (зарплата, вклад, ипотека, кредитная карта, поставщики услуг) и открывает их;
// даты - до начала первого месяца и после него на несколько лет.
func (w *world) setupContracts() {
	first := w.cfg.start
	startDate := ymd(first.AddDate(0, 0, -5))
	endDate := ymd(first.AddDate(40, 0, 0))
	openAt := time.Date(first.Year(), first.Month(), 1, 9, 0, 0, 0, time.UTC)
	a := w.acc

	create := func(what string, in ledger.ContractInput, rules ...ledger.ContractRemindRuleInput) ledger.ContractID {
		c, vs, err := w.svc.CreateContract(w.ctx, in, false)
		check(w.t, "create contract "+what, vs, err)
		if len(rules) > 0 {
			_, vs, err = w.svc.ReplaceContractRemindRules(w.ctx, c.ID, rules)
			check(w.t, "set remind rules of "+what, vs, err)
		}
		b, vs, err := w.svc.CreateStateOperation(w.ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
			Operation: ledger.ContractOpOpen, DateTime: dt(openAt), Note: "Open " + what})
		check(w.t, "create opening of "+what, vs, err)
		_, vs, err = w.svc.PostContractBatch(w.ctx, b.ID)
		check(w.t, "open contract "+what, vs, err)
		return c.ID
	}
	kind := func(name string, acc ledger.AccountID, dir ledger.SalaryDirection) ledger.SalaryAccountID {
		s, vs, err := w.svc.CreateSalaryAccount(w.ctx, ledger.SalaryAccountInput{Name: name, AccountID: acc, Direction: dir})
		check(w.t, "create salary kind "+name, vs, err)
		return s.ID
	}
	w.wage = kind("Wage", a.salary, ledger.SalaryAccrual)
	w.bonus = kind("Bonus", a.salary, ledger.SalaryAccrual)
	w.tax = kind("Income tax", a.taxes, ledger.SalaryDeduction)
	w.union = kind("Union fee", a.taxes, ledger.SalaryDeduction)

	w.work = create("work", ledger.ContractInput{AnalyticSetID: w.employer, Kind: ledger.ContractKindWork, Currency: w.cur.ID,
		DateStart: startDate, DateEnd: endDate, Note: "Employment",
		Work: &ledger.ContractWorkInput{Salary: 3000 * denom, IncomeAccountID: a.salary}})
	w.depositC = create("deposit", ledger.ContractInput{AnalyticSetID: w.bank, Kind: ledger.ContractKindDeposit, Currency: w.cur.ID,
		DateStart: startDate, DateEnd: endDate, Note: "Deposit",
		Deposit: &ledger.ContractDepositInput{Rate: 700, Capitalization: true, DepositAccountID: a.deposit,
			InterestAccountID: a.depositInterest, PayoutAccountID: a.checking}})
	w.mortgageC = create("mortgage", ledger.ContractInput{AnalyticSetID: w.bank, Kind: ledger.ContractKindLoan, Currency: w.cur.ID,
		DateStart: startDate, DateEnd: endDate, Note: "Mortgage",
		Loan: &ledger.ContractLoanInput{Rate: mortgageRate, Amount: mortgageAmount, PaymentsCount: mortgageMonths,
			RepaymentKind: ledger.RepaymentAnnuity, LoanAccountID: a.mortgage, InterestAccountID: a.loanInterest,
			PaymentAccountID: a.checking}},
		ledger.ContractRemindRuleInput{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: mortgageDay})
	w.cardC = create("credit card", ledger.ContractInput{AnalyticSetID: w.bank, Kind: ledger.ContractKindLoan, Currency: w.cur.ID,
		DateStart: startDate, DateEnd: endDate, Note: "Credit card",
		Loan: &ledger.ContractLoanInput{Revolving: true, Rate: 2490, Amount: 100000 * denom, PaymentsCount: 12,
			RepaymentKind: ledger.RepaymentEqual, LoanAccountID: a.card, InterestAccountID: a.loanInterest,
			PaymentAccountID: a.checking}},
		ledger.ContractRemindRuleInput{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: cardPaymentDay})
	w.setupVendors(create, startDate, endDate)
}

// Условия ипотеки: ставка в сотых долях процента, сумма и число платежей.
const (
	mortgageRate   = 700
	mortgageAmount = ledger.Amount(200000 * denom)
	mortgageMonths = 240
)

// setupVendors создает поставщиков услуг: сотовая связь, интернет и общий счет (электричество, вода, содержание дома).
func (w *world) setupVendors(create func(string, ledger.ContractInput, ...ledger.ContractRemindRuleInput) ledger.ContractID, startDate, endDate int64) {
	units := w.unitsByCode()
	service := func(name, unit string) (ledger.ItemID, int64) {
		it, vs, err := w.svc.CreateItem(w.ctx, ledger.ItemInput{Group: w.groupServices, Name: name, Type: ledger.ItemTypeService,
			Unit: units[unit].ID})
		check(w.t, "create service "+name, vs, err)
		return it.ID, int64(units[unit].Denom)
	}
	line := func(name, unit string, qtyLo, qtyHi, priceLo, priceHi float64) serviceLine {
		id, d := service(name, unit)
		return serviceLine{item: id, denom: d, qtyLo: qtyLo, qtyHi: qtyHi, priceLo: priceLo, priceHi: priceHi}
	}
	defs := []struct {
		name    string
		day     int
		expense ledger.AccountID
		lines   []serviceLine
	}{
		{"Mobile", 8, w.acc.mobile, []serviceLine{line("Mobile plan", "pcs", 1, 1, 1500, 1500),
			line("Mobile data", "pcs", 1, 3, 300, 900)}},
		{"Internet", 12, w.acc.internet, []serviceLine{line("Internet access", "pcs", 1, 1, 2500, 2800)}},
		{"Utilities", 18, w.acc.utilities, []serviceLine{line("Electricity", "kwh", 150, 400, 12, 16),
			line("Cold water", "m3", 3, 9, 150, 190), line("Hot water", "m3", 2, 6, 450, 520),
			line("House maintenance", "pcs", 1, 1, 6000, 6500), line("Waste collection", "pcs", 1, 1, 900, 900)}},
	}
	for _, d := range defs {
		supplier := w.counterparty(w.cpAnalytic, "VENDOR_"+d.name, d.name+" provider")
		var template []ledger.ContractVendorLineInput
		for _, l := range d.lines {
			qty, amount := l.sample(w.rnd, 0)
			template = append(template, ledger.ContractVendorLineInput{ItemID: l.item, Qty: qty, Amount: amount})
		}
		id := create(d.name, ledger.ContractInput{AnalyticSetID: supplier, Kind: ledger.ContractKindVendor, Currency: w.cur.ID,
			DateStart: startDate, DateEnd: endDate, Note: d.name,
			Vendor: &ledger.ContractVendorInput{BalanceAccountID: w.acc.payables, ExpenseAccountID: d.expense, Template: template}})
		w.vendors = append(w.vendors, vendor{id: id, name: d.name, day: d.day, lines: d.lines})
	}
}

// sample возвращает случайные количество (в минимальных единицах) и сумму строки счета; month - номер месяца
// (цены растут вместе с ним).
func (l serviceLine) sample(rnd *rand.Rand, month int) (ledger.Quantity, ledger.Amount) {
	qty := l.qtyLo + rnd.Float64()*(l.qtyHi-l.qtyLo)
	price := (l.priceLo + rnd.Float64()*(l.priceHi-l.priceLo)) * (1 + 0.003*float64(month))
	qtyMin := max(1, int64(qty*float64(l.denom)+0.5))
	amount := max(1, int64(qty*price+0.5))
	return ledger.Quantity(qtyMin), ledger.Amount(amount)
}

// setupOpening вводит начальные остатки (операция главной книги: расчетный счет и касса против капитала), получает
// ипотечный кредит на покупку недвижимости и делает первый взнос по вкладу.
func (w *world) setupOpening() {
	day := time.Date(w.cfg.start.Year(), w.cfg.start.Month(), 1, 8, 0, 0, 0, time.UTC)
	a := w.acc
	b, vs, err := w.svc.SaveBatch(w.ctx, ledger.BatchInput{DateTime: dt(day), Notes: "Opening balances", OperationID: ledger.General,
		Lines: []ledger.BatchLineInput{{AccountID: a.checking, Amount: 30000 * denom}, {AccountID: a.wallet, Amount: 500 * denom},
			{AccountID: a.opening, Amount: -30500 * denom}}})
	check(w.t, "save opening balances", vs, err)
	_, vs, err = w.svc.PostBatch(w.ctx, b.ID)
	check(w.t, "post opening balances", vs, err)

	d, vs, err := w.svc.CreateLoanDrawdown(w.ctx, ledger.ContractLoanDrawdownInput{ContractID: w.mortgageC,
		DateTime: dt(day.Add(2 * time.Hour)), Note: "Mortgage drawdown", AccountID: a.realEstate, Amount: mortgageAmount})
	check(w.t, "create mortgage drawdown", vs, err)
	_, vs, err = w.svc.PostContractBatch(w.ctx, d.ID)
	check(w.t, "post mortgage drawdown", vs, err)
	w.mortgageDebt = int64(mortgageAmount)

	dep, vs, err := w.svc.CreateDepositOperation(w.ctx, ledger.ContractDepositOperationInput{ContractID: w.depositC,
		Operation: ledger.ContractOpTopup, DateTime: dt(day.Add(3 * time.Hour)), Note: "Initial deposit", AccountID: a.checking,
		Amount: 5000 * denom})
	check(w.t, "create initial deposit", vs, err)
	_, vs, err = w.svc.PostContractBatch(w.ctx, dep.ID)
	check(w.t, "post initial deposit", vs, err)
	w.depositBalance = 5000 * denom
}
