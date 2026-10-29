package demo

import "github.com/dv-proj/ledger-it/internal/datatext"

// named — наименование и примечание справочника или счёта.
type named struct{ Name, Note string }

// op — описание операции (что она делает в целом) и примечания её проводок по порядку (что делает каждая строка).
type op struct {
	Desc  string
	Memos []string
}

// texts — все тексты тестовой БД одного языка. Пустых описаний быть не должно (проверяет тест internal/e2e).
type texts struct {
	BaseName, BaseUnit           string
	USD, Coffee, Milk            named
	Home                         named
	Employer, Sber, Shop, Ivan   named
	Card, CashUSD, Car           named
	GramUnit, PieceUnit          string
	Opening1, Opening2, Salary   op
	Exchange, Purchase, Consume  op
	Loan, Debt, Revalue          op
	PurchaseCoffee, PurchaseMilk string // примечания строк покупки (поле memo строки)
	ConsumeCoffee                string // примечание строки списания
	PriceSource, PeriodNote      string
	X                            extraTexts // операции остальных типов и видов (см. extra.go)
}

// extraTexts — тексты дополнительных счетов и операций: вместе со сценарием internal/demo покрывают все типы и виды операций.
type extraTexts struct {
	CashRub, Deposit, Loan2, Dacha named
	DepositUSD, SubsUSD            named
	InterestUSD                    named
	SubsPurchase                   op
	DepositInterestUSD             op
	Income, Transfer               op
	DepositPut, DepositInterest    op
	DepositWithdraw, LoanReceive   op
	LoanAccrue, DebtCollect        op
	DebtTake, DebtRepay            op
	DebtWriteOff, StockTransfer    op
	Sale, Adjust, Manual, Correct  op
	ManualMemo, ReverseDesc        string
}

func textsFor(lang string) texts {
	if lang == datatext.EN {
		return en
	}
	return ru
}

// Повторяющиеся значения сценария.
const (
	baseCode      = "RUB"
	moneyOnCardRU = "Деньги поступили на карту"
	moneyOnCardEN = "Money received on the card"
)

var ru = texts{
	BaseName: "Рубль", BaseUnit: baseCode, GramUnit: "г", PieceUnit: "шт",
	USD:      named{"Доллар США", "Иностранная валюта: наличные доллары"},
	Coffee:   named{"Кофе", "Кофе в зёрнах, учёт в граммах"},
	Milk:     named{"Молоко", "Молоко, учёт в штуках"},
	Home:     named{"Дом", "Домашний склад продуктов"},
	Employer: named{"Работодатель", "Источник зарплаты"},
	Sber:     named{"Сбербанк", "Банк, выдавший автокредит"},
	Shop:     named{"Пятёрочка", "Магазин, где покупаются продукты"},
	Ivan:     named{"Иван", "Знакомый, которому даны деньги в долг"},
	Card:     named{"Карта", "Банковская карта для повседневных расходов"},
	CashUSD:  named{"Наличные USD", "Наличные доллары США"},
	Car:      named{"Автокредит", "Кредит на автомобиль в Сбербанке"},
	Opening1: op{"Ввод начального остатка по карте на начало учёта",
		[]string{"Начальный остаток увеличивает баланс карты", "Противоположная запись в начальных остатках капитала"}},
	Opening2: op{"Ввод начального долга по автокредиту на начало учёта",
		[]string{"Начальная задолженность по кредиту (обязательство)", "Противоположная запись в начальных остатках капитала"}},
	Salary: op{"Получение зарплаты на карту",
		[]string{"Зарплата поступила на карту", "Доход от зарплаты"}},
	Exchange: op{"Обмен рублей на доллары США наличными",
		[]string{"Списание рублей с карты на покупку валюты", "Получение долларов наличными по текущей оценке"}},
	Purchase: op{"Покупка продуктов в магазине картой: кофе на склад, молоко сразу в расход",
		[]string{"Оплата покупки картой", "Кофе поступил на склад", "Молоко поступило на склад",
			"Молоко сразу списано со склада", "Стоимость молока отнесена на расходы на продукты"}},
	Consume: op{"Списание части кофе со склада в потребление",
		[]string{"Кофе списан со склада", "Стоимость списанного кофе отнесена на расходы на продукты"}},
	Loan: op{"Ежемесячный платёж по автокредиту: основной долг и проценты",
		[]string{"Погашение основного долга по кредиту", "Проценты по кредиту отнесены на расходы", "Списание платежа с карты"}},
	Debt: op{"Выдача денег в долг Ивану с карты",
		[]string{"Списание суммы займа с карты", "Долг Ивана перед вами"}},
	Revalue: op{"Переоценка валютных остатков по курсу на конец месяца",
		[]string{"Доллары наличными переоценены по новому курсу", "Положительная курсовая разница признана доходом"}},
	PurchaseCoffee: "Кофе в зёрнах, 1 кг", PurchaseMilk: "Молоко, 2 упаковки", ConsumeCoffee: "Кофе израсходован за месяц",
	PriceSource: "Курс доллара на конец месяца %s (тестовые данные)", PeriodNote: "%s: период тестового сценария",
	X: extraTexts{
		CashRub:     named{"Наличные рубли", "Рубли наличными в кошельке"},
		Deposit:     named{"Вклад в банке", "Накопительный вклад с выплатой процентов"},
		Loan2:       named{"Потребительский кредит", "Кредит наличными на ремонт"},
		Dacha:       named{"Дача", "Склад на даче"},
		DepositUSD:  named{"Вклад в долларах", "Валютный вклад в долларах США"},
		SubsUSD:     named{"Подписки (USD)", "Расходы на подписки, оплачиваемые в долларах"},
		InterestUSD: named{"Проценты по вкладу (USD)", "Доход по валютному вкладу в долларах"},
		SubsPurchase: op{"Оплата сервисной подписки в долларах из наличных USD",
			[]string{"Списание долларов из наличных", "Расход на подписку в долларах"}},
		DepositInterestUSD: op{"Начисленные проценты по валютному вкладу в долларах",
			[]string{"Проценты зачислены на валютный вклад", "Процентный доход в долларах"}},
		Income: op{"Прочий доход: кэшбэк за покупки на карту",
			[]string{"Кэшбэк зачислен на карту", "Кэшбэк признан прочим доходом"}},
		Transfer: op{"Перевод с карты в наличные с комиссией",
			[]string{"Снятие наличных с карты", "Наличные поступили в кошелёк", "Комиссия банка за снятие"}},
		DepositPut: op{"Пополнение вклада с карты",
			[]string{"Списание суммы с карты", "Сумма зачислена на вклад"}},
		DepositInterest: op{"Начисленные проценты по вкладу зачислены на карту",
			[]string{"Проценты поступили на карту", "Проценты признаны доходом"}},
		DepositWithdraw: op{"Частичное снятие денег со вклада на карту",
			[]string{"Сумма снята со вклада", "Сумма зачислена на карту"}},
		LoanReceive: op{"Получение потребительского кредита на карту с комиссией за выдачу",
			[]string{"Кредит зачислен на карту", "Увеличение долга по кредиту", "Комиссия за выдачу кредита"}},
		LoanAccrue: op{"Начисление процентов по автокредиту за месяц без платежа",
			[]string{"Проценты отнесены на расходы", "Проценты добавлены к долгу по кредиту"}},
		DebtCollect: op{"Иван вернул часть долга на карту",
			[]string{moneyOnCardRU, "Долг Ивана уменьшился"}},
		DebtTake: op{"Взял в долг у Ивана на карту",
			[]string{moneyOnCardRU, "Ваш долг перед Иваном"}},
		DebtRepay: op{"Вернул часть долга Ивану с карты",
			[]string{"Списание с карты", "Ваш долг перед Иваном уменьшился"}},
		DebtWriteOff: op{"Списание безнадёжной части долга Ивана",
			[]string{"Долг Ивана уменьшился", "Сумма отнесена на безнадёжные долги"}},
		StockTransfer: op{"Перемещение части кофе со склада «Дом» на дачу",
			[]string{"Кофе списан со склада «Дом»", "Кофе поступил на склад «Дача»"}},
		Sale: op{"Продажа части кофе соседу за наличные на карту",
			[]string{"Кофе списан со склада", moneyOnCardRU, "Результат продажи"}},
		Adjust: op{"Инвентаризация: фактический остаток кофе меньше учётного",
			[]string{"Недостача кофе списана со склада", "Недостача отнесена на расходы"}},
		Manual: op{"Ручная операция: оплата услуги с карты",
			[]string{"Списание с карты", "Расход на продукты"}},
		Correct: op{"Корректировка: комиссия банка, не учтённая ранее",
			[]string{"Списание комиссии с карты", "Комиссия банка отнесена на расходы"}},
		ManualMemo: "Оплата услуги", ReverseDesc: "Сторно ручной операции: оплата была ошибочной",
	},
}

var en = texts{
	BaseName: "Ruble", BaseUnit: baseCode, GramUnit: "g", PieceUnit: "pcs",
	USD:      named{"US dollar", "Foreign currency: cash dollars"},
	Coffee:   named{"Coffee", "Coffee beans, accounted in grams"},
	Milk:     named{"Milk", "Milk, accounted in pieces"},
	Home:     named{"Home", "Home pantry"},
	Employer: named{"Employer", "Source of the salary"},
	Sber:     named{"Sberbank", "The bank that issued the car loan"},
	Shop:     named{"Pyaterochka", "Shop where groceries are bought"},
	Ivan:     named{"Ivan", "Acquaintance who was lent money"},
	Card:     named{"Card", "Bank card for everyday spending"},
	CashUSD:  named{"Cash USD", "Cash US dollars"},
	Car:      named{"Car loan", "Car loan at Sberbank"},
	Opening1: op{"Entering the opening balance of the card at the start of bookkeeping",
		[]string{"The opening balance increases the card balance", "The offsetting entry in the opening equity"}},
	Opening2: op{"Entering the opening debt of the car loan at the start of bookkeeping",
		[]string{"The opening loan debt (liability)", "The offsetting entry in the opening equity"}},
	Salary: op{"Salary received on the card",
		[]string{"The salary arrived on the card", "Salary income"}},
	Exchange: op{"Exchanging rubles for cash US dollars",
		[]string{"Rubles withdrawn from the card to buy currency", "Cash dollars received at the current valuation"}},
	Purchase: op{"Groceries bought in a shop by card: coffee to the pantry, milk straight to expenses",
		[]string{"Paying for the purchase by card", "Coffee added to the pantry", "Milk added to the pantry",
			"Milk written off the pantry at once", "Cost of the milk charged to food expenses"}},
	Consume: op{"Writing part of the coffee off the pantry as consumed",
		[]string{"Coffee written off the pantry", "Cost of the consumed coffee charged to food expenses"}},
	Loan: op{"Monthly car loan payment: principal and interest",
		[]string{"Repaying the loan principal", "Loan interest charged to expenses", "Payment withdrawn from the card"}},
	Debt: op{"Lending money to Ivan from the card",
		[]string{"The loan amount withdrawn from the card", "Ivan's debt to you"}},
	Revalue: op{"Revaluing foreign currency balances at the month-end rate",
		[]string{"Cash dollars revalued at the new rate", "The positive exchange difference recognised as income"}},
	PurchaseCoffee: "Coffee beans, 1 kg", PurchaseMilk: "Milk, 2 packs", ConsumeCoffee: "Coffee used up during the month",
	PriceSource: "Dollar rate at the end of month %s (test data)", PeriodNote: "%s: period of the test scenario",
	X: extraTexts{
		CashRub:     named{"Cash rubles", "Rubles in the wallet"},
		Deposit:     named{"Bank deposit", "Savings deposit with interest payout"},
		Loan2:       named{"Consumer loan", "Cash loan for renovation"},
		Dacha:       named{"Dacha", "Storage at the dacha"},
		DepositUSD:  named{"USD deposit", "Foreign currency deposit in US dollars"},
		SubsUSD:     named{"Subscriptions (USD)", "Subscription expenses paid in dollars"},
		InterestUSD: named{"Deposit interest (USD)", "Income from the dollar deposit"},
		SubsPurchase: op{"Paying for a service subscription in dollars from cash USD",
			[]string{"Dollars taken from the cash", "Subscription expense in dollars"}},
		DepositInterestUSD: op{"Accrued interest on the dollar deposit",
			[]string{"Interest credited to the dollar deposit", "Interest income in dollars"}},
		Income: op{"Other income: cashback for card purchases",
			[]string{"Cashback credited to the card", "Cashback recognised as other income"}},
		Transfer: op{"Transfer from the card to cash with a fee",
			[]string{"Cash withdrawn from the card", "Cash received into the wallet", "Bank fee for the withdrawal"}},
		DepositPut: op{"Topping up the deposit from the card",
			[]string{"Amount withdrawn from the card", "Amount credited to the deposit"}},
		DepositInterest: op{"Accrued deposit interest credited to the card",
			[]string{"Interest received on the card", "Interest recognised as income"}},
		DepositWithdraw: op{"Partial withdrawal from the deposit to the card",
			[]string{"Amount withdrawn from the deposit", "Amount credited to the card"}},
		LoanReceive: op{"Receiving a consumer loan on the card with an origination fee",
			[]string{"Loan credited to the card", "Loan debt increased", "Loan origination fee"}},
		LoanAccrue: op{"Accruing monthly interest on the car loan without a payment",
			[]string{"Interest charged to expenses", "Interest added to the loan debt"}},
		DebtCollect: op{"Ivan repaid part of the debt to the card",
			[]string{moneyOnCardEN, "Ivan's debt decreased"}},
		DebtTake: op{"Borrowed money from Ivan to the card",
			[]string{moneyOnCardEN, "Your debt to Ivan"}},
		DebtRepay: op{"Repaid part of the debt to Ivan from the card",
			[]string{"Withdrawn from the card", "Your debt to Ivan decreased"}},
		DebtWriteOff: op{"Writing off the bad part of Ivan's debt",
			[]string{"Ivan's debt decreased", "Amount charged to bad debts"}},
		StockTransfer: op{"Moving some coffee from the Home warehouse to the dacha",
			[]string{"Coffee taken from the Home warehouse", "Coffee received at the Dacha warehouse"}},
		Sale: op{"Selling some coffee to a neighbour, money to the card",
			[]string{"Coffee taken from the warehouse", moneyOnCardEN, "Result of the sale"}},
		Adjust: op{"Stocktaking: actual coffee stock is below the book value",
			[]string{"Coffee shortage written off the warehouse", "Shortage charged to expenses"}},
		Manual: op{"Manual operation: paying for a service from the card",
			[]string{"Withdrawn from the card", "Food expense"}},
		Correct: op{"Adjustment: a bank fee that was not recorded earlier",
			[]string{"Fee withdrawn from the card", "Bank fee charged to expenses"}},
		ManualMemo: "Service payment", ReverseDesc: "Reversal of the manual operation: the payment was a mistake",
	},
}
