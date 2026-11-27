import {computed, onBeforeUnmount, ref} from 'vue'
import {getColumnWidths, saveColumnWidths} from '@/api/shell'
import {applyWidths, clampWidth, defaultWidth, defaultWidths, resizedWidth, toSaveWidths, totalWidth} from './columnWidths'
import type {ColumnDef, Widths} from './columnWidths'

// Изменяемые ширины столбцов таблицы с сохранением между запусками.
// Использование: <table :style="tableStyle"><colgroup><col v-for ... :style="colStyle(key)"/></colgroup>,
// в <th> - <span class="col-resizer" v-bind="resizerProps(key)"/>.
export function useColumnWidths(tableKey: string, columns: ColumnDef[]) {
  const widths = ref<Widths>(defaultWidths(columns))
  // Ширины, которые отличаются от умолчаний (загруженные или изменённые) - именно они уходят в хранилище
  const overrides = ref<Widths>({})
  const resizing = ref<string | null>(null)
  const byKey = new Map(columns.map((c) => [c.key, c]))

  // Загрузка стартует сразу в setup: до ответа показываются ширины по умолчанию
  const loaded = Promise.resolve(getColumnWidths(tableKey)).then((saved) => {
    const applied = applyWidths(columns, saved)
    const nextWidths = {...widths.value}
    const nextOverrides = {...overrides.value}
    for (const c of columns) {
      // Пока шла загрузка, пользователь мог уже потянуть столбец - его значение важнее
      if (c.key in nextOverrides) continue
      const w = saved?.[c.key]
      if (typeof w === 'number' && w > 0) {
        nextWidths[c.key] = applied[c.key]!
        nextOverrides[c.key] = applied[c.key]!
      }
    }
    widths.value = nextWidths
    overrides.value = nextOverrides
  })

  const persist = (): Promise<void> => saveColumnWidths(tableKey, toSaveWidths(overrides.value))

  // Перетаскивание: слушатели на window, как в BaseDialog; сохранение один раз в конце
  let drag: { key: string; startX: number; startWidth: number; moved: boolean } | null = null

  function onMove(e: PointerEvent): void {
    if (!drag) return
    const c = byKey.get(drag.key)!
    const w = resizedWidth(drag.startWidth, e.clientX - drag.startX, c.minWidth)
    if (w !== widths.value[drag.key]) drag.moved = true
    widths.value = {...widths.value, [drag.key]: w}
  }

  function stopListening(): void {
    window.removeEventListener('pointermove', onMove)
    window.removeEventListener('pointerup', onEnd)
    window.removeEventListener('pointercancel', onEnd)
  }

  function onEnd(): void {
    const d = drag
    drag = null
    resizing.value = null
    stopListening()
    if (!d?.moved) return
    overrides.value = {...overrides.value, [d.key]: widths.value[d.key]!}
    void persist()
  }

  function startResize(key: string, e: PointerEvent): void {
    if (!byKey.has(key) || (e.button !== undefined && e.button !== 0)) return
    // Перетаскивание ручки не должно ни сортировать/выбирать, ни двигать диалог
    e.preventDefault()
    e.stopPropagation()
    drag = {key, startX: e.clientX, startWidth: widths.value[key]!, moved: false}
    resizing.value = key
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onEnd)
    window.addEventListener('pointercancel', onEnd)
  }

  // Ширина по умолчанию (двойной щелчок по ручке, когда содержимое измерить нельзя)
  function resetColumn(key: string): void {
    const c = byKey.get(key)
    if (!c) return
    const w = defaultWidth(c)
    const changed = widths.value[key] !== w || key in overrides.value
    widths.value = {...widths.value, [key]: w}
    if (!changed) return
    // Значение по умолчанию сохраняется явно (положительное целое), чтобы не зависеть от способа слияния в хранилище
    overrides.value = {...overrides.value, [key]: w}
    void persist()
  }

  // Двойной щелчок по ручке: ширина по содержимому столбца (заголовок и все строки); если измерить
  // не удалось (нет таблицы или нулевые размеры) - ширина по умолчанию
  function fitColumn(key: string, handle: EventTarget | null): void {
    const c = byKey.get(key)
    if (!c) return
    const measured = handle instanceof Element ? contentWidth(handle) : undefined
    if (measured === undefined) {
      resetColumn(key)
      return
    }
    const w = clampWidth(measured, c.minWidth)
    if (widths.value[key] === w && key in overrides.value) return
    widths.value = {...widths.value, [key]: w}
    overrides.value = {...overrides.value, [key]: w}
    void persist()
  }

  // Обработчики для ручки столбца
  const resizerProps = (key: string) => ({
    onPointerdown: (e: PointerEvent) => startResize(key, e),
    onDblclick: (e: MouseEvent) => {
      e.stopPropagation()
      fitColumn(key, e.currentTarget)
    },
    onClick: (e: MouseEvent) => e.stopPropagation(),
  })

  const colStyle = (key: string) => ({width: `${widths.value[key]}px`})
  const tableStyle = computed(() => ({width: `${totalWidth(columns, widths.value)}px`}))

  onBeforeUnmount(() => {
    drag = null
    stopListening()
  })

  return {widths, resizing, loaded, colStyle, tableStyle, resizerProps, startResize, resetColumn, fitColumn}
}

// Ширина содержимого столбца, в заголовке которого лежит ручка handle: наибольший scrollWidth ячеек этого столбца
// (у ячеек nowrap + overflow: hidden он равен полной ширине текста с отступами). Ячейки с colspan пропускаются.
// undefined - таблицы нет или все ячейки нулевой ширины (например, без раскладки в тестах).
export function contentWidth(handle: Element): number | undefined {
  const th = handle.closest('th')
  const table = th?.closest('table')
  if (!th || !table) return undefined
  const idx = th.cellIndex
  let max = 0
  for (const row of Array.from(table.rows)) {
    const cell = row.cells[idx]
    if (!cell || cell.colSpan > 1) continue
    max = Math.max(max, cell.scrollWidth)
  }
  // +1 - на границу ячейки, чтобы текст не обрезался многоточием
  return max > 0 ? max + 1 : undefined
}
