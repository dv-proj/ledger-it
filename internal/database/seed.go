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

// Validate проверяет параметры, не обращаясь к файловой системе; возвращает *ValidationError
// со всеми нарушениями сразу.
func (p CreateParams) Validate() error {
	return violationsError(ledger.ValidateCreateParams(p.Title, p.Language, p.Currency, p.Formats()))
}

// buildCurrencies возвращает справочник валют новой БД: ISO 4217 плюс валюта пользователя
// (с тем же кодом - вместо ISO-записи). Конфликт названий проверяется в CreateParams.Validate.
func buildCurrencies(lang i18n.Lang, user ledger.Currency) []ledger.Currency {
	iso := ledger.ISOCurrencies(lang)
	res := make([]ledger.Currency, 0, len(iso)+1)
	replaced := false
	for _, c := range iso {
		if c.ID == user.ID {
			res = append(res, user)
			replaced = true
			continue
		}
		res = append(res, c)
	}
	if !replaced {
		res = append(res, user)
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
				Lft:      counter,
				Level:    int64(len(parents)),
				Code:     code,
				FullCode: ledger.FullCode(path...),
				Name:     name,
				Kind:     a.Kind,
				Currency: a.Currency,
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
