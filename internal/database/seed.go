package database

import (
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// CreateParams - параметры создаваемой БД.
type CreateParams struct {
	Title    string
	Language i18n.Lang
	Currency ledger.Currency
	// CodeSeparator, DateFormat, TimeFormat и DecimalSeparator - форматы отображения (см. ledger.Formats).
	CodeSeparator    string
	DateFormat       string
	TimeFormat       string
	DecimalSeparator string
	TestData         bool
}

// Formats возвращает форматы отображения из параметров.
func (p CreateParams) Formats() ledger.Formats {
	return ledger.Formats{CodeSeparator: p.CodeSeparator, DateFormat: p.DateFormat, TimeFormat: p.TimeFormat,
		DecimalSeparator: p.DecimalSeparator}
}

// Validate проверяет параметры, не обращаясь к файловой системе; возвращает все нарушения сразу.
func (p CreateParams) Validate() []ledger.Violation {
	return ledger.ValidateCreateParams(p.Title, p.Language, p.Currency, p.Formats())
}

// buildCurrencies возвращает справочник валют новой БД: только валюта пользователя, а с тестовыми данными -
// еще иностранные валюты тестовых данных (ledger.TestForeignCurrencies) из списка ISO 4217 на языке lang.
// Конфликт названий проверяется в CreateParams.Validate.
func buildCurrencies(lang i18n.Lang, user ledger.Currency, testData bool) []ledger.Currency {
	res := []ledger.Currency{user}
	if !testData {
		return res
	}
	foreign := ledger.TestForeignCurrencies(user.ID)
	for _, c := range ledger.ISOCurrencies(lang) {
		if c.ID == foreign[0] || c.ID == foreign[1] {
			res = append(res, c)
		}
	}
	return res
}

// accountRow - строка плана счетов с рассчитанными вложенными множествами.
type accountRow struct {
	Lft      int64
	Rgt      int64
	Level    int64
	Code     ledger.AccountCode
	FullCode string
	Name     string
	Kind     ledger.KindID
	// Currency - валюта счета; пусто - валюта БД по умолчанию.
	Currency ledger.CurrencyID
	// CounterpartyRequired - признак "вести по контрагентам".
	CounterpartyRequired ledger.InheritedFlag
	// MoneyAccount - признак "денежный счет".
	MoneyAccount ledger.InheritedFlag
	// DefaultCounterparty - полный код контрагента по умолчанию; пусто - не задан.
	DefaultCounterparty string
	// PeriodClose - роль счета в закрытии периода; пусто - нет.
	PeriodClose ledger.PeriodCloseRole
}

// buildAccounts раскладывает план счетов в строки в порядке обхода в глубину (родитель перед потомками).
// Нумерация lft/rgt сквозная на весь лес; level у счетов верхнего уровня равен 0.
func buildAccounts(chart []ledger.ChartAccount, lang i18n.Lang) []accountRow {
	var rows []accountRow
	counter := int64(1)
	var walk func(accs []ledger.ChartAccount, parents []ledger.AccountCode)
	walk = func(accs []ledger.ChartAccount, parents []ledger.AccountCode) {
		for _, a := range accs {
			idx := len(rows)
			code := a.CodeIn(lang)
			path := append(append([]ledger.AccountCode(nil), parents...), code)
			name := i18n.T(lang, a.NameKey)
			if a.Currency != "" {
				name += " " + string(a.Currency)
			}
			rows = append(rows, accountRow{
				Lft:                  counter,
				Level:                int64(len(parents)),
				Code:                 code,
				FullCode:             ledger.FullCode(path...),
				Name:                 name,
				Kind:                 a.Kind,
				Currency:             a.Currency,
				CounterpartyRequired: a.CounterpartyRequired,
				MoneyAccount:         a.MoneyAccount,
				DefaultCounterparty:  a.DefaultCounterparty,
				PeriodClose:          a.PeriodClose,
			})
			counter++
			walk(a.Children, path)
			rows[idx].Rgt = counter
			counter++
		}
	}
	walk(chart, nil)
	return rows
}

// counterpartyRow - строка справочника контрагентов с рассчитанными вложенными множествами.
type counterpartyRow struct {
	Lft      int64
	Rgt      int64
	Level    int64
	Code     ledger.CounterpartyCode
	FullCode string
	Name     string
}

// buildCounterparties раскладывает дерево контрагентов в строки в порядке обхода в глубину (как buildAccounts).
func buildCounterparties(tree []ledger.ChartCounterparty, lang i18n.Lang) []counterpartyRow {
	var rows []counterpartyRow
	counter := int64(1)
	var walk func(nodes []ledger.ChartCounterparty, parents []ledger.CounterpartyCode)
	walk = func(nodes []ledger.ChartCounterparty, parents []ledger.CounterpartyCode) {
		for _, n := range nodes {
			idx := len(rows)
			path := append(append([]ledger.CounterpartyCode(nil), parents...), n.Code)
			rows = append(rows, counterpartyRow{Lft: counter, Level: int64(len(parents)), Code: n.Code,
				FullCode: ledger.CounterpartyFullCode(path...), Name: i18n.T(lang, n.NameKey)})
			counter++
			walk(n.Children, path)
			rows[idx].Rgt = counter
			counter++
		}
	}
	walk(tree, nil)
	return rows
}
