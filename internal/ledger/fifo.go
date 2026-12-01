package ledger

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"strconv"
)

// Ключи переводов и параметры нарушений партионного учета FIFO.
const (
	// KeyStockFIFOBackdated - дата операции раньше допустимой по хронологии FIFO ключа (номенклатура, склад).
	KeyStockFIFOBackdated = "error.stock_fifo_backdated"
	// KeyStockFIFONoLots - переоценка FIFO, а на складе нет ни одной партии номенклатуры с остатком.
	KeyStockFIFONoLots = "error.stock_fifo_no_lots"
	// KeyStockFIFOUnpostUsed - снятие проведения запрещено: партии операции уже использованы другой операцией.
	KeyStockFIFOUnpostUsed = "error.stock_fifo_unpost_used"
	// KeyStockFIFOTransferCurrency - перенос FIFO-номенклатуры между складами со счетами в разных валютах.
	KeyStockFIFOTransferCurrency = "error.stock_fifo_transfer_currency"

	// ParamBatch - параметр нарушения: номер (id) операции главной книги.
	ParamBatch = "batch"
	// ParamFrom и ParamTo - параметры нарушения: коды складов источника и получателя.
	ParamFrom = "from"
	ParamTo   = "to"
)

// LotID - идентификатор партии FIFO (item_lot.id); 0 - не партия (строки средней и остаток средней).
type LotID int64

// LotStock - остаток партии на складе (строка item_stocks) с датой партии; Qty > 0.
type LotStock struct {
	Lot LotID
	// DateTime - дата партии (item_lot.lot_date_time): задает порядок FIFO вместе с Lot.
	DateTime int64
	Qty      Quantity
	Amount   Amount
}

// LotPart - часть строки по одной партии. У расхода и переноса Qty > 0 и Amount - снимаемые количество и сумма
// (модули, знак ставит строка); у переоценки Qty = 0, а Amount - доля суммы переоценки со знаком.
type LotPart struct {
	Lot      LotID
	DateTime int64
	Qty      Quantity
	Amount   Amount
}

// LotFault - почему части по партиям не построены.
type LotFault int

const (
	// LotFaultNone - части построены.
	LotFaultNone LotFault = iota
	// LotFaultInsufficient - остатка партий не хватает (по количеству или сумма партии ушла бы ниже нуля).
	LotFaultInsufficient
	// LotFaultNoLots - для переоценки нет ни одной партии с остатком.
	LotFaultNoLots
)

// LotFaultViolation возвращает нарушение по причине f для ключа k (n - названия для показа); LotFaultNone - нет
// нарушения (ok = false).
func LotFaultViolation(f LotFault, k StockKey, n StockNames) (v Violation, ok bool) {
	switch f {
	case LotFaultInsufficient:
		return StockInsufficient(k, n), true
	case LotFaultNoLots:
		return Violation{Field: FieldBatchLines, Key: KeyStockFIFONoLots, Params: k.params(n),
			Message: fmt.Sprintf("no lots of item %d with stock in location %d to revalue", k.Item, k.Location)}, true
	default:
		return Violation{}, false
	}
}

// SortLots упорядочивает остатки партий в порядке FIFO: по дате партии, затем по id.
func SortLots(stocks []LotStock) {
	slices.SortFunc(stocks, func(x, y LotStock) int {
		return cmp.Or(cmp.Compare(x.DateTime, y.DateTime), cmp.Compare(x.Lot, y.Lot))
	})
}

// AllocateLots снимает количество qty (> 0) с партий stocks, упорядоченных по FIFO (SortLots): партии берутся по
// порядку, пока количество не набрано. Сумма части - amount партии × q / qty партии с округлением до целого от нуля
// при .5; если остаток партии снимается целиком - вся его сумма. Партии с нулевым количеством пропускаются. Не
// хватает количества - LotFaultInsufficient без частей.
func AllocateLots(stocks []LotStock, qty Quantity) ([]LotPart, LotFault, error) {
	if qty <= 0 {
		return nil, LotFaultNone, fmt.Errorf("allocate non-positive quantity %d", qty)
	}
	var parts []LotPart
	rest := qty
	for _, s := range stocks {
		if rest == 0 {
			break
		}
		if s.Qty <= 0 {
			continue
		}
		p := LotPart{Lot: s.Lot, DateTime: s.DateTime, Qty: min(rest, s.Qty), Amount: s.Amount}
		if p.Qty < s.Qty {
			share, err := mulDivRound(s.Amount, int64(p.Qty), int64(s.Qty))
			if err != nil {
				return nil, LotFaultNone, err
			}
			p.Amount = share
		}
		parts = append(parts, p)
		rest -= p.Qty
	}
	if rest > 0 {
		return nil, LotFaultInsufficient, nil
	}
	return parts, LotFaultNone, nil
}

// AllocateLotsWithAmount - расход ручной операции: количество qty (> 0) снимается с партий по FIFO, как в
// AllocateLots, а сумма amount (модуль, введенная пользователем) раскладывается по частям пропорционально количеству
// (SpreadByQty, остаток округления - последней части). Сумма партии ниже нуля после снятия - LotFaultInsufficient.
func AllocateLotsWithAmount(stocks []LotStock, qty Quantity, amount Amount) ([]LotPart, LotFault, error) {
	parts, fault, err := AllocateLots(stocks, qty)
	if err != nil || fault != LotFaultNone {
		return nil, fault, err
	}
	weights := make([]Quantity, len(parts))
	for i, p := range parts {
		weights[i] = p.Qty
	}
	shares, err := SpreadByQty(amount, weights, len(parts)-1)
	if err != nil {
		return nil, LotFaultNone, err
	}
	have := lotAmounts(stocks)
	for i := range parts {
		parts[i].Amount = shares[i]
		if shares[i] > have[parts[i].Lot] {
			return nil, LotFaultInsufficient, nil
		}
	}
	return parts, LotFaultNone, nil
}

// SpreadRevaluation раскладывает сумму переоценки amount (со знаком) по партиям stocks с ненулевым количеством
// пропорционально количеству; остаток округления - партии, последней в порядке FIFO (наибольшие дата и id). Части с
// нулевой долей не возвращаются. Нет партий с количеством - LotFaultNoLots; сумма партии ушла бы ниже нуля -
// LotFaultInsufficient.
func SpreadRevaluation(stocks []LotStock, amount Amount) ([]LotPart, LotFault, error) {
	var lots []LotStock
	for _, s := range stocks {
		if s.Qty > 0 {
			lots = append(lots, s)
		}
	}
	if len(lots) == 0 {
		return nil, LotFaultNoLots, nil
	}
	SortLots(lots)
	weights := make([]Quantity, len(lots))
	for i, s := range lots {
		weights[i] = s.Qty
	}
	shares, err := SpreadByQty(amount, weights, len(lots)-1)
	if err != nil {
		return nil, LotFaultNone, err
	}
	var parts []LotPart
	for i, s := range lots {
		if shares[i] == 0 {
			continue
		}
		total, aerr := AddAmounts(s.Amount, shares[i])
		if aerr != nil {
			return nil, LotFaultNone, aerr
		}
		if total < 0 {
			return nil, LotFaultInsufficient, nil
		}
		parts = append(parts, LotPart{Lot: s.Lot, DateTime: s.DateTime, Amount: shares[i]})
	}
	return parts, LotFaultNone, nil
}

// SpreadByQty раскладывает total пропорционально положительным весам weights: доля - целая часть total × w / сумма
// весов (с отбрасыванием дробной части к нулю, поэтому доли одного знака с total и не больше его по модулю), остаток
// округления - строке rest. Пустой weights - nil.
func SpreadByQty(total Amount, weights []Quantity, rest int) ([]Amount, error) {
	if len(weights) == 0 {
		return nil, nil
	}
	sum := new(big.Int)
	for _, w := range weights {
		if w <= 0 {
			return nil, fmt.Errorf("spread over non-positive weight %d", w)
		}
		sum.Add(sum, big.NewInt(int64(w)))
	}
	t := big.NewInt(int64(total))
	res := make([]Amount, len(weights))
	used := Amount(0)
	for i, w := range weights {
		if i == rest {
			continue
		}
		share := new(big.Int).Mul(t, big.NewInt(int64(w)))
		share.Quo(share, sum)
		res[i] = Amount(share.Int64()) // |доля| <= |total|
		used += res[i]                 // сумма долей по модулю не больше |total|
	}
	res[rest] = total - used
	return res, nil
}

// mulDivRound возвращает a × num / den (den > 0) с округлением до целого от нуля при .5; вне int64 -
// ErrAmountOverflow.
func mulDivRound(a Amount, num, den int64) (Amount, error) {
	res := divRound(new(big.Int).Mul(big.NewInt(int64(a)), big.NewInt(num)), big.NewInt(den))
	if !res.IsInt64() {
		return 0, fmt.Errorf("%w: %d * %d / %d", ErrAmountOverflow, a, num, den)
	}
	return Amount(res.Int64()), nil
}

// lotAmounts возвращает суммы остатков партий по id.
func lotAmounts(stocks []LotStock) map[LotID]Amount {
	res := make(map[LotID]Amount, len(stocks))
	for _, s := range stocks {
		res[s.Lot] = s.Amount
	}
	return res
}

// LotPartsAmount возвращает сумму Amount частей parts (себестоимость расхода по партиям). Части снимаются с остатков
// партий одного ключа, сумма которых хранится в item_stocks: переполнения нет.
func LotPartsAmount(parts []LotPart) Amount {
	var sum Amount
	for _, p := range parts {
		sum += p.Amount
	}
	return sum
}

// LotLines строит строки операции по частям parts на основе строки base (счет, набор аналитик, склад, номенклатура,
// примечание - как у base): у каждой строки партия части, количество и сумма части; при negate количество и сумма
// берутся с обратным знаком (расход и расход перемещения: части хранят модули).
func LotLines(base BatchLineInput, parts []LotPart, negate bool) []BatchLineInput {
	res := make([]BatchLineInput, len(parts))
	for i, p := range parts {
		l := base
		l.LotID, l.Qty, l.Amount = p.Lot, p.Qty, p.Amount
		if negate {
			l.Qty, l.Amount = -p.Qty, -p.Amount
		}
		res[i] = l
	}
	return res
}

// FIFOKeyUse - как операция затрагивает ключ (номенклатура, склад) FIFO.
type FIFOKeyUse struct {
	// Receipt - приход новой партии или приход перемещения (qty > 0).
	Receipt bool
	// Outflow - выбытие или изменение стоимости имеющихся партий (расход, переоценка, расход перемещения).
	Outflow bool
}

// FIFOKeyHistory - даты последних проведенных движений по ключу (date_time операций); 0 - движений нет.
type FIFOKeyHistory struct {
	// LastMove - последнее движение любого вида, включая приход.
	LastMove int64
	// LastOutflow - последнее выбытие или переоценка.
	LastOutflow int64
}

// FIFOBackdatedLimit проверяет хронологию FIFO для операции с датой dateTime: выбытие и переоценка не раньше
// последнего движения по ключу, приход - не раньше последнего выбытия или переоценки. Возвращает дату, раньше которой
// операцию по ключу проводить нельзя, и ok = false при нарушении.
func FIFOBackdatedLimit(dateTime int64, use FIFOKeyUse, h FIFOKeyHistory) (limit int64, ok bool) {
	if use.Outflow && dateTime < h.LastMove {
		limit = h.LastMove
	}
	if use.Receipt && dateTime < h.LastOutflow {
		limit = max(limit, h.LastOutflow)
	}
	return limit, limit == 0
}

// StockFIFOBackdated создает нарушение "по ключу k нельзя проводить операцию раньше limit" (YYYYMMDDhhmmss);
// dateFormat - формат даты БД для параметра {date}.
func StockFIFOBackdated(k StockKey, n StockNames, limit int64, dateFormat string) Violation {
	p := k.params(n)
	p[ParamDate] = FormatDate(limit/1_000_000, dateFormat)
	return Violation{Field: FieldBatchDateTime, Key: KeyStockFIFOBackdated, Params: p,
		Message: fmt.Sprintf("FIFO stock of item %d in location %d cannot move before %d", k.Item, k.Location, limit)}
}

// StockFIFOUnpostUsed создает нарушение снятия проведения "партии по ключу k уже использованы операцией batch".
func StockFIFOUnpostUsed(k StockKey, n StockNames, batch BatchID) Violation {
	p := k.params(n)
	p[ParamBatch] = strconv.FormatInt(int64(batch), 10)
	return Violation{Field: FieldBatchLines, Key: KeyStockFIFOUnpostUsed, Params: p,
		Message: fmt.Sprintf("cannot unpost: lots of item %d in location %d are used by batch %d", k.Item, k.Location, batch)}
}

// StockFIFOTransferCurrency создает нарушение "перенос FIFO-номенклатуры item между складами from и to со счетами в
// разных валютах" (названия и коды - для показа).
func StockFIFOTransferCurrency(item, from, to string) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyStockFIFOTransferCurrency,
		Params:  map[string]string{"item": item, ParamFrom: from, ParamTo: to},
		Message: fmt.Sprintf("cannot transfer FIFO item %q between locations %q and %q in different currencies", item, from, to)}
}
