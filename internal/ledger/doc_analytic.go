package ledger

import "fmt"

const (
	// KeyAccountAnalyticConflict - ключ перевода нарушения разноски документа "значение аналитики документа вне
	// области счета".
	KeyAccountAnalyticConflict = "error.account_analytic_conflict"
	// ParamAccount - параметр нарушений: полный код счета.
	ParamAccount = "account"
)

// DocAnalytics - аналитика для разноски документа: наборы шапки и собственные наборы строк по порядку (nil - у строк
// документа аналитики нет), счета проводок с действующими наборами по умолчанию (нет в Accounts - у счета набор не
// задан) и аналитики, значения которых проверяются по набору счета (analytic_table.check_hierarchy).
type DocAnalytics struct {
	Header         AnalyticSet
	Lines          []AnalyticSet
	Accounts       map[AccountID]DocAccount
	CheckHierarchy map[AnalyticID]bool
}

// DocAccount - счет проводки документа и его действующий набор аналитик по умолчанию (собственный или ближайшего
// предка; пустой - не задан).
type DocAccount struct {
	AccountRef
	Set AnalyticSet
}

// AnalyticSource - источник аналитики проводки: набор Set, заданный в поле документа Field.
type AnalyticSource struct {
	Field string
	Set   AnalyticSet
}

// AnalyticValueWithin сообщает, что значение v совпадает со значением scope или лежит ниже него в дереве.
func AnalyticValueWithin(v, scope AnalyticValue) bool {
	return v.Lft >= scope.Lft && v.Rgt <= scope.Rgt
}

// EntryAnalytic строит итоговую аналитику проводки по счету acc. Основа - набор по умолчанию счета base: он и шаблон
// (низший приоритет), и допустимая область значений. Поверх него по порядку накладываются источники list (от слабого к
// сильному): заданное значение аналитики перекрывает прежнее, незаданное ничего не перекрывает. Затем итог
// проверяется: у каждой аналитики base из check (с флагом «проверять иерархию») итоговое значение должно совпадать со
// значением счета или лежать ниже него; остальные аналитики и аналитики, которых в base нет, не ограничены; пустая
// base - проверки нет. Нарушение указывает на поле источника, давшего итоговое значение.
// Возвращает состав итогового набора: пары base в ее порядке, затем добавленные аналитики источников.
func EntryAnalytic(acc AccountRef, base AnalyticSet, list []AnalyticSource,
	check map[AnalyticID]bool) ([]AnalyticPair, []Violation) {
	pairs := base.Pairs()
	values := make([]AnalyticValue, 0, len(base.Items))
	fields := make([]string, 0, len(base.Items))
	for _, it := range base.Items {
		values, fields = append(values, it.Value), append(fields, "")
	}
	for _, src := range list {
		for _, it := range src.Set.Items {
			i := analyticPairIndex(pairs, it.Analytic)
			if i < 0 {
				pairs = append(pairs, AnalyticPair{Analytic: it.Analytic})
				values = append(values, AnalyticValue{})
				fields = append(fields, "")
				i = len(pairs) - 1
			}
			pairs[i].Value, values[i], fields[i] = it.Value.ID, it.Value, src.Field
		}
	}
	var vs []Violation
	for i, it := range base.Items {
		if fields[i] == "" || !check[it.Analytic] || AnalyticValueWithin(values[i], it.Value) {
			continue
		}
		vs = append(vs, AccountAnalyticConflict(fields[i], acc, it.Value, values[i]))
	}
	return pairs, vs
}

// analyticPairIndex возвращает номер пары аналитики analytic в pairs; -1 - ее нет.
func analyticPairIndex(pairs []AnalyticPair, analytic AnalyticID) int {
	for i, p := range pairs {
		if p.Analytic == analytic {
			return i
		}
	}
	return -1
}

// entryRef - проводка, для которой строится итоговая аналитика: счет, чей набор по умолчанию служит основой (0 - основы
// нет, например у торговой проводки), и строка документа (-1 - проводка шапки).
type entryRef struct {
	account AccountID
	line    int
}

// entryAnalytics строит итоговую аналитику каждой проводки refs (EntryAnalytic): основа - набор по умолчанию счета
// проводки (счета нет - основы нет), источники - набор шапки (поле headerField), затем у проводок строки документа -
// собственный набор строки (поле LineAnalyticSetField). Одинаковые нарушения (поле, счет, аналитика, значение) не
// повторяются.
func entryAnalytics(refs []entryRef, a DocAnalytics, headerField string) ([][]AnalyticPair, []Violation) {
	sets := make([][]AnalyticPair, len(refs))
	var vs []Violation
	seen := map[string]bool{}
	for k, e := range refs {
		list := []AnalyticSource{{Field: headerField, Set: a.Header}}
		if e.line >= 0 && e.line < len(a.Lines) {
			list = append(list, AnalyticSource{Field: LineAnalyticSetField(e.line), Set: a.Lines[e.line]})
		}
		acc := a.Accounts[e.account]
		if e.account == 0 {
			acc = DocAccount{}
		}
		pairs, evs := EntryAnalytic(acc.AccountRef, acc.Set, list, a.CheckHierarchy)
		sets[k] = pairs
		for _, v := range evs {
			// Сообщение содержит счет, значение и допустимое значение полными кодами.
			key := v.Field + "|" + v.Message
			if !seen[key] {
				seen[key] = true
				vs = append(vs, v)
			}
		}
	}
	return sets, vs
}

// docEntryAnalytics строит итоговую аналитику каждой проводки закупки или продажи entries (entryAnalytics): у
// торговых проводок счет еще не задан - основы нет.
func docEntryAnalytics(entries []docEntry, a DocAnalytics, headerField string) ([][]AnalyticPair, []Violation) {
	refs := make([]entryRef, len(entries))
	for k, e := range entries {
		refs[k] = entryRef{account: e.AccountID, line: e.line}
	}
	return entryAnalytics(refs, a, headerField)
}

// docEntryAccounts возвращает счета проводок entries (торговые без счета пропускаются).
func docEntryAccounts(entries []docEntry) []AccountID {
	var res []AccountID
	for _, e := range entries {
		if e.AccountID != 0 {
			res = append(res, e.AccountID)
		}
	}
	return res
}

// EntryAccounts возвращает счета проводок разноски, чьи наборы по умолчанию нужны для EntryAnalytics.
func (p PurchPostPlan) EntryAccounts() []AccountID { return docEntryAccounts(p.entries) }

// EntryAnalytics возвращает итоговую аналитику каждой проводки разноски закупки (номер как в PurchLines) и нарушения
// совместимости с наборами счетов (docEntryAnalytics): у проводок строк источники - шапка, затем строка.
func (p PurchPostPlan) EntryAnalytics(a DocAnalytics) ([][]AnalyticPair, []Violation) {
	return docEntryAnalytics(p.entries, a, FieldPurchAnalyticSet)
}

// EntryAccounts возвращает счета проводок разноски, чьи наборы по умолчанию нужны для EntryAnalytics.
func (p SalesPostPlan) EntryAccounts() []AccountID { return docEntryAccounts(p.entries) }

// EntryAnalytics возвращает итоговую аналитику каждой проводки разноски продажи (номер как в SalesLines) и нарушения
// совместимости с наборами счетов (docEntryAnalytics). Аналитики строк у продажи нет: источник - только шапка.
func (p SalesPostPlan) EntryAnalytics(a DocAnalytics) ([][]AnalyticPair, []Violation) {
	return docEntryAnalytics(p.entries, DocAnalytics{Header: a.Header, Accounts: a.Accounts,
		CheckHierarchy: a.CheckHierarchy}, FieldSalesAnalyticSet)
}

// AccountAnalyticConflict создает нарушение "значение аналитики документа v вне области значения scope счета acc"
// (field - поле набора шапки или строки документа).
func AccountAnalyticConflict(field string, acc AccountRef, scope, v AnalyticValue) Violation {
	return Violation{Field: field, Key: KeyAccountAnalyticConflict,
		Params: map[string]string{ParamAccount: acc.FullCode, "value": v.Name, "allowed": scope.Name},
		Message: fmt.Sprintf("analytic value %q is outside value %q allowed by account %s",
			v.FullCode, scope.FullCode, acc.FullCode)}
}
