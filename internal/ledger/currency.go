package ledger

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sync"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// CurrencyID - код валюты, например "USD".
type CurrencyID string

// Denom - число минимальных единиц в одной целой единице валюты.
type Denom int64

// Amount - сумма в минимальных единицах.
type Amount int64

// Currency - валюта. Пустой Symbol означает отсутствие символа.
type Currency struct {
	ID     CurrencyID
	Symbol string
	Name   string
	Denom  Denom
}

const maxSymbolRunes = 8

var currencyIDRe = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,9}$`)

// Denoms возвращает допустимые значения Denom.
func Denoms() []Denom {
	return []Denom{1, 10, 100, 1000, 10000, 100000, 1000000}
}

// Valid сообщает, допустим ли Denom.
func (d Denom) Valid() bool {
	for _, v := range Denoms() {
		if v == d {
			return true
		}
	}
	return false
}

// Validate проверяет валюту и возвращает первое нарушение.
func (c Currency) Validate() error { return firstViolation(currencyViolations(c)) }

//go:embed currencies.json
var currenciesJSON []byte

type isoEntry struct {
	ID     CurrencyID `json:"id"`
	Symbol string     `json:"symbol"`
	Denom  Denom      `json:"denom"`
}

// isoEntries разбирает встроенный справочник один раз.
var isoEntries = sync.OnceValue(func() []isoEntry {
	var res []isoEntry
	if err := json.Unmarshal(currenciesJSON, &res); err != nil {
		panic(fmt.Sprintf("parse embedded currencies: %v", err))
	}
	return res
})

func (e isoEntry) currency(lang i18n.Lang) Currency {
	return Currency{ID: e.ID, Symbol: e.Symbol, Name: i18n.T(lang, "currency."+string(e.ID)), Denom: e.Denom}
}

// ISOCurrencies возвращает встроенный список валют ISO 4217, отсортированный по ID.
func ISOCurrencies(lang i18n.Lang) []Currency {
	entries := isoEntries()
	res := make([]Currency, len(entries))
	for i, e := range entries {
		res[i] = e.currency(lang)
	}
	return res
}

// ISOCurrency возвращает встроенную валюту по коду.
func ISOCurrency(lang i18n.Lang, id CurrencyID) (Currency, bool) {
	for _, e := range isoEntries() {
		if e.ID == id {
			return e.currency(lang), true
		}
	}
	return Currency{}, false
}
