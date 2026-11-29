import type {Analytic, AnalyticSet, AnalyticSetCondition, AnalyticValue} from '@/api/gen/analytic'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {fullCodeText} from '@/items/groupOptions'

/** Подпись аналитики: код и название. */
export const analyticLabel = (a: Pick<Analytic, 'code' | 'name'>): string => [a.code, a.name].filter(Boolean).join(' ')

/** Полный код значения в тексте: разделитель "~" от backend заменяется разделителем кодов БД. */
export const valueCode = (v: Pick<AnalyticValue, 'full_code'>, separator: string): string => fullCodeText(v.full_code, separator)

/** Подпись значения аналитики: полный код (через разделитель БД) и название. */
export const valueLabel = (v: Pick<AnalyticValue, 'full_code' | 'name'>, separator: string): string => [valueCode(v, separator), v.name].filter(Boolean).join(' ')

/** Варианты выбора аналитики: значение - id, подпись - код, пояснение - название; порядок сервера (приоритет) сохраняется. */
export function analyticChoices(analytics: readonly Analytic[]): PickerOption[] {
  return analytics.map((a) => ({value: a.id, label: a.code, detail: a.name}))
}

/** Варианты выбора значения: значение - id, подпись - полный код (через разделитель БД), пояснение - название, отступ - глубина; порядок дерева сохраняется. */
export function valueChoices(values: readonly AnalyticValue[], separator: string): PickerOption[] {
  return values.map((v) => ({value: v.id, label: valueCode(v, separator), detail: v.name, level: v.level}))
}

/** Значения, сгруппированные по аналитике; порядок внутри группы - порядок сервера (обход дерева). */
export function valuesByAnalytic(values: readonly AnalyticValue[]): Map<string, AnalyticValue[]> {
  const result = new Map<string, AnalyticValue[]>()
  for (const v of values) {
    const list = result.get(v.analytic_id)
    if (list) list.push(v)
    else result.set(v.analytic_id, [v])
  }
  return result
}

/** Аналитики в порядке приоритета: sort_order по возрастанию, затем id (как на сервере). */
export function byPriority(analytics: readonly Analytic[]): Analytic[] {
  const num = (s: string): bigint => BigInt(s || '0')
  return [...analytics].sort((a, b) => {
    const d = num(a.sort_order) - num(b.sort_order)
    if (d !== 0n) return d < 0n ? -1 : 1
    const i = num(a.id) - num(b.id)
    return i === 0n ? 0 : i < 0n ? -1 : 1
  })
}

/**
 * Условия (или состав набора) по выбранным значениям: по одному на аналитику в порядке приоритета;
 * пустое значение (или '0') - аналитика не участвует.
 */
export function buildConditions(analytics: readonly Analytic[], chosen: Readonly<Record<string, string>>): AnalyticSetCondition[] {
  return byPriority(analytics)
    .map((a) => ({analytic_id: a.id, value_id: chosen[a.id] ?? ''}))
    .filter((c) => c.value_id !== '' && c.value_id !== '0')
}

/** Текст ячейки набора для аналитики: полный код (через разделитель БД) и название значения; пусто, если аналитики в наборе нет. */
export function setCell(set: AnalyticSet, analyticId: string, separator: string): string {
  const item = set.items.find((i) => i.analytic_id === analyticId)
  return item?.value ? valueLabel(item.value, separator) : ''
}
