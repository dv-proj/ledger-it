package ledger

import (
	"slices"
	"strings"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// Префикс ключей перевода кодов счетов тестового плана: "accountcode.<slug>".
const accountCodeKeyPrefix = "accountcode."

// ChartAccount - счёт плана счетов; NameKey - ключ перевода названия.
type ChartAccount struct {
	// Code - код сегмента; у счетов с CodeKey пуст (код зависит от языка БД).
	Code AccountCode
	// CodeKey - ключ перевода кода сегмента (тестовый план); пуст - код задан в Code.
	CodeKey string
	NameKey string
	Kind    KindID
	// Currency - валюта счёта, отличная от валюты БД по умолчанию; пусто - валюта по умолчанию. Валюта
	// должна быть в справочнике валют БД; код валюты добавляется к названию счёта.
	Currency CurrencyID
	// CounterpartyRequired - признак "вести по контрагентам"; по умолчанию - наследовать.
	CounterpartyRequired InheritedFlag
	// MoneyAccount - признак "денежный счет"; по умолчанию - наследовать.
	MoneyAccount InheritedFlag
	// DefaultCounterparty - полный код контрагента по умолчанию (CounterpartyFullCode); пусто - не задан.
	DefaultCounterparty string
	// PeriodClose - роль счета в закрытии периода (счет результата по доходам или по расходам своей валюты,
	// period_close_account); пусто - нет.
	PeriodClose PeriodCloseRole
	Children    []ChartAccount
}

// PeriodCloseRole - роль счета капитала в закрытии периода.
type PeriodCloseRole string

// Роли счетов капитала закрытия периода.
const (
	// PeriodCloseIncome - счет результата по доходам.
	PeriodCloseIncome PeriodCloseRole = "income"
	// PeriodCloseExpense - счет результата по расходам.
	PeriodCloseExpense PeriodCloseRole = "expense"
)

// retained создает пару счетов результата (по доходам и по расходам) для закрытия периода: коды - codes[0] и codes[1],
// валюта currency (пусто - валюта БД по умолчанию).
func retained(codes [2]AccountCode, currency CurrencyID) []ChartAccount {
	income, expense := sub(codes[0], "retained_income"), sub(codes[1], "retained_expenses")
	income.Currency, income.PeriodClose = currency, PeriodCloseIncome
	expense.Currency, expense.PeriodClose = currency, PeriodCloseExpense
	return []ChartAccount{income, expense}
}

// CodeIn возвращает код сегмента счёта на языке lang.
func (a ChartAccount) CodeIn(lang i18n.Lang) AccountCode {
	if a.CodeKey != "" {
		return AccountCode(i18n.T(lang, a.CodeKey))
	}
	return a.Code
}

// ChartFullCode строит полный код счёта тестового плана на языке lang по слагам кодов сегментов
// (например, "assets", "bank", "checking").
func ChartFullCode(lang i18n.Lang, slugs ...string) string {
	codes := make([]AccountCode, len(slugs))
	for i, s := range slugs {
		codes[i] = AccountCode(i18n.T(lang, accountCodeKeyPrefix+s))
	}
	return FullCode(codes...)
}

// textCodes заменяет коды счетов плана (слаги) ключами перевода: коды становятся словами на языке БД.
func textCodes(accs []ChartAccount) {
	for i := range accs {
		accs[i].CodeKey = accountCodeKeyPrefix + string(accs[i].Code)
		accs[i].Code = ""
		textCodes(accs[i].Children)
	}
}

// root создаёт корневой счёт с указанными дочерними.
func root(code AccountCode, slug string, kind KindID, children ...ChartAccount) ChartAccount {
	return ChartAccount{Code: code, NameKey: "account." + slug, Kind: kind, Children: children}
}

// sub создаёт дочерний счёт; вид наследуется от корня при сборке плана.
func sub(code AccountCode, slug string, children ...ChartAccount) ChartAccount {
	return ChartAccount{Code: code, NameKey: "account." + slug, Children: children}
}

// subIn создаёт дочерний счёт в валюте currency (не равной валюте по умолчанию).
func subIn(code AccountCode, slug string, currency CurrencyID) ChartAccount {
	a := sub(code, slug)
	a.Currency = currency
	return a
}

// requiring задает счету плана признак "вести по контрагентам".
func requiring(a ChartAccount, r InheritedFlag) ChartAccount {
	a.CounterpartyRequired = r
	return a
}

// money задает счету плана признак "денежный счет".
func money(a ChartAccount) ChartAccount {
	a.MoneyAccount = FlagYes
	return a
}

// withDefaultCounterparty задает счету плана контрагента по умолчанию (по полному коду).
func withDefaultCounterparty(a ChartAccount, fullCode string) ChartAccount {
	a.DefaultCounterparty = fullCode
	return a
}

// setKind проставляет вид всем потомкам.
func setKind(accs []ChartAccount, kind KindID) {
	for i := range accs {
		accs[i].Kind = kind
		setKind(accs[i].Children, kind)
	}
}

// buildChart собирает план счетов; дочерним счетам передаётся вид корня. Тестовый план (withChildren) имеет
// текстовые коды счетов: слова на языке БД (ключи "accountcode.<slug>"); стандартный - числовые коды корней.
func buildChart(withChildren bool, foreign [2]CurrencyID) []ChartAccount {
	// Счета результата закрытия периода в валюте БД - в обоих планах.
	children := map[KindID][]ChartAccount{KindEquity: retained([2]AccountCode{"1", "2"}, "")}
	rootCode := func(num, slug string) AccountCode { return AccountCode(num) }
	if withChildren {
		rootCode = func(_, slug string) AccountCode { return AccountCode(slug) }
		children = map[KindID][]ChartAccount{
			KindAssets: {
				// Денежные счета: касса, банковские счета (признак задан на группе и наследуется субсчетами) и карты.
				money(sub("cash", "cash")),
				money(sub("bank", "bank", sub("checking", "bank_checking"), sub("savings", "bank_savings"))),
				sub("receivables", "receivables"),
				// Счета учета запасов номенклатуры (только тестовый план): товары и материалы.
				sub("goods", "inventory_goods"),
				sub("materials", "inventory_materials"),
				// Счета в иностранных валютах (только тестовый план).
				money(sub("foreign", "bank_foreign", subIn("foreign_first", "bank_foreign_account", foreign[0]),
					subIn("foreign_second", "bank_foreign_account", foreign[1]))),
			},
			// Кредит банка - счет договора вида «Банковский кредит».
			KindLiabilities: {money(sub("credit_card", "credit_card")), requiring(sub("loans", "loans"), FlagYes),
				sub("bank_loan", "bank_loan")},
			// Счета результата закрытия периода: в валюте БД и в иностранных валютах, по которым есть счета доходов
			// (вторая) или расходов (первая).
			KindEquity: slices.Concat([]ChartAccount{sub("opening", "opening_balances")},
				retained([2]AccountCode{"retained_income", "retained_expenses"}, ""),
				retained([2]AccountCode{"retained_income_first", "retained_expenses_first"}, foreign[0]),
				retained([2]AccountCode{"retained_income_second", "retained_expenses_second"}, foreign[1])),
			// Зарплата и проценты по вкладам ведутся по контрагентам: начисления по договорам идут с работодателем,
			// проценты по вкладам - с банком.
			KindIncome: {requiring(sub("salary", "salary"), FlagYes), sub("interest", "interest"),
				requiring(sub("deposit_interest", "deposit_interest"), FlagYes), subIn("freelance", "freelance", foreign[1])},
			KindExpenses: {
				sub("food", "food"),
				// Признак задан на группе "да"; у субсчета utilities он переопределен на "нет", у rent наследуется.
				withDefaultCounterparty(requiring(sub("housing", "housing", sub("rent", "rent"),
					requiring(sub("utilities", "utilities"), FlagNo)), FlagYes),
					CounterpartyFullCode(TestCounterpartyPartners, TestCounterpartyLandlord)),
				sub("transport", "transport"),
				// Налоги и взносы с зарплаты (удержания по договорам вида «Работа»): ведутся по контрагентам.
				requiring(sub("taxes", "taxes"), FlagYes),
				sub("travel", "travel", subIn("abroad", "travel_abroad", foreign[0])),
				// Проценты и пени по кредитам банка: ведутся по контрагентам (в проводку попадает банк).
				requiring(sub("loan_interest", "loan_interest"), FlagYes),
			},
		}
	}
	res := []ChartAccount{
		root(rootCode("1", "assets"), "assets", KindAssets, children[KindAssets]...),
		root(rootCode("2", "liabilities"), "liabilities", KindLiabilities, children[KindLiabilities]...),
		root(rootCode("3", "equity"), "equity", KindEquity, children[KindEquity]...),
		root(rootCode("4", "income"), "income", KindIncome, children[KindIncome]...),
		root(rootCode("5", "expenses"), "expenses", KindExpenses, children[KindExpenses]...),
	}
	for i := range res {
		setKind(res[i].Children, res[i].Kind)
	}
	if withChildren {
		textCodes(res)
	}
	return res
}

// testForeignCandidates - валюты-кандидаты для иностранных счетов тестового плана (есть в справочнике ISO).
var testForeignCandidates = []CurrencyID{"EUR", "USD", "GBP"}

// TestForeignCurrencies возвращает две иностранные валюты тестовых данных: первые две из EUR, USD, GBP,
// отличные от валюты БД по умолчанию def (она может быть любой, в том числе пользовательской).
func TestForeignCurrencies(def CurrencyID) [2]CurrencyID {
	var res [2]CurrencyID
	n := 0
	for _, c := range testForeignCandidates {
		if c != def && n < len(res) {
			res[n] = c
			n++
		}
	}
	return res
}

// DefaultChart возвращает план счетов по умолчанию: корневые счета и под капиталом счета результата закрытия периода
// в валюте БД.
func DefaultChart() []ChartAccount { return buildChart(false, [2]CurrencyID{}) }

// TestChart возвращает тестовый план счетов с вложенными счетами, в том числе со счетами в иностранных
// валютах (TestForeignCurrencies для валюты БД по умолчанию def).
func TestChart(def CurrencyID) []ChartAccount { return buildChart(true, TestForeignCurrencies(def)) }

// ChartCounterparty - контрагент справочника, создаваемый вместе с БД; NameKey - ключ перевода названия.
type ChartCounterparty struct {
	// Code - код сегмента (не зависит от языка БД).
	Code     CounterpartyCode
	NameKey  string
	Children []ChartCounterparty
}

// Коды контрагентов тестового справочника.
const (
	TestCounterpartyPartners   CounterpartyCode = "PARTNERS"
	TestCounterpartyLandlord   CounterpartyCode = "LANDLORD"
	TestCounterpartyFriend     CounterpartyCode = "FRIEND"
	TestCounterpartyEmployer   CounterpartyCode = "EMPLOYER"
	TestCounterpartyTax        CounterpartyCode = "TAX"
	TestCounterpartyUnion      CounterpartyCode = "UNION"
	TestCounterpartyBank       CounterpartyCode = "BANK"
	testCounterpartyNamePrefix                  = "counterparty."
)

// cp создает контрагента справочника; ключ названия - "counterparty.<slug>", slug - код в нижнем регистре.
func cp(code CounterpartyCode, children ...ChartCounterparty) ChartCounterparty {
	return ChartCounterparty{Code: code, NameKey: testCounterpartyNamePrefix + strings.ToLower(string(code)), Children: children}
}

// DefaultCounterparties возвращает справочник контрагентов новой БД: пустой.
func DefaultCounterparties() []ChartCounterparty { return nil }

// TestCounterparties возвращает небольшое дерево контрагентов тестовых данных: группа "Партнеры" (арендодатель,
// друг), работодатель, налоговая служба, профсоюз и банк (контрагент договоров вклада) верхнего уровня.
func TestCounterparties() []ChartCounterparty {
	return []ChartCounterparty{
		cp(TestCounterpartyPartners, cp(TestCounterpartyLandlord), cp(TestCounterpartyFriend)),
		cp(TestCounterpartyEmployer),
		cp(TestCounterpartyTax),
		cp(TestCounterpartyUnion),
		cp(TestCounterpartyBank),
	}
}
