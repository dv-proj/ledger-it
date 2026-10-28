// Описание отчётов ReportService (api/proto/ledger/v1/report.proto) для ReportTab: параметры, вызов API, колонки и
// итоговые строки. Суммы форматируются по scale: количество — по commodity счёта / товара, стоимость — по базовой валюте.
import {reportApi} from './api'
import {accountCode, accountName, accountScale, commodityCode, commodityQty, counterpartyName, operationTypeName, valueText, warehouseName} from './lookup'
import {formatAmount, formatDate, today} from './format'
import {t} from './i18n'

export type ParamType = 'date' | 'account' | 'flag' | 'warehouse' | 'counterparty' | 'commodity' | 'commodity_kind' | 'counterparty_kind'

export interface Param {
  key: string
  label: string
  type: ParamType
  init?: () => unknown
}

export interface Col {
  title: string
  // текст ячейки
  get: (row: any) => string
  num?: boolean
  // отступ дерева по глубине строки
  depth?: (row: any) => number
}

export interface ReportResult {
  rows: any[]
  // итоговые строки: подпись и текст; warn — предупреждения API
  summary?: [string, string][]
  warnings?: string[]
}

export interface ReportDef {
  id: string
  title: string
  params: Param[]
  run: (p: Record<string, any>) => Promise<ReportResult>
  columns: Col[]
  isGroup?: (row: any) => boolean
}

const monthStart = () => Math.floor(today() / 100) * 100 + 1
const from: Param = {key: 'date_from', label: 'report.from', type: 'date', init: monthStart}
const to: Param = {key: 'date_to', label: 'report.to', type: 'date', init: today}
const asOf: Param = {key: 'as_of', label: 'report.asOf', type: 'date'}
const id0 = (v: string) => v || '0'

const V = valueText
const codeCol = (title = 'account.code'): Col => ({title, get: r => r.display_code, depth: r => r.depth})
const nameCol = (): Col => ({title: 'account.name', get: r => accountName(r.account_id)})
const qtyOfAccount = (r: any, qty: string) => (r.is_group ? '' : formatAmount(qty, accountScale(r.account_id)))

export const reports: ReportDef[] = [
  {
    id: 'balances', title: 'report.balances',
    params: [asOf, {key: 'include_zero', label: 'report.includeZero', type: 'flag'}],
    run: async p => ({rows: (await reportApi.balances({as_of: p.as_of, account_ids: [], roles: [], include_zero: p.include_zero})).rows}),
    columns: [
      codeCol(), nameCol(),
      {title: 'account.commodity', get: r => commodityCode(r.commodity_id)},
      {title: 'account.qty', num: true, get: r => commodityQty(r.commodity_id, r.qty)},
      {title: 'account.value', num: true, get: r => V(r.value)},
    ],
  },
  {
    id: 'trial_balance', title: 'report.trialBalance',
    params: [from, to, {key: 'rollup_groups', label: 'report.rollup', type: 'flag', init: () => true},
      {key: 'include_closing', label: 'report.includeClosing', type: 'flag'}],
    run: async p => {
      const r = await reportApi.trialBalance({date_from: p.date_from, date_to: p.date_to, rollup_groups: p.rollup_groups, include_closing: p.include_closing})
      return {
        rows: r.rows,
        summary: [[t('report.totals'), [r.total_opening_value, r.total_debit_value, r.total_credit_value, r.total_closing_value]
            .map(v => V(v)).join('  |  ')]],
      }
    },
    isGroup: r => r.is_group,
    columns: [
      codeCol(), nameCol(),
      {title: 'report.openQty', num: true, get: r => qtyOfAccount(r, r.opening_qty)},
      {title: 'report.openValue', num: true, get: r => V(r.opening_value)},
      {title: 'report.debit', num: true, get: r => V(r.debit_value)},
      {title: 'report.credit', num: true, get: r => V(r.credit_value)},
      {title: 'report.closeQty', num: true, get: r => qtyOfAccount(r, r.closing_qty)},
      {title: 'report.closeValue', num: true, get: r => V(r.closing_value)},
    ],
  },
  {
    id: 'account_ledger', title: 'report.accountLedger',
    params: [{key: 'account_id', label: 'report.account', type: 'account'}, {...from, init: undefined}, {...to, init: undefined}],
    run: async p => {
      const r = await reportApi.accountLedger({account_id: id0(p.account_id), date_from: p.date_from, date_to: p.date_to})
      const s = accountScale(p.account_id)
      return {
        rows: r.rows,
        summary: [
          [t('report.opening'), `${formatAmount(r.opening_qty, s)}  |  ${V(r.opening_value)}`],
          [t('report.closing'), `${formatAmount(r.closing_qty, s)}  |  ${V(r.closing_value)}`],
        ],
      }
    },
    columns: [
      {title: 'op.date', get: r => formatDate(r.date)},
      {title: 'txn.operationType', get: r => operationTypeName(r.operation_type)},
      {title: 'op.counterparty', get: r => counterpartyName(r.counterparty_id)},
      {title: 'op.description', get: r => r.description || r.memo},
      {title: 'account.qty', num: true, get: r => r.qtyText},
      {title: 'account.value', num: true, get: r => V(r.value)},
      {title: 'report.runningQty', num: true, get: r => r.runningQtyText},
      {title: 'report.runningValue', num: true, get: r => V(r.running_value)},
    ],
  },
  {
    id: 'stock', title: 'report.stock',
    params: [asOf, {key: 'warehouse_id', label: 'op.warehouse', type: 'warehouse'}, {key: 'commodity_kind', label: 'report.commodityKind', type: 'commodity_kind'}],
    run: async p => ({rows: (await reportApi.stock({as_of: p.as_of, warehouse_id: id0(p.warehouse_id), commodity_kind: p.commodity_kind})).rows}),
    columns: [
      {title: 'op.warehouse', get: r => warehouseName(r.warehouse_id)},
      {title: 'op.commodity', get: r => commodityCode(r.commodity_id)},
      {title: 'account.code', get: r => accountCode(r.account_id)},
      {title: 'account.qty', num: true, get: r => commodityQty(r.commodity_id, r.qty)},
      {title: 'account.value', num: true, get: r => V(r.value)},
      {title: 'report.avgCost', num: true, get: r => V(r.avg_cost)},
    ],
  },
  {
    id: 'consumption', title: 'report.consumption',
    params: [{...from}, {...to}, {key: 'warehouse_id', label: 'op.warehouse', type: 'warehouse'}, {key: 'commodity_id', label: 'op.commodity', type: 'commodity'}],
    run: async p => ({rows: (await reportApi.consumption({
      date_from: p.date_from, date_to: p.date_to, warehouse_id: id0(p.warehouse_id), commodity_id: id0(p.commodity_id),
    })).rows}),
    columns: [
      {title: 'op.commodity', get: r => commodityCode(r.commodity_id)},
      {title: 'op.warehouse', get: r => warehouseName(r.warehouse_id)},
      {title: 'account.qty', num: true, get: r => commodityQty(r.commodity_id, r.qty)},
      {title: 'account.value', num: true, get: r => V(r.value)},
    ],
  },
  {
    id: 'income_expense', title: 'report.incomeExpense',
    params: [from, to, {key: 'rollup_groups', label: 'report.rollup', type: 'flag', init: () => true}],
    run: async p => {
      const r = await reportApi.incomeExpense({date_from: p.date_from, date_to: p.date_to, rollup_groups: p.rollup_groups})
      return {
        rows: r.rows,
        summary: [[t('report.totalIncome'), V(r.total_income)], [t('report.totalExpense'), V(r.total_expense)], [t('report.result'), V(r.result)]],
      }
    },
    isGroup: r => r.is_group,
    columns: [
      codeCol(), nameCol(),
      {title: 'account.type', get: r => t('report.type.' + r.type)},
      {title: 'account.value', num: true, get: r => V(r.value)},
    ],
  },
  {
    id: 'by_counterparty', title: 'report.byCounterparty',
    params: [{...from}, {...to}, {key: 'counterparty_id', label: 'op.counterparty', type: 'counterparty'},
      {key: 'kind_id', label: 'report.counterpartyKind', type: 'counterparty_kind'}],
    run: async p => ({rows: (await reportApi.byCounterparty({
      date_from: p.date_from, date_to: p.date_to, counterparty_id: id0(p.counterparty_id), kind_id: id0(p.kind_id),
    })).rows}),
    columns: [
      {title: 'op.counterparty', get: r => counterpartyName(r.counterparty_id)},
      {title: 'account.code', get: r => accountCode(r.account_id)},
      {title: 'account.name', get: r => accountName(r.account_id)},
      {title: 'report.debit', num: true, get: r => V(r.debit_value)},
      {title: 'report.credit', num: true, get: r => V(r.credit_value)},
    ],
  },
  {
    id: 'net_worth', title: 'report.netWorth',
    params: [asOf, {key: 'at_market', label: 'report.atMarket', type: 'flag'}],
    run: async p => {
      const r = await reportApi.netWorth({as_of: p.as_of, at_market: p.at_market})
      return {
        rows: [],
        summary: [[t('report.assets'), V(r.assets)], [t('report.liabilities'), V(r.liabilities)], [t('report.net'), V(r.net)]],
        warnings: r.warnings,
      }
    },
    columns: [],
  },
]

export const reportById = (id: string): ReportDef | undefined => reports.find(r => r.id === id)
