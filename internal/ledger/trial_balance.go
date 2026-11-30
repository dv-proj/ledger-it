package ledger

import (
	"cmp"
	"fmt"
	"slices"
)

// Пути полей и ключи переводов нарушений параметров отчета «Оборотно-сальдовая ведомость».
const (
	FieldTrialBalanceAccount = "account_id"
	FieldTrialBalanceDateTo  = "date_to"

	KeyTrialBalanceAccountNotFound = "report.trial_balance.error.account_not_found"
	KeyTrialBalancePeriodInvalid   = "report.trial_balance.error.period_invalid"
)

// TurnoverFilter - параметры свода оборотов по счетам (общий для отчетов по оборотам).
type TurnoverFilter struct {
	// DateFrom и DateTo - границы периода по ledger_batch.date_time включительно (YYYYMMDDhhmmss); 0 - без
	// границы. Проводки до DateFrom входят в остаток на начало, после DateTo не учитываются.
	DateFrom, DateTo int64
	// Posted - фильтр по признаку проведения операций; по умолчанию - любые.
	Posted PostedFilter
	// Account - корень области: только этот счет и его подчиненные; 0 - все счета.
	Account AccountID
	// ByAnalytics - свод в разрезе наборов аналитик проводок; иначе по счету целиком.
	ByAnalytics bool
}

// Turnover - остаток на начало и обороты за период в минимальных единицах валюты: Opening со знаком (дебетовый
// остаток положителен), Debit и Credit неотрицательны.
type Turnover struct {
	Opening, Debit, Credit Amount
}

// IsZero сообщает, что остаток на начало и оба оборота равны нулю.
func (t Turnover) IsZero() bool { return t == Turnover{} }

// ClosingAmount возвращает остаток на конец: Opening + Debit - Credit. Переполнение - ErrAmountOverflow.
func (t Turnover) ClosingAmount() (Amount, error) {
	c, err := AddAmounts(t.Opening, t.Debit)
	if err != nil {
		return 0, err
	}
	// Кредит неотрицателен: его отрицание не переполняется.
	return AddAmounts(c, -t.Credit)
}

// add прибавляет к t остаток и обороты o.
func (t *Turnover) add(o Turnover) error {
	var err error
	if t.Opening, err = AddAmounts(t.Opening, o.Opening); err != nil {
		return err
	}
	if t.Debit, err = AddAmounts(t.Debit, o.Debit); err != nil {
		return err
	}
	t.Credit, err = AddAmounts(t.Credit, o.Credit)
	return err
}

// AccountTurnover - свод собственных проводок счета (без подчиненных) в валюте счета: целиком или по одному набору
// аналитик (TurnoverFilter.ByAnalytics; нулевой ID набора - проводки без набора).
type AccountTurnover struct {
	Account     AccountID
	AnalyticSet AnalyticSetRef
	Turnover
}

// TrialBalanceFilter - параметры отчета «Оборотно-сальдовая ведомость».
type TrialBalanceFilter struct {
	// DateFrom и DateTo - границы ledger_batch.date_time включительно (YYYYMMDDhhmmss); 0 - без границы.
	DateFrom, DateTo int64
	// Posted - фильтр по признаку проведения операций (в остатках и оборотах); по умолчанию - любые.
	Posted PostedFilter
	// Account - только этот счет и его подчиненные; 0 - все счета.
	Account AccountID
	// ByAnalytics - строки по наборам аналитик собственных проводок под строкой счета.
	ByAnalytics bool
	// IncludeZero - выводить и нулевые строки; счет без проводок - нулевая строка в валюте счета.
	IncludeZero bool
}

// Violations возвращает нарушения параметров, проверяемые без БД: начало периода позже конца.
func (f TrialBalanceFilter) Violations() []Violation {
	if f.DateFrom != 0 && f.DateTo != 0 && f.DateFrom > f.DateTo {
		return []Violation{TrialBalancePeriodInvalid()}
	}
	return nil
}

// Turnovers возвращает параметры свода оборотов отчета.
func (f TrialBalanceFilter) Turnovers() TurnoverFilter {
	return TurnoverFilter{DateFrom: f.DateFrom, DateTo: f.DateTo, Posted: f.Posted, Account: f.Account,
		ByAnalytics: f.ByAnalytics}
}

// TrialBalanceAccountNotFound создает нарушение "счета отчета нет в БД".
func TrialBalanceAccountNotFound(id AccountID) Violation {
	return Violation{Field: FieldTrialBalanceAccount, Key: KeyTrialBalanceAccountNotFound,
		Params: idParams(int64(id)), Message: fmt.Sprintf("unknown account %d", id)}
}

// TrialBalancePeriodInvalid создает нарушение "начало периода позже конца".
func TrialBalancePeriodInvalid() Violation {
	return Violation{Field: FieldTrialBalanceDateTo, Key: KeyTrialBalancePeriodInvalid,
		Message: "trial balance period start is after its end"}
}

// TrialBalanceAccount - счет области отчета: позиция в дереве (вложенные множества) и валюта.
type TrialBalanceAccount struct {
	Ref      AccountRef
	Level    int32
	Lft, Rgt int64
	Currency Currency
}

// IsLeaf сообщает, что у счета нет подчиненных.
func (a TrialBalanceAccount) IsLeaf() bool { return a.Rgt == a.Lft+1 }

// TrialBalanceRow - строка отчета: счет (с подчиненными) в одной валюте или набор аналитик собственных проводок
// счета (IsAnalytic). Closing = Opening + Debit - Credit.
type TrialBalanceRow struct {
	Account    AccountRef
	Level      int32
	IsLeaf     bool
	Currency   Currency
	IsAnalytic bool
	// AnalyticSet - набор строки IsAnalytic; нулевой ID - проводки без набора.
	AnalyticSet AnalyticSetRef
	Turnover
	Closing Amount
}

// TrialBalanceTotal - итог по валюте по строкам счетов верхнего уровня области: остатки разделены по знаку
// построчно (OpeningCredit и ClosingCredit - модули сумм отрицательных остатков); все значения неотрицательны.
type TrialBalanceTotal struct {
	Currency                    Currency
	OpeningDebit, OpeningCredit Amount
	Debit, Credit               Amount
	ClosingDebit, ClosingCredit Amount
}

// TrialBalanceReport - отчет: строки в порядке дерева и итоги по коду валюты.
type TrialBalanceReport struct {
	Rows   []TrialBalanceRow
	Totals []TrialBalanceTotal
}

// tbNode - счет при свертке: собственные суммы, суммы по валютам (свои и подчиненных) и собственные своды по
// наборам аналитик.
type tbNode struct {
	acc       TrialBalanceAccount
	top       bool
	own       Turnover
	hasOwn    bool
	sums      map[CurrencyID]*Turnover
	analytics []AccountTurnover
}

// BuildTrialBalance строит отчет из счетов области (в порядке lft) и сводов их собственных проводок: сворачивает
// суммы к предкам, раскладывает строки по валютам и наборам аналитик, отбрасывает нулевые строки (если они не
// включены) и считает итоги по счетам верхнего уровня области (счетам без предков среди accounts). Своды по счетам
// вне accounts пропускаются. Переполнение - ErrAmountOverflow.
func BuildTrialBalance(f TrialBalanceFilter, accounts []TrialBalanceAccount, turnovers []AccountTurnover) (TrialBalanceReport, error) {
	nodes, err := tbNodes(accounts, turnovers, f.ByAnalytics)
	if err != nil {
		return TrialBalanceReport{}, err
	}
	if err = rollUpTrialBalance(nodes); err != nil {
		return TrialBalanceReport{}, err
	}
	currencies := map[CurrencyID]Currency{}
	for _, a := range accounts {
		currencies[a.Currency.ID] = a.Currency
	}
	var res TrialBalanceReport
	totals := map[CurrencyID]*TrialBalanceTotal{}
	for i := range nodes {
		var rows []TrialBalanceRow
		if rows, err = nodes[i].rows(f.IncludeZero, currencies); err != nil {
			return TrialBalanceReport{}, err
		}
		res.Rows = append(res.Rows, rows...)
		if nodes[i].top {
			if err = addTrialBalanceTotals(totals, rows); err != nil {
				return TrialBalanceReport{}, err
			}
		}
	}
	for _, t := range totals {
		res.Totals = append(res.Totals, *t)
	}
	slices.SortFunc(res.Totals, func(x, y TrialBalanceTotal) int { return cmp.Compare(x.Currency.ID, y.Currency.ID) })
	return res, nil
}

// tbNodes создает узлы счетов и разносит по ним собственные своды (с byAnalytics - и по наборам аналитик); своды
// по счетам вне accounts пропускаются.
func tbNodes(accounts []TrialBalanceAccount, turnovers []AccountTurnover, byAnalytics bool) ([]tbNode, error) {
	nodes := make([]tbNode, len(accounts))
	index := make(map[AccountID]int, len(accounts))
	for i, a := range accounts {
		nodes[i] = tbNode{acc: a, sums: map[CurrencyID]*Turnover{}}
		index[a.Ref.ID] = i
	}
	for _, t := range turnovers {
		i, ok := index[t.Account]
		if !ok {
			continue
		}
		n := &nodes[i]
		if err := n.own.add(t.Turnover); err != nil {
			return nil, err
		}
		n.hasOwn = true
		if byAnalytics {
			n.analytics = append(n.analytics, t)
		}
	}
	return nodes, nil
}

// rollUpTrialBalance сворачивает собственные суммы счетов (в порядке lft) к ним самим и всем предкам по стеку
// предков текущего счета и отмечает счета верхнего уровня (без предков в области).
func rollUpTrialBalance(nodes []tbNode) error {
	var stack []int
	for i := range nodes {
		n := &nodes[i]
		for len(stack) > 0 && nodes[stack[len(stack)-1]].acc.Rgt < n.acc.Lft {
			stack = stack[:len(stack)-1]
		}
		n.top = len(stack) == 0
		stack = append(stack, i)
		if !n.hasOwn {
			continue
		}
		for _, j := range stack {
			if err := nodes[j].sum(n.acc.Currency.ID).add(n.own); err != nil {
				return err
			}
		}
	}
	return nil
}

// addTrialBalanceTotals добавляет строки счета верхнего уровня (без строк аналитик) к итогам по валютам.
func addTrialBalanceTotals(totals map[CurrencyID]*TrialBalanceTotal, rows []TrialBalanceRow) error {
	for _, r := range rows {
		if r.IsAnalytic {
			continue
		}
		t, ok := totals[r.Currency.ID]
		if !ok {
			t = &TrialBalanceTotal{Currency: r.Currency}
			totals[r.Currency.ID] = t
		}
		if err := t.add(r); err != nil {
			return err
		}
	}
	return nil
}

// sum возвращает накопитель сумм узла в валюте c, создавая его при необходимости.
func (n *tbNode) sum(c CurrencyID) *Turnover {
	t, ok := n.sums[c]
	if !ok {
		t = &Turnover{}
		n.sums[c] = t
	}
	return t
}

// rows возвращает строки счета по коду валюты; за строкой валюты счета - строки его наборов аналитик. Без
// includeZero нулевые строки опускаются, но строка счета остается, если под ней есть ненулевые строки аналитик.
// Счет без проводок при includeZero - нулевая строка в валюте счета. Заполняет Closing строк.
func (n *tbNode) rows(includeZero bool, currencies map[CurrencyID]Currency) ([]TrialBalanceRow, error) {
	if len(n.sums) == 0 && includeZero {
		n.sum(n.acc.Currency.ID)
	}
	ids := make([]CurrencyID, 0, len(n.sums))
	for id := range n.sums {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var res []TrialBalanceRow
	for _, id := range ids {
		row := TrialBalanceRow{Account: n.acc.Ref, Level: n.acc.Level, IsLeaf: n.acc.IsLeaf(), Currency: currencies[id],
			Turnover: *n.sums[id]}
		var sub []TrialBalanceRow
		if id == n.acc.Currency.ID {
			sub = n.analyticRows(row, includeZero)
		}
		if !includeZero && row.IsZero() && len(sub) == 0 {
			continue
		}
		res = append(res, row)
		res = append(res, sub...)
	}
	for i := range res {
		var err error
		if res[i].Closing, err = res[i].ClosingAmount(); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// analyticRows возвращает строки наборов аналитик собственных проводок счета по образцу строки счета row: проводки
// без набора первыми, затем по коду набора; без includeZero нулевые строки опускаются.
func (n *tbNode) analyticRows(row TrialBalanceRow, includeZero bool) []TrialBalanceRow {
	slices.SortFunc(n.analytics, func(x, y AccountTurnover) int {
		return cmp.Or(compareBool(x.AnalyticSet.ID != 0, y.AnalyticSet.ID != 0),
			cmp.Compare(x.AnalyticSet.Code, y.AnalyticSet.Code), cmp.Compare(x.AnalyticSet.ID, y.AnalyticSet.ID))
	})
	var res []TrialBalanceRow
	for _, a := range n.analytics {
		if !includeZero && a.IsZero() {
			continue
		}
		r := row
		r.IsAnalytic, r.AnalyticSet, r.Turnover = true, a.AnalyticSet, a.Turnover
		res = append(res, r)
	}
	return res
}

// compareBool сравнивает признаки: false раньше true.
func compareBool(x, y bool) int {
	switch {
	case x == y:
		return 0
	case !x:
		return -1
	default:
		return 1
	}
}

// add добавляет строку счета к итогу: остатки - к дебетовой или кредитовой части по знаку.
func (t *TrialBalanceTotal) add(r TrialBalanceRow) error {
	var err error
	if t.OpeningDebit, t.OpeningCredit, err = addSigned(t.OpeningDebit, t.OpeningCredit, r.Opening); err != nil {
		return err
	}
	if t.Debit, err = AddAmounts(t.Debit, r.Debit); err != nil {
		return err
	}
	if t.Credit, err = AddAmounts(t.Credit, r.Credit); err != nil {
		return err
	}
	t.ClosingDebit, t.ClosingCredit, err = addSigned(t.ClosingDebit, t.ClosingCredit, r.Closing)
	return err
}

// addSigned добавляет остаток a к дебетовой части (положительный) или модуль - к кредитовой (отрицательный).
func addSigned(debit, credit, a Amount) (Amount, Amount, error) {
	if a >= 0 {
		d, err := AddAmounts(debit, a)
		return d, credit, err
	}
	m, err := NegateAmount(a)
	if err != nil {
		return 0, 0, err
	}
	c, err := AddAmounts(credit, m)
	return debit, c, err
}
