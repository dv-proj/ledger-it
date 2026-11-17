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

	KeyBatchLinesRequired           = "error.batch_lines_required"
	KeyBatchAccountRequired         = "error.batch_account_required"
	KeyBatchAmountZero              = "error.batch_amount_zero"
	KeyBatchSingleCurrency          = "error.batch_single_currency"
	KeyBatchExchangeCurrencies      = "error.batch_exchange_currencies"
	KeyBatchTradingAccountForbidden = "error.batch_trading_account_forbidden"
	KeyBatchUnbalanced              = "error.batch_unbalanced"
	KeyBatchRateSign                = "error.batch_rate_sign"
	KeyBatchRateConflict            = "error.batch_rate_conflict"
	KeyBatchAlreadyPosted           = "error.batch_already_posted"
	KeyBatchNotPosted               = "error.batch_not_posted"
)

// ExchangeCurrencies - число валют обычных проводок обмена валют.
const ExchangeCurrencies = 2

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
	// Counterparty - контрагент проводки; 0 - не выбран.
	Counterparty CounterpartyID
	// CounterpartyRequired - действующий признак счета "вести по контрагентам" (см. AccountRow).
	CounterpartyRequired bool
}

// TradingLine - служебная проводка по торговому счету валюты, добавляемая при проведении обмена.
type TradingLine struct {
	Currency CurrencyID
	Amount   Amount
}

// PostingPlan - что нужно сделать при проведении сверх проверок.
type PostingPlan struct {
	// Rate - курс, следующий из операции, в нормализованном виде; nil - курс не выводится.
	Rate *ExchangeRateInput
	// ReplaceTrading - существующие проводки операции по торговым счетам удаляются (они служебные) и
	// заменяются на TradingLines.
	ReplaceTrading bool
	// TradingLines - проводки по торговым счетам, которые добавляются в операцию (по валютам по возрастанию кода).
	TradingLines []TradingLine
}

// PlanPosting проверяет сохраненные проводки операции типа op на дату dateTime и строит план проведения.
// Сначала - структурные правила (дата, счет и сумма каждой строки, контрагент обычной строки с выбранным
// счетом по действующему признаку счета, не меньше двух полных строк); при их
// нарушении дальнейшие правила не проверяются. Затем - правила типа:
//   - money_move: все проводки в одной валюте, торговых счетов нет (каждая такая проводка - нарушение),
//     сумма проводок нулевая; курс не выводится.
//   - currency_exchange: проводки по обычным (не торговым) счетам - ровно в двух валютах, их суммы
//     ненулевые и разного знака, модули задают курс (FromAmount единиц первой по коду валюты = ToAmount
//     единиц второй). Проводки по торговым счетам служебные: план удаляет их и добавляет проводки,
//     обнуляющие сумму каждой из двух валют, поэтому баланс проверять не нужно.
//
// Возвращает все найденные нарушения; переполнение сумм - ошибка ErrAmountOverflow. Тип без правил
// (неизвестный) проверяется только структурно.
func PlanPosting(op OperationID, dateTime int64, lines []PostingLine) (PostingPlan, []Violation, error) {
	var vs []Violation
	if !ValidDateTime(dateTime) {
		vs = append(vs, InvalidBatchDate(dateTime))
	}
	vs = append(vs, postingLineViolations(lines)...)
	if len(vs) > 0 {
		return PostingPlan{}, vs, nil
	}
	switch op {
	case MoneyMove:
		return planMoneyMove(lines)
	case CurrencyExchange:
		return planExchange(dateTime, lines)
	}
	return PostingPlan{}, nil, nil
}

// currencySums - итоги проводок по валютам.
type currencySums struct {
	sums   map[CurrencyID]Amount
	denoms map[CurrencyID]Denom
}

// sumPostingLines считает итоги проводок по валютам с проверкой переполнения; проводки по торговым
// счетам учитываются только при withTrading.
func sumPostingLines(lines []PostingLine, withTrading bool) (currencySums, error) {
	res := currencySums{sums: map[CurrencyID]Amount{}, denoms: map[CurrencyID]Denom{}}
	for _, l := range lines {
		if l.Trading && !withTrading {
			continue
		}
		c := l.Currency.ID
		res.denoms[c] = l.Currency.Denom
		var err error
		if res.sums[c], err = AddAmounts(res.sums[c], l.Amount); err != nil {
			return currencySums{}, err
		}
	}
	return res, nil
}

// planMoneyMove проверяет движение денег: без торговых счетов, в одной валюте, с нулевой суммой.
func planMoneyMove(lines []PostingLine) (PostingPlan, []Violation, error) {
	var vs []Violation
	for _, l := range lines {
		if l.Trading {
			vs = append(vs, BatchTradingAccountForbidden(l.Index))
		}
	}
	sums, err := sumPostingLines(lines, true)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	cur := sortedCurrencies(sums.sums)
	if len(cur) > 1 {
		return PostingPlan{}, append(vs, BatchSingleCurrency(cur)), nil
	}
	for _, c := range cur {
		if sums.sums[c] != 0 {
			vs = append(vs, BatchUnbalanced(c, sums.sums[c], sums.denoms[c]))
		}
	}
	return PostingPlan{}, vs, nil
}

// planExchange разбирает обмен двух валют обычных проводок: курс (или нарушение знаков) и служебные
// проводки по торговым счетам, обнуляющие сумму каждой валюты.
func planExchange(dateTime int64, lines []PostingLine) (PostingPlan, []Violation, error) {
	sums, err := sumPostingLines(lines, false)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	cur := sortedCurrencies(sums.sums)
	if len(cur) != ExchangeCurrencies {
		return PostingPlan{}, []Violation{BatchExchangeCurrencies(cur)}, nil
	}
	c1, c2 := cur[0], cur[1]
	s1, s2 := sums.sums[c1], sums.sums[c2]
	if s1 == 0 || s2 == 0 || (s1 > 0) == (s2 > 0) {
		return PostingPlan{}, []Violation{BatchRateSign(c1, c2)}, nil
	}
	rate, err := impliedRate(dateTime, c1, c2, s1, s2)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	plan := PostingPlan{Rate: &rate, ReplaceTrading: true}
	for _, c := range cur {
		amount, nerr := NegateAmount(sums.sums[c])
		if nerr != nil {
			return PostingPlan{}, nil, nerr
		}
		plan.TradingLines = append(plan.TradingLines, TradingLine{Currency: c, Amount: amount})
	}
	return plan, nil, nil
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

// postingLineViolations проверяет каждую строку (счет выбран, сумма ненулевая) и число полных строк.
func postingLineViolations(lines []PostingLine) []Violation {
	var vs []Violation
	complete := 0
	for _, l := range lines {
		if l.Account == 0 {
			vs = append(vs, BatchAccountRequired(l.Index))
		}
		if l.Amount == 0 {
			vs = append(vs, BatchAmountZero(l.Index))
		}
		if l.Account != 0 {
			if l.Amount != 0 {
				complete++
			}
			vs = append(vs, counterpartyViolations(l)...)
		}
	}
	if complete < 2 {
		vs = append(vs, Violation{Field: FieldBatchLines, Key: KeyBatchLinesRequired,
			Message: fmt.Sprintf("batch has %d complete lines, want at least 2", complete)})
	}
	return vs
}

// counterpartyViolations проверяет контрагента обычной строки с выбранным счетом: признак счета "да" - контрагент
// обязателен, "нет" (в том числе по умолчанию) - контрагента быть не должно. Строки торговых счетов служебные
// и не проверяются.
func counterpartyViolations(l PostingLine) []Violation {
	switch {
	case l.Trading:
		return nil
	case l.CounterpartyRequired && l.Counterparty == 0:
		return []Violation{BatchCounterpartyRequired(l.Index)}
	case !l.CounterpartyRequired && l.Counterparty != 0:
		return []Violation{BatchCounterpartyForbidden(l.Index)}
	}
	return nil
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

// currencyList собирает коды валют в строку через запятую.
func currencyList(currencies []CurrencyID) string {
	ids := make([]string, len(currencies))
	for i, c := range currencies {
		ids[i] = string(c)
	}
	return strings.Join(ids, ", ")
}

// BatchSingleCurrency создает нарушение "движение денег допускает одну валюту".
func BatchSingleCurrency(currencies []CurrencyID) Violation {
	list := currencyList(currencies)
	return Violation{Field: FieldBatchLines, Key: KeyBatchSingleCurrency, Params: map[string]string{"currencies": list},
		Message: fmt.Sprintf("money move must use a single currency, got %s", list)}
}

// BatchExchangeCurrencies создает нарушение "обмен валюты требует ровно две валюты".
func BatchExchangeCurrencies(currencies []CurrencyID) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchExchangeCurrencies,
		Message: fmt.Sprintf("currency exchange must use exactly %d currencies, got %d (%s)", ExchangeCurrencies,
			len(currencies), currencyList(currencies))}
}

// BatchTradingAccountForbidden создает нарушение "торговые счета в проводках вручную не используются".
func BatchTradingAccountForbidden(index int) Violation {
	return Violation{Field: LineAccountField(index), Key: KeyBatchTradingAccountForbidden,
		Message: fmt.Sprintf("line %d uses a trading account", index)}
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
