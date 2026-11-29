package ledger

import (
	"cmp"
	"fmt"
	"slices"
)

// Путь поля и ключи переводов нарушений параметров отчета «Движение по счету».
const (
	FieldAccountActivityAccount = "account_id"

	KeyAccountActivityAccountRequired = "report.account_activity.error.account_required"
	KeyAccountActivityAccountNotFound = "report.account_activity.error.account_not_found"
)

// AccountActivityFilter - параметры отчета «Движение по счету».
type AccountActivityFilter struct {
	// Account - счет отчета; обязателен.
	Account AccountID
	// DateFrom и DateTo - границы ledger_batch.date_time включительно (YYYYMMDDhhmmss); 0 - без границы.
	DateFrom, DateTo int64
	// ExcludeSubaccounts - только проводки самого счета, без подчиненных.
	ExcludeSubaccounts bool
	// Posted - фильтр по признаку проведения операций (в строках, оборотах и остатках); по умолчанию - любые.
	Posted PostedFilter
}

// Violations возвращает нарушения параметров, проверяемые без БД: счет не задан.
func (f AccountActivityFilter) Violations() []Violation {
	if f.Account == 0 {
		return []Violation{AccountActivityAccountRequired()}
	}
	return nil
}

// AccountActivityAccountRequired создает нарушение "счет отчета не задан".
func AccountActivityAccountRequired() Violation {
	return Violation{Field: FieldAccountActivityAccount, Key: KeyAccountActivityAccountRequired,
		Message: "account activity account is required"}
}

// AccountActivityAccountNotFound создает нарушение "счета отчета нет в БД".
func AccountActivityAccountNotFound(id AccountID) Violation {
	return Violation{Field: FieldAccountActivityAccount, Key: KeyAccountActivityAccountNotFound,
		Params: inventIDParams(int64(id)), Message: fmt.Sprintf("unknown account %d", id)}
}

// AccountActivityLine - проводка отчета вместе с данными ее операции. Amount со знаком (дебет положителен) в
// минимальных единицах валюты счета проводки.
type AccountActivityLine struct {
	TransID    int64
	BatchID    BatchID
	DateTime   int64
	Operation  Operation
	Posted     bool
	BatchNotes string
	// Account - счет проводки: сам счет отчета или подчиненный.
	Account  AccountRef
	Currency Currency
	Amount   Amount
	// Counterparty - контрагент; нулевой ID - не выбран.
	Counterparty CounterpartyRef
	Note         string
	// Location и Item - место хранения и номенклатура; нулевой ID - нет.
	Location LocationRef
	Item     LineItem
	Qty      Quantity
	// BalanceBefore и BalanceAfter - остаток валюты строки (по всем счетам отчета) до и после проводки: входящий
	// остаток плюс суммы предыдущих строк отчета этой валюты.
	BalanceBefore, BalanceAfter Amount
}

// AccountActivityBalance - остаток в одной валюте (входящий остаток отчета).
type AccountActivityBalance struct {
	Currency Currency
	Amount   Amount
}

// AccountActivityTotal - итоги отчета по одной валюте: входящий остаток, обороты (неотрицательны), исходящий
// остаток = Opening + Debit - Credit и число строк.
type AccountActivityTotal struct {
	Currency                        Currency
	Opening, Debit, Credit, Closing Amount
	LineCount                       int32
}

// AccountActivityReport - отчет: счет, строки по date_time, batch_id, trans_id и итоги по коду валюты.
type AccountActivityReport struct {
	Account AccountRef
	Lines   []AccountActivityLine
	Totals  []AccountActivityTotal
}

// AccountActivityTotals считает итоги по валютам из входящих остатков и строк периода. Валюта попадает в итоги,
// если у нее ненулевой входящий остаток или есть строки; порядок - по коду валюты. Заодно заполняет у строк (по
// порядку) BalanceBefore и BalanceAfter. Переполнение - ErrAmountOverflow.
func AccountActivityTotals(opening []AccountActivityBalance, lines []AccountActivityLine) ([]AccountActivityTotal, error) {
	sums := map[CurrencyID]*AccountActivityTotal{}
	get := func(c Currency) *AccountActivityTotal {
		t, ok := sums[c.ID]
		if !ok {
			t = &AccountActivityTotal{Currency: c}
			sums[c.ID] = t
		}
		return t
	}
	var err error
	for _, b := range opening {
		if b.Amount == 0 {
			continue
		}
		t := get(b.Currency)
		if t.Opening, err = AddAmounts(t.Opening, b.Amount); err != nil {
			return nil, err
		}
	}
	running := map[CurrencyID]Amount{}
	for id, t := range sums {
		running[id] = t.Opening
	}
	for i := range lines {
		l := &lines[i]
		t := get(l.Currency)
		t.LineCount++
		l.BalanceBefore = running[l.Currency.ID]
		if l.BalanceAfter, err = AddAmounts(l.BalanceBefore, l.Amount); err != nil {
			return nil, err
		}
		running[l.Currency.ID] = l.BalanceAfter
		if err = t.addTurnover(l.Amount); err != nil {
			return nil, err
		}
	}
	res := make([]AccountActivityTotal, 0, len(sums))
	for _, t := range sums {
		if t.Closing, err = AddAmounts(t.Opening, t.Debit); err == nil {
			// Кредит неотрицателен: его отрицание не переполняется.
			t.Closing, err = AddAmounts(t.Closing, -t.Credit)
		}
		if err != nil {
			return nil, err
		}
		res = append(res, *t)
	}
	slices.SortFunc(res, func(x, y AccountActivityTotal) int { return cmp.Compare(x.Currency.ID, y.Currency.ID) })
	return res, nil
}

// addTurnover добавляет сумму проводки к дебетовому (положительная) или кредитовому (отрицательная) обороту.
func (t *AccountActivityTotal) addTurnover(a Amount) error {
	var err error
	if a >= 0 {
		t.Debit, err = AddAmounts(t.Debit, a)
		return err
	}
	var credit Amount
	if credit, err = NegateAmount(a); err == nil {
		t.Credit, err = AddAmounts(t.Credit, credit)
	}
	return err
}
