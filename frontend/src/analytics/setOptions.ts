import type {AnalyticSet} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import type {RevKind} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {fullCodeText} from '@/items/groupOptions'
import {valueCode} from './options'

// Справочники, от которых зависят варианты выбора наборов аналитик: сами наборы, коды и названия значений, приоритет аналитик
export const ANALYTIC_SET_REVISIONS: readonly RevKind[] = ['analyticSets', 'analytics', 'analyticValues']

// Разделитель значений в коде и названии набора (как в AnalyticSetRef от backend)
const SET_JOIN = '; '

// Набор аналитик для выбора: код - полные коды значений (через разделитель БД) в порядке приоритета аналитик через "; ",
// название - названия значений так же
export interface AnalyticSetOption {
  id: string
  code: string
  name: string
}

/** Все наборы аналитик (без отбора). */
export async function listAllAnalyticSets(): Promise<AnalyticSet[]> {
  return (await analyticService.listAnalyticSets({conditions: []})).sets
}

/** Код набора в тексте (AnalyticSetRef.code): разделитель "~" от backend заменяется разделителем кодов БД. */
export const analyticSetCode = (code: string, separator: string): string => fullCodeText(code, separator)

/** Набор для выбора: код и название собираются из значений набора (элементы уже в порядке приоритета). */
export function analyticSetOption(set: AnalyticSet, separator: string): AnalyticSetOption {
  const values = set.items.map((i) => i.value).filter((v) => v !== undefined)
  return {id: set.id, code: values.map((v) => valueCode(v, separator)).join(SET_JOIN), name: values.map((v) => v.name).join(SET_JOIN)}
}

/** Наборы для выбора; порядок сервера сохраняется. */
export function analyticSetOptions(sets: readonly AnalyticSet[], separator: string): AnalyticSetOption[] {
  return sets.map((s) => analyticSetOption(s, separator))
}

/** Набор по введенному тексту (код, без учета регистра); undefined, если такого нет. */
export function findAnalyticSet(options: readonly AnalyticSetOption[], text: string): AnalyticSetOption | undefined {
  const needle = text.trim().toLowerCase()
  return needle === '' ? undefined : options.find((o) => o.code.toLowerCase() === needle)
}

/** Варианты выбора набора: значение и подпись - код, пояснение - название; порядок сервера сохраняется. */
export function analyticSetChoices(options: readonly AnalyticSetOption[]): PickerOption[] {
  return options.map((o) => ({value: o.code, label: o.code, detail: o.name}))
}

/** Варианты выбора набора по id: значение - id, подпись - код, пояснение - название; порядок сервера сохраняется. */
export function analyticSetIdChoices(sets: readonly AnalyticSet[], separator: string): PickerOption[] {
  return analyticSetOptions(sets, separator).map((o) => ({value: o.id, label: o.code, detail: o.name}))
}
