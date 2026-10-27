package shared

// Типы счетов (таблица account_types).
const (
	TypeAsset     AccountType = "asset"
	TypeLiability AccountType = "liability"
	TypeEquity    AccountType = "equity"
	TypeIncome    AccountType = "income"
	TypeExpense   AccountType = "expense"
)

// Роли счетов (таблица account_roles).
const (
	RoleGroup          AccountRole = "group"
	RoleCash           AccountRole = "cash"
	RoleBank           AccountRole = "bank"
	RoleDeposit        AccountRole = "deposit"
	RoleInvestment     AccountRole = "investment"
	RoleReceivable     AccountRole = "receivable"
	RoleInventory      AccountRole = "inventory"
	RoleOtherAsset     AccountRole = "other_asset"
	RolePayable        AccountRole = "payable"
	RoleLoan           AccountRole = "loan"
	RoleOtherLiability AccountRole = "other_liability"
	RoleIncome         AccountRole = "income"
	RoleExpense        AccountRole = "expense"
	RoleEquity         AccountRole = "equity"
)

// Виды commodities (таблица commodity_kinds).
const (
	CommodityCurrency CommodityKind = "currency"
	CommodityGoods    CommodityKind = "goods"
	CommodityProperty CommodityKind = "property"
	CommoditySecurity CommodityKind = "security"
	CommodityOther    CommodityKind = "other"
)

// Виды контрагентов (таблица counterparty_kinds).
const (
	CounterpartyEmployer   CounterpartyKind = "employer"
	CounterpartyBank       CounterpartyKind = "bank"
	CounterpartyShop       CounterpartyKind = "shop"
	CounterpartyPerson     CounterpartyKind = "person"
	CounterpartyBroker     CounterpartyKind = "broker"
	CounterpartyGovernment CounterpartyKind = "government"
	CounterpartyOther      CounterpartyKind = "other"
)

// Виды операций (таблица transaction_kinds).
const (
	KindRegular     TransactionKind = "regular"
	KindOpening     TransactionKind = "opening"
	KindAdjustment  TransactionKind = "adjustment"
	KindRevaluation TransactionKind = "revaluation"
	KindClosing     TransactionKind = "closing"
	KindReversal    TransactionKind = "reversal"
)

// Типы бизнес-операций (таблица operation_types).
const (
	OperationManual              OperationType = "manual"
	OperationOpeningBalance      OperationType = "opening_balance"
	OperationSalary              OperationType = "salary"
	OperationIncome              OperationType = "income"
	OperationTransfer            OperationType = "transfer"
	OperationExchange            OperationType = "exchange"
	OperationDebtGive            OperationType = "debt_give"
	OperationDebtCollect         OperationType = "debt_collect"
	OperationDebtTake            OperationType = "debt_take"
	OperationDebtRepay           OperationType = "debt_repay"
	OperationDebtWriteOff        OperationType = "debt_write_off"
	OperationDepositPut          OperationType = "deposit_put"
	OperationDepositWithdraw     OperationType = "deposit_withdraw"
	OperationDepositInterest     OperationType = "deposit_interest"
	OperationLoanReceive         OperationType = "loan_receive"
	OperationLoanPayment         OperationType = "loan_payment"
	OperationLoanInterestAccrual OperationType = "loan_interest_accrual"
	OperationPurchase            OperationType = "purchase"
	OperationConsumption         OperationType = "consumption"
	OperationStockTransfer       OperationType = "stock_transfer"
	OperationSale                OperationType = "sale"
	OperationInventoryAdjustment OperationType = "inventory_adjustment"
	OperationRevaluation         OperationType = "revaluation"
	OperationPeriodClosing       OperationType = "period_closing"
	OperationReversal            OperationType = "reversal"
)

// Статусы периодов (таблица period_statuses).
const (
	PeriodOpen    PeriodStatus = "open"
	PeriodClosing PeriodStatus = "closing"
	PeriodClosed  PeriodStatus = "closed"
)

// Типы значений настроек (таблица setting_value_types).
const (
	ValueString       SettingValueType = "string"
	ValueInt          SettingValueType = "int"
	ValueBool         SettingValueType = "bool"
	ValueChar         SettingValueType = "char"
	ValueDate         SettingValueType = "date"
	ValueDateTime     SettingValueType = "datetime"
	ValueRefCommodity SettingValueType = "ref_commodity"
)

// Ключи настроек (таблица setting_keys).
const (
	SettingAccountSeparator SettingKey = "account_separator"
	SettingBaseCommodityID  SettingKey = "base_commodity_id"
	SettingInitializedAt    SettingKey = "initialized_at"
	SettingDataLanguage     SettingKey = "data_language"
)

// Виды назначения счетов (таблица account_purpose_kinds).
const (
	PurposeWarehouse PurposeKind = "warehouse"
	PurposeDebtor    PurposeKind = "debtor"
	PurposeCreditor  PurposeKind = "creditor"
)

// Таблицы, на которые указывает purpose_id.
const (
	RefWarehouses     RefTable = "warehouses"
	RefCounterparties RefTable = "counterparties"
	RefCommodities    RefTable = "commodities"
)

// Системные счета (таблица system_account_codes).
const (
	SysOpeningEquity             SystemAccountCode = "opening_equity"
	SysRetainedEarnings          SystemAccountCode = "retained_earnings"
	SysSalaryIncome              SystemAccountCode = "salary_income"
	SysInterestIncome            SystemAccountCode = "interest_income"
	SysOtherIncome               SystemAccountCode = "other_income"
	SysFxGain                    SystemAccountCode = "fx_gain"
	SysFxLoss                    SystemAccountCode = "fx_loss"
	SysRevaluationGain           SystemAccountCode = "revaluation_gain"
	SysRevaluationLoss           SystemAccountCode = "revaluation_loss"
	SysAssetSaleGain             SystemAccountCode = "asset_sale_gain"
	SysAssetSaleLoss             SystemAccountCode = "asset_sale_loss"
	SysInventorySurplus          SystemAccountCode = "inventory_surplus"
	SysInventoryShortage         SystemAccountCode = "inventory_shortage"
	SysDebtForgivenIncome        SystemAccountCode = "debt_forgiven_income"
	SysBadDebtExpense            SystemAccountCode = "bad_debt_expense"
	SysLoanInterestExpense       SystemAccountCode = "loan_interest_expense"
	SysBankFeeExpense            SystemAccountCode = "bank_fee_expense"
	SysTaxExpense                SystemAccountCode = "tax_expense"
	SysConsumptionDefaultExpense SystemAccountCode = "consumption_default_expense"
	SysGroupMoney                SystemAccountCode = "group_money"
	SysGroupDeposits             SystemAccountCode = "group_deposits"
	SysGroupReceivable           SystemAccountCode = "group_receivable"
	SysGroupInventory            SystemAccountCode = "group_inventory"
	SysGroupPayable              SystemAccountCode = "group_payable"
	SysGroupLoans                SystemAccountCode = "group_loans"
	SysGroupIncome               SystemAccountCode = "group_income"
	SysGroupExpense              SystemAccountCode = "group_expense"
)

// LookupTable — справочная таблица перечислений, доступная через Dictionary.ListKinds.
type LookupTable string

// Справочные таблицы.
const (
	TableAccountTypes        LookupTable = "account_types"
	TableAccountRoles        LookupTable = "account_roles"
	TableAccountPurposeKinds LookupTable = "account_purpose_kinds"
	TableCommodityKinds      LookupTable = "commodity_kinds"
	TableCounterpartyKinds   LookupTable = "counterparty_kinds"
	TableTransactionKinds    LookupTable = "transaction_kinds"
	TableOperationTypes      LookupTable = "operation_types"
	TablePeriodStatuses      LookupTable = "period_statuses"
	TableSystemAccountCodes  LookupTable = "system_account_codes"
	TableSettingKeys         LookupTable = "setting_keys"
	TableSettingValueTypes   LookupTable = "setting_value_types"
)

// EnumValues возвращает все объявленные константы по справочным таблицам (для сверки с seed в тесте).
func EnumValues() map[LookupTable][]string {
	conv := func(vs ...string) []string { return vs }
	return map[LookupTable][]string{
		TableAccountTypes: conv(string(TypeAsset), string(TypeLiability), string(TypeEquity), string(TypeIncome), string(TypeExpense)),
		TableAccountRoles: conv(string(RoleGroup), string(RoleCash), string(RoleBank), string(RoleDeposit), string(RoleInvestment),
			string(RoleReceivable), string(RoleInventory), string(RoleOtherAsset), string(RolePayable), string(RoleLoan),
			string(RoleOtherLiability), string(RoleIncome), string(RoleExpense), string(RoleEquity)),
		TableAccountPurposeKinds: conv(string(PurposeWarehouse), string(PurposeDebtor), string(PurposeCreditor)),
		TableCommodityKinds: conv(string(CommodityCurrency), string(CommodityGoods), string(CommodityProperty),
			string(CommoditySecurity), string(CommodityOther)),
		TableCounterpartyKinds: conv(string(CounterpartyEmployer), string(CounterpartyBank), string(CounterpartyShop),
			string(CounterpartyPerson), string(CounterpartyBroker), string(CounterpartyGovernment), string(CounterpartyOther)),
		TableTransactionKinds: conv(string(KindRegular), string(KindOpening), string(KindAdjustment), string(KindRevaluation),
			string(KindClosing), string(KindReversal)),
		TableOperationTypes: conv(string(OperationManual), string(OperationOpeningBalance), string(OperationSalary),
			string(OperationIncome), string(OperationTransfer), string(OperationExchange), string(OperationDebtGive),
			string(OperationDebtCollect), string(OperationDebtTake), string(OperationDebtRepay), string(OperationDebtWriteOff),
			string(OperationDepositPut), string(OperationDepositWithdraw), string(OperationDepositInterest),
			string(OperationLoanReceive), string(OperationLoanPayment), string(OperationLoanInterestAccrual),
			string(OperationPurchase), string(OperationConsumption), string(OperationStockTransfer), string(OperationSale),
			string(OperationInventoryAdjustment), string(OperationRevaluation), string(OperationPeriodClosing),
			string(OperationReversal)),
		TablePeriodStatuses: conv(string(PeriodOpen), string(PeriodClosing), string(PeriodClosed)),
		TableSystemAccountCodes: conv(string(SysOpeningEquity), string(SysRetainedEarnings), string(SysSalaryIncome),
			string(SysInterestIncome), string(SysOtherIncome), string(SysFxGain), string(SysFxLoss), string(SysRevaluationGain),
			string(SysRevaluationLoss), string(SysAssetSaleGain), string(SysAssetSaleLoss), string(SysInventorySurplus),
			string(SysInventoryShortage), string(SysDebtForgivenIncome), string(SysBadDebtExpense),
			string(SysLoanInterestExpense), string(SysBankFeeExpense), string(SysTaxExpense),
			string(SysConsumptionDefaultExpense), string(SysGroupMoney), string(SysGroupDeposits), string(SysGroupReceivable),
			string(SysGroupInventory), string(SysGroupPayable), string(SysGroupLoans), string(SysGroupIncome),
			string(SysGroupExpense)),
		TableSettingKeys: conv(string(SettingAccountSeparator), string(SettingBaseCommodityID), string(SettingInitializedAt),
			string(SettingDataLanguage)),
		TableSettingValueTypes: conv(string(ValueString), string(ValueInt), string(ValueBool), string(ValueChar),
			string(ValueDate), string(ValueDateTime), string(ValueRefCommodity)),
	}
}

// IsLookupTable — таблица входит в список Dictionary.ListKinds.
func IsLookupTable(t LookupTable) bool {
	_, ok := EnumValues()[t]
	return ok
}

// DataLanguage — язык данных БД (код как у языков интерфейса); хранится в readonly-настройке data_language.
type DataLanguage string

// Поддерживаемые языки данных.
const (
	LangRU DataLanguage = "RU_ru"
	LangEN DataLanguage = "EN_us"
)

// NormalizeLanguage возвращает известный язык или LangRU (пусто и неизвестные коды).
func NormalizeLanguage(l DataLanguage) DataLanguage {
	if l == LangEN {
		return LangEN
	}
	return LangRU
}
