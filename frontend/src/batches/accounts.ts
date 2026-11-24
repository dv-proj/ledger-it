import type {Account} from '@/api/gen/account'
import type {Currency} from '@/api/gen/common'
import type {ComboOption} from '@/components/ComboBox.vue'
import type {PickerOption} from '@/components/PickerSelect.vue'

// Счет для выбора: полный код (сегменты предков через разделитель БД), название и валюта
export interface AccountOption {
  id: string
  code: string
  name: string
  currency: Currency | undefined
  // виртуальный счет: в строках операции использовать нельзя (правило backend; здесь только скрытие из подсказок)
  isVirtual: boolean
  // торговый счет: в обмене валюты использовать нельзя (правило backend; здесь только скрытие из подсказок)
  isTrading: boolean
  // действующий признак счета «контрагент обязателен» (по данным API; подсказка, проверка - на backend)
  counterpartyRequired: boolean
  // полный код контрагента по умолчанию в виде, как его вернул сервер ('~' - разделитель); пусто, если не задан
  defaultCounterpartyCode: string
}

const isTop = (parentId: string): boolean => parentId === '' || parentId === '0'

/** Счета с полным кодом; порядок сервера (родитель раньше потомков) сохраняется. */
export function accountOptions(accounts: readonly Account[], separator: string): AccountOption[] {
  const codes = new Map<string, string>()
  return accounts.map((a) => {
    const parent = isTop(a.parent_id) ? undefined : codes.get(a.parent_id)
    const code = parent === undefined ? a.code : `${parent}${separator}${a.code}`
    codes.set(a.id, code)
    return {id: a.id, code, name: a.name, currency: a.currency, isVirtual: a.is_virtual, isTrading: a.is_trading, counterpartyRequired: a.counterparty_required_effective, defaultCounterpartyCode: a.default_counterparty_effective && a.default_counterparty_effective.id !== '0' ? a.default_counterparty_effective.full_code : ''}
  })
}

/** Подпись счета в списке подсказок: название и код валюты. */
export const optionLabel = (o: AccountOption): string => [o.name, o.currency?.id].filter(Boolean).join(' ')

/** Счет по введенному тексту (полный код, без учета регистра); undefined, если такого нет. */
export function findByCode(options: readonly AccountOption[], text: string): AccountOption | undefined {
  const needle = text.trim().toLowerCase()
  return needle === '' ? undefined : options.find((o) => o.code.toLowerCase() === needle)
}

/** Подсказки по введенному тексту: совпадение с частью кода или названия; не более limit штук. */
export function suggestions(options: readonly AccountOption[], text: string, limit = 50): ComboOption[] {
  const needle = text.trim().toLowerCase()
  const found = needle === '' ? options : options.filter((o) => o.code.toLowerCase().includes(needle) || o.name.toLowerCase().includes(needle))
  return found.slice(0, limit).map((o) => ({value: o.code, label: optionLabel(o)}))
}

/** Счета, которые можно предлагать в редакторе операции: без виртуальных (введенный код виртуального счета все равно находится через findByCode, и backend отвергнет его нарушением). */
export const pickable = (options: readonly AccountOption[]): AccountOption[] => options.filter((o) => !o.isVirtual)

/** Варианты для PickerSelect: значение и подпись - полный код, пояснение - название и валюта; виртуальные счета выбрать нельзя. */
export const accountChoices = (options: readonly AccountOption[]): PickerOption[] =>
  options.map((o) => ({value: o.code, label: o.code, detail: optionLabel(o), disabled: o.isVirtual}))

/** Счета для обмена валюты: без виртуальных и торговых (правило проверяет backend; здесь только скрытие из подсказок). */
export const exchangeAccounts = (options: readonly AccountOption[]): AccountOption[] => options.filter((o) => !o.isVirtual && !o.isTrading)
