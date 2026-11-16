package ledger

// ChartAccount - счёт плана счетов; NameKey - ключ перевода названия.
type ChartAccount struct {
	Code     AccountCode
	NameKey  string
	Kind     KindID
	Children []ChartAccount
}

// root создаёт корневой счёт с указанными дочерними.
func root(code AccountCode, slug string, kind KindID, children ...ChartAccount) ChartAccount {
	return ChartAccount{Code: code, NameKey: "account." + slug, Kind: kind, Children: children}
}

// sub создаёт дочерний счёт; вид наследуется от корня при сборке плана.
func sub(code AccountCode, slug string, children ...ChartAccount) ChartAccount {
	return ChartAccount{Code: code, NameKey: "account." + slug, Children: children}
}

// setKind проставляет вид всем потомкам.
func setKind(accs []ChartAccount, kind KindID) {
	for i := range accs {
		accs[i].Kind = kind
		setKind(accs[i].Children, kind)
	}
}

// buildChart собирает план счетов; дочерним счетам передаётся вид корня.
func buildChart(withChildren bool) []ChartAccount {
	children := map[KindID][]ChartAccount{}
	if withChildren {
		children = map[KindID][]ChartAccount{
			KindAssets: {
				sub("10", "cash"),
				sub("20", "bank", sub("01", "bank_checking"), sub("02", "bank_savings")),
				sub("30", "receivables"),
			},
			KindLiabilities: {sub("10", "credit_card"), sub("20", "loans")},
			KindEquity:      {sub("10", "opening_balances")},
			KindIncome:      {sub("10", "salary"), sub("20", "interest")},
			KindExpenses: {
				sub("10", "food"),
				sub("20", "housing", sub("01", "rent"), sub("02", "utilities")),
				sub("30", "transport"),
			},
		}
	}
	res := []ChartAccount{
		root("1", "assets", KindAssets, children[KindAssets]...),
		root("2", "liabilities", KindLiabilities, children[KindLiabilities]...),
		root("3", "equity", KindEquity, children[KindEquity]...),
		root("4", "income", KindIncome, children[KindIncome]...),
		root("5", "expenses", KindExpenses, children[KindExpenses]...),
	}
	for i := range res {
		setKind(res[i].Children, res[i].Kind)
	}
	return res
}

// DefaultChart возвращает план счетов по умолчанию: только корневые счета.
func DefaultChart() []ChartAccount { return buildChart(false) }

// TestChart возвращает тестовый план счетов с вложенными счетами.
func TestChart() []ChartAccount { return buildChart(true) }
