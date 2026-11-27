package ledger

import (
	"fmt"
	"strconv"
)

// Поля и ключи переводов нарушений удаления счета с переносом на целевой счет.
const (
	// FieldAccountTarget - поле целевого счета переноса.
	FieldAccountTarget = "target_account_id"

	// KeyAccountDeleteTargetRequired - целевой счет не задан, а на счет есть ссылки или у него есть субсчета.
	KeyAccountDeleteTargetRequired = "error.account_delete_target_required"
	// KeyAccountDeleteTargetUnknown - целевого счета нет; параметр {id}.
	KeyAccountDeleteTargetUnknown = "error.account_delete_target_unknown"
	// KeyAccountDeleteTargetKind - вид целевого счета отличается от вида удаляемого.
	KeyAccountDeleteTargetKind = "error.account_delete_target_kind"
	// KeyAccountDeleteTargetCurrency - валюта целевого счета отличается от валюты удаляемого; параметр {currency_id} -
	// валюта удаляемого счета.
	KeyAccountDeleteTargetCurrency = "error.account_delete_target_currency"
	// KeyAccountDeleteTargetSubtree - целевой счет - удаляемый счет или его потомок.
	KeyAccountDeleteTargetSubtree = "error.account_delete_target_subtree"
	// KeyAccountDeleteTargetNotPostable - целевой счет виртуальный или торговый, а переносятся проводки или ссылки.
	KeyAccountDeleteTargetNotPostable = "error.account_delete_target_not_postable"
	// KeyAccountDeleteCodeDuplicate - полный код переподчиненного субсчета совпадет с кодом другого счета; параметр
	// {full_code}.
	KeyAccountDeleteCodeDuplicate = "error.account_delete_code_duplicate"
	// KeyAccountDeleteDocumentInvalid - перенос сделает документ некорректным (одинаковые счета там, где они должны
	// различаться); параметр {document} - документ на языке БД.
	KeyAccountDeleteDocumentInvalid = "error.account_delete_document_invalid"
	// KeyAccountDeleteTrading - торговый счет валюты и виртуальная группа торговых счетов не удаляются.
	KeyAccountDeleteTrading = "error.account_delete_trading"
	// KeyAccountDeleteClosedPeriod - предупреждение: у самого счета (не субсчетов) есть проводки в закрытом периоде;
	// параметры {date} - дата последнего закрытия в формате БД, {count} - число проводок.
	KeyAccountDeleteClosedPeriod = "error.account_delete_closed_period"

	// ParamDocument - параметр нарушения: документ.
	ParamDocument = "document"
	// ParamCount - параметр нарушения: число.
	ParamCount = "count"
)

// Ключи подписей сводки использования счета (AccountUsageItem.LabelKey) в порядке показа.
const (
	UsageLedgerPosted     = "account_usage.ledger_posted"
	UsageLedgerDraft      = "account_usage.ledger_draft"
	UsageAccountMovements = "account_usage.account_movements"
	UsagePurchases        = "account_usage.purchases"
	UsageSales            = "account_usage.sales"
	UsageInventJournals   = "account_usage.invent_journals"
	UsageExchanges        = "account_usage.exchanges"
	UsageContracts        = "account_usage.contracts"
	UsageSalaryAccounts   = "account_usage.salary_accounts"
	UsageCounterparties   = "account_usage.counterparties"
	UsageItemGroups       = "account_usage.item_groups"
	UsagePeriodClose      = "account_usage.period_close"
	UsageSubaccounts      = "account_usage.subaccounts"
	UsageItemStocks       = "account_usage.item_stocks"
)

// UsageOrder - порядок показа счетчиков сводки: проводки, документы по видам, ссылки настроек, субсчета, складские
// остатки.
var UsageOrder = []string{UsageLedgerPosted, UsageLedgerDraft, UsageAccountMovements, UsagePurchases, UsageSales,
	UsageInventJournals, UsageExchanges, UsageContracts, UsageSalaryAccounts, UsageCounterparties, UsageItemGroups,
	UsagePeriodClose, UsageSubaccounts, UsageItemStocks}

// AccountUsageItem - число ссылок одного вида на счет; LabelKey - ключ перевода подписи.
type AccountUsageItem struct {
	LabelKey string
	Count    int64
}

// AccountUsage - использование счета: ненулевые счетчики в порядке UsageOrder и предупреждения удаления.
type AccountUsage struct {
	Items []AccountUsageItem
	// NeedsTarget - удаление требует целевого счета: есть ссылки или субсчета.
	NeedsTarget bool
	// NeedsPostableTarget - переносятся проводки или ссылки (не только субсчета): целевой счет не может быть
	// виртуальным или торговым.
	NeedsPostableTarget bool
	// Warnings - предупреждения, не мешающие удалению (проводки в закрытом периоде).
	Warnings []Violation
}

// NewAccountUsage собирает сводку из счетчиков counts (по ключам подписей): нулевые отбрасываются, порядок - UsageOrder.
func NewAccountUsage(counts map[string]int64, warnings []Violation) AccountUsage {
	u := AccountUsage{Items: []AccountUsageItem{}, Warnings: warnings}
	for _, key := range UsageOrder {
		n := counts[key]
		if n == 0 {
			continue
		}
		u.Items = append(u.Items, AccountUsageItem{LabelKey: key, Count: n})
		u.NeedsTarget = true
		if key != UsageSubaccounts {
			u.NeedsPostableTarget = true
		}
	}
	return u
}

// AccountDeleteTarget - сведения о целевом счете переноса, нужные для проверки.
type AccountDeleteTarget struct {
	ID       AccountID
	Kind     KindID
	Currency CurrencyID
	Virtual  bool
	Trading  bool
	// InSubtree - целевой счет - удаляемый счет или его потомок.
	InSubtree bool
}

// AccountDeleteTargetViolations проверяет целевой счет t переноса счета вида kind в валюте currency: тот же вид, та же
// валюта (перенос в другую валюту потребовал бы пересчета сумм), не удаляемый счет и не его потомок, а если переносятся
// проводки или ссылки (postable) - не виртуальный и не торговый.
func AccountDeleteTargetViolations(kind KindID, currency CurrencyID, t AccountDeleteTarget, postable bool) []Violation {
	var vs []Violation
	if t.InSubtree {
		vs = append(vs, Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteTargetSubtree,
			Message: fmt.Sprintf("target account %d is the deleted account or its subaccount", t.ID)})
	}
	if t.Kind != kind {
		vs = append(vs, Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteTargetKind,
			Message: fmt.Sprintf("target account %d is of kind %s, want %s", t.ID, t.Kind, kind)})
	}
	if t.Currency != currency {
		vs = append(vs, Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteTargetCurrency,
			Params:  map[string]string{ParamCurrencyID: string(currency)},
			Message: fmt.Sprintf("target account %d is in %s, want %s", t.ID, t.Currency, currency)})
	}
	if postable && (t.Virtual || t.Trading) {
		vs = append(vs, Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteTargetNotPostable,
			Message: fmt.Sprintf("target account %d is virtual or trading and cannot receive lines and references", t.ID)})
	}
	return vs
}

// AccountDeleteTargetRequired создает нарушение "целевой счет не задан".
func AccountDeleteTargetRequired(id AccountID) Violation {
	return Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteTargetRequired,
		Message: fmt.Sprintf("account %d is used or has subaccounts: a target account is required", id)}
}

// AccountDeleteTargetUnknown создает нарушение "целевого счета нет".
func AccountDeleteTargetUnknown(id AccountID) Violation {
	return Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteTargetUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("target account %d not found", id)}
}

// AccountDeleteCodeDuplicate создает нарушение "полный код переподчиненного субсчета fullCode уже занят".
func AccountDeleteCodeDuplicate(fullCode string) Violation {
	return Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteCodeDuplicate, Params: map[string]string{ParamFullCode: fullCode},
		Message: fmt.Sprintf("subaccount full code %q is already taken under the target account", fullCode)}
}

// AccountDeleteDocumentInvalid создает нарушение "перенос сделает документ document некорректным" (document - документ
// на языке БД).
func AccountDeleteDocumentInvalid(document string) Violation {
	return Violation{Field: FieldAccountTarget, Key: KeyAccountDeleteDocumentInvalid, Params: map[string]string{ParamDocument: document},
		Message: fmt.Sprintf("moving to the target account would make %s use the same account twice", document)}
}

// AccountDeleteTrading создает нарушение "торговый счет и группа торговых счетов не удаляются".
func AccountDeleteTrading(id AccountID) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountDeleteTrading,
		Message: fmt.Sprintf("account %d is a trading account or the trading group and cannot be deleted", id)}
}

// AccountDeleteClosedPeriod создает предупреждение "count проводок счета в закрытом периоде (по closeDate) будут
// перенесены"; dateFormat - формат даты БД.
func AccountDeleteClosedPeriod(closeDate int64, dateFormat string, count int64) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountDeleteClosedPeriod,
		Params:  map[string]string{ParamDate: FormatDate(closeDate, dateFormat), ParamCount: strconv.FormatInt(count, 10)},
		Message: fmt.Sprintf("%d lines are in the period closed through %d", count, closeDate)}
}
