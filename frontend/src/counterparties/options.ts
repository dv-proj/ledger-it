import type {Counterparty} from '@/api/gen/counterparty'
import type {PickerOption} from '@/components/PickerSelect.vue'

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

/** Варианты выбора контрагента: значение и подпись - полный код, пояснение - название; порядок сервера сохраняется. */
export function counterpartyChoices(options: readonly CounterpartyOption[]): PickerOption[] {
  return options.map((o) => ({value: o.code, label: o.code, detail: o.name}))
}
