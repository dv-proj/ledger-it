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
	KeyBatchMaxCurrencies   = "error.batch_max_currencies"
	KeyBatchUnbalanced      = "error.batch_unbalanced"
	KeyBatchRateSign        = "error.batch_rate_sign"
	KeyBatchAlreadyPosted   = "error.batch_already_posted"
	KeyBatchNotPosted       = "error.batch_not_posted"
)

// MaxBatchCurrencies - наибольшее число валют в проводках одной операции.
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
	// Trading - торговый счет валюты (вид trading, не виртуальный).
	Trading bool
	// Virtual - виртуальный счет (группа): в проводках не используется.
	Virtual bool
	// Currency - валюта счета.
	Currency Currency
	Amount   Amount
	// Counterparty - контрагент проводки; 0 - не выбран.
	Counterparty CounterpartyID
	// CounterpartyRequired - действующий признак счета "вести по контрагентам" (см. AccountRow).
	CounterpartyRequired bool
	// Item - номенклатура проводки; 0 - не выбрана. ItemType - ее тип (пусто, если номенклатуры нет).
	Item     ItemID
	ItemType ItemTypeID
	// Location - место хранения проводки; 0 - не выбрано. LocationAccount и LocationAccountCode - счет склада и его
	// полный код (0 и пусто - у склада нет счета).
	Location            LocationID
	LocationAccount     AccountID
	LocationAccountCode string
	// Qty - количество в минимальных единицах единицы измерения номенклатуры.
	Qty Quantity
}

// PostingPlan - что нужно сделать при проведении сверх проверок.
type PostingPlan struct {
	// Rate - курс, следующий из операции, в нормализованном виде; nil - курс не выводится.
	Rate *ExchangeRateInput
}

// PlanPosting проверяет сохраненные проводки операции типа op на дату dateTime и строит план проведения.
// Сначала - структурные правила (дата, счет и сумма каждой строки, виртуальный счет, контрагент строки с
// выбранным счетом по действующему признаку счета, номенклатура, место хранения и количество строки, не меньше
// двух полных строк); при их нарушении дальнейшие правила не проверяются. Затем - правила типа:
//   - general: проводки не более чем в двух валютах (валюта проводки - валюта счета), сумма проводок в каждой
//     валюте нулевая. Если валют две, курс пары выводится из проводок по обычным (не торговым) счетам: их суммы
//     в обеих валютах ненулевые и разного знака, модули задают курс (FromAmount единиц первой по коду валюты =
//     ToAmount единиц второй). Торговые счета вводит пользователь, система проводки не добавляет.
//   - currency_exchange: те же правила, что у general (автоматическая операция, проводки создает разноска обмена).
//
// Правила выбирает дескриптор типа (operationDescriptors), а не сравнение с конкретным типом. Возвращает все
// найденные нарушения; переполнение сумм - ошибка ErrAmountOverflow. Тип без правил (неизвестный)
// проверяется только структурно.
func PlanPosting(op OperationID, dateTime int64, lines []PostingLine) (PostingPlan, []Violation, error) {
	var vs []Violation
	if !ValidDateTime(dateTime) {
		vs = append(vs, InvalidBatchDate(dateTime))
	}
	d := operationDescriptors[op]
	vs = append(vs, postingLineViolations(lines, d.closing)...)
	if len(vs) > 0 {
		return PostingPlan{}, vs, nil
	}
	if d.plan != nil {
		return d.plan(dateTime, lines)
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

// planGeneral проверяет общую операцию: не больше двух валют, нулевая сумма в каждой валюте, для двух валют -
// курс по проводкам обычных счетов (или нарушение знаков). Все нарушения собираются.
func planGeneral(dateTime int64, lines []PostingLine) (PostingPlan, []Violation, error) {
	all, err := sumPostingLines(lines, true)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	var vs []Violation
	cur := sortedCurrencies(all.sums)
	if len(cur) > MaxBatchCurrencies {
		vs = append(vs, BatchMaxCurrencies(cur))
	}
	for _, c := range cur {
		if all.sums[c] != 0 {
			vs = append(vs, BatchUnbalanced(c, all.sums[c], all.denoms[c]))
		}
	}
	if len(cur) != MaxBatchCurrencies {
		return PostingPlan{}, vs, nil
	}
	plain, err := sumPostingLines(lines, false)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	c1, c2 := cur[0], cur[1]
	s1, s2 := plain.sums[c1], plain.sums[c2]
	if s1 == 0 && s2 == 0 {
		// Нулевые суммы в обеих валютах: курс вывести не из чего, документ проводится без курса.
		return PostingPlan{}, vs, nil
	}
	if s1 == 0 || s2 == 0 || (s1 > 0) == (s2 > 0) {
		return PostingPlan{}, append(vs, BatchRateSign(c1, c2)), nil
	}
	rate, err := impliedRate(dateTime, c1, c2, s1, s2)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	if len(vs) > 0 {
		return PostingPlan{}, vs, nil
	}
	return PostingPlan{Rate: &rate}, nil, nil
}

// planPeriodClosing проверяет операцию закрытия периода: сумма проводок в каждой валюте нулевая (число валют не
// ограничено, курс не выводится).
func planPeriodClosing(_ int64, lines []PostingLine) (PostingPlan, []Violation, error) {
	all, err := sumPostingLines(lines, true)
	if err != nil {
		return PostingPlan{}, nil, err
	}
	var vs []Violation
	for _, c := range sortedCurrencies(all.sums) {
		if all.sums[c] != 0 {
			vs = append(vs, BatchUnbalanced(c, all.sums[c], all.denoms[c]))
		}
	}
	return PostingPlan{}, vs, nil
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

// postingLineViolations проверяет каждую строку (счет выбран; нулевая сумма допустима) и число полных строк. У
// операции закрытия периода (closing) число строк и контрагент строки не проверяются.
func postingLineViolations(lines []PostingLine, closing bool) []Violation {
	var vs []Violation
	complete := 0
	for _, l := range lines {
		if l.Account == 0 {
			vs = append(vs, BatchAccountRequired(l.Index))
		}
		if l.Account != 0 {
			complete++
			if l.Virtual {
				vs = append(vs, BatchVirtualAccount(l.Index))
			}
			if !closing {
				vs = append(vs, counterpartyViolations(l)...)
			}
		}
		vs = append(vs, StockLineViolations(l)...)
	}
	if complete < 2 && !closing {
		vs = append(vs, Violation{Field: FieldBatchLines, Key: KeyBatchLinesRequired,
			Message: fmt.Sprintf("batch has %d complete lines, want at least 2", complete)})
	}
	return vs
}

// counterpartyViolations проверяет контрагента строки с выбранным счетом: признак счета "да" - контрагент
// обязателен; при "нет" (в том числе по умолчанию) контрагента указывать можно. Запрещен он только в строке
// торгового счета, у которого действующий признак не "да" (торговый счет наследует признак группы).
func counterpartyViolations(l PostingLine) []Violation {
	switch {
	case l.CounterpartyRequired && l.Counterparty == 0:
		return []Violation{BatchCounterpartyRequired(l.Index)}
	case l.Trading && !l.CounterpartyRequired && l.Counterparty != 0:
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

// currencyList собирает коды валют в строку через запятую.
func currencyList(currencies []CurrencyID) string {
	ids := make([]string, len(currencies))
	for i, c := range currencies {
		ids[i] = string(c)
	}
	return strings.Join(ids, ", ")
}

// BatchMaxCurrencies создает нарушение "операция допускает не более двух валют".
func BatchMaxCurrencies(currencies []CurrencyID) Violation {
	list := currencyList(currencies)
	return Violation{Field: FieldBatchLines, Key: KeyBatchMaxCurrencies, Params: map[string]string{"currencies": list},
		Message: fmt.Sprintf("batch must use at most %d currencies, got %d (%s)", MaxBatchCurrencies, len(currencies), list)}
}

// BatchUnbalanced создает нарушение "сумма проводок в валюте не равна нулю"; sum - в минимальных единицах.
func BatchUnbalanced(currency CurrencyID, sum Amount, denom Denom) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchUnbalanced,
		Params: map[string]string{ParamCurrencyID: string(currency), "sum": strconv.FormatInt(int64(sum), 10),
			"denom": strconv.FormatInt(int64(denom), 10)},
		Message: fmt.Sprintf("batch is unbalanced in %s by %d minimal units", currency, sum)}
}

// BatchRateSign создает нарушение "суммы проводок по обычным счетам в двух валютах должны быть ненулевыми и разного знака".
func BatchRateSign(from, to CurrencyID) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchRateSign,
		Params:  map[string]string{"from": string(from), "to": string(to)},
		Message: fmt.Sprintf("amounts of ordinary accounts in %s and %s must be non-zero and of opposite signs", from, to)}
}

// BatchAlreadyPosted создает нарушение "операция уже проведена".
func BatchAlreadyPosted() Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchAlreadyPosted, Message: "batch is already posted"}
}

// BatchNotPosted создает нарушение "операция не проведена".
func BatchNotPosted() Violation {
	return Violation{Field: FieldBatchLines, Key: KeyBatchNotPosted, Message: "batch is not posted"}
}
