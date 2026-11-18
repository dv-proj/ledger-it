import {computed, onBeforeUnmount, onMounted, ref, type Ref} from 'vue'
import {getColumnWidths, saveColumnWidths} from '@/api/shell'

// Ключ хранилища ширин (state.json) и имя единственной записи
export const SPLIT_TABLE = 'items.split'
export const SPLIT_KEY = 'left'
// Минимальная ширина каждой панели и шаг клавиатуры, px
export const SPLIT_MIN_PANE = 160
export const SPLIT_KEY_STEP = 16

/** Ширина левой панели в пределах [min, total - min - handle]; если места мало, левой достается минимум. */
export function clampSplit(left: number, total: number, handle: number, min = SPLIT_MIN_PANE): number {
  const max = total - handle - min
  return Math.max(min, Math.min(left, max))
}

// Перетаскиваемый разделитель двух панелей: ширина левой панели в px (null - по умолчанию, задается CSS).
// Ширина читается при открытии, сохраняется когда перетаскивание или нажатие клавиши закончено
export function useSplit(container: Ref<HTMLElement | null>, leftPane: Ref<HTMLElement | null>, handleWidth: number) {
  const saved = ref<number | null>(null)
  const total = ref(0)
  const dragging = ref(false)

  // Ширина с учетом текущего размера окна; сохраненное значение при этом не меняется
  // Пока размер области неизвестен (total = 0), ограничивается только минимум
  const fit = (v: number): number => (total.value > 0 ? clampSplit(v, total.value, handleWidth) : Math.max(SPLIT_MIN_PANE, v))
  const left = computed(() => (saved.value === null ? null : fit(saved.value)))
  const leftStyle = computed(() => (left.value === null ? undefined : {flex: `0 0 ${left.value}px`}))

  const measure = (): void => {
    total.value = container.value?.clientWidth ?? 0
  }
  const persist = (): void => {
    if (saved.value !== null) void saveColumnWidths(SPLIT_TABLE, {[SPLIT_KEY]: Math.round(saved.value)})
  }
  const current = (): number => left.value ?? leftPane.value?.offsetWidth ?? 0

  let startX = 0
  let startLeft = 0
  let moved = false

  function onMove(e: PointerEvent): void {
    measure()
    const next = fit(startLeft + e.clientX - startX)
    if (next !== saved.value) moved = true
    saved.value = next
  }
  function stop(): void {
    window.removeEventListener('pointermove', onMove)
    window.removeEventListener('pointerup', onEnd)
    window.removeEventListener('pointercancel', onEnd)
  }
  function onEnd(): void {
    stop()
    dragging.value = false
    if (moved) persist()
    moved = false
  }
  function onPointerdown(e: PointerEvent): void {
    if (e.button !== undefined && e.button !== 0) return
    // Перетаскивание не должно выделять текст или двигать диалог
    e.preventDefault()
    e.stopPropagation()
    measure()
    startX = e.clientX
    startLeft = current()
    moved = false
    dragging.value = true
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onEnd)
    window.addEventListener('pointercancel', onEnd)
  }
  // Стрелки влево/вправо двигают разделитель
  function onKeydown(e: KeyboardEvent): void {
    const dir = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0
    if (!dir) return
    e.preventDefault()
    measure()
    saved.value = fit(current() + dir * SPLIT_KEY_STEP)
    persist()
  }

  let observer: ResizeObserver | undefined
  onMounted(() => {
    measure()
    // Размер диалога меняется и без события окна, поэтому следим за самой областью
    if (typeof ResizeObserver !== 'undefined' && container.value) {
      observer = new ResizeObserver(measure)
      observer.observe(container.value)
    }
    void Promise.resolve(getColumnWidths(SPLIT_TABLE)).then((w) => {
      const v = w?.[SPLIT_KEY]
      // Пока шло чтение, пользователь мог уже потянуть разделитель - его значение важнее
      if (typeof v === 'number' && v > 0 && saved.value === null) saved.value = v
    })
  })
  onBeforeUnmount(() => {
    stop()
    observer?.disconnect()
  })

  return {left, leftStyle, dragging, onPointerdown, onKeydown}
}
