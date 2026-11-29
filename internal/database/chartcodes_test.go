package database

import "github.com/dv-proj/ledger-it/internal/ledger"

// Полные коды счетов тестового плана (ledger.TestChart) на языке en_US - язык БД, который создает
// testEnv.params по умолчанию. Тесты ссылаются на счета через эти константы, а не через литералы.
var (
	cAssets      = tc("assets")
	cCash        = tc("assets", "cash")
	cBank        = tc("assets", "bank")
	cChecking    = tc("assets", "bank", "checking")
	cSavings     = tc("assets", "bank", "savings")
	cReceivables = tc("assets", "receivables")
	cGoods       = tc("assets", "goods")
	cMaterials   = tc("assets", "materials")
	cForeign     = tc("assets", "foreign")
	cForeignA    = tc("assets", "foreign", "foreign_first")
	cForeignB    = tc("assets", "foreign", "foreign_second")
	cLiabilities = tc("liabilities")
	cCreditCard  = tc("liabilities", "credit_card")
	cEquity      = tc("equity")
	cOpening     = tc("equity", "opening")
	cSalary      = tc("income", "salary")
	cInterest    = tc("income", "interest")
	cExpenses    = tc("expenses")
	cFood        = tc("expenses", "food")
	cRent        = tc("expenses", "housing", "rent")
	cLoans       = tc("liabilities", "loans")
	cTransport   = tc("expenses", "transport")
	// cTrading - группа торговых счетов (счет верхнего уровня), счета валют - cTradingOf.
	cTrading = tc("trading")
)

// tc строит полный код счета тестового плана на языке en_US.
func tc(slugs ...string) string { return ledger.ChartFullCode("en_US", slugs...) }

// cTradingOf возвращает полный код торгового счета валюты cur.
func cTradingOf(cur string) string { return cTrading + ledger.FullCodeSeparator + cur }

// q заключает полный код в одинарные кавычки для вставки в текст SQL-запроса.
func q(code string) string { return "'" + code + "'" }
