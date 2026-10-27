import type {Account} from './api'
import {accounts, baseScale, commodities, counterparties, kinds, scaleOf, settings, warehouses} from './api/cache'
import {formatAmount} from './format'
import type {AccountOption} from './accountOptions'
import {accountOptions} from './accountOptions'

// Поиск названий по идентификаторам в загруженных справочниках (кэш api/cache.ts) и форматирование сумм счёта.
// Справочники загружает вызывающий экран (loadAll).

// loadAll загружает справочники, нужные экранам учёта.
export function loadAll(): Promise<unknown> {
  return Promise.all([
    commodities.get(), settings.get(), accounts.get(), counterparties.get(), warehouses.get(),
    kinds('operation_types').get(), kinds('transaction_kinds').get(), kinds('account_types').get(), kinds('account_roles').get(),
  ])
}

export const accountOf = (id: string): Account | undefined => accounts.data.value?.find(a => a.id === id)

// Код счёта для показа (display_code) по id.
export const accountCode = (id: string): string => (id === '0' ? '' : accountOf(id)?.display_code ?? id)

export const accountName = (id: string): string => accountOf(id)?.name ?? ''

export const counterpartyName = (id: string): string => (id === '0' ? '' : counterparties.data.value?.find(c => c.id === id)?.name ?? id)

export const warehouseName = (id: string): string => (id === '0' ? '' : warehouses.data.value?.find(c => c.id === id)?.name ?? id)

export const commodityCode = (id: string): string => (id === '0' ? '' : commodities.data.value?.find(c => c.id === id)?.code ?? id)

// Число знаков единицы учёта счёта.
export const accountScale = (id: string): number => scaleOf(accountOf(id)?.commodity_id ?? '0')

// Количество по счёту: в единицах его commodity.
export const qtyText = (accountId: string, qty: string): string => formatAmount(qty, accountScale(accountId))

// Количество по commodity.
export const commodityQty = (commodityId: string, qty: string): string => formatAmount(qty, scaleOf(commodityId))

// Стоимость в базовой валюте.
export const valueText = (value: string): string => formatAmount(value, baseScale())

// Условие отбора счетов для AccountPicker: роли, типы, commodity (id) и признак «включая группы».
export interface AccountFilter {
  roles?: string[]
  types?: string[]
  commodityId?: string
  groups?: boolean
}

// Счета, подходящие под фильтр, в виде вариантов AccountPicker. Закрытые счета не предлагаются; группы остаются
// в дереве как неактивные строки, если в них есть подходящие счета-потомки.
export function filteredAccounts(f: AccountFilter): AccountOption[] {
  const all = accounts.data.value ?? []
  const ok = (a: Account) => !a.is_group && a.closed_on === 0 && (!f.roles?.length || f.roles.includes(a.role)) &&
      (!f.types?.length || f.types.includes(a.type)) && (!f.commodityId || f.commodityId === '0' || a.commodity_id === f.commodityId)
  const keep = new Set<number>()
  all.forEach((a, i) => {
    if (!ok(a)) return
    keep.add(i)
    // предки: ближайшие слева группы с меньшей глубиной
    let d = a.depth
    for (let k = i - 1; k >= 0 && d > 0; k--) {
      if (all[k].depth < d) {
        keep.add(k)
        d = all[k].depth
      }
    }
  })
  return accountOptions(all.filter((_, i) => keep.has(i)))
}

export const operationTypeName = (code: string): string => kinds('operation_types').data.value?.find(k => k.code === code)?.name ?? code
export const txnKindName = (code: string): string => kinds('transaction_kinds').data.value?.find(k => k.code === code)?.name ?? code
