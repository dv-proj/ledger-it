import type {Counterparty} from '@/api/gen/ledger'
import type {ComboOption} from '@/components/ComboBox.vue'

// Контрагент для выбора: полный код (сегменты через разделитель БД) и название
export interface CounterpartyOption {
  id: string
  code: string
  name: string
}

/** Полный код в тексте: если сервер отдал разделитель счетов "~", он заменяется разделителем БД. */
export const counterpartyCode = (fullCode: string, separator: string): string => fullCode.split('~').join(separator)

/** Контрагенты для выбора; порядок сервера (родитель раньше потомков) сохраняется. */
export function counterpartyOptions(items: readonly Counterparty[], separator: string): CounterpartyOption[] {
  return items.map((c) => ({id: c.id, code: counterpartyCode(c.full_code, separator), name: c.name}))
}

/** Контрагент по введенному тексту (полный код, без учета регистра); undefined, если такого нет. */
export function findCounterparty(options: readonly CounterpartyOption[], text: string): CounterpartyOption | undefined {
  const needle = text.trim().toLowerCase()
  return needle === '' ? undefined : options.find((o) => o.code.toLowerCase() === needle)
}

/** Подсказки по введенному тексту: совпадение с частью кода или названия; не более limit штук. */
export function counterpartySuggestions(options: readonly CounterpartyOption[], text: string, limit = 50): ComboOption[] {
  const needle = text.trim().toLowerCase()
  const found = needle === '' ? options : options.filter((o) => o.code.toLowerCase().includes(needle) || o.name.toLowerCase().includes(needle))
  return found.slice(0, limit).map((o) => ({value: o.code, label: o.name}))
}
