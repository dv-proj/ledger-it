package ledger

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Путь поля "операция в целом" и ключи переводов нарушений проведения.
const (
	FieldBatchLines = "lines"

	KeyBatchLinesRequired   = "error.batch_lines_required"
	KeyBatchAccountRequired = "error.batch_account_required"
	KeyBatchAmountZero      = "error.batch_amount_zero"
	KeyBatchCurrenciesLimit = "error.batch_currencies_limit"
	KeyBatchUnbalanced      = "error.batch_unbalanced"
	KeyBatchRateSign        = "error.batch_rate_sign"
	KeyBatchRateConflict    = "error.batch_rate_conflict"
	KeyBatchAlreadyPosted   = "error.batch_already_posted"
	KeyBatchNotPosted       = "error.batch_not_posted"
)

// MaxBatchCurrencies - наибольшее число разных валют в проводках одной операции.
const MaxBatchCurrencies = 2

// ErrAmountOverflow - сумма вышла за пределы int64.
var ErrAmountOverflow = errors.New("amount overflow")

// AddAmounts складывает суммы с проверкой переполнения.
func AddAmounts(a, b Amount) (Amount, error) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, fmt.Errorf("%w: %d + %d", ErrAmountOverflow, a, b)
	}
	return s, nil
}

// NegateAmount меняет знак суммы с проверкой переполнения.
func NegateAmount(a Amount) (Amount, error) {
	if a == math.MinInt64 {
		return 0, fmt.Errorf("%w: -(%d)", ErrAmountOverflow, a)
	}
	return -a, nil
}

// PostingLine - сохраненная проводка со сведениями о счете, нужными для проведения.
type PostingLine struct {
	// Index - номер проводки в порядке id (с 0); по нему строится путь поля нарушения.
	Index int
	// Account - счет проводки; 0 - счет не выбран (черновая строка).
	Account AccountID
	// FullCode - полный код счета.
	FullCode string
	// Trading - счет торговый (помечен валютой trading_currency_id).
	Trading bool
	// Currency - валюта счета.
	Currency Currency
	Amount   Amount
}

// TradingLine - проводка по торговому счету валюты, добавляемая при проведении.
type TradingLine struct {
	Currency CurrencyID
	Amount   Amount
}

// PostingPlan - что нужно сделать при проведении сверх проверок.
type PostingPlan struct {
	// Rate - курс, следующий из операции, в нормализованном виде; nil - курс не выводится.
	Rate *ExchangeRateInput
	// TradingLines - проводки по торговым счетам, которые добавляются в операцию (по валютам по возрастанию кода).
	TradingLines []TradingLine
}

// PlanPosting проверяет сохраненные проводки операции на дату dateTime и строит план проведения.
// Сначала - структурные правила (дата, счет и сумма каждой строки, не меньше двух полных строк, не больше
// MaxBatchCurrencies валют); при их нарушении дальнейшие правила не проверяются. Затем - обмен валют: если
// у проводок по обычным (не торговым) счетам ровно две валюты и их суммы не обе нулевые, суммы должны быть
// ненулевыми и разного знака, а их модули задают курс (FromAmount единиц первой по коду валюты = ToAmount
// единиц второй). Если проводок по торговым счетам в операции нет, в план добавляются проводки, обнуляющие
// сумму каждой из двух валют. Наконец, сумма проводок в каждой валюте (с добавленными) должна быть нулевой.
// Возвращает все нарушения; переполнение сумм - ошибка ErrAmountOverflow.
func PlanPosting(dateTime int64, lines []PostingLine) (PostingPlan, []Violation, error) {
	var vs []Violation
	if !ValidDateTime(dateTime) {
		vs = append(vs, InvalidBatchDate(dateTime))
	}
	vs = append(vs, postingLineViolations(lines)...)
	if len(vs) > 0 {
		return PostingPlan{}, vs, nil
	}
	sums, err := sumPostingLines(lines)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	var plan PostingPlan
	if len(sums.ordinary) == MaxBatchCurrencies {
		if plan, vs, err = planConversion(dateTime, &sums); err != nil {
			return PostingPlan{}, nil, err
		}
	}
	for _, c := range sortedCurrencies(sums.totals) {
		if sums.totals[c] != 0 {
			vs = append(vs, BatchUnbalanced(c, sums.totals[c], sums.denoms[c]))
		}
	}
	return plan, vs, nil
}

// postingSums - итоги проводок операции по валютам.
type postingSums struct {
	// totals - все проводки, ordinary - проводки по обычным (не торговым) счетам.
	totals, ordinary map[CurrencyID]Amount
	denoms           map[CurrencyID]Denom
	// hasTrading - в операции есть проводки по торговым счетам.
	hasTrading bool
}

// sumPostingLines считает итоги проводок по валютам с проверкой переполнения.
func sumPostingLines(lines []PostingLine) (postingSums, error) {
	res := postingSums{totals: map[CurrencyID]Amount{}, ordinary: map[CurrencyID]Amount{}, denoms: map[CurrencyID]Denom{}}
	for _, l := range lines {
		c := l.Currency.ID
		res.denoms[c] = l.Currency.Denom
		var err error
		if res.totals[c], err = AddAmounts(res.totals[c], l.Amount); err != nil {
			return postingSums{}, err
		}
		if l.Trading {
			res.hasTrading = true
			continue
		}
		if res.ordinary[c], err = AddAmounts(res.ordinary[c], l.Amount); err != nil {
			return postingSums{}, err
		}
	}
	return res, nil
}

// planConversion разбирает обмен двух валют обычных проводок: курс (или нарушение знаков) и, если
// проводок по торговым счетам нет, обнуляющие проводки по торговым счетам; их суммы добавляются в sums.totals.
func planConversion(dateTime int64, sums *postingSums) (PostingPlan, []Violation, error) {
	cur := sortedCurrencies(sums.ordinary)
	c1, c2 := cur[0], cur[1]
	s1, s2 := sums.ordinary[c1], sums.ordinary[c2]
	if s1 == 0 && s2 == 0 {
		return PostingPlan{}, nil, nil
	}
	var plan PostingPlan
	var vs []Violation
	if s1 == 0 || s2 == 0 || (s1 > 0) == (s2 > 0) {
		vs = append(vs, BatchRateSign(c1, c2))
	} else {
		rate, err := impliedRate(dateTime, c1, c2, s1, s2)
		if err != nil {
			return PostingPlan{}, nil, err
		}
		plan.Rate = &rate
	}
	if sums.hasTrading {
		return plan, vs, nil
	}
	for _, c := range cur {
		if sums.ordinary[c] == 0 {
			continue
		}
		amount, err := NegateAmount(sums.ordinary[c])
		if err != nil {
			return PostingPlan{}, nil, err
		}
		plan.TradingLines = append(plan.TradingLines, TradingLine{Currency: c, Amount: amount})
		if sums.totals[c], err = AddAmounts(sums.totals[c], amount); err != nil {
			return PostingPlan{}, nil, err
		}
	}
	return plan, vs, nil
}

// impliedRate строит нормализованный курс по суммам разного знака: |s1| единиц c1 = |s2| единиц c2.
func impliedRate(dateTime int64, c1, c2 CurrencyID, s1, s2 Amount) (ExchangeRateInput, error) {
	a1, err := absAmount(s1)
	if err != nil {
		return ExchangeRateInput{}, err
	}
	a2, err := absAmount(s2)
	if err != nil {
		return ExchangeRateInput{}, err
	}
	return ExchangeRateInput{DateTime: dateTime, From: c1, To: c2, FromAmount: a1, ToAmount: a2}.Normalize(), nil
}

// absAmount возвращает модуль суммы с проверкой переполнения.
func absAmount(a Amount) (Amount, error) {
	if a < 0 {
		return NegateAmount(a)
	}
	return a, nil
}

// postingLineViolations проверяет каждую строку (счет выбран, сумма ненулевая), число
// полных строк и число валют.
func postingLineViolations(lines []PostingLine) []Violation {
	var vs []Violation
	complete := 0
	currencies := map[CurrencyID]Amount{}
	for _, l := range lines {
		if l.Account == 0 {
			vs = append(vs, BatchAccountRequired(l.Index))
		}
		if l.Amount == 0 {
			vs = append(vs, BatchAmountZero(l.Index))
		}
		if l.Account != 0 {
			currencies[l.Currency.ID] = 0
			if l.Amount != 0 {
				complete++
			}
		}
	}
	if complete < 2 {
		vs = append(vs, Violation{Field: FieldBatchLines, Key: KeyBatchLinesRequired,
			Message: fmt.Sprintf("batch has %d complete lines, want at least 2", complete)})
	}
	if len(currencies) > MaxBatchCurrencies {
		vs = append(vs, BatchCurrenciesLimit(sortedCurrencies(currencies)))
	}
	return vs
}

// sortedCurrencies возвращает ключи по возрастанию кода валюты.
func sortedCurrencies(m map[CurrencyID]Amount) []CurrencyID {
	res := make([]CurrencyID, 0, len(m))
	for c := range m {
		res = append(res, c)
	}
	slices.Sort(res)
	return res
}

// AccountDelta - изменение остатка счета.
type AccountDelta struct {
	Account AccountID
	Amount  Amount
}

// AccountDeltas суммирует проводки по счетам (по возрастанию id); при revert знаки меняются (снятие
// проведения). Строки без счета пропускаются. Переполнение - ErrAmountOverflow.
func AccountDeltas(lines []PostingLine, revert bool) ([]AccountDelta, error) {
	sums := map[AccountID]Amount{}
	for _, l := range lines {
		if l.Account == 0 {
			continue
		}
		amount := l.Amount
		if revert {
			var err error
			if amount, err = NegateAmount(amount); err != nil {
				return nil, err
			}
		}
		s, err := AddAmounts(sums[l.Account], amount)
		if err != nil {
			return nil, err
		}
		sums[l.Account] = s
	}
	res := make([]AccountDelta, 0, len(sums))
	for a, s := range sums {
		res = append(res, AccountDelta{Account: a, Amount: s})
	}
	slices.SortFunc(res, func(x, y AccountDelta) int { return cmp.Compare(x.Account, y.Account) })
	return res, nil
}

// LineAmountField возвращает путь поля суммы проводки с номером i.
func LineAmountField(i int) string { return "lines[" + strconv.Itoa(i) + "].amount" }

// BatchAccountRequired создает нарушение "у проводки не выбран счет".
func BatchAccountRequired(index int) Violation {
	return Violation{Field: LineAccountField(index), Key: KeyBatchAccountRequired,
		Message: fmt.Sprintf("line %d has no account", index)}
}

// BatchAmountZero создает нарушение "сумма проводки нулевая".
func BatchAmountZero(index int) Violation {
	return Violation{Field: LineAmountField(index), Key: KeyBatchAmountZero,
		Message: fmt.Sprintf("line %d has a zero amount", index)}
}

// BatchCurrenciesLimit создает нарушение "в операции больше MaxBatchCurrencies валют".
func BatchCurrenciesLimit(currencies []CurrencyID) Violation {
	ids := make([]string, len(currencies))
	for i, c := range currencies {
		ids[i] = string(c)
	}
	list := strings.Join(ids, ", ")
	return Violation{Field: FieldBatchLines, Key: KeyBatchCurrenciesLimit, Params: map[string]string{"currencies": list},
		Message: fmt.Sprintf("batch uses %d currencies (%s), at most %d allowed", len(ids), list, MaxBatchCurrencies)}
}

// BatchUnbalanced создает нарушение "сумма проводок в валюте не равна нулю"; sum - в минимальных единицах.
func BatchUnbalanced(currency CurrencyID, sum Amount, denom Denom) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchUnbalanced,
		Params: map[string]string{"currency_id": string(currency), "sum": strconv.FormatInt(int64(sum), 10),
			"denom": strconv.FormatInt(int64(denom), 10)},
		Message: fmt.Sprintf("batch is unbalanced in %s by %d minimal units", currency, sum)}
}

// BatchRateSign создает нарушение "суммы двух валют обмена должны быть ненулевыми и разного знака".
func BatchRateSign(from, to CurrencyID) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchRateSign,
		Params:  map[string]string{"from": string(from), "to": string(to)},
		Message: fmt.Sprintf("amounts in %s and %s must be non-zero and of opposite signs", from, to)}
}

// BatchRateConflict создает нарушение "на то же время для пары уже сохранен другой курс".
func BatchRateConflict(existing, implied ExchangeRateInput) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchRateConflict,
		Params: map[string]string{"from": string(implied.From), "to": string(implied.To),
			"date_time":            strconv.FormatInt(implied.DateTime, 10),
			"existing_from_amount": strconv.FormatInt(int64(existing.FromAmount), 10),
			"existing_to_amount":   strconv.FormatInt(int64(existing.ToAmount), 10),
			"new_from_amount":      strconv.FormatInt(int64(implied.FromAmount), 10),
			"new_to_amount":        strconv.FormatInt(int64(implied.ToAmount), 10)},
		Message: fmt.Sprintf("exchange rate %s/%s at %d is %d/%d, the batch implies %d/%d", implied.From, implied.To,
			implied.DateTime, existing.FromAmount, existing.ToAmount, implied.FromAmount, implied.ToAmount)}
}

// BatchAlreadyPosted создает нарушение "операция уже проведена".
func BatchAlreadyPosted() Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchAlreadyPosted, Message: "batch is already posted"}
}

// BatchNotPosted создает нарушение "операция не проведена".
func BatchNotPosted() Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchNotPosted, Message: "batch is not posted"}
}
