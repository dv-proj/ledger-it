import {nextTick, ref} from 'vue'
import type {Violation} from '@/api/gen/common'
import {firstFocusable, focusCell} from '@/components/gridNav'
import type {MessageKey, MessageParams} from '@/i18n'

/**
 * Сводка нарушений backend после неудачного сохранения, разноски или отмены разноски документа «шапка + строки»:
 * окно со всеми сообщениями (с указанием строки и поля), после закрытия - фокус на первое ошибочное поле.
 */

// Нарушение с местом в форме: field без line - поле шапки, line (с 1, номер видимой строки) - поле строки, без field и line - общее
export interface ViolationItem {
  text: string
  field?: string
  line?: number
}

// Подписи полей: ключи i18n по именам полей шапки и строк; порядок ключей - порядок сообщений (как поля на форме)
export interface ViolationCaptions {
  header?: Readonly<Record<string, MessageKey>>
  line?: Readonly<Record<string, MessageKey>>
}

export type ViolationAction = 'save' | 'post' | 'unpost'

type Tr = (key: MessageKey, params?: MessageParams) => string

const TITLES: Record<ViolationAction, MessageKey> = {
  save: 'doc.violations.title_save',
  post: 'doc.violations.title_post',
  unpost: 'doc.violations.title_unpost',
}

/**
 * Места нарушений формы, где строки привязаны как lines[i].поле: i - индекс в sentKeys (ключи отправленных строк), номер строки -
 * позиция ее ключа в lineKeys (текущие строки формы). Нарушения строк, которых уже нет, и полей вне списков - общие.
 */
export function locateViolations(list: readonly Violation[], opts: {
  headerFields: readonly string[]
  lineFields: readonly string[]
  sentKeys: readonly number[]
  lineKeys: readonly number[]
  text: (v: Violation) => string
}): ViolationItem[] {
  const lineRe = new RegExp(`^lines\\[(\\d+)]\\.(${opts.lineFields.join('|')})$`)
  return list.map((v) => {
    const text = opts.text(v)
    if (opts.headerFields.includes(v.field)) return {text, field: v.field}
    const m = lineRe.exec(v.field)
    const key = m ? opts.sentKeys[Number(m[1])] : undefined
    const pos = key === undefined ? -1 : opts.lineKeys.indexOf(key)
    return pos >= 0 ? {text, field: m![2], line: pos + 1} : {text}
  })
}

const orderOf = (map: Readonly<Record<string, MessageKey>> | undefined, field: string | undefined): number => {
  const i = field && map ? Object.keys(map).indexOf(field) : -1
  return i < 0 ? Number.MAX_SAFE_INTEGER : i
}

/** Порядок сводки: сначала шапка (в порядке подписей), затем строки по номеру (поля в порядке подписей), затем общие. */
export function sortViolations(items: readonly ViolationItem[], captions: ViolationCaptions): ViolationItem[] {
  const group = (x: ViolationItem): number => (x.line !== undefined ? 1 : x.field !== undefined ? 0 : 2)
  return items
    .map((x, i) => ({x, i}))
    .sort((a, b) => group(a.x) - group(b.x)
      || (a.x.line ?? 0) - (b.x.line ?? 0)
      || orderOf(a.x.line !== undefined ? captions.line : captions.header, a.x.field) - orderOf(b.x.line !== undefined ? captions.line : captions.header, b.x.field)
      || a.i - b.i)
    .map(({x}) => x)
}

/** Текст сообщения: «Строка N, <столбец>: <текст>», «<поле>: <текст>» или текст общего нарушения. */
export function violationMessage(item: ViolationItem, captions: ViolationCaptions, tr: Tr): string {
  if (item.line !== undefined) {
    const key = item.field ? captions.line?.[item.field] : undefined
    const where = tr('doc.violations.line', {n: item.line})
    return key ? `${where}, ${tr(key)}: ${item.text}` : `${where}: ${item.text}`
  }
  const key = item.field ? captions.header?.[item.field] : undefined
  return key ? `${tr(key)}: ${item.text}` : item.text
}

/** Фокус на первое ошибочное место: ячейка с сообщением в строке item.line сетки (таблица с v-grid-nav) или первое поле шапки с ошибкой. */
export function focusViolation(root: Element | null, item: ViolationItem | undefined): void {
  if (!root || !item) return
  let target: HTMLElement | null = null
  if (item.line !== undefined) {
    const table = root.querySelector<HTMLTableElement>('table[data-grid-nav]')
    const row = table?.tBodies[0]?.rows[item.line - 1]
    if (row) {
      const cells = Array.from(row.cells)
      const cell = cells.find((c) => c.querySelector('[role="alert"]'))
      target = (cell && firstFocusable(cell)) ?? cells.map(firstFocusable).find((el) => !!el) ?? null
    }
  } else if (item.field !== undefined) {
    const field = root.querySelector('.field.invalid')
    target = field ? firstFocusable(field) : null
  }
  if (!target) return
  target.scrollIntoView?.({block: 'nearest', inline: 'nearest'})
  focusCell(target)
}

/**
 * Окно сводки нарушений для диалога документа. run оборачивает сохранение/разноску/отмену: если вызов принес новые нарушения
 * (source() сменился и items() не пуст), открывается окно; close закрывает его и переводит фокус на первую ошибку внутри root().
 */
export function useViolationReport(opts: {
  tr: Tr
  captions: ViolationCaptions
  items: () => readonly ViolationItem[]
  // Список нарушений формы: новый массив после каждого ответа backend
  source: () => unknown
  root: () => Element | null
  // Свои заголовки окна (например, у операции ГК - "Операция не проведена"); не заданные - как у документа
  titles?: Partial<Record<ViolationAction, MessageKey>>
}) {
  const view = ref<{title: string; lines: string[]} | null>(null)
  let first: ViolationItem | undefined

  function show(action: ViolationAction): void {
    const sorted = sortViolations(opts.items(), opts.captions)
    if (sorted.length === 0) return
    first = sorted[0]
    view.value = {title: opts.tr(opts.titles?.[action] ?? TITLES[action]), lines: sorted.map((x) => violationMessage(x, opts.captions, opts.tr))}
  }

  async function run<T>(fn: () => Promise<T>, action: ViolationAction | ((result: T) => ViolationAction)): Promise<T> {
    const before = opts.source()
    const result = await fn()
    if (opts.source() !== before) show(typeof action === 'function' ? action(result) : action)
    return result
  }

  async function close(): Promise<void> {
    view.value = null
    // окно сводки при закрытии возвращает фокус туда, где он был; переводим его после этого
    await nextTick()
    focusViolation(opts.root(), first)
  }

  return {view, show, run, close}
}

/** useViolationReport для формы документа, отдающей violations (список backend) и violationItems (места нарушений). */
export function useFormViolationReport(
  form: {violations: {readonly value: unknown}; violationItems: {readonly value: readonly ViolationItem[]}},
  opts: {tr: Tr; captions: ViolationCaptions; root: {readonly value: Element | null}; titles?: Partial<Record<ViolationAction, MessageKey>>},
) {
  return useViolationReport({tr: opts.tr, captions: opts.captions, items: () => form.violationItems.value, source: () => form.violations.value,
    root: () => opts.root.value, titles: opts.titles})
}
