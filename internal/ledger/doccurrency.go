package ledger

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// Общие правила документов в двух валютах (закупка, продажа, складской журнал): подбор счета по валюте, распределение
// суммы во второй валюте по строкам и пересчет по курсу документа.

// KeyAccountCurrencySubaccountMissing - у счета нет ни подходящей валюты, ни прямого субсчета в одной из нужных валют.
const KeyAccountCurrencySubaccountMissing = "error.account_currency_subaccount_missing"

// CurrencyCandidate - счет-кандидат подбора по валюте: действующий счет или его прямой субсчет.
type CurrencyCandidate struct {
	Account InventAccount
	Virtual bool
	Trading bool
}

// usable сообщает, что на счет-кандидат можно провести сумму в валюте c: он не виртуальный, не торговый и в валюте c.
func (c CurrencyCandidate) usable(cur CurrencyID) bool {
	return c.Account.ID != 0 && !c.Virtual && !c.Trading && c.Account.Currency.ID == cur
}

// PickCurrencyAccount подбирает счет по валюте: base - действующий счет (например, счета расходов группы), children -
// его прямые субсчета в порядке lft, prefer - допустимые валюты по убыванию предпочтения (пустые значения
// пропускаются). Если base годится для одной из валют prefer, берется он; иначе первый годный субсчет в валюте
// prefer[0], затем prefer[1] и т. д. (поиск по валюте счета, не по коду). ok = false - подходящего счета нет.
func PickCurrencyAccount(base CurrencyCandidate, children []CurrencyCandidate, prefer []CurrencyID) (InventAccount, bool) {
	for _, cur := range prefer {
		if cur != "" && base.usable(cur) {
			return base.Account, true
		}
	}
	for _, cur := range prefer {
		if cur == "" {
			continue
		}
		for _, c := range children {
			if c.usable(cur) {
				return c.Account, true
			}
		}
	}
	return InventAccount{}, false
}

// DocCurrencies возвращает различные непустые валюты в порядке первого появления.
func DocCurrencies(currencies ...CurrencyID) []CurrencyID {
	var res []CurrencyID
	for _, c := range currencies {
		if c != "" && !slices.Contains(res, c) {
			res = append(res, c)
		}
	}
	return res
}

// JoinCurrencies соединяет коды валют через ", " (параметр currencies нарушений).
func JoinCurrencies(currencies []CurrencyID) string {
	parts := make([]string, len(currencies))
	for i, c := range currencies {
		parts[i] = string(c)
	}
	return strings.Join(parts, ", ")
}

// AccountCurrencySubaccountMissing создает нарушение "у счета account (полный код) нет субсчета в валютах prefer" для
// поля field.
func AccountCurrencySubaccountMissing(field, account string, prefer []CurrencyID) Violation {
	cur := JoinCurrencies(DocCurrencies(prefer...))
	return Violation{Field: field, Key: KeyAccountCurrencySubaccountMissing,
		Params:  map[string]string{ParamAccount: account, "currencies": cur},
		Message: fmt.Sprintf("account %q has no subaccount in %s", account, cur)}
}

// AllocateAmount распределяет total по строкам пропорционально весам weights: доля строки - целая часть
// total * w / сумма весов (с отбрасыванием дробной части к нулю), остаток округления - в строку с наибольшим |w| (при
// равенстве - в первую из них). Если сумма весов нулевая, весь total - в строку с наибольшим |w|. Пустой weights - nil.
// Результат не переполняется: доли по модулю не больше |total|, кроме случая весов разного знака, где переполнение -
// ErrAmountOverflow.
func AllocateAmount(total Amount, weights []Amount) ([]Amount, error) {
	if len(weights) == 0 {
		return nil, nil
	}
	largest := 0
	sum := new(big.Int)
	for i, w := range weights {
		sum.Add(sum, big.NewInt(int64(w)))
		if magnitude(w).Cmp(magnitude(weights[largest])) > 0 {
			largest = i
		}
	}
	res := make([]Amount, len(weights))
	if sum.Sign() == 0 {
		res[largest] = total
		return res, nil
	}
	t := big.NewInt(int64(total))
	used := new(big.Int)
	for i, w := range weights {
		share := new(big.Int).Mul(t, big.NewInt(int64(w)))
		share.Quo(share, sum)
		if !share.IsInt64() {
			return nil, fmt.Errorf("%w: share of %d", ErrAmountOverflow, total)
		}
		res[i] = Amount(share.Int64())
		used.Add(used, share)
	}
	rest := new(big.Int).Sub(t, used)
	last := new(big.Int).Add(big.NewInt(int64(res[largest])), rest)
	if !last.IsInt64() {
		return nil, fmt.Errorf("%w: share of %d", ErrAmountOverflow, total)
	}
	res[largest] = Amount(last.Int64())
	return res, nil
}

// magnitude возвращает модуль суммы (для сравнения весов; MinInt64 сравнивается как наибольший).
func magnitude(a Amount) *big.Int {
	return new(big.Int).Abs(big.NewInt(int64(a)))
}

// ConvertByRate пересчитывает amount по курсу документа "from единиц = to единиц второй валюты": amount * to / from с
// округлением от нуля при .5. from = 0 - ok = false; результат вне int64 - ErrAmountOverflow.
func ConvertByRate(amount, from, to Amount) (res Amount, ok bool, err error) {
	if from == 0 {
		return 0, false, nil
	}
	num := new(big.Int).Mul(big.NewInt(int64(amount)), big.NewInt(int64(to)))
	den := big.NewInt(int64(from))
	if den.Sign() < 0 {
		num.Neg(num)
		den.Neg(den)
	}
	q := divRound(num, den)
	if !q.IsInt64() {
		return 0, false, fmt.Errorf("%w: %d * %d / %d", ErrAmountOverflow, amount, to, from)
	}
	return Amount(q.Int64()), true, nil
}
