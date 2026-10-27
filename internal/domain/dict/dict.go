// Пакет dict — состав справочных таблиц (перечислений) БД: какие строки в них есть, их порядок и связи.
// Коды — Go-константы из shared; тексты name — в internal/datatext (на языке данных БД).
// Строки записываются в БД командой System.Init, а не миграциями.
package dict

import "github.com/dv-proj/ledger-it/internal/domain/shared"

// Key возвращает ключ текста name строки справочника в datatext.Set.Names: «таблица/код».
func Key(table shared.LookupTable, code string) string { return string(table) + "/" + code }

// AccountType — строка account_types.
type AccountType struct {
	Type       shared.AccountType
	NormalSign int
}

// AccountTypes — типы счетов по порядку показа.
var AccountTypes = []AccountType{
	{shared.TypeAsset, 1}, {shared.TypeLiability, -1}, {shared.TypeEquity, -1}, {shared.TypeIncome, -1}, {shared.TypeExpense, 1},
}

// AccountRole — строка account_roles.
type AccountRole struct {
	Role shared.AccountRole
	Type shared.AccountType
}

// AccountRoles — роли счетов по порядку показа (sort_order — номер роли внутри типа, у group — 0).
var AccountRoles = func() []AccountRole {
	res := make([]AccountRole, 0, 18)
	for _, t := range []shared.AccountType{shared.TypeAsset, shared.TypeLiability, shared.TypeEquity, shared.TypeIncome, shared.TypeExpense} {
		res = append(res, AccountRole{shared.RoleGroup, t})
	}
	return append(res,
		AccountRole{shared.RoleCash, shared.TypeAsset}, AccountRole{shared.RoleBank, shared.TypeAsset},
		AccountRole{shared.RoleDeposit, shared.TypeAsset}, AccountRole{shared.RoleInvestment, shared.TypeAsset},
		AccountRole{shared.RoleReceivable, shared.TypeAsset}, AccountRole{shared.RoleInventory, shared.TypeAsset},
		AccountRole{shared.RoleOtherAsset, shared.TypeAsset},
		AccountRole{shared.RolePayable, shared.TypeLiability}, AccountRole{shared.RoleLoan, shared.TypeLiability},
		AccountRole{shared.RoleOtherLiability, shared.TypeLiability},
		AccountRole{shared.RoleIncome, shared.TypeIncome}, AccountRole{shared.RoleExpense, shared.TypeExpense},
		AccountRole{shared.RoleEquity, shared.TypeEquity})
}()

// CommodityKinds — виды commodity по порядку показа.
var CommodityKinds = []shared.CommodityKind{
	shared.CommodityCurrency, shared.CommodityGoods, shared.CommodityProperty, shared.CommoditySecurity, shared.CommodityOther,
}

// CounterpartyKinds — виды контрагентов по порядку показа.
var CounterpartyKinds = []shared.CounterpartyKind{
	shared.CounterpartyEmployer, shared.CounterpartyBank, shared.CounterpartyShop, shared.CounterpartyPerson,
	shared.CounterpartyBroker, shared.CounterpartyGovernment, shared.CounterpartyOther,
}

// TransactionKinds — виды проводок по порядку показа.
var TransactionKinds = []shared.TransactionKind{
	shared.KindRegular, shared.KindOpening, shared.KindAdjustment, shared.KindRevaluation, shared.KindClosing, shared.KindReversal,
}

// OperationType — строка operation_types.
type OperationType struct {
	Type shared.OperationType
	Kind shared.TransactionKind
}

// OperationTypes — типы операций по порядку показа.
var OperationTypes = []OperationType{
	{shared.OperationManual, shared.KindRegular}, {shared.OperationOpeningBalance, shared.KindOpening},
	{shared.OperationSalary, shared.KindRegular}, {shared.OperationIncome, shared.KindRegular},
	{shared.OperationTransfer, shared.KindRegular}, {shared.OperationExchange, shared.KindRegular},
	{shared.OperationDebtGive, shared.KindRegular}, {shared.OperationDebtCollect, shared.KindRegular},
	{shared.OperationDebtTake, shared.KindRegular}, {shared.OperationDebtRepay, shared.KindRegular},
	{shared.OperationDebtWriteOff, shared.KindAdjustment},
	{shared.OperationDepositPut, shared.KindRegular}, {shared.OperationDepositWithdraw, shared.KindRegular},
	{shared.OperationDepositInterest, shared.KindRegular},
	{shared.OperationLoanReceive, shared.KindRegular}, {shared.OperationLoanPayment, shared.KindRegular},
	{shared.OperationLoanInterestAccrual, shared.KindAdjustment},
	{shared.OperationPurchase, shared.KindRegular}, {shared.OperationConsumption, shared.KindRegular},
	{shared.OperationStockTransfer, shared.KindRegular}, {shared.OperationSale, shared.KindRegular},
	{shared.OperationInventoryAdjustment, shared.KindAdjustment},
	{shared.OperationRevaluation, shared.KindRevaluation}, {shared.OperationPeriodClosing, shared.KindClosing},
	{shared.OperationReversal, shared.KindReversal},
}

// PeriodStatuses — статусы периодов по порядку показа.
var PeriodStatuses = []shared.PeriodStatus{shared.PeriodOpen, shared.PeriodClosing, shared.PeriodClosed}

// SettingValueTypes — типы значений настроек по порядку показа.
var SettingValueTypes = []shared.SettingValueType{
	shared.ValueString, shared.ValueInt, shared.ValueBool, shared.ValueChar, shared.ValueDate, shared.ValueDateTime,
	shared.ValueRefCommodity,
}

// SettingKey — строка setting_keys. Default == nil — значения по умолчанию нет.
type SettingKey struct {
	Key       shared.SettingKey
	ValueType shared.SettingValueType
	Default   *string
	ReadOnly  bool
}

func ptr(s string) *string { return &s }

// SettingKeys — ключи настроек по порядку показа.
var SettingKeys = []SettingKey{
	{shared.SettingAccountSeparator, shared.ValueChar, ptr(":"), false},
	{shared.SettingBaseCommodityID, shared.ValueRefCommodity, nil, true},
	{shared.SettingInitializedAt, shared.ValueDateTime, nil, true},
	{shared.SettingDataLanguage, shared.ValueString, nil, true},
}

// SystemAccount — строка system_account_codes.
type SystemAccount struct {
	Code    shared.SystemAccountCode
	Role    shared.AccountRole
	Type    shared.AccountType
	IsGroup bool
}

func sys(c shared.SystemAccountCode, r shared.AccountRole, t shared.AccountType) SystemAccount {
	return SystemAccount{c, r, t, false}
}

func grp(c shared.SystemAccountCode, t shared.AccountType) SystemAccount {
	return SystemAccount{c, shared.RoleGroup, t, true}
}

// SystemAccounts — системные счета: сначала листья, затем группы.
var SystemAccounts = []SystemAccount{
	sys(shared.SysOpeningEquity, shared.RoleEquity, shared.TypeEquity),
	sys(shared.SysRetainedEarnings, shared.RoleEquity, shared.TypeEquity),
	sys(shared.SysSalaryIncome, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysInterestIncome, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysOtherIncome, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysFxGain, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysFxLoss, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysRevaluationGain, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysRevaluationLoss, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysAssetSaleGain, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysAssetSaleLoss, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysInventorySurplus, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysInventoryShortage, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysDebtForgivenIncome, shared.RoleIncome, shared.TypeIncome),
	sys(shared.SysBadDebtExpense, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysLoanInterestExpense, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysBankFeeExpense, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysTaxExpense, shared.RoleExpense, shared.TypeExpense),
	sys(shared.SysConsumptionDefaultExpense, shared.RoleExpense, shared.TypeExpense),
	grp(shared.SysGroupMoney, shared.TypeAsset),
	grp(shared.SysGroupDeposits, shared.TypeAsset),
	grp(shared.SysGroupReceivable, shared.TypeAsset),
	grp(shared.SysGroupInventory, shared.TypeAsset),
	grp(shared.SysGroupPayable, shared.TypeLiability),
	grp(shared.SysGroupLoans, shared.TypeLiability),
	grp(shared.SysGroupIncome, shared.TypeIncome),
	grp(shared.SysGroupExpense, shared.TypeExpense),
}

// Purpose — строка account_purpose_kinds (шаблоны кодов и имён — в datatext, зависят от языка).
type Purpose struct {
	Kind             shared.PurposeKind
	RefTable         shared.RefTable
	ParentSystemCode shared.SystemAccountCode
	ItemRole         shared.AccountRole
	ItemType         shared.AccountType
	HasGroup         bool // есть шаблоны группы (склад)
}

// Purposes — виды назначения счетов по порядку показа.
var Purposes = []Purpose{
	{shared.PurposeWarehouse, shared.RefWarehouses, shared.SysGroupInventory, shared.RoleInventory, shared.TypeAsset, true},
	{shared.PurposeDebtor, shared.RefCounterparties, shared.SysGroupReceivable, shared.RoleReceivable, shared.TypeAsset, false},
	{shared.PurposeCreditor, shared.RefCounterparties, shared.SysGroupPayable, shared.RolePayable, shared.TypeLiability, false},
}

// Codes возвращает коды таблицы в строковом виде в порядке Go-списка (для сверки с shared.EnumValues).
func Codes() map[shared.LookupTable][]string {
	res := map[shared.LookupTable][]string{}
	add := func(t shared.LookupTable, c string) { res[t] = append(res[t], c) }
	for _, r := range AccountTypes {
		add(shared.TableAccountTypes, string(r.Type))
	}
	for _, r := range AccountRoles {
		add(shared.TableAccountRoles, string(r.Role))
	}
	for _, r := range Purposes {
		add(shared.TableAccountPurposeKinds, string(r.Kind))
	}
	for _, r := range CommodityKinds {
		add(shared.TableCommodityKinds, string(r))
	}
	for _, r := range CounterpartyKinds {
		add(shared.TableCounterpartyKinds, string(r))
	}
	for _, r := range TransactionKinds {
		add(shared.TableTransactionKinds, string(r))
	}
	for _, r := range OperationTypes {
		add(shared.TableOperationTypes, string(r.Type))
	}
	for _, r := range PeriodStatuses {
		add(shared.TablePeriodStatuses, string(r))
	}
	for _, r := range SystemAccounts {
		add(shared.TableSystemAccountCodes, string(r.Code))
	}
	for _, r := range SettingKeys {
		add(shared.TableSettingKeys, string(r.Key))
	}
	for _, r := range SettingValueTypes {
		add(shared.TableSettingValueTypes, string(r))
	}
	return res
}
