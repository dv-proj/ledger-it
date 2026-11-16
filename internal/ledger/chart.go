package ledger

import "github.com/dv-proj/ledger-it/internal/i18n"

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
	Children []ChartAccount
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
	children := map[KindID][]ChartAccount{}
	rootCode := func(num, slug string) AccountCode { return AccountCode(num) }
	if withChildren {
		rootCode = func(_, slug string) AccountCode { return AccountCode(slug) }
		children = map[KindID][]ChartAccount{
			KindAssets: {
				sub("cash", "cash"),
				sub("bank", "bank", sub("checking", "bank_checking"), sub("savings", "bank_savings")),
				sub("receivables", "receivables"),
				// Счета в иностранных валютах (только тестовый план).
				sub("foreign", "bank_foreign", subIn("foreign_first", "bank_foreign_account", foreign[0]),
					subIn("foreign_second", "bank_foreign_account", foreign[1])),
			},
			KindLiabilities: {sub("credit_card", "credit_card"), sub("loans", "loans")},
			KindEquity:      {sub("opening", "opening_balances")},
			KindIncome:      {sub("salary", "salary"), sub("interest", "interest"), subIn("freelance", "freelance", foreign[1])},
			KindExpenses: {
				sub("food", "food"),
				sub("housing", "housing", sub("rent", "rent"), sub("utilities", "utilities")),
				sub("transport", "transport"),
				sub("travel", "travel", subIn("abroad", "travel_abroad", foreign[0])),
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

// DefaultChart возвращает план счетов по умолчанию: только корневые счета.
func DefaultChart() []ChartAccount { return buildChart(false, [2]CurrencyID{}) }

// TestChart возвращает тестовый план счетов с вложенными счетами, в том числе со счетами в иностранных
// валютах (TestForeignCurrencies для валюты БД по умолчанию def).
func TestChart(def CurrencyID) []ChartAccount { return buildChart(true, TestForeignCurrencies(def)) }
