import {computed, type Ref, ref} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {ContractVendorLineInput, ContractVendorTemplateLine} from '@/api/gen/contract'
import {minorText} from '@/docform/fields'
import {displayParams} from '@/docform/violations'
import {useTrailingEmptyLine} from '@/docform/trailing'
import {formatMoney, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import type {MessageParams} from '@/i18n'
import {type ItemInfo, itemInfoOfLine} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Поля строки шаблона или поставки, к которым привязываются нарушения backend (имена полей API)
export type VendorLineField = 'item_id' | 'qty' | 'amount' | 'expensed'
const LINE_FIELDS: readonly VendorLineField[] = ['item_id', 'qty', 'amount', 'expensed']

// Строка таблицы ТМЦ договора с поставщиком (шаблон договора или строки поставки): значения как их ввел пользователь
export interface VendorGridLine {
  key: number
  // id ТМЦ; '' - не выбрана
  item: string
  // количество в единицах измерения ТМЦ
  qty: string
  // сумма в валюте договора
  amount: string
  // товар сразу списывается в расход (у услуги всегда false)
  expensed: boolean
}

// Строка из API: строка шаблона договора и строка поставки устроены одинаково
type ApiLine = Pick<ContractVendorTemplateLine, 'item' | 'qty' | 'amount' | 'expensed'>

// Справочник ТМЦ формы: сведения о ТМЦ (единица, услуга) и затравка ТМЦ из документа
export interface VendorItems {
  itemInfoById: (id: string) => ItemInfo | undefined
  seedItem: (info: ItemInfo | undefined) => void
}

export interface VendorLinesOptions {
  items: VendorItems
  // валюта договора: суммы строк в ее минимальных единицах (у нового договора может меняться)
  currency: () => {id: string; denom: number; symbol: string} | undefined
  // префикс поля нарушения backend: "vendor.template" (договор, изменение условий) или "lines" (поставка)
  prefix: string
  // нарушения формы (общий список): строки читают и снимают из него свои
  violations: Ref<Violation[]>
  tr: (key: string, params?: MessageParams) => string
  // строки можно править (иначе пустая строка в конце не добавляется)
  editable: () => boolean
}

const isEmptyLine = (l: VendorGridLine): boolean => l.item === '' && l.qty.trim() === '' && l.amount.trim() === '' && !l.expensed

const escapeRe = (s: string): string => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/**
 * Строки ТМЦ договора с поставщиком: шаблон поставки в договоре и изменении условий, строки поставки. Пустая строка в конце,
 * удаление строк, сумма строк, нарушения backend по строкам (префикс[i].поле - i-я отправленная строка). Правила проверки живут на backend.
 */
export function useVendorLines(opts: VendorLinesOptions) {
  const shell = useShell()
  const separator = (): string => shell.decimalSeparator.value
  const denom = (): number => opts.currency()?.denom ?? 1
  // знаков дроби суммы, пока валюта договора неизвестна, - 2
  const amountDigits = computed(() => {
    const c = opts.currency()
    return c ? scaledDigits(c.denom) : 2
  })
  const lines = ref<VendorGridLine[]>([])
  // Ключи строк, отправленных в последнем запросе: префикс[i] в нарушениях - это sentKeys[i]
  const sentKeys = ref<number[]>([])
  let keyCounter = 0
  const nextKey = (): number => ++keyCounter
  const empty = (): VendorGridLine => ({key: nextKey(), item: '', qty: '', amount: '', expensed: false})
  const lineRe = new RegExp(`^${escapeRe(opts.prefix)}\\[(\\d+)]\\.(${LINE_FIELDS.join('|')})$`)

  const info = (line: {item: string}): ItemInfo | undefined => opts.items.itemInfoById(line.item)
  const qtyDigitsOf = (line: {item: string}): number => scaledDigits(info(line)?.denom ?? 1)
  const unitCodeOf = (line: {item: string}): string => info(line)?.unitCode ?? ''
  const isService = (line: {item: string}): boolean => info(line)?.service === true

  // Строки из API (у новой формы - пусто); пустая строка в конце добавляется сама
  function load(list: readonly ApiLine[]): void {
    lines.value = list.map((l) => {
      const i = l.item && l.item.id !== '0' ? {...itemInfoOfLine(l.item), service: l.item.type?.id === 'service'} : undefined
      opts.items.seedItem(i)
      return {key: nextKey(), item: i?.id ?? '', qty: i ? minorText(l.qty, i.denom, separator()) : '', amount: minorText(l.amount, denom(), separator()), expensed: l.expensed && !i?.service}
    })
    sentKeys.value = lines.value.map((l) => l.key)
  }
  useTrailingEmptyLine(lines, {isEmpty: isEmptyLine, create: empty, enabled: opts.editable})

  // --- нарушения ---
  const indexOf = (line: {key: number}): number => sentKeys.value.indexOf(line.key)
  const text = (v: Violation): string => {
    const res = opts.tr(v.key, displayParams(v.params, shell.codeSeparator.value))
    return res === v.key ? v.message : res
  }
  /** Нарушение относится к строке, которая есть в таблице (иначе оно - общее сообщение формы). */
  function owns(v: Violation): boolean {
    const m = lineRe.exec(v.field)
    if (!m) return false
    const key = sentKeys.value[Number(m[1])]
    return key !== undefined && lines.value.some((l) => l.key === key)
  }
  const lineError = (line: {key: number}, field: VendorLineField): string => {
    const i = indexOf(line)
    if (i < 0) return ''
    const v = opts.violations.value.find((x) => x.field === `${opts.prefix}[${i}].${field}`)
    return v ? text(v) : ''
  }
  const clearLine = (line: {key: number}, field: VendorLineField): void => {
    const i = indexOf(line)
    if (i >= 0) opts.violations.value = opts.violations.value.filter((v) => v.field !== `${opts.prefix}[${i}].${field}`)
  }

  // --- правка ---
  function setItem(line: VendorGridLine, id: string): void {
    line.item = id
    clearLine(line, 'item_id')
    line.qty = limitQtyInput(line.qty, qtyDigitsOf(line), separator())
    if (isService(line)) line.expensed = false
  }
  function setQty(line: VendorGridLine, value: string): void {
    line.qty = limitQtyInput(value, qtyDigitsOf(line), separator())
    clearLine(line, 'qty')
  }
  function setAmount(line: VendorGridLine, value: string): void {
    line.amount = value
    clearLine(line, 'amount')
  }
  function setExpensed(line: VendorGridLine, value: boolean): void {
    line.expensed = value && !isService(line)
    clearLine(line, 'expensed')
  }
  const addLine = (): void => void lines.value.push(empty())
  function removeLine(key: number): void {
    lines.value = lines.value.filter((l) => l.key !== key)
  }

  // Сумма строк в минимальных единицах валюты договора (BigInt, без чисел с плавающей точкой)
  const sumMinor = computed(() => lines.value.reduce((sum, l) => sum + BigInt(parseScaled(l.amount, denom(), separator())), 0n).toString())
  const sumText = computed(() => formatMoney(sumMinor.value, opts.currency(), separator()))

  /** Строки для API (без пустых): количество - в минимальных единицах единицы ТМЦ, сумма - валюты договора. */
  const build = (): ContractVendorLineInput[] => lines.value.filter((l) => !isEmptyLine(l)).map((l) => ({
    item_id: l.item || '0',
    qty: parseScaled(l.qty, info(l)?.denom ?? 1, separator()),
    amount: parseScaled(l.amount, denom(), separator()),
    expensed: l.expensed && !isService(l),
  }))
  /** Отправляемые строки (как build); запоминает отправленные строки - к ним привязываются нарушения ответа. */
  function input(): ContractVendorLineInput[] {
    sentKeys.value = lines.value.filter((l) => !isEmptyLine(l)).map((l) => l.key)
    return build()
  }

  return {
    lines, amountDigits, qtyDigitsOf, unitCodeOf, isService, load, owns, text, lineError, setItem, setQty, setAmount, setExpensed, addLine, removeLine, sumMinor, sumText,
    build, input,
  }
}

export type VendorLines = ReturnType<typeof useVendorLines>
