// Package datatext — тексты данных БД, создаваемые приложением само: план счетов по умолчанию, примечания
// и системные описания операций. Язык выбирается один раз при System.Init и хранится в настройке data_language;
// позже данные не переводятся. Тексты интерфейса — в internal/i18n, не здесь.
//
//nolint:goconst,gosec // таблицы текстов данных: повторы строк между языками и ложные «пароли» ожидаемы
package datatext

import (
	"fmt"
	"strings"
)

// Языки данных (совпадают с кодами языков интерфейса).
const (
	RU = "RU_ru"
	EN = "EN_us"
)

// Account — наименование и примечание счёта плана по умолчанию.
type Account struct{ Name, Note string }

// Set — все тексты одного языка.
type Set struct {
	Chart          map[string]Account // план счетов по умолчанию, ключ — полный код (domain/chart/README.md)
	BaseNote       string             // примечание базовой валюты
	Closing        string             // описание операции закрытия периода
	ClosingZero    string             // примечание проводки обнуления счёта результата
	ClosingResult  string             // примечание проводки итога на нераспределённый результат
	Revalue        string             // описание переоценки при закрытии, %d — дата YYYYMMDD
	RevalueMemo    string             // примечание проводок переоценки при закрытии
	Reversal       string             // описание сторно, %d — номер операции
	WarehouseGroup string             // примечание автосчёта-группы склада
	WarehouseItem  string             // примечание автосчёта запасов товара на складе
	Debtor         string             // примечание автосчёта «Мне должны»
	Creditor       string             // примечание автосчёта «Я должен»
	WarehouseCode  string             // шаблон кода группы склада, {code} — код склада
	DebtCode       string             // шаблон кода автосчёта долга, {id}, {commodity_code}
	Names          map[string]string  // названия строк справочников, ключ — dict.Key
	ChartCodes     map[string]string  // коды счетов плана по умолчанию на языке данных, ключ — базовый полный код; нет — как в ключе
}

// ChartCode возвращает код счёта плана по умолчанию (последний сегмент ключа full) на языке данных.
func (s Set) ChartCode(full string) string {
	if c, ok := s.ChartCodes[full]; ok {
		return c
	}
	return full[strings.LastIndex(full, "|")+1:]
}

// ChartPath переводит базовый полный код плана по умолчанию («ASSET|MONEY») в полный код на языке данных.
func (s Set) ChartPath(full string) string {
	src := strings.Split(full, "|")
	out := make([]string, len(src))
	for i := range src {
		out[i] = s.ChartCode(strings.Join(src[:i+1], "|"))
	}
	return strings.Join(out, "|")
}

// For возвращает тексты языка; пусто и неизвестный код — RU.
func For(lang string) Set {
	if lang == EN {
		return en
	}
	return ru
}

// ReversalText форматирует описание сторно.
func (s Set) ReversalText(id int64) string { return fmt.Sprintf(s.Reversal, id) }

// RevalueText форматирует описание переоценки при закрытии периода.
func (s Set) RevalueText(date int32) string { return fmt.Sprintf(s.Revalue, date) }

var ru = Set{
	Chart: map[string]Account{
		"ASSET":                    {"Активы", "Всё, чем вы владеете: деньги, вклады, имущество, долги вам"},
		"ASSET|DEPOSITS":           {"Вклады и инвестиции", "Вклады, брокерские счета и другие вложения"},
		"ASSET|INVENTORY":          {"Имущество и запасы", "Вещи и запасы товаров по складам"},
		"ASSET|MONEY":              {"Деньги", "Наличные, банковские счета и карты"},
		"ASSET|RECEIVABLE":         {"Мне должны", "Долги других людей и организаций перед вами"},
		"EQUITY":                   {"Капитал", "Собственные средства: начальные остатки и накопленный результат"},
		"EQUITY|OPENING":           {"Начальные остатки", "Корреспондирующий счёт для ввода начальных остатков"},
		"EQUITY|RETAINED":          {"Нераспределённый результат", "Накопленный результат закрытых периодов"},
		"EXPENSE":                  {"Расходы", "Все расходы"},
		"EXPENSE|BAD_DEBT":         {"Безнадёжные долги", "Списанные долги, которые вам не вернут"},
		"EXPENSE|CONSUMPTION":      {"Потребление", "Расход товаров и запасов при потреблении"},
		"EXPENSE|CONSUMPTION|FOOD": {"Продукты", "Продукты питания; счёт расхода по умолчанию при списании товара"},
		"EXPENSE|FEES":             {"Комиссии", "Банковские и прочие комиссии"},
		"EXPENSE|FX_LOSS":          {"Курсовые разницы (расход)", "Отрицательные курсовые разницы при обмене и переоценке"},
		"EXPENSE|LOAN_INTEREST":    {"Проценты по кредитам", "Проценты, уплаченные по кредитам"},
		"EXPENSE|REVAL_LOSS":       {"Уценка имущества", "Убыток от снижения оценки имущества"},
		"EXPENSE|SALE_LOSS":        {"Продажа имущества (убыток)", "Убыток от продажи имущества дешевле балансовой стоимости"},
		"EXPENSE|SHORTAGE":         {"Недостачи", "Недостачи, выявленные при инвентаризации"},
		"EXPENSE|TAXES":            {"Налоги", "Уплаченные налоги"},
		"INCOME":                   {"Доходы", "Все доходы"},
		"INCOME|FORGIVEN":          {"Прощённые долги", "Долги, которые вам простили"},
		"INCOME|FX_GAIN":           {"Курсовые разницы (доход)", "Положительные курсовые разницы при обмене и переоценке"},
		"INCOME|INTEREST":          {"Проценты по вкладам", "Проценты, полученные по вкладам"},
		"INCOME|OTHER":             {"Прочие доходы", "Доходы, не вошедшие в другие статьи"},
		"INCOME|REVAL_GAIN":        {"Дооценка имущества", "Прибыль от роста оценки имущества"},
		"INCOME|SALARY":            {"Зарплата", "Заработная плата"},
		"INCOME|SALE_GAIN":         {"Продажа имущества (прибыль)", "Прибыль от продажи имущества дороже балансовой стоимости"},
		"INCOME|SURPLUS":           {"Излишки", "Излишки, выявленные при инвентаризации"},
		"LIAB":                     {"Обязательства", "Всё, что вы должны другим"},
		"LIAB|LOANS":               {"Кредиты", "Кредиты и займы, полученные вами"},
		"LIAB|PAYABLE":             {"Я должен", "Ваши долги перед людьми и организациями"},
	},
	BaseNote:       "Базовая валюта: в ней ведётся учёт стоимости",
	Closing:        "Закрытие периода",
	ClosingZero:    "Обнуление остатка счёта дохода или расхода за период",
	ClosingResult:  "Итог периода переносится на нераспределённый результат",
	Revalue:        "Переоценка при закрытии периода %d",
	RevalueMemo:    "Переоценка остатка по курсу на конец периода",
	Reversal:       "Сторно #%d",
	WarehouseGroup: "Группа счетов запасов склада; создана автоматически",
	WarehouseItem:  "Запасы товара на складе; счёт создан автоматически",
	Debtor:         "Долг контрагента перед вами; счёт создан автоматически",
	Creditor:       "Ваш долг перед контрагентом; счёт создан автоматически",
	WarehouseCode:  "Склад_{code}",
	DebtCode:       "Долги_{id}_{commodity_code}",
	Names:          namesRU,
	ChartCodes: map[string]string{
		"ASSET": "АКТИВЫ", "ASSET|DEPOSITS": "ВКЛАДЫ", "ASSET|INVENTORY": "ЗАПАСЫ", "ASSET|MONEY": "ДЕНЬГИ",
		"ASSET|RECEIVABLE": "ДОЛЖНИКИ", "EQUITY": "КАПИТАЛ", "EQUITY|OPENING": "НАЧАЛЬНЫЕ", "EQUITY|RETAINED": "РЕЗУЛЬТАТ",
		"EXPENSE": "РАСХОДЫ", "EXPENSE|BAD_DEBT": "БЕЗНАДЁЖНЫЕ", "EXPENSE|CONSUMPTION": "ПОТРЕБЛЕНИЕ",
		"EXPENSE|CONSUMPTION|FOOD": "ПРОДУКТЫ", "EXPENSE|FEES": "КОМИССИИ", "EXPENSE|FX_LOSS": "КУРС_РАСХОД",
		"EXPENSE|LOAN_INTEREST": "ПРОЦЕНТЫ_КРЕДИТ", "EXPENSE|REVAL_LOSS": "УЦЕНКА", "EXPENSE|SALE_LOSS": "ПРОДАЖА_УБЫТОК",
		"EXPENSE|SHORTAGE": "НЕДОСТАЧИ", "EXPENSE|TAXES": "НАЛОГИ", "INCOME": "ДОХОДЫ", "INCOME|FORGIVEN": "ПРОЩЁННЫЕ",
		"INCOME|FX_GAIN": "КУРС_ДОХОД", "INCOME|INTEREST": "ПРОЦЕНТЫ_ВКЛАД", "INCOME|OTHER": "ПРОЧИЕ",
		"INCOME|REVAL_GAIN": "ДООЦЕНКА", "INCOME|SALARY": "ЗАРПЛАТА", "INCOME|SALE_GAIN": "ПРОДАЖА_ПРИБЫЛЬ",
		"INCOME|SURPLUS": "ИЗЛИШКИ", "LIAB": "ОБЯЗАТЕЛЬСТВА", "LIAB|LOANS": "КРЕДИТЫ", "LIAB|PAYABLE": "МОИ_ДОЛГИ",
	},
}

var en = Set{
	Chart: map[string]Account{
		"ASSET":                    {"Assets", "Everything you own: money, deposits, property, debts owed to you"},
		"ASSET|DEPOSITS":           {"Deposits and investments", "Deposits, brokerage accounts and other investments"},
		"ASSET|INVENTORY":          {"Property and inventory", "Belongings and stocks of goods by warehouse"},
		"ASSET|MONEY":              {"Money", "Cash, bank accounts and cards"},
		"ASSET|RECEIVABLE":         {"Owed to me", "Debts of other people and organisations to you"},
		"EQUITY":                   {"Equity", "Own funds: opening balances and accumulated result"},
		"EQUITY|OPENING":           {"Opening balances", "Offsetting account for entering opening balances"},
		"EQUITY|RETAINED":          {"Retained result", "Accumulated result of closed periods"},
		"EXPENSE":                  {"Expenses", "All expenses"},
		"EXPENSE|BAD_DEBT":         {"Bad debts", "Written-off debts that will not be repaid"},
		"EXPENSE|CONSUMPTION":      {"Consumption", "Goods and inventory used up"},
		"EXPENSE|CONSUMPTION|FOOD": {"Food", "Food; default expense account when goods are consumed"},
		"EXPENSE|FEES":             {"Fees", "Bank and other fees"},
		"EXPENSE|FX_LOSS":          {"Exchange differences (expense)", "Negative exchange differences on exchange and revaluation"},
		"EXPENSE|LOAN_INTEREST":    {"Loan interest", "Interest paid on loans"},
		"EXPENSE|REVAL_LOSS":       {"Property write-down", "Loss from a lower valuation of property"},
		"EXPENSE|SALE_LOSS":        {"Property sale (loss)", "Loss from selling property below its book value"},
		"EXPENSE|SHORTAGE":         {"Shortages", "Shortages found during a stock count"},
		"EXPENSE|TAXES":            {"Taxes", "Taxes paid"},
		"INCOME":                   {"Income", "All income"},
		"INCOME|FORGIVEN":          {"Forgiven debts", "Debts that were forgiven to you"},
		"INCOME|FX_GAIN":           {"Exchange differences (income)", "Positive exchange differences on exchange and revaluation"},
		"INCOME|INTEREST":          {"Deposit interest", "Interest received on deposits"},
		"INCOME|OTHER":             {"Other income", "Income not covered by other items"},
		"INCOME|REVAL_GAIN":        {"Property write-up", "Gain from a higher valuation of property"},
		"INCOME|SALARY":            {"Salary", "Salary and wages"},
		"INCOME|SALE_GAIN":         {"Property sale (gain)", "Gain from selling property above its book value"},
		"INCOME|SURPLUS":           {"Surpluses", "Surpluses found during a stock count"},
		"LIAB":                     {"Liabilities", "Everything you owe to others"},
		"LIAB|LOANS":               {"Loans", "Loans and credits you have taken"},
		"LIAB|PAYABLE":             {"I owe", "Your debts to people and organisations"},
	},
	BaseNote:       "Base currency: values are accounted in it",
	Closing:        "Period closing",
	ClosingZero:    "Zeroing the period balance of an income or expense account",
	ClosingResult:  "The period result is carried to retained result",
	Revalue:        "Revaluation at period closing %d",
	RevalueMemo:    "Balance revalued at the rate of the period end",
	Reversal:       "Reversal of #%d",
	WarehouseGroup: "Group of a warehouse's stock accounts; created automatically",
	WarehouseItem:  "Stock of a commodity in a warehouse; account created automatically",
	Debtor:         "Counterparty's debt to you; account created automatically",
	Creditor:       "Your debt to the counterparty; account created automatically",
	WarehouseCode:  "Warehouse_{code}",
	DebtCode:       "Debts_{id}_{commodity_code}",
	Names:          namesEN,
}

// HasCyrillic сообщает, есть ли в строке кириллица (проверка английских наборов).
func HasCyrillic(s string) bool {
	for _, r := range s {
		if r >= 'Ѐ' && r <= 'ӿ' {
			return true
		}
	}
	return false
}
