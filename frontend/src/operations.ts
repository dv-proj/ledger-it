// Описание бизнес-операций OperationService (api/proto/ledger/v1/operation.proto) для OperationDialog: каждая
// операция — метод API, заголовок, поля и (для покупки, списания, перемещения) таблица строк. Диалог по описанию
// собирает форму и запрос; общая часть запроса (OpBase) — в OpBaseBlock. Все проверки выполняет API.

// Как определить число знаков суммы: 'base' — базовая валюта; acc — commodity счёта из поля верхнего уровня;
// com — commodity из поля верхнего уровня; rowAcc / rowCom — то же для поля строки таблицы. Первый подходящий.
export type Scale = 'base' | { acc: string } | { com: string } | { rowAcc: string } | { rowCom: string }

export type FieldType = 'account' | 'amount' | 'value' | 'counterparty' | 'warehouse' | 'commodity' | 'text' | 'list' | 'flag'

export interface Field {
  key: string
  // ключ i18n подписи
  label: string
  type: FieldType
  // account: отбор счетов
  roles?: string[]
  types?: string[]
  // account: commodity счёта должна совпадать с commodity счёта из этого поля (верхнего уровня или строки)
  sameAs?: string
  // account/warehouse/commodity/counterparty: значение не обязательно (можно «не задано»)
  optional?: boolean
  // amount: как определить scale
  scale?: Scale[]
  // подсказка под полем (ключ i18n)
  hint?: string
}

export interface LinesSpec {
  key: string
  title: string
  fields: Field[]
}

export interface OpSpec {
  id: string
  // имя метода в operationApi
  method: string
  // ключ i18n заголовка
  title: string
  // подпись контрагента вместо «Контрагент»
  counterpartyLabel?: string
  fields: Field[]
  lines?: LinesSpec
}

const MONEY = ['cash', 'bank']
const MONEY_DEP = ['cash', 'bank', 'deposit']

const acc = (key: string, label: string, roles?: string[], more: Partial<Field> = {}): Field => ({key, label, type: 'account', roles, ...more})
const amt = (key: string, label: string, ...scale: Scale[]): Field => ({key, label, type: 'amount', scale})
const val = (key: string, label: string): Field => ({key, label, type: 'value', scale: ['base']})
const fee = (from: string): Field[] => [
  amt('fee_amount', 'op.fee', {acc: from}),
  acc('fee_account_id', 'op.feeAccount', undefined, {types: ['expense'], optional: true}),
]
const debt = (id: string, method: string, debtRoles: string[]): OpSpec => ({
  id, method, title: 'op.' + id, counterpartyLabel: 'op.debtor',
  fields: [
    acc('money_account_id', 'op.moneyAccount', MONEY_DEP),
    amt('amount', 'op.amount', {acc: 'money_account_id'}),
    acc('debt_account_id', 'op.debtAccount', debtRoles, {optional: true, hint: 'op.debtAccountHint'}),
    val('value', 'op.value'),
  ],
})

const incomeAcc = acc('income_account_id', 'op.incomeAccount', undefined, {types: ['income'], optional: true})

export const operations: OpSpec[] = [
  {
    id: 'opening_balance', method: 'openingBalance', title: 'op.opening_balance',
    fields: [acc('account_id', 'op.account'), amt('qty', 'op.qtySigned', {acc: 'account_id'}), val('value', 'op.value')],
  },
  {
    id: 'salary', method: 'salary', title: 'op.salary', counterpartyLabel: 'op.employer',
    fields: [
      acc('to_account_id', 'op.toAccount', MONEY_DEP), amt('amount', 'op.amountNet', {acc: 'to_account_id'}), val('value', 'op.value'),
      {...amt('tax_amount', 'op.tax', 'base'), hint: 'op.taxHint'}, incomeAcc,
      acc('tax_account_id', 'op.taxAccount', undefined, {types: ['expense'], optional: true}),
    ],
  },
  {
    id: 'income', method: 'income', title: 'op.income',
    fields: [
      acc('to_account_id', 'op.toAccount'), acc('income_account_id', 'op.incomeAccount', undefined, {types: ['income']}),
      amt('amount', 'op.amount', {acc: 'to_account_id'}), val('value', 'op.value'),
    ],
  },
  {
    id: 'transfer', method: 'transfer', title: 'op.transfer',
    fields: [
      acc('from_account_id', 'op.fromAccount', undefined, {types: ['asset', 'liability']}),
      acc('to_account_id', 'op.toAccount', undefined, {types: ['asset', 'liability'], sameAs: 'from_account_id'}),
      amt('amount', 'op.amount', {acc: 'from_account_id'}), ...fee('from_account_id'),
    ],
  },
  {
    id: 'exchange', method: 'exchange', title: 'op.exchange',
    fields: [
      acc('from_account_id', 'op.fromAccount', MONEY_DEP), amt('from_amount', 'op.fromAmount', {acc: 'from_account_id'}),
      acc('to_account_id', 'op.toAccount', MONEY_DEP), amt('to_amount', 'op.toAmount', {acc: 'to_account_id'}),
      ...fee('from_account_id'),
    ],
  },
  debt('debt_give', 'debtGive', ['receivable']),
  debt('debt_collect', 'debtCollect', ['receivable']),
  debt('debt_take', 'debtTake', ['payable']),
  debt('debt_repay', 'debtRepay', ['payable']),
  {
    id: 'debt_write_off', method: 'debtWriteOff', title: 'op.debt_write_off',
    fields: [
      acc('debt_account_id', 'op.debtAccount', ['receivable', 'payable']), amt('amount', 'op.amount', {acc: 'debt_account_id'}),
      acc('result_account_id', 'op.resultAccount', undefined, {types: ['income', 'expense'], optional: true}),
    ],
  },
  ...['deposit_put:depositPut', 'deposit_withdraw:depositWithdraw'].map((s): OpSpec => {
    const [id, method] = s.split(':')
    return {
      id, method, title: 'op.' + id,
      fields: [
        acc('deposit_account_id', 'op.depositAccount', ['deposit', 'investment']), acc('money_account_id', 'op.moneyAccount', MONEY),
        amt('amount', 'op.amount', {acc: 'deposit_account_id'}),
      ],
    }
  }),
  {
    id: 'deposit_interest', method: 'depositInterest', title: 'op.deposit_interest',
    fields: [
      acc('deposit_account_id', 'op.depositAccount', ['deposit', 'investment']),
      acc('to_account_id', 'op.toAccount', MONEY_DEP, {optional: true, hint: 'op.capitalizeHint'}),
      amt('amount', 'op.amount', {acc: 'deposit_account_id'}), val('value', 'op.value'), incomeAcc,
    ],
  },
  {
    id: 'loan_receive', method: 'loanReceive', title: 'op.loan_receive', counterpartyLabel: 'op.bank',
    fields: [
      acc('loan_account_id', 'op.loanAccount', ['loan']), acc('to_account_id', 'op.toAccount', MONEY, {sameAs: 'loan_account_id'}),
      amt('amount', 'op.amount', {acc: 'loan_account_id'}), amt('fee_amount', 'op.fee', {acc: 'loan_account_id'}),
      acc('fee_account_id', 'op.feeAccount', undefined, {types: ['expense'], optional: true}),
    ],
  },
  {
    id: 'loan_payment', method: 'loanPayment', title: 'op.loan_payment', counterpartyLabel: 'op.bank',
    fields: [
      acc('loan_account_id', 'op.loanAccount', ['loan']), acc('from_account_id', 'op.fromAccount', MONEY, {sameAs: 'loan_account_id'}),
      amt('principal', 'op.principal', {acc: 'loan_account_id'}), amt('interest', 'op.interest', {acc: 'loan_account_id'}),
      amt('fee', 'op.fee', {acc: 'loan_account_id'}),
      acc('interest_account_id', 'op.interestAccount', undefined, {types: ['expense'], optional: true}),
      acc('fee_account_id', 'op.feeAccount', undefined, {types: ['expense'], optional: true}),
    ],
  },
  {
    id: 'loan_accrue_interest', method: 'loanAccrueInterest', title: 'op.loan_accrue_interest',
    fields: [
      acc('loan_account_id', 'op.loanAccount', ['loan']), amt('amount', 'op.amount', {acc: 'loan_account_id'}),
      acc('interest_account_id', 'op.interestAccount', undefined, {types: ['expense'], optional: true}),
    ],
  },
  {
    id: 'purchase', method: 'purchase', title: 'op.purchase', counterpartyLabel: 'op.shop',
    fields: [
      acc('pay_account_id', 'op.payAccount', ['cash', 'bank', 'loan']), amt('pay_amount', 'op.payAmount', {acc: 'pay_account_id'}),
    ],
    lines: {
      key: 'lines', title: 'op.lines',
      fields: [
        {key: 'commodity_id', label: 'op.commodity', type: 'commodity', optional: true},
        amt('qty', 'op.qty', {rowCom: 'commodity_id'}),
        {key: 'warehouse_id', label: 'op.warehouse', type: 'warehouse', optional: true},
        acc('target_account_id', 'op.targetAccount', ['inventory', 'investment', 'other_asset'], {optional: true}),
        amt('amount', 'op.amount', {acc: 'pay_account_id'}),
        {key: 'consume_immediately', label: 'op.consumeNow', type: 'flag'},
        acc('expense_account_id', 'op.expenseAccount', undefined, {types: ['expense'], optional: true}),
        {key: 'memo', label: 'txn.memo', type: 'text'},
      ],
    },
  },
  {
    id: 'consume', method: 'consume', title: 'op.consume',
    fields: [],
    lines: {
      key: 'lines', title: 'op.lines',
      fields: [
        acc('account_id', 'op.inventoryAccount', ['inventory'], {optional: true}),
        {key: 'warehouse_id', label: 'op.warehouse', type: 'warehouse', optional: true},
        {key: 'commodity_id', label: 'op.commodity', type: 'commodity', optional: true},
        amt('qty', 'op.qty', {rowAcc: 'account_id'}, {rowCom: 'commodity_id'}),
        {key: 'all', label: 'op.all', type: 'flag'},
        acc('expense_account_id', 'op.expenseAccount', undefined, {types: ['expense'], optional: true}),
        {key: 'memo', label: 'txn.memo', type: 'text'},
      ],
    },
  },
  {
    id: 'stock_transfer', method: 'stockTransfer', title: 'op.stock_transfer',
    fields: [
      {key: 'from_warehouse_id', label: 'op.fromWarehouse', type: 'warehouse'},
      {key: 'to_warehouse_id', label: 'op.toWarehouse', type: 'warehouse'},
    ],
    lines: {
      key: 'lines', title: 'op.lines',
      fields: [
        {key: 'commodity_id', label: 'op.commodity', type: 'commodity'},
        amt('qty', 'op.qty', {rowCom: 'commodity_id'}),
        {key: 'all', label: 'op.all', type: 'flag'},
      ],
    },
  },
  {
    id: 'sale', method: 'sale', title: 'op.sale',
    fields: [
      acc('source_account_id', 'op.inventoryAccount', ['inventory', 'investment', 'other_asset'], {optional: true}),
      {key: 'warehouse_id', label: 'op.warehouse', type: 'warehouse', optional: true},
      {key: 'commodity_id', label: 'op.commodity', type: 'commodity', optional: true},
      amt('qty', 'op.qty', {acc: 'source_account_id'}, {com: 'commodity_id'}),
      acc('to_account_id', 'op.toAccount', MONEY_DEP), amt('amount', 'op.proceeds', {acc: 'to_account_id'}),
      val('received_value', 'op.value'), amt('fee_amount', 'op.fee', {acc: 'to_account_id'}),
      acc('fee_account_id', 'op.feeAccount', undefined, {types: ['expense'], optional: true}),
    ],
  },
  {
    id: 'inventory_adjust', method: 'inventoryAdjust', title: 'op.inventory_adjust',
    fields: [
      acc('account_id', 'op.inventoryAccount', ['inventory'], {optional: true}),
      {key: 'warehouse_id', label: 'op.warehouse', type: 'warehouse', optional: true},
      {key: 'commodity_id', label: 'op.commodity', type: 'commodity', optional: true},
      amt('actual_qty', 'op.actualQty', {acc: 'account_id'}, {com: 'commodity_id'}), val('surplus_value', 'op.surplusValue'),
    ],
  },
  {
    id: 'revalue', method: 'revalue', title: 'op.revalue',
    fields: [acc('account_id', 'op.account', undefined, {types: ['asset', 'liability']}), val('new_value', 'op.newValue')],
  },
  {
    id: 'revalue_all', method: 'revalueAll', title: 'op.revalue_all',
    fields: [
      {key: 'roles', label: 'op.roles', type: 'list', hint: 'op.rolesHint'},
      {key: 'commodity_kinds', label: 'op.commodityKinds', type: 'list', hint: 'op.commodityKindsHint'},
    ],
  },
]

export const operationById = (id: string): OpSpec | undefined => operations.find(o => o.id === id)
