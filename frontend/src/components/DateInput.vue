<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {addDays, shiftMonth, today} from '@/format/calendar'
import {formatDate, parseDate} from '@/format/datetime'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import CalendarGrid from './CalendarGrid.vue'
import {useDeferredText} from './deferredText'
import {usePopup} from './popup'

// Поле даты: текст в формате даты БД (v-model - именно текст) и выпадающий календарь.
// Свой календарь вместо <input type=date>: в WebKitGTK нативный виджет недоступен.
const props = defineProps<{
  id?: string
  ariaLabel?: string
  describedBy?: string
  invalid?: boolean
  disabled?: boolean
  readonly?: boolean
  // Показывать кнопку «Очистить» (фильтры, где дата необязательна)
  clearable?: boolean
  title?: string
  // Поле фильтра: недописанный текст не попадает в модель (см. useDeferredText)
  deferred?: boolean
}>()
const model = defineModel<string>({required: true})

const {t} = useI18n()
const shell = useShell()
const root = ref<HTMLElement | null>(null)
const popupEl = ref<HTMLElement | null>(null)
const {open, style, show, hide} = usePopup(root, popupEl)

const locked = computed(() => !!props.disabled || !!props.readonly)
// Текст полностью соответствует формату даты БД: его можно сразу отдавать в модель
function isComplete(value: string): boolean {
  const date = parseDate(value, shell.dateFormat.value)
  return !!date && value.trim() === formatDate(date, shell.dateFormat.value)
}
const {draft, commit, set, onInput, onKeydown: commitOnKey} = useDeferredText(model, isComplete, () => !!props.deferred)
const selected = computed(() => parseDate(draft.value, shell.dateFormat.value))

// Курсор календаря (выбранный день с клавиатуры); показываемый месяц следует за ним
const cursor = ref<Date>(today())

function openPopup(): void {
  if (locked.value) return
  cursor.value = selected.value ?? today()
  show()
}

function onArrow(): void {
  if (open.value) hide()
  else openPopup()
}

function pick(date: Date): void {
  set(formatDate(date, shell.dateFormat.value))
  hide()
  inputEl.value?.focus()
}

function clear(): void {
  set('')
  hide()
  inputEl.value?.focus()
}

const inputEl = ref<HTMLInputElement | null>(null)

// После ввода текст приводится к формату БД («20261231» -> «2026-12-31»); нечитаемый остается как есть
function normalize(): void {
  if (selected.value && draft.value.trim()) set(formatDate(selected.value, shell.dateFormat.value))
  else commit()
}

function onKeydown(e: KeyboardEvent): void {
  commitOnKey(e)
  if (e.key === 'ArrowDown' && e.altKey) {
    e.preventDefault()
    openPopup()
    return
  }
  if (!open.value) {
    if (e.key === 'Enter') normalize()
    return
  }
  const c = cursor.value
  const step: Record<string, Date> = {
    ArrowLeft: addDays(c, -1),
    ArrowRight: addDays(c, 1),
    ArrowUp: addDays(c, -7),
    ArrowDown: addDays(c, 7),
    PageUp: shiftMonth(c, e.shiftKey ? -12 : -1),
    PageDown: shiftMonth(c, e.shiftKey ? 12 : 1),
  }
  if (e.key in step) {
    e.preventDefault()
    cursor.value = step[e.key]!
  } else if (e.key === 'Enter') {
    e.preventDefault()
    pick(c)
  } else if (e.key === 'Escape') {
    // закрывает только календарь, но не диалог
    e.stopPropagation()
    hide()
  } else if (e.key === 'Tab') {
    hide()
  }
}

// Escape внутри окна (фокус на списках месяца/года или кнопках)
function onPopupKeydown(e: KeyboardEvent): void {
  if (e.key !== 'Escape') return
  e.stopPropagation()
  hide()
  inputEl.value?.focus()
}

// При смене языка/формата окно закрывается, чтобы не показывать устаревшее
watch(() => shell.dateFormat.value, hide)
</script>

<template>
  <div ref="root" class="date-input" :class="{ invalid }">
    <input :id="id" ref="inputEl" v-model="draft" type="text" autocomplete="off" :placeholder="shell.dateFormat.value" :readonly="readonly" :disabled="disabled"
           :aria-label="ariaLabel" :aria-invalid="invalid || undefined" :aria-describedby="describedBy" :aria-expanded="open" aria-haspopup="dialog"
           :title="title" @input="onInput" @change="commit" @keydown="onKeydown" @blur="normalize">
    <button type="button" class="arrow" tabindex="-1" :aria-label="t('datepicker.open')" :title="t('datepicker.open')" :disabled="locked"
            @mousedown.prevent @click="onArrow">
      <svg viewBox="0 0 10 6" width="10" height="6" aria-hidden="true"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5"/></svg>
    </button>
    <Teleport to="body">
      <div v-if="open" ref="popupEl" class="date-popup" role="dialog" :aria-label="t('datepicker.title')" :style="style" @mousedown.self.prevent @keydown="onPopupKeydown">
        <CalendarGrid v-model:cursor="cursor" :selected="selected" @pick="pick"/>
        <div class="foot">
          <button type="button" class="btn today-btn" @mousedown.prevent @click="pick(today())">{{ t('datepicker.today') }}</button>
          <button v-if="clearable" type="button" class="btn clear-btn" @mousedown.prevent @click="clear">{{ t('datepicker.clear') }}</button>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.date-input { position: relative; display: flex; }
.date-input input { flex: 1; min-width: 0; border-top-right-radius: 0; border-bottom-right-radius: 0; }
.date-input.invalid input { border-color: var(--danger); }
.arrow { display: flex; align-items: center; justify-content: center; width: 22px; padding: 0; color: inherit; background: var(--chrome-bg); border: 1px solid var(--border); border-left: 0; border-radius: 0 3px 3px 0; }
.arrow:hover:not(:disabled) { background: var(--hover); }
.arrow:disabled { color: var(--text-disabled); }
</style>
