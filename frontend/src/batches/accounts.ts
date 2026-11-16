import type {Account, Currency} from '@/api/gen/ledger'
import type {ComboOption} from '@/components/ComboBox.vue'

// Счет для выбора: полный код (сегменты предков через разделитель БД), название и валюта
export interface AccountOption {
  id: string
  code: string
  name: string
  currency: Currency | undefined
}

const isTop = (parentId: string): boolean => parentId === '' || parentId === '0'

/** Счета с полным кодом; порядок сервера (родитель раньше потомков) сохраняется. */
export function accountOptions(accounts: readonly Account[], separator: string): AccountOption[] {
  const codes = new Map<string, string>()
  return accounts.map((a) => {
    const parent = isTop(a.parent_id) ? undefined : codes.get(a.parent_id)
    const code = parent === undefined ? a.code : `${parent}${separator}${a.code}`
    codes.set(a.id, code)
    return {id: a.id, code, name: a.name, currency: a.currency}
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
