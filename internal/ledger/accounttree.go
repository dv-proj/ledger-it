package ledger

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
)

// AccountID - идентификатор счета главной книги.
type AccountID int64

// AccountRow - строка таблицы счетов (вложенные множества) вместе с видом и валютой.
type AccountRow struct {
	ID       AccountID
	Lft, Rgt int64
	// Level - глубина вложенности: 0 у счетов верхнего уровня.
	Level int32
	Code  AccountCode
	// FullCode - коды предков и самого счета через FullCodeSeparator.
	FullCode string
	Name     string
	Kind     KindID
	KindName string
	Currency Currency
	// Balance - собственный остаток в минимальных единицах валюты счета.
	Balance Amount
	// HasOperations - есть проводки по счету (в том числе в непроведенных операциях) или он участвует в обмене валюты.
	HasOperations bool
	// IsTrading - торговый счет валюты: вид trading и не виртуальный (не более одного на валюту).
	IsTrading bool
	// IsVirtual - виртуальный счет (группа торговых счетов): в проводках не используется.
	IsVirtual bool
	// CounterpartyRequired - собственное значение признака "вести по контрагентам".
	CounterpartyRequired InheritedFlag
	// CounterpartyRequiredEffective - действующее значение: собственное либо ближайшего предка с заданным
	// значением; иначе false. Вычисляется запросом по вложенным множествам, в БД не хранится.
	CounterpartyRequiredEffective bool
	// MoneyAccount - собственное значение признака "денежный счет" (касса, банковский счет, карта).
	MoneyAccount InheritedFlag
	// MoneyAccountEffective - действующее значение: собственное либо ближайшего предка с заданным значением;
	// иначе false. Вычисляется запросом по вложенным множествам, в БД не хранится.
	MoneyAccountEffective bool
	// DefaultCounterparty - контрагент по умолчанию; нулевой ID - не задан.
	DefaultCounterparty CounterpartyRef
	// DefaultCounterpartyEffective - действующий контрагент по умолчанию: собственный либо ближайшего
	// предка с заданным значением; нулевой ID - не задан. Вычисляется запросом, в БД не хранится.
	DefaultCounterpartyEffective CounterpartyRef
}

// CurrencyPair - пара валют: из какой в какую нужно пересчитать сумму.
type CurrencyPair struct {
	From, To CurrencyID
}

// Account - счет в дереве с вычисленными родителем и итогом по субсчетам.
type Account struct {
	AccountRow
	// ParentID - ближайший предок; 0 у счетов верхнего уровня.
	ParentID    AccountID
	HasChildren bool
	// TotalBalance - остаток счета и всех субсчетов в валюте счета; неточен, если MissingRates не пуст.
	TotalBalance Amount
	// MissingRates - пары (валюта субсчетов, валюта счета) с ненулевой суммой, для которых нет курса.
	MissingRates []CurrencyPair
}

// RateBook - курсы для пересчета: на каждую пару валют один курс (последний на нужный момент).
type RateBook struct {
	rates map[CurrencyPair]rateAmounts
}

// rateAmounts - суммы курса в порядке From < To: fromAmount единиц From равны toAmount единицам To.
type rateAmounts struct {
	fromAmount, toAmount int64
}

// NewRateBook собирает книгу курсов. Для одной пары при повторах побеждает курс с большим DateTime,
// поэтому список можно передавать целиком; курсы с неположительными суммами пропускаются.
func NewRateBook(rates []ExchangeRate) RateBook {
	latest := make(map[CurrencyPair]int64, len(rates))
	b := RateBook{rates: make(map[CurrencyPair]rateAmounts, len(rates))}
	for _, r := range rates {
		if r.FromAmount <= 0 || r.ToAmount <= 0 {
			continue
		}
		key := CurrencyPair{From: r.From.ID, To: r.To.ID}
		if dt, ok := latest[key]; ok && dt >= r.DateTime {
			continue
		}
		latest[key] = r.DateTime
		b.rates[key] = rateAmounts{fromAmount: int64(r.FromAmount), toAmount: int64(r.ToAmount)}
	}
	return b
}

// Convert пересчитывает сумму sum (минимальные единицы валюты src) в минимальные единицы валюты dst.
//
// Курс хранится как "fromAmount минимальных единиц From равны toAmount минимальным единицам To"
// (см. ExchangeRate и описание в api/exchangerate.proto), поэтому точность валют (denom) в формулу не входит:
// она уже учтена в самих суммах курса. Для src == From результат sum * toAmount / fromAmount,
// для src == To - sum * fromAmount / toAmount. Пара ищется в любом направлении. Результат округляется
// до целого от нуля при .5. Если курса пары нет, ok == false.
func (b RateBook) Convert(sum *big.Int, src, dst CurrencyID) (res *big.Int, ok bool) {
	var mul, div int64
	if r, found := b.rates[CurrencyPair{From: src, To: dst}]; found {
		mul, div = r.toAmount, r.fromAmount
	} else if r, found = b.rates[CurrencyPair{From: dst, To: src}]; found {
		mul, div = r.fromAmount, r.toAmount
	} else {
		return nil, false
	}
	return divRound(new(big.Int).Mul(sum, big.NewInt(mul)), big.NewInt(div)), true
}

// divRound делит num на положительное den, округляя до целого от нуля при остатке не меньше половины.
func divRound(num, den *big.Int) *big.Int {
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if r.Sign() == 0 {
		return q
	}
	// 2*|r| >= den: остаток не меньше половины делителя.
	twice := new(big.Int).Abs(r)
	twice.Lsh(twice, 1)
	if twice.Cmp(den) >= 0 {
		q.Add(q, big.NewInt(int64(num.Sign())))
	}
	return q
}

// ErrTotalOverflow - итог по счету не помещается в int64.
var ErrTotalOverflow = errors.New("account total balance overflows int64")

// BuildAccountTree строит дерево счетов из строк, упорядоченных по lft (обход в глубину): вычисляет
// родителя, признак наличия субсчетов и итог по счету и его субсчетам в валюте счета.
//
// Итог: собственный остаток плюс остатки всех потомков, сгруппированные по валютам; группа в валюте
// счета берется как есть, каждая другая группа с ненулевой суммой пересчитывается один раз по курсу
// пары из rates. Нет курса - группа не входит в итог, а пара (валюта группы, валюта счета) попадает
// в MissingRates. Группы с нулевой суммой игнорируются и курса не требуют. За один проход строки
// обходятся с конца, и сводка по валютам каждого счета передается его родителю.
func BuildAccountTree(rows []AccountRow, rates RateBook) ([]Account, error) {
	res := make([]Account, len(rows))
	parents := linkParents(rows, res)
	sums := make([]map[CurrencyID]*big.Int, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		if sums[i] == nil {
			sums[i] = map[CurrencyID]*big.Int{}
		}
		addSum(sums[i], rows[i].Currency.ID, big.NewInt(int64(rows[i].Balance)))
		total, missing := accountTotal(rows[i].Currency.ID, sums[i], rates)
		if !total.IsInt64() {
			return nil, fmt.Errorf("%w: account %d", ErrTotalOverflow, rows[i].ID)
		}
		res[i].TotalBalance, res[i].MissingRates = Amount(total.Int64()), missing
		if p := parents[i]; p >= 0 {
			if sums[p] == nil {
				sums[p] = map[CurrencyID]*big.Int{}
			}
			for cur, sum := range sums[i] {
				addSum(sums[p], cur, sum)
			}
		}
		sums[i] = nil // сводка больше не нужна, освобождаем память
	}
	return res, nil
}

// linkParents заполняет res из rows (ParentID, HasChildren) одним проходом со стеком предков и
// возвращает индекс родителя каждой строки (-1 у счетов верхнего уровня).
func linkParents(rows []AccountRow, res []Account) []int {
	parents := make([]int, len(rows))
	var stack []int // предки текущей строки, ближайший - в конце
	for i, r := range rows {
		for len(stack) > 0 && rows[stack[len(stack)-1]].Rgt < r.Lft {
			stack = stack[:len(stack)-1]
		}
		parents[i] = -1
		res[i].AccountRow = r
		res[i].HasChildren = r.Rgt-r.Lft > 1
		if len(stack) > 0 {
			parents[i] = stack[len(stack)-1]
			res[i].ParentID = rows[parents[i]].ID
		}
		stack = append(stack, i)
	}
	return parents
}

// accountTotal складывает сводку по валютам в валюте own: своя группа как есть, прочие ненулевые -
// после пересчета; группы без курса возвращает парами в missing (по коду исходной валюты).
func accountTotal(own CurrencyID, sums map[CurrencyID]*big.Int, rates RateBook) (total *big.Int, missing []CurrencyPair) {
	total = new(big.Int)
	for cur, sum := range sums {
		switch {
		case sum.Sign() == 0:
		case cur == own:
			total.Add(total, sum)
		default:
			if conv, ok := rates.Convert(sum, cur, own); ok {
				total.Add(total, conv)
			} else {
				missing = append(missing, CurrencyPair{From: cur, To: own})
			}
		}
	}
	sort.Slice(missing, func(a, b int) bool { return missing[a].From < missing[b].From })
	return total, missing
}

// addSum добавляет v к сумме валюты cur в сводке m.
func addSum(m map[CurrencyID]*big.Int, cur CurrencyID, v *big.Int) {
	if s, ok := m[cur]; ok {
		s.Add(s, v)
		return
	}
	m[cur] = new(big.Int).Set(v)
}
