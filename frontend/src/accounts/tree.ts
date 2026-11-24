import type {Account, CurrencyPair} from '@/api/gen/account'
import {formatMinor, fractionDigits} from '@/rates/amount'

const isTop = (parentId: string): boolean => parentId === '' || parentId === '0'

// Узел дерева со ссылкой на родителя (счет, контрагент)
export interface TreeNode {
  id: string
  parent_id: string
}

/** Узлы, видимые при заданном наборе свернутых: скрыты все потомки свернутого узла. Порядок сервера сохраняется. */
export function visibleNodes<T extends TreeNode>(nodes: readonly T[], collapsed: ReadonlySet<string>): T[] {
  const hidden = new Set<string>()
  const result: T[] = []
  for (const a of nodes) {
    if (!isTop(a.parent_id) && (collapsed.has(a.parent_id) || hidden.has(a.parent_id))) {
      hidden.add(a.id)
    } else {
      result.push(a)
    }
  }
  return result
}

/** Подпись суммы: число по знакам дроби валюты и разделителю БД, затем символ (при пустом символе - код валюты). */
export function formatBalance(minor: string, currency: Account['currency'], separator: string): string {
  const text = formatMinor(minor, fractionDigits(currency?.denom ?? 1), separator)
  if (text === '') return ''
  const unit = currency ? currency.symbol || currency.id : ''
  return unit ? `${text} ${unit}` : text
}

/** Отрицательная ли сумма (минимальные единицы, строка int64). */
export const isNegative = (minor: string): boolean => minor.startsWith('-') && /[1-9]/.test(minor)

/** Пары без курса для подсказки: "USD → UZS, EUR → UZS". */
export function missingRatesText(pairs: CurrencyPair[]): string {
  return pairs.map((p) => `${p.from_currency_id} → ${p.to_currency_id}`).join(', ')
}

/** Подпись валюты счета: код и название. */
export const accountCurrencyLabel = (currency: Account['currency']): string => (currency ? [currency.id, currency.name].filter(Boolean).join(' ') : '')

/** Счета, видимые при заданном наборе свернутых. */
export const visibleAccounts = (accounts: Account[], collapsed: ReadonlySet<string>): Account[] => visibleNodes(accounts, collapsed)

/** Родитель узла среди переданных узлов. */
export function parentOf<T extends TreeNode>(nodes: readonly T[], node: T): T | undefined {
  return isTop(node.parent_id) ? undefined : nodes.find((a) => a.id === node.parent_id)
}

/** Знак для показа: у видов с инверсией (пассивы, капитал, доходы) сумма меняет знак; ноль остается "0". */
export function displayMinor(minor: string, inverted: boolean): string {
  if (!inverted || !/[1-9]/.test(minor)) return minor
  return minor.startsWith('-') ? minor.slice(1) : `-${minor}`
}
