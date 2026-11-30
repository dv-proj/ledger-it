<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onBeforeUnmount, onMounted, ref, useId} from 'vue'
import {getDialogBounds, saveDialogBounds} from '@/api/shell'
import AppIcon from '@/components/AppIcon.vue'
import {useI18n} from '@/i18n'
import type {IconName} from '@/icons/registry'
import {clampRect, type Edge, isValidRect, MIN_SIZE, moveRect, type Rect, resizeRect, restoreRect, type Size} from './bounds'

// Заголовок любого диалога перетаскивается мышью (окно перемещается в пределах приложения).
// resizable - рамка тянется, размер задается явно; boundsKey - запоминать и восстанавливать положение и размер между запусками.
// altSubmitOnCtrlShiftEnter - Ctrl+Shift+Enter вызывает altSubmit.
// submitOnCtrlEnter - Ctrl+Enter / Cmd+Enter из любого места диалога (в том числе из полей) вызывает submit; обычный Enter не затрагивается.
// icon - декоративная иконка перед заголовком (та же, что у команды меню, открывшей окно).
// initialFocus - CSS-селектор элемента внутри диалога, получающего фокус при открытии (по умолчанию - первый фокусируемый).
// defaultWidth/defaultHeight - CSS-размер, пока диалог не перемещали и не растягивали (иначе размер по содержимому)
const props = defineProps<{ title: string; icon?: IconName; resizable?: boolean; boundsKey?: string; defaultWidth?: string; defaultHeight?: string; initialFocus?: string; submitOnCtrlEnter?: boolean; altSubmitOnCtrlShiftEnter?: boolean }>()
const emit = defineEmits<{ close: []; submit: []; altSubmit: [] }>()

const {t} = useI18n()
const titleId = useId()
const dialog = ref<HTMLElement | null>(null)
const footer = ref<HTMLElement | null>(null)
let previous: HTMLElement | null = null

const FOCUSABLE = 'button:not([disabled]):not([tabindex="-1"]),[href],input,select,textarea,[tabindex]:not([tabindex="-1"])'
const EDGES: Edge[] = ['n', 's', 'w', 'e', 'nw', 'ne', 'sw', 'se']

// Явные границы: null - диалог по центру со своими размерами; после перемещения, растяжения или восстановления - позиция и размер
const rect = ref<Rect | null>(null)
// Пока восстанавливаются сохранённые границы, диалог прозрачен, чтобы не мигать в центре
const pending = ref(!!props.boundsKey)

const viewport = (): Size => ({width: window.innerWidth, height: window.innerHeight})

// Наименьший размер диалога: кнопки и флажки подвала помещаются в одну строку
function minSize(): Size {
  const el = footer.value
  if (!el || !dialog.value) return MIN_SIZE
  const cs = getComputedStyle(el)
  const items = [...el.children] as HTMLElement[]
  const content = items.reduce((sum, item) => sum + item.getBoundingClientRect().width, 0)
  const gaps = (parseFloat(cs.columnGap) || 0) * Math.max(items.length - 1, 0)
  const padding = (parseFloat(cs.paddingLeft) || 0) + (parseFloat(cs.paddingRight) || 0)
  const ds = getComputedStyle(dialog.value)
  const border = (parseFloat(ds.borderLeftWidth) || 0) + (parseFloat(ds.borderRightWidth) || 0)
  return {width: Math.max(MIN_SIZE.width, Math.ceil(content + gaps + padding + border)), height: MIN_SIZE.height}
}

const dialogStyle = computed(() => {
  if (rect.value) {
    const r = rect.value
    // Без resizable перемещается только положение, размер остается по содержимому
    return props.resizable ? {left: `${r.x}px`, top: `${r.y}px`, width: `${r.width}px`, height: `${r.height}px`} : {left: `${r.x}px`, top: `${r.y}px`}
  }
  return {width: props.defaultWidth, height: props.defaultHeight}
})

// Фокус уходит внутрь диалога и возвращается при закрытии
onMounted(async () => {
  previous = document.activeElement as HTMLElement | null
  const first = (props.initialFocus ? dialog.value?.querySelector<HTMLElement>(props.initialFocus) : null) ?? dialog.value?.querySelector<HTMLElement>(FOCUSABLE)
  ;(first ?? dialog.value)?.focus()
  window.addEventListener('resize', onWindowResize)
  if (props.boundsKey) {
    const saved = restoreRect(await getDialogBounds(props.boundsKey), viewport(), minSize())
    if (saved && !rect.value) rect.value = saved
    pending.value = false
  }
})
onBeforeUnmount(() => {
  previous?.focus()
  window.removeEventListener('resize', onWindowResize)
  stopDrag()
})

// При изменении окна приложения диалог остаётся внутри него (в сохранённые границы это не пишется)
function onWindowResize(): void {
  if (rect.value) rect.value = clampRect(rect.value, viewport(), minSize())
}

// Перетаскивание заголовка и рамки: движение применяется к границам на момент нажатия, сохранение - по отпусканию
let drag: { edge: Edge | null; startX: number; startY: number; start: Rect; min: Size } | null = null

function startDrag(e: PointerEvent, edge: Edge | null): void {
  if ((edge && !props.resizable) || !dialog.value || e.button > 0) return
  e.preventDefault()
  const box = dialog.value.getBoundingClientRect()
  const min = minSize()
  const start = rect.value ?? clampRect({x: box.left, y: box.top, width: box.width, height: box.height}, viewport(), min)
  rect.value = start
  drag = {edge, startX: e.clientX, startY: e.clientY, start, min}
  window.addEventListener('pointermove', onDragMove)
  window.addEventListener('pointerup', onDragEnd)
  window.addEventListener('pointercancel', onDragEnd)
}

function onDragMove(e: PointerEvent): void {
  if (!drag) return
  const dx = e.clientX - drag.startX
  const dy = e.clientY - drag.startY
  rect.value = drag.edge ? resizeRect(drag.start, drag.edge, dx, dy, viewport(), drag.min) : moveRect(drag.start, dx, dy, viewport(), drag.min)
}

function stopDrag(): void {
  drag = null
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerup', onDragEnd)
  window.removeEventListener('pointercancel', onDragEnd)
}

// Границы пишутся один раз - когда перетаскивание закончено, и только корректные
function onDragEnd(): void {
  if (!drag) return
  stopDrag()
  if (props.boundsKey && rect.value && isValidRect(rect.value)) void saveDialogBounds(props.boundsKey, rect.value)
}

// Фаза перехвата: сочетание работает и внутри полей и списков; автоповтор клавиши игнорируется
function onCaptureKeydown(e: KeyboardEvent): void {
  if (!props.submitOnCtrlEnter || e.key !== 'Enter' || !(e.ctrlKey || e.metaKey)) return
  e.preventDefault()
  e.stopPropagation()
  if (e.repeat) return
  // Ctrl+Shift+Enter - альтернативное действие ("сохранить и разнести"), если диалог его объявил
  if (e.shiftKey && props.altSubmitOnCtrlShiftEnter) emit('altSubmit')
  else if (!e.shiftKey) emit('submit')
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    emit('close')
  } else if (e.key === 'Tab' && dialog.value) {
    // фокус не выходит за пределы диалога
    const items = [...dialog.value.querySelectorAll<HTMLElement>(FOCUSABLE)]
    const first = items[0]
    const last = items[items.length - 1]
    if (!first || !last) return
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault()
      last.focus()
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault()
      first.focus()
    }
  }
}
</script>

<template>
  <div class="overlay" :class="{ pending }" @keydown.capture="onCaptureKeydown" @keydown="onKeydown">
    <div ref="dialog" class="dialog" :class="{ explicit: rect, sized: rect && resizable }" :style="dialogStyle" role="dialog" aria-modal="true"
         :aria-labelledby="titleId" tabindex="-1">
      <header :id="titleId" class="dialog-title draggable" @pointerdown="startDrag($event, null)">
        <span class="dialog-title-main"><AppIcon v-if="icon" :name="icon"/><span class="dialog-title-text">{{ title }}</span></span>
        <!-- Только для мыши: с клавиатуры окно закрывается по Escape, поэтому кнопка вне порядка Tab -->
        <button type="button" class="dialog-x" tabindex="-1" :aria-label="t('dialog.close')" :title="t('dialog.close')"
                @pointerdown.stop @click="emit('close')">×</button>
      </header>
      <div class="dialog-body"><slot/></div>
      <footer ref="footer" class="dialog-footer">
        <slot name="footer">
          <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.close') }}</button>
        </slot>
      </footer>
      <template v-if="resizable">
        <div v-for="edge in EDGES" :key="edge" class="grip" :class="`grip-${edge}`" @pointerdown="startDrag($event, edge)"/>
      </template>
    </div>
  </div>
</template>

<style scoped>
.overlay { position: fixed; inset: 0; z-index: 200; display: flex; align-items: center; justify-content: center; background: var(--overlay); }
.overlay.pending { opacity: 0; }
.dialog { position: relative; box-sizing: border-box; min-width: 320px; max-width: 80vw; max-height: 90vh; display: flex; flex-direction: column; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 8px 24px var(--shadow); }
.dialog.explicit { position: absolute; }
.dialog.sized { min-width: 0; max-width: none; max-height: none; }
.dialog-title { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 8px 12px; font-weight: 600; background: var(--chrome-bg); border-bottom: 1px solid var(--border); }
.dialog-title-main { display: flex; align-items: center; gap: 6px; min-width: 0; }
.dialog-title-text { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.dialog-x { flex: none; width: 22px; height: 22px; padding: 0; line-height: 1; font-size: 18px; color: inherit; background: transparent; border: 0; border-radius: 3px; cursor: pointer; }
.dialog-x:hover { background: var(--border); }
.dialog-title.draggable { cursor: move; user-select: none; touch-action: none; }
.dialog-body { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; padding: 14px 12px; user-select: text; cursor: auto; }
.dialog-footer { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; padding: 8px 12px; }
/* Невидимые зоны растяжения по краям и углам рамки */
.grip { position: absolute; z-index: 1; touch-action: none; }
.grip-n, .grip-s { left: 10px; right: 10px; height: 5px; cursor: ns-resize; }
.grip-w, .grip-e { top: 10px; bottom: 10px; width: 5px; cursor: ew-resize; }
.grip-n { top: 0; }
.grip-s { bottom: 0; }
.grip-w { left: 0; }
.grip-e { right: 0; }
.grip-nw, .grip-ne, .grip-sw, .grip-se { width: 10px; height: 10px; }
.grip-nw { top: 0; left: 0; cursor: nwse-resize; }
.grip-se { bottom: 0; right: 0; cursor: nwse-resize; }
.grip-ne { top: 0; right: 0; cursor: nesw-resize; }
.grip-sw { bottom: 0; left: 0; cursor: nesw-resize; }
</style>
