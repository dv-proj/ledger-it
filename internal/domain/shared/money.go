package shared

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

func addInt(a, b int64) (int64, bool) {
	c := a + b
	return c, (c > a) == (b > 0)
}

// Add складывает количества с контролем переполнения.
func (q Quantity) Add(o Quantity) (Quantity, error) {
	c, ok := addInt(int64(q), int64(o))
	if !ok {
		return 0, Overflow()
	}
	return Quantity(c), nil
}

// Sub вычитает количества с контролем переполнения.
func (q Quantity) Sub(o Quantity) (Quantity, error) {
	n, err := o.Neg()
	if err != nil {
		return 0, err
	}
	return q.Add(n)
}

// Neg меняет знак; -MinInt64 — переполнение.
func (q Quantity) Neg() (Quantity, error) {
	if q == math.MinInt64 {
		return 0, Overflow()
	}
	return -q, nil
}

// Add складывает суммы с контролем переполнения.
func (a Amount) Add(o Amount) (Amount, error) {
	c, ok := addInt(int64(a), int64(o))
	if !ok {
		return 0, Overflow()
	}
	return Amount(c), nil
}

// Sub вычитает суммы с контролем переполнения.
func (a Amount) Sub(o Amount) (Amount, error) {
	n, err := o.Neg()
	if err != nil {
		return 0, err
	}
	return a.Add(n)
}

// Neg меняет знак; -MinInt64 — переполнение.
func (a Amount) Neg() (Amount, error) {
	if a == math.MinInt64 {
		return 0, Overflow()
	}
	return -a, nil
}

// AmountOfBase — стоимость количества на счёте в базовой валюте (qty = value).
func AmountOfBase(q Quantity) Amount { return Amount(q) }

// MulDiv считает v*num/den с округлением half away from zero через math/big; не влезло в int64 → OVERFLOW.
func MulDiv(v Amount, num, den Quantity) (Amount, error) {
	if den == 0 {
		return 0, Validation("den", "division by zero").Reason("DIVISION_BY_ZERO")
	}
	n := new(big.Int).Mul(big.NewInt(int64(v)), big.NewInt(int64(num)))
	d := big.NewInt(int64(den))
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	// остаток по модулю не меньше половины делителя → округляем от нуля
	if new(big.Int).Abs(r).Lsh(new(big.Int).Abs(r), 1).Cmp(new(big.Int).Abs(d)) >= 0 {
		if n.Sign()*d.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	if !q.IsInt64() {
		return 0, Overflow()
	}
	return Amount(q.Int64()), nil
}

// Allocate делит total пропорционально weights: доли усекаются к нулю, остаток от округления получает
// строка с наибольшим весом (при равенстве — первая). Веса неотрицательны, их сумма положительна.
func Allocate(total Amount, weights []Quantity) ([]Amount, error) {
	if len(weights) == 0 {
		return nil, Validation("weights", "no weights").Reason("WEIGHTS_EMPTY")
	}
	var sum Quantity
	maxIdx := 0
	for i, w := range weights {
		if w < 0 {
			return nil, Validation("weights", "negative weight").Reason("WEIGHT_NEGATIVE")
		}
		var err error
		if sum, err = sum.Add(w); err != nil {
			return nil, err
		}
		if w > weights[maxIdx] { //nolint:gosec // maxIdx < len(weights)
			maxIdx = i
		}
	}
	if sum == 0 {
		return nil, Validation("weights", "zero total weight").Reason("WEIGHTS_ZERO_TOTAL")
	}
	res := make([]Amount, len(weights))
	var allocated Amount
	for i, w := range weights {
		// доля усекается к нулю (|доля| ≤ |total|, переполнения нет); остаток уйдёт самой крупной строке
		part := new(big.Int).Mul(big.NewInt(int64(total)), big.NewInt(int64(w)))
		part.Quo(part, big.NewInt(int64(sum)))
		res[i] = Amount(part.Int64())
		var err error
		if allocated, err = allocated.Add(res[i]); err != nil {
			return nil, err
		}
	}
	rest, err := total.Sub(allocated)
	if err != nil {
		return nil, err
	}
	if res[maxIdx], err = res[maxIdx].Add(rest); err != nil {
		return nil, err
	}
	return res, nil
}

// Format выводит количество в виде десятичной дроби: Format(-150050, 2) = "-1500.50".
func Format(q Quantity, s Scale) string {
	neg := q < 0
	u := uint64(q) //nolint:gosec // знак обрабатывается ниже
	if neg {
		u = -u // корректно и для MinInt64
	}
	digits := strconv.FormatUint(u, 10)
	if s > 0 {
		if len(digits) <= int(s) {
			digits = strings.Repeat("0", int(s)-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-int(s)] + "." + digits[len(digits)-int(s):]
	}
	if neg {
		return "-" + digits
	}
	return digits
}
