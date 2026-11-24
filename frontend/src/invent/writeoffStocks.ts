import type {ItemStock} from '@/api/gen/itemstock'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {counterpartyCode} from '@/counterparties/options'
import {formatQuantity} from '@/format/scaled'
import {fullCodeText} from '@/items/groupOptions'

/**
 * Предлагаемая сумма строки списания в минимальных единицах валюты: round(amount * qty / stock.qty), при qty, равном всему
 * остатку, - весь остаток. undefined, если предложить нечего (нет остатка или количества). Арифметика на BigInt, округление
 * половины вверх.
 */
export function proposeAmount(stock: Pick<ItemStock, 'qty' | 'amount'> | undefined, qtyMinor: string): string | undefined {
  if (!stock || !/^\d+$/.test(qtyMinor) || !/^-?\d+$/.test(stock.qty) || !/^-?\d+$/.test(stock.amount)) return undefined
  const qty = BigInt(qtyMinor)
  const stockQty = BigInt(stock.qty)
  const amount = BigInt(stock.amount)
  if (qty <= 0n || stockQty <= 0n) return undefined
  if (qty === stockQty) return amount.toString()
  return ((amount * qty * 2n + stockQty) / (stockQty * 2n)).toString()
}

/** Ключ остатка: номенклатура и счет в месте хранения (место задано запросом). */
export const stockKey = (s: ItemStock): string => `${s.item?.id ?? ''}:${s.account?.id ?? ''}`

const unitOf = (s: ItemStock): {denom: number; code: string} | undefined => (s.unit ? {denom: s.unit.denom, code: s.unit.code} : undefined)
const accountText = (s: ItemStock, codeSeparator: string): string => (s.account ? counterpartyCode(s.account.full_code, codeSeparator) : '')

/**
 * Варианты номенклатуры по остаткам: значение - id номенклатуры; одна и та же номенклатура на разных счетах - разные строки
 * (meta - id счета остатка), в пояснении - остаток и счет.
 */
export function itemStockOptions(stocks: readonly ItemStock[], codeSeparator: string, decimalSeparator: string): PickerOption[] {
  return stocks
    .filter((s) => s.item && s.account)
    .map((s) => {
      const item = s.item!
      const label = item.group_full_code === '' ? item.name : `${fullCodeText(item.group_full_code, codeSeparator)} / ${item.name}`
      return {
        value: item.id, label, detail: [formatQuantity(s.qty, unitOf(s), decimalSeparator), accountText(s, codeSeparator)].filter(Boolean).join(' · '),
        key: stockKey(s), meta: s.account!.id,
      }
    })
    .sort((a, b) => a.label.localeCompare(b.label) || a.detail.localeCompare(b.detail))
}

/** Варианты счета по остаткам номенклатуры: значение - id счета, в пояснении - название счета и остаток. */
export function accountStockOptions(stocks: readonly ItemStock[], codeSeparator: string, decimalSeparator: string): PickerOption[] {
  return stocks
    .filter((s) => s.account)
    .map((s) => ({
      value: s.account!.id, label: accountText(s, codeSeparator), detail: [s.account!.name, formatQuantity(s.qty, unitOf(s), decimalSeparator)].filter(Boolean).join(' · '),
      key: stockKey(s),
    }))
    .sort((a, b) => a.label.localeCompare(b.label))
}
