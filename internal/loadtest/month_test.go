//go:build loadtest

package loadtest

import (
	"fmt"
	"math"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Дни месяца сценария: события не позже 28-го числа, поэтому месяц любой длины подходит.
const (
	daysInScenario = 28
	// salaryDay1 и salaryDay2 - дни выплаты зарплаты.
	salaryDay1, salaryDay2 = 5, 20
	depositTopupDay        = 10
	depositInterestDay     = 28
	mortgageDay            = 15
	cardPaymentDay         = 25
	inventDay              = 25
	salesDay               = 27
)

// householdPurchaseDays - дни еженедельной закупки хозтоваров.
var householdPurchaseDays = map[int]bool{3: true, 10: true, 17: true, 24: true}

// at возвращает момент дня day текущего месяца сценария.
func (w *world) at(day, hour, minute int) time.Time {
	return time.Date(w.monthStart.Year(), w.monthStart.Month(), day, hour, minute, 0, 0, time.UTC)
}

// runMonth выполняет сценарий месяца m (с 0): события по дням в хронологическом порядке, затем отчеты.
func (w *world) runMonth(m int) {
	w.monthStart = w.cfg.start.AddDate(0, m, 0)
	w.rec.startMonth(w.monthStart.Format("2006-01"))
	w.newHouseholdItems()
	for day := 1; day <= daysInScenario; day++ {
		w.foodPurchases(m, day)
		if householdPurchaseDays[day] {
			w.householdPurchase(m, day)
		}
		switch day {
		case salaryDay1, salaryDay2:
			w.salary(day)
		case depositTopupDay:
			w.depositTopup(day)
		case mortgageDay:
			w.mortgagePayment(day)
		case cardPaymentDay:
			w.cardPayment(day)
		case depositInterestDay:
			w.depositInterest(day)
		case movementDay1, movementDay2:
			w.accountMovement(day)
		case exchangeDay:
			w.exchange(m, day)
		}
		for _, v := range w.vendors {
			if v.day == day {
				w.vendorBill(m, v, day)
			}
		}
		if day == inventDay {
			w.inventJournals(day)
		}
		if day == salesDay {
			w.sale(day)
		}
	}
	w.views()
	w.reports(m)
	w.closePeriod()
}

// pick возвращает случайный элемент items.
func pick[T any](w *world, items []T) T { return items[w.rnd.Intn(len(items))] }

// payAccount выбирает счет оплаты продуктов: расчетный счет, касса или кредитная карта.
func (w *world) payAccount() ledger.AccountID {
	switch n := w.rnd.Intn(100); {
	case n < 60:
		return w.acc.checking
	case n < 80:
		return w.acc.wallet
	default:
		return w.acc.card
	}
}

// foodPurchases создает 2-3 закупки продуктов за день: по 10-15 позиций, автоматически списываемых в расход.
func (w *world) foodPurchases(m, day int) {
	for n := 2 + w.rnd.Intn(2); n > 0; n-- {
		moment := w.at(day, 8+w.rnd.Intn(12), w.rnd.Intn(60))
		count := 10 + w.rnd.Intn(6)
		perm := w.rnd.Perm(len(w.products))[:count]
		ids := make([]ledger.ItemID, count)
		for i, p := range perm {
			ids[i] = w.products[p].id
		}
		defaults, ok := query(w.rec, "purch_defaults", func() (ledger.PurchDefaults, error) {
			return w.svc.ResolvePurchDefaults(w.ctx, ids)
		})
		in := ledger.PurchInput{DateTime: dt(moment), Note: "Groceries", AnalyticSetID: pick(w, w.shops), LocationID: w.loc.main,
			AccountID: w.payAccount()}
		var sum int64
		for i, p := range perm {
			pr := w.products[p]
			qty := pr.qtyMin(w.rnd)
			// Цена слегка меняется: тренд по месяцам плюс случайный разброс.
			price := float64(pr.price) * (1 + 0.004*float64(m)) * (0.97 + 0.06*w.rnd.Float64())
			amount := max(1, int64(price*float64(qty)/float64(pr.denom)+0.5))
			sum += amount
			expensed := true
			if ok {
				expensed = defaults.Items[i].ExpenseOnPurchase
			}
			in.Lines = append(in.Lines, ledger.PurchLineInput{ItemID: pr.id, Qty: ledger.Quantity(qty), Amount: ledger.Amount(amount),
				Expensed: expensed})
		}
		if w.purchase("purch_food", in) && in.AccountID == w.acc.card {
			w.cardOwed += sum
		}
	}
}

// qtyMin возвращает случайное количество продукта в минимальных единицах: штуки или вес в десятках граммов.
func (p product) qtyMin(rnd interface{ Intn(int) int }) int64 {
	if p.denom == 1 {
		return int64(1 + rnd.Intn(4))
	}
	return int64(200+50*rnd.Intn(41)) * p.denom / 1000
}

// purchase создает и разносит закупку; op - префикс типа операции для замеров.
func (w *world) purchase(op string, in ledger.PurchInput) bool {
	saved, ok := call(w.rec, op+"_create", func() (ledger.PurchTable, []ledger.Violation, error) {
		return w.svc.CreatePurchTable(w.ctx, in)
	})
	if !ok {
		return false
	}
	w.rec.doc()
	posted, ok := call(w.rec, op+"_post", func() (ledger.PurchTable, []ledger.Violation, error) {
		return w.svc.PostPurchTable(w.ctx, saved.ID)
	})
	if ok {
		w.viewPurch(posted)
	}
	return ok
}

// newHouseholdItems создает в начале месяца несколько новых номенклатур хозтоваров.
func (w *world) newHouseholdItems() {
	for n := 3 + w.rnd.Intn(3); n > 0; n-- {
		it, ok := call(w.rec, "item_create", func() (ledger.Item, []ledger.Violation, error) {
			return w.svc.CreateItem(w.ctx, w.householdItemInput())
		})
		if ok {
			w.household = append(w.household, product{id: it.ID, denom: int64(w.unitPcs.Denom), price: int64(200 + w.rnd.Intn(6000))})
		}
	}
}

// householdPurchase создает еженедельную закупку хозтоваров без автосписания: 3-6 позиций, предпочтительно новых.
func (w *world) householdPurchase(m, day int) {
	count := min(len(w.household), 3+w.rnd.Intn(4))
	// Новые номенклатуры (конец списка) берутся в первую очередь, остальные - случайно.
	chosen := map[int]bool{}
	for i := 0; i < count/2; i++ {
		chosen[len(w.household)-1-i] = true
	}
	for len(chosen) < count {
		chosen[w.rnd.Intn(len(w.household))] = true
	}
	in := ledger.PurchInput{DateTime: dt(w.at(day, 11, w.rnd.Intn(30))), Note: "Household goods", AnalyticSetID: pick(w, w.shops),
		LocationID: w.loc.home, AccountID: w.acc.checking}
	for i := range w.household {
		if !chosen[i] {
			continue
		}
		it := w.household[i]
		qty := int64(3 + w.rnd.Intn(18))
		price := float64(it.price) * (1 + 0.004*float64(m)) * (0.97 + 0.06*w.rnd.Float64())
		in.Lines = append(in.Lines, ledger.PurchLineInput{ItemID: it.id, Qty: ledger.Quantity(qty),
			Amount: ledger.Amount(max(1, int64(price*float64(qty)+0.5)))})
	}
	w.purchase("purch_household", in)
}

// salary создает и проводит выплату зарплаты: оклад, во второй половине месяца премия, налог и профвзнос.
func (w *world) salary(day int) {
	wage := int64(3000 * denom)
	lines := []ledger.ContractPayoutLineInput{{SalaryAccountID: w.wage, Amount: ledger.Amount(wage)}}
	gross := wage
	if day == salaryDay2 {
		bonus := int64(100+w.rnd.Intn(500)) * denom
		lines = append(lines, ledger.ContractPayoutLineInput{SalaryAccountID: w.bonus, Amount: ledger.Amount(bonus)})
		gross += bonus
	}
	lines = append(lines, ledger.ContractPayoutLineInput{SalaryAccountID: w.tax, Amount: ledger.Amount(gross * 13 / 100)},
		ledger.ContractPayoutLineInput{SalaryAccountID: w.union, Amount: ledger.Amount(gross / 100)})
	b, ok := call(w.rec, "payout_create", func() (ledger.ContractBatch, []ledger.Violation, error) {
		return w.svc.CreatePayout(w.ctx, ledger.ContractPayoutInput{ContractID: w.work, DateTime: dt(w.at(day, 9, 0)),
			Note: "Salary", AccountID: w.acc.checking, Lines: lines})
	})
	w.postContractBatch("payout_post", b.ID, ok)
}

// postContractBatch проводит созданную операцию договора; ok - операция создана.
func (w *world) postContractBatch(op string, id ledger.ContractBatchID, created bool) bool {
	if !created {
		return false
	}
	w.rec.doc()
	posted, ok := call(w.rec, op, func() (ledger.ContractBatch, []ledger.Violation, error) {
		return w.svc.PostContractBatch(w.ctx, id)
	})
	if ok {
		w.viewContract(posted)
	}
	return ok
}

// depositTopup пополняет вклад с расчетного счета.
func (w *world) depositTopup(day int) {
	amount := int64(500 * denom)
	b, ok := call(w.rec, "deposit_topup_create", func() (ledger.ContractBatch, []ledger.Violation, error) {
		return w.svc.CreateDepositOperation(w.ctx, ledger.ContractDepositOperationInput{ContractID: w.depositC,
			Operation: ledger.ContractOpTopup, DateTime: dt(w.at(day, 10, 0)), Note: "Deposit top-up", AccountID: w.acc.checking,
			Amount: ledger.Amount(amount)})
	})
	if w.postContractBatch("deposit_topup_post", b.ID, ok) {
		w.depositBalance += amount
	}
}

// depositInterest начисляет месячные проценты по вкладу с капитализацией.
func (w *world) depositInterest(day int) {
	amount := w.depositBalance * 700 / 120000
	if amount <= 0 {
		return
	}
	b, ok := call(w.rec, "deposit_interest_create", func() (ledger.ContractBatch, []ledger.Violation, error) {
		return w.svc.CreateDepositOperation(w.ctx, ledger.ContractDepositOperationInput{ContractID: w.depositC,
			Operation: ledger.ContractOpInterest, DateTime: dt(w.at(day, 9, 0)), Note: "Deposit interest", Amount: ledger.Amount(amount)})
	})
	if w.postContractBatch("deposit_interest_post", b.ID, ok) {
		w.depositBalance += amount
	}
}

// mortgagePayment вносит ежемесячный аннуитетный платеж по ипотеке: проценты на остаток долга и тело платежа.
func (w *world) mortgagePayment(day int) {
	r := float64(mortgageRate) / 10000 / 12
	n := float64(mortgageMonths)
	payment := float64(mortgageAmount) * r / (1 - math.Pow(1+r, -n))
	interest := int64(float64(w.mortgageDebt)*r + 0.5)
	body := int64(payment+0.5) - interest
	b, ok := call(w.rec, "loan_payment_create", func() (ledger.ContractBatch, []ledger.Violation, error) {
		return w.svc.CreateLoanPayment(w.ctx, ledger.ContractLoanPaymentInput{ContractID: w.mortgageC,
			DateTime: dt(w.at(day, 12, 0)), Note: "Mortgage payment", Body: ledger.Amount(body), Interest: ledger.Amount(interest)})
	})
	if w.postContractBatch("loan_payment_post", b.ID, ok) {
		w.mortgageDebt -= body
	}
}

// cardPayment погашает долг по кредитной карте: потраченное по карте плюс проценты.
func (w *world) cardPayment(day int) {
	body := w.cardOwed
	if body <= 0 {
		return
	}
	interest := body * 2 / 100
	b, ok := call(w.rec, "card_payment_create", func() (ledger.ContractBatch, []ledger.Violation, error) {
		return w.svc.CreateLoanPayment(w.ctx, ledger.ContractLoanPaymentInput{ContractID: w.cardC, DateTime: dt(w.at(day, 12, 0)),
			Note: "Credit card payment", Body: ledger.Amount(body), Interest: ledger.Amount(interest)})
	})
	if w.postContractBatch("card_payment_post", b.ID, ok) {
		w.cardOwed -= body
	}
}

// vendorBill создает и проводит счет поставщика услуг с детализацией потребления: несколько строк, оплата с расчетного счета.
func (w *world) vendorBill(m int, v vendor, day int) {
	in := ledger.ContractVendorDeliveryInput{ContractID: v.id, DateTime: dt(w.at(day, 10, w.rnd.Intn(30))), Note: v.name + " bill",
		AccountID: w.acc.checking}
	var sum ledger.Amount
	for _, l := range v.lines {
		qty, amount := l.sample(w.rnd, m)
		sum += amount
		in.Lines = append(in.Lines, ledger.ContractVendorLineInput{ItemID: l.item, Qty: qty, Amount: amount})
	}
	in.Amount = sum
	b, ok := call(w.rec, "vendor_bill_create", func() (ledger.ContractBatch, []ledger.Violation, error) {
		return w.svc.CreateVendorDelivery(w.ctx, in)
	})
	w.postContractBatch("vendor_bill_post", b.ID, ok)
}

// stocks возвращает остатки склада loc (только ненулевые).
func (w *world) stocks(loc ledger.LocationID) []ledger.ItemStock {
	res, _ := query(w.rec, "item_stocks_list", func() ([]ledger.ItemStock, error) {
		return w.svc.ListItemStocks(w.ctx, ledger.ItemStockFilter{Location: loc, HideZero: true})
	})
	return res
}

// share возвращает долю сумму остатка s, соответствующую количеству qty.
func share(s ledger.ItemStock, qty int64) ledger.Amount {
	if s.Qty <= 0 {
		return 0
	}
	return ledger.Amount(int64(s.Amount) * qty / int64(s.Qty))
}

// pickStocks выбирает до n позиций остатка в случайном порядке.
func (w *world) pickStocks(all []ledger.ItemStock, n int) []ledger.ItemStock {
	idx := w.rnd.Perm(len(all))[:min(n, len(all))]
	res := make([]ledger.ItemStock, 0, len(idx))
	for _, i := range idx {
		res = append(res, all[i])
	}
	return res
}

// fraction возвращает случайную часть остатка (10-40 %), не меньше одной минимальной единицы.
func (w *world) fraction(s ledger.ItemStock) int64 {
	return max(1, int64(s.Qty)*int64(10+w.rnd.Intn(31))/100)
}

// inventJournals создает складские журналы месяца: перемещение между складами, корректировку (инвентаризацию) и
// списание произвольного количества произвольных позиций.
func (w *world) inventJournals(day int) {
	home := w.loc.home
	if st := w.stocks(home); len(st) > 0 {
		in := ledger.InventInput{DateTime: dt(w.at(day, 12, 0)), Note: "Transfer to garage", OperationID: ledger.InventTransferOperation,
			FromLocationID: home, ToLocationID: w.loc.garage}
		for _, s := range w.pickStocks(st, 2+w.rnd.Intn(3)) {
			q := w.fraction(s)
			in.Lines = append(in.Lines, ledger.InventLineInput{ItemID: s.Item.ID, Qty: ledger.Quantity(q), Amount: share(s, q)})
		}
		w.inventJournal("invent_transfer", in)
	}
	if st := w.stocks(home); len(st) > 0 {
		in := ledger.InventInput{DateTime: dt(w.at(day, 13, 0)), Note: "Stocktaking", OperationID: ledger.InventCorrectionOperation,
			FromLocationID: home, FromAccountID: w.acc.invGain, ToAccountID: w.acc.invLoss}
		for _, s := range w.pickStocks(st, 2+w.rnd.Intn(2)) {
			q := int64(1 + w.rnd.Intn(3))
			if w.rnd.Intn(2) == 0 && int64(s.Qty) > q {
				q = -q
			}
			unit := max(1, int64(s.Amount)/max(1, int64(s.Qty)))
			amount := ledger.Amount(unit * q)
			if q < 0 {
				amount = share(s, -q) * -1
			}
			in.Lines = append(in.Lines, ledger.InventLineInput{ItemID: s.Item.ID, Qty: ledger.Quantity(q), Amount: amount})
		}
		w.inventJournal("invent_correction", in)
	}
	if st := w.stocks(home); len(st) > 0 {
		in := ledger.InventInput{DateTime: dt(w.at(day, 14, 0)), Note: "Write-off", OperationID: ledger.InventWriteoffOperation,
			FromLocationID: home, ToAccountID: w.acc.invLoss}
		for _, s := range w.pickStocks(st, 2+w.rnd.Intn(3)) {
			q := min(int64(s.Qty), 1+int64(s.Qty)*int64(w.rnd.Intn(15))/100)
			in.Lines = append(in.Lines, ledger.InventLineInput{ItemID: s.Item.ID, Qty: ledger.Quantity(q), Amount: share(s, q)})
		}
		w.inventJournal("invent_writeoff", in)
	}
}

// inventJournal создает и разносит складской журнал.
func (w *world) inventJournal(op string, in ledger.InventInput) {
	saved, ok := call(w.rec, op+"_create", func() (ledger.InventJournal, []ledger.Violation, error) {
		return w.svc.CreateInventJournal(w.ctx, in)
	})
	if !ok {
		return
	}
	w.rec.doc()
	posted, ok := call(w.rec, op+"_post", func() (ledger.InventJournal, []ledger.Violation, error) {
		return w.svc.PostInventJournal(w.ctx, saved.ID)
	})
	if ok {
		w.viewInvent(posted)
	}
}

// sale создает и разносит продажу части остатков хозтоваров со склада за наличные.
func (w *world) sale(day int) {
	st := w.stocks(w.loc.home)
	if len(st) == 0 {
		return
	}
	in := ledger.SalesInput{DateTime: dt(w.at(day, 11, 0)), Note: "Sale of household goods", AnalyticSetID: pick(w, w.buyers),
		LocationID: w.loc.home, AccountID: w.acc.wallet}
	for _, s := range w.pickStocks(st, 3+w.rnd.Intn(4)) {
		q := w.fraction(s)
		// Выручка - себестоимость проданной части с наценкой 25 %.
		in.Lines = append(in.Lines, ledger.SalesLineInput{ItemID: s.Item.ID, Qty: ledger.Quantity(q),
			Amount: max(1, share(s, q)*125/100)})
	}
	saved, ok := call(w.rec, "sales_create", func() (ledger.SalesTable, []ledger.Violation, error) {
		return w.svc.CreateSalesTable(w.ctx, in)
	})
	if !ok {
		return
	}
	w.rec.doc()
	posted, ok := call(w.rec, "sales_post", func() (ledger.SalesTable, []ledger.Violation, error) {
		return w.svc.PostSalesTable(w.ctx, saved.ID)
	})
	if ok {
		w.viewSales(posted)
	}
}

// reports формирует отчеты конца месяца m: за месяц и накопительно за последние 12 месяцев (включая текущий), но не раньше начала истории.
func (w *world) reports(m int) {
	first := w.monthStart
	last := first.AddDate(0, 1, -1)
	monthFrom, monthTo := dt(first), dt(time.Date(last.Year(), last.Month(), last.Day(), 23, 59, 59, 0, time.UTC))
	// Окно «накопительно» - не длиннее 12 месяцев.
	winStart := first.AddDate(0, -11, 0)
	if winStart.Before(w.cfg.start) {
		winStart = w.cfg.start
	}
	totalFrom := dt(winStart)
	monthDay := ledger.DateRange{DateFrom: ymd(first), DateTo: ymd(last)}
	totalDay := ledger.DateRange{DateFrom: ymd(winStart), DateTo: ymd(last)}

	trial := func(name string, f ledger.TrialBalanceFilter) {
		query(w.rec, reportPrefix+name, func() (ledger.TrialBalanceReport, error) {
			rep, vs, err := w.svc.GetTrialBalance(w.ctx, f)
			return rep, violationsError(vs, err)
		})
	}
	trial("trial_balance_month", ledger.TrialBalanceFilter{DateFrom: monthFrom, DateTo: monthTo, Posted: ledger.PostedYes})
	trial("trial_balance_total", ledger.TrialBalanceFilter{DateFrom: totalFrom, DateTo: monthTo, Posted: ledger.PostedYes})
	trial("trial_balance_analytics_total", ledger.TrialBalanceFilter{DateFrom: totalFrom, DateTo: monthTo, Posted: ledger.PostedYes,
		ByAnalytics: true})

	income := func(name string, r ledger.DateRange, split ledger.IncomeExpenseSplit) {
		query(w.rec, reportPrefix+name, func() (ledger.IncomeExpenseReport, error) {
			rep, vs, err := w.svc.GetIncomeExpense(w.ctx, ledger.IncomeExpenseFilter{DateFrom: r.DateFrom, DateTo: r.DateTo, Split: split})
			return rep, violationsError(vs, err)
		})
	}
	income("income_expense_month", monthDay, ledger.SplitDay)
	totalSplit := ledger.SplitMonth
	if m+1 > ledger.MaxIncomeExpensePeriods {
		totalSplit = ledger.SplitNone
	}
	income("income_expense_total", totalDay, totalSplit)

	activity := func(name string, acc ledger.AccountID, from int64) {
		query(w.rec, reportPrefix+name, func() (ledger.AccountActivityReport, error) {
			rep, vs, err := w.svc.GetAccountActivity(w.ctx, ledger.AccountActivityFilter{Account: acc, DateFrom: from, DateTo: monthTo,
				Posted: ledger.PostedYes})
			return rep, violationsError(vs, err)
		})
	}
	activity("account_activity_checking_month", w.acc.checking, monthFrom)
	activity("account_activity_checking_total", w.acc.checking, totalFrom)
	activity("account_activity_wallet_total", w.acc.wallet, totalFrom)
	activity("account_activity_household_total", w.acc.household, totalFrom)

	query(w.rec, reportPrefix+"item_stocks", func() ([]ledger.ItemStock, error) {
		return w.svc.ListItemStocks(w.ctx, ledger.ItemStockFilter{HideZero: true})
	})
	query(w.rec, reportPrefix+"item_stocks_by_lots", func() ([]ledger.ItemStock, error) {
		return w.svc.ListItemStocks(w.ctx, ledger.ItemStockFilter{HideZero: true, ByLots: true})
	})
	query(w.rec, reportPrefix+"item_lots", func() ([]ledger.ItemLot, error) {
		return w.svc.ListItemLots(w.ctx, ledger.ItemLotFilter{})
	})
}

// violationsError превращает нарушения отчета в ошибку (у чтения нарушений быть не должно).
func violationsError(vs []ledger.Violation, err error) error {
	if err == nil && len(vs) > 0 {
		return fmt.Errorf("violation %s (%s): %s", vs[0].Key, vs[0].Field, vs[0].Message)
	}
	return err
}
