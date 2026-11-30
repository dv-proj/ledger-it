package ledger

import "fmt"

const (
	// KeyAccountAnalyticConflict - ключ перевода нарушения разноски документа "значение аналитики документа вне
	// области счета".
	KeyAccountAnalyticConflict = "error.account_analytic_conflict"
	// ParamAccount - параметр нарушений: полный код счета.
	ParamAccount = "account"
)

// DocAnalytics - наборы аналитик для разноски документа: шапки, собственные наборы строк по порядку (nil - у строк
// документа аналитики нет) и действующие наборы по умолчанию счетов проводок (нет в Accounts или пустой набор - у
// счета аналитика не задана).
type DocAnalytics struct {
	Header   AnalyticSet
	Lines    []AnalyticSet
	Accounts map[AccountID]AnalyticSet
}

// AnalyticValueWithin сообщает, что значение v совпадает со значением scope или лежит ниже него в дереве.
func AnalyticValueWithin(v, scope AnalyticValue) bool {
	return v.Lft >= scope.Lft && v.Rgt <= scope.Rgt
}

// docAnalyticCheck - проверка совместимости счетов accs с аналитикой документа для строки line (-1 - только шапка).
type docAnalyticCheck struct {
	line int
	accs []InventAccount
}

// accountAnalyticViolations выполняет проверки checks над аналитикой a документа (headerField - поле набора шапки):
// у каждой аналитики набора по умолчанию счета значение документа (строки, иначе шапки) должно совпадать со значением
// счета или лежать ниже него в дереве. Аналитики счета, которой нет в документе, проверка не касается (значение
// возьмется из счета); аналитики, не заданные у счета, не ограничены; нулевые счета пропускаются. Нарушение указывает на
// поле набора строки, если значение задано в строке, иначе на поле набора шапки; одинаковые нарушения не повторяются.
func accountAnalyticViolations(a DocAnalytics, headerField string, checks []docAnalyticCheck) []Violation {
	var vs []Violation
	seen := map[string]bool{}
	for _, c := range checks {
		var line AnalyticSet
		if c.line >= 0 && c.line < len(a.Lines) {
			line = a.Lines[c.line]
		}
		for _, acc := range c.accs {
			if acc.ID != 0 {
				vs = append(vs, accountConflicts(acc, a.Accounts[acc.ID], c.line, headerField, a.Header, line, seen)...)
			}
		}
	}
	return vs
}

// accountConflicts возвращает нарушения совместимости счета acc (scope - его набор по умолчанию) с аналитикой строки i
// документа (header, line; см. accountAnalyticViolations); seen - уже найденные нарушения (дополняется).
func accountConflicts(acc InventAccount, scope AnalyticSet, i int, headerField string, header, line AnalyticSet,
	seen map[string]bool) []Violation {
	var vs []Violation
	for _, it := range scope.Items {
		field, v, ok := docAnalyticValue(i, headerField, header, line, it.Analytic)
		if !ok || AnalyticValueWithin(v, it.Value) {
			continue
		}
		key := fmt.Sprintf("%s|%d|%d|%d", field, acc.ID, it.Analytic, v.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		vs = append(vs, AccountAnalyticConflict(field, acc.AccountRef, it.Value, v))
	}
	return vs
}

// docAnalyticValue возвращает значение аналитики analytic документа для строки i: из набора строки line, иначе из
// набора шапки header, и поле набора, где оно задано (headerField - поле шапки); ok = false - аналитика в документе не
// задана.
func docAnalyticValue(i int, headerField string, header, line AnalyticSet,
	analytic AnalyticID) (field string, v AnalyticValue, ok bool) {
	if v, ok = analyticSetValue(line, analytic); ok {
		return LineAnalyticSetField(i), v, true
	}
	if v, ok = analyticSetValue(header, analytic); ok {
		return headerField, v, true
	}
	return "", AnalyticValue{}, false
}

// analyticSetValue возвращает значение аналитики analytic набора s; ok = false - в наборе ее нет.
func analyticSetValue(s AnalyticSet, analytic AnalyticID) (AnalyticValue, bool) {
	for _, it := range s.Items {
		if it.Analytic == analytic {
			return it.Value, true
		}
	}
	return AnalyticValue{}, false
}

// docAccountAnalytics сообщает, что проводка k (номер в entries) получает аналитику своего счета: все проводки, кроме
// торговых.
func docAccountAnalytics(entries []docEntry, k int) bool {
	if k < 0 || k >= len(entries) {
		return false
	}
	kind := entries[k].kind
	return kind != docEntryTradingHeader && kind != docEntryTradingLocation
}

// PurchAccountAnalyticViolations проверяет совместимость счетов закупки t с ее аналитикой a (accountAnalyticViolations)
// для каждой строки: счет оплаты (шапки), счет строки (у товара - счет склада, у услуги - счет расходов) и у товара
// «сразу в расход» - счет расходов списания.
func PurchAccountAnalyticViolations(t PurchTable, a DocAnalytics) []Violation {
	checks := make([]docAnalyticCheck, len(t.Lines))
	for i, l := range t.Lines {
		accs := []InventAccount{t.Account, l.Account}
		if l.writesOff() {
			accs = append(accs, l.ExpenseAccount)
		}
		checks[i] = docAnalyticCheck{line: i, accs: accs}
	}
	return accountAnalyticViolations(a, FieldPurchAnalyticSet, checks)
}

// AccountAnalytics сообщает, что проводка k операции разноски (номер в PurchLines) получает аналитику своего счета:
// все проводки, кроме торговых.
func (p PurchPostPlan) AccountAnalytics(k int) bool { return docAccountAnalytics(p.entries, k) }

// SalesAccountAnalyticViolations проверяет совместимость счетов продажи t с аналитикой ее шапки a
// (accountAnalyticViolations): счет оплаты (шапки) и, если есть товар, счет склада. Аналитики строк у продажи нет.
func SalesAccountAnalyticViolations(t SalesTable, a DocAnalytics) []Violation {
	accs := []InventAccount{t.Account}
	if t.hasGoods() {
		accs = append(accs, t.LocationAccount)
	}
	return accountAnalyticViolations(DocAnalytics{Header: a.Header, Accounts: a.Accounts}, FieldSalesAnalyticSet,
		[]docAnalyticCheck{{line: -1, accs: accs}})
}

// AccountAnalytics сообщает, что проводка k операции разноски (номер в SalesLines) получает аналитику своего счета:
// все проводки, кроме торговых.
func (p SalesPostPlan) AccountAnalytics(k int) bool { return docAccountAnalytics(p.entries, k) }

// AccountAnalyticConflict создает нарушение "значение аналитики документа v вне области значения scope счета acc"
// (field - поле набора шапки или строки документа).
func AccountAnalyticConflict(field string, acc AccountRef, scope, v AnalyticValue) Violation {
	return Violation{Field: field, Key: KeyAccountAnalyticConflict,
		Params: map[string]string{ParamAccount: acc.FullCode, "value": v.Name, "allowed": scope.Name},
		Message: fmt.Sprintf("analytic value %q is outside value %q allowed by account %s",
			v.FullCode, scope.FullCode, acc.FullCode)}
}
