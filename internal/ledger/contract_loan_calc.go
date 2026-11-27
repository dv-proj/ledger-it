package ledger

import (
	"fmt"
	"math/big"
	"strconv"
)

// Поля и ключи нарушений расчета платежей по кредиту.
const (
	FieldLoanPeriods = "periods"
	FieldLoanValue   = "value"

	// KeyLoanPeriodsInvalid - число периодов вне диапазона 1..MaxLoanPeriods.
	KeyLoanPeriodsInvalid = "error.contract_loan_periods_invalid"
	// KeyLoanValueInvalid - поправленный платеж (тело) отрицателен.
	KeyLoanValueInvalid = "error.contract_loan_value_invalid"
	// KeyLoanNoDrawdown - по кредиту нет получений: исходной точки расчета нет.
	KeyLoanNoDrawdown = "error.contract_loan_no_drawdown"
	// KeyLoanNoDebt - остаток долга не больше нуля: рассчитывать нечего.
	KeyLoanNoDebt = "error.contract_loan_no_debt"
	// KeyLoanNoPaymentsLeft - все платежи по числу платежей уже есть.
	KeyLoanNoPaymentsLeft = "error.contract_loan_no_payments_left"
)

// MaxLoanPeriods - наибольшее число периодов расчета платежей за один запуск.
const MaxLoanPeriods = MaxRemindDrafts

// rateScale - знаменатель ставки: сотые доли процента (10,25 % = 1025 -> 0,1025).
const rateScale = 10_000

// LoanPaymentsInput - запрос расчета платежей по кредиту. Periods - число периодов K (1..MaxLoanPeriods);
// IncludeDrafts - исходная точка, долг и число оставшихся платежей считаются с черновиками платежей и получений (иначе
// только по проведенным); Value - поправленный платеж (аннуитет) или тело (равными долями), 0 - рассчитанное значение;
// TimeOfDay - время суток hhmmss создаваемых черновиков.
type LoanPaymentsInput struct {
	ContractID    ContractID
	Periods       int
	IncludeDrafts bool
	Value         Amount
	TimeOfDay     int64
}

// LoanState - состояние кредита для расчета платежей: остаток долга (получения минус тело платежей), число платежей с
// гашением тела, момент исходной точки (YYYYMMDDhhmmss UTC последнего платежа, а без платежей - последнего получения; 0 -
// получений нет).
type LoanState struct {
	Debt        Amount
	Made        int
	Start       int64
	HasDrawdown bool
	// LastPayment - момент (UTC) последнего учтенного платежа; 0 - платежей нет.
	LastPayment int64
	// StartDate - исходная дата расчета (местная, YYYYMMDD), когда она задана датой договора, а не моментом операции
	// (Start); 0 - исходная точка - Start.
	StartDate int64
}

// LoanScheduleRow - строка расчета: дата YYYYMMDD, тело, проценты, итог и остаток долга после платежа.
type LoanScheduleRow struct {
	Date      int64
	Body      Amount
	Interest  Amount
	Total     Amount
	DebtAfter Amount
}

// LoanSchedule - результат расчета платежей: исходная точка (местная дата start, долг, оставшееся число платежей),
// рассчитанный по текущим условиям платеж (аннуитет) или тело (равными долями) - Computed, примененное значение
// (поправленное или рассчитанное) - Value, строки по датам, пропущенные даты и (при создании) id созданных черновиков.
type LoanSchedule struct {
	StartDate int64
	Debt      Amount
	Remaining int
	Computed  Amount
	Value     Amount
	Rows      []LoanScheduleRow
	Skipped   []RemindDraftSkip
	Created   []ContractBatchID
}

// LoanPaymentsInputViolations проверяет запрос расчета платежей, не требующий БД: число периодов, поправленное значение и
// время суток.
func LoanPaymentsInputViolations(in LoanPaymentsInput) []Violation {
	var vs []Violation
	if in.Periods < 1 || in.Periods > MaxLoanPeriods {
		vs = append(vs, contractViolation(FieldLoanPeriods, KeyLoanPeriodsInvalid,
			fmt.Sprintf("periods %d must be between 1 and %d", in.Periods, MaxLoanPeriods),
			map[string]string{paramLimit: strconv.Itoa(MaxLoanPeriods)}))
	}
	if in.Value < 0 {
		vs = append(vs, contractViolation(FieldLoanValue, KeyLoanValueInvalid, fmt.Sprintf("value %d must not be negative", in.Value), nil))
	}
	if !validTimeOfDay(in.TimeOfDay) {
		vs = append(vs, contractViolation(FieldRemindTime, KeyRemindTimeInvalid,
			fmt.Sprintf("invalid time of day %d, want hhmmss", in.TimeOfDay), nil))
	}
	return vs
}

// validTimeOfDay сообщает, что v - корректное время суток hhmmss.
func validTimeOfDay(v int64) bool { return v >= 0 && v <= 235959 && ValidDateTime(20000101000000+v) }

// LoanStateOf возвращает состояние кредита по его операциям batches (получения и платежи; остальные пропускаются):
// includeDrafts - учитывать и непроведенные.
func LoanStateOf(batches []ContractBatch, includeDrafts bool) LoanState {
	var (
		st                        LoanState
		lastPayment, lastDrawdown int64
	)
	for _, b := range batches {
		if !b.Posted && !includeDrafts {
			continue
		}
		switch b.Operation.ID {
		case ContractOpDrawdown:
			st.Debt += b.Amount
			st.HasDrawdown = true
			lastDrawdown = max(lastDrawdown, b.DateTime)
		case ContractOpPayment:
			st.Debt -= b.Body
			if b.Body > 0 {
				st.Made++
			}
			lastPayment = max(lastPayment, b.DateTime)
		}
	}
	st.Start, st.LastPayment = lastDrawdown, lastPayment
	if lastPayment != 0 {
		st.Start = lastPayment
	}
	return st
}

// LoanStateOfContract возвращает состояние кредита c по его операциям batches (см. LoanStateOf). У возобновляемой линии
// долг - текущий долг договора (остаток счета кредита по всем проведенным проводкам, Contract.Balance), а при
// includeDrafts к нему добавляются непроведенные получения и вычитается тело непроведенных платежей. Долг линии
// возникает и без получений (покупки по счету карты), поэтому исходная точка - последний платеж, а без платежей - дата
// начала договора; получения нужны, только если дата начала не задана.
func LoanStateOfContract(c Contract, batches []ContractBatch, includeDrafts bool) LoanState {
	st := LoanStateOf(batches, includeDrafts)
	if c.IsRevolving() {
		st.Debt = c.Balance + st.Debt - LoanStateOf(batches, false).Debt
		if st.LastPayment == 0 && c.DateStart != 0 {
			st.Start, st.StartDate, st.HasDrawdown = 0, c.DateStart, true
		}
	}
	return st
}

// LoanStateViolations проверяет, что по состоянию st кредита с числом платежей count есть что рассчитывать: есть
// получения, долг больше нуля, остались платежи.
func LoanStateViolations(st LoanState, count int) []Violation {
	switch {
	case !st.HasDrawdown:
		return []Violation{contractViolation(FieldContractID, KeyLoanNoDrawdown, "the loan has no drawdowns", nil)}
	case st.Debt <= 0:
		return []Violation{contractViolation(FieldContractID, KeyLoanNoDebt, fmt.Sprintf("loan debt %d is not positive", st.Debt), nil)}
	case count-st.Made <= 0:
		return []Violation{contractViolation(FieldContractID, KeyLoanNoPaymentsLeft,
			fmt.Sprintf("all %d payments are already made", count), map[string]string{paramCount: strconv.Itoa(count)})}
	}
	return nil
}

// NextDay возвращает дату YYYYMMDD, следующую за date.
func NextDay(date int64) int64 { return timeYMD(ymdTime(date).AddDate(0, 0, 1)) }

// periodRate возвращает точную ставку за период правила r при годовой ставке rate (сотые доли процента): «раз в X
// дней» - ставка × X / 365, неделя - / 52, месяц - / 12, квартал - / 4, полугодие - / 2, год - / 1.
func periodRate(rate int64, r RemindRule) *big.Rat {
	per := int64(1)
	days := int64(1)
	switch r.Period {
	case RemindDays:
		per, days = 365, int64(r.DayNo)
	case RemindWeek:
		per = 52
	case RemindMonth:
		per = 12
	case RemindQuarter:
		per = 4
	case RemindHalfYear:
		per = 2
	}
	num := new(big.Int).Mul(big.NewInt(rate), big.NewInt(days))
	return new(big.Rat).SetFrac(num, new(big.Int).Mul(big.NewInt(rateScale), big.NewInt(per)))
}

// roundDiv возвращает a / b, округленное до целого (половина - от нуля); b > 0.
func roundDiv(a, b *big.Int) Amount {
	q, r := new(big.Int).QuoRem(a, b, new(big.Int))
	if new(big.Int).Mul(new(big.Int).Abs(r), big.NewInt(2)).Cmp(b) >= 0 {
		if a.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return Amount(q.Int64())
}

// LoanScheduleValue возвращает рассчитанное значение для долга debt и remaining оставшихся платежей (больше нуля): при
// погашении равными долями - тело D / R, при аннуитете - платеж A = D·i / (1 − (1 + i)^−R), где i - ставка за период
// правила r (при нулевой ставке A = D / R). Округление - до минимальных единиц.
func LoanScheduleValue(kind ContractRepaymentKindID, rate int64, r RemindRule, debt Amount, remaining int) Amount {
	if remaining <= 0 {
		return debt
	}
	i := periodRate(rate, r)
	if kind != RepaymentAnnuity || i.Sign() == 0 {
		return roundDiv(big.NewInt(int64(debt)), big.NewInt(int64(remaining)))
	}
	return annuityPayment(debt, i, remaining)
}

// annuityPayment возвращает аннуитетный платеж A = D·i / (1 − (1 + i)^−n) в целых числах: при i = p / q
// A = D·p·(q + p)^n / (q·((q + p)^n − q^n)), округленный до минимальных единиц только в конце; i ≠ 0, n > 0.
func annuityPayment(debt Amount, i *big.Rat, n int) Amount {
	p, q := i.Num(), i.Denom()
	exp := big.NewInt(int64(n))
	qp := new(big.Int).Exp(new(big.Int).Add(q, p), exp, nil)
	num := new(big.Int).Mul(big.NewInt(int64(debt)), p)
	num.Mul(num, qp)
	den := new(big.Int).Sub(qp, new(big.Int).Exp(q, exp, nil))
	den.Mul(den, q)
	if den.Sign() < 0 {
		num.Neg(num)
		den.Neg(den)
	}
	return roundDiv(num, den)
}

// LoanInterest возвращает проценты на долг debt по годовой ставке rate (сотые доли процента) за дни от даты from до даты
// to (YYYYMMDD): D × ставка × дни / дней в году даты to (365 или 366), округленные до минимальных единиц.
func LoanInterest(debt Amount, rate int64, from, to int64) Amount {
	days := int64(ymdTime(to).Sub(ymdTime(from)).Hours() / 24)
	if days <= 0 || debt <= 0 || rate <= 0 {
		return 0
	}
	year := int64(365)
	if y := ymdTime(to).Year(); y%4 == 0 && (y%100 != 0 || y%400 == 0) {
		year = 366
	}
	num := new(big.Int).Mul(big.NewInt(int64(debt)), big.NewInt(rate))
	num.Mul(num, big.NewInt(days))
	return roundDiv(num, big.NewInt(rateScale*year))
}

// LoanScheduleRows рассчитывает платежи кредита по датам dates (YYYYMMDD по возрастанию, после даты start) от долга
// debt при remaining оставшихся платежах. value - платеж (аннуитет) или тело (равными долями), постоянные для всех дат.
// Проценты на каждую дату - LoanInterest от предыдущей даты (первой - от start); тело равными долями - value, аннуитетом -
// value минус проценты (не меньше 0); тело не больше долга, а платеж, после которого оставшихся платежей не будет (R дошло
// до 1), гасит весь долг. Долг уменьшается на тело после каждой даты; когда он погашен, расчет заканчивается.
func LoanScheduleRows(kind ContractRepaymentKindID, rate int64, debt Amount, remaining int, start int64, dates []int64,
	value Amount) []LoanScheduleRow {
	var rows []LoanScheduleRow
	prev := start
	for _, date := range dates {
		if debt <= 0 || remaining <= 0 {
			break
		}
		interest := LoanInterest(debt, rate, prev, date)
		body := value
		if kind == RepaymentAnnuity {
			body = max(0, value-interest)
		}
		if remaining == 1 || body > debt {
			body = debt
		}
		if body+interest == 0 {
			// Нулевой платеж не создается: проценты на следующую дату считаются от предыдущей.
			continue
		}
		debt -= body
		remaining--
		rows = append(rows, LoanScheduleRow{Date: date, Body: body, Interest: interest, Total: body + interest, DebtAfter: debt})
		prev = date
	}
	return rows
}
