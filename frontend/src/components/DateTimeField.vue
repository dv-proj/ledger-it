<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {addDays, hasSeconds, shiftMonth, today} from '@/format/calendar'
import {formatDate, formatTime, parseMoment} from '@/format/datetime'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import CalendarGrid from './CalendarGrid.vue'
import {useDeferredText} from './deferredText'
import {usePopup} from './popup'

// Поле даты и времени одним текстом: «дата[ время]» в форматах БД (v-model - именно текст).
// Время можно опустить или ввести частично («10:49»). Выпадающее окно: календарь, часы/минуты/секунды, «Сейчас», «Очистить».
const props = defineProps<{
  id?: string
  ariaLabel?: string
  describedBy?: string
  invalid?: boolean
  disabled?: boolean
  readonly?: boolean
  title?: string
  // Поле фильтра: недописанный текст не попадает в модель (см. useDeferredText)
  deferred?: boolean
}>()
const model = defineModel<string>({required: true})

const {t} = useI18n()
const shell = useShell()
const root = ref<HTMLElement | null>(null)
const popupEl = ref<HTMLElement | null>(null)
const inputEl = ref<HTMLInputElement | null>(null)
const {open, style, show, hide} = usePopup(root, popupEl)

const locked = computed(() => !!props.disabled || !!props.readonly)
const placeholder = computed(() => `${shell.dateFormat.value} ${shell.timeFormat.value}`)
// Текст полностью соответствует формату БД (дата или дата со временем): его можно сразу отдавать в модель
function isComplete(value: string): boolean {
  const m = parseMoment(value, shell.dateFormat.value, shell.timeFormat.value)
  return !!m && value.trim() === (m.hasTime ? text(m.date) : formatDate(m.date, shell.dateFormat.value))
}
const {draft, commit, set, onInput, onKeydown: commitOnKey} = useDeferredText(model, isComplete, () => !!props.deferred)
const moment = computed(() => parseMoment(draft.value, shell.dateFormat.value, shell.timeFormat.value))
const selected = computed(() => {
  const d = moment.value?.date
  return d ? new Date(d.getFullYear(), d.getMonth(), d.getDate()) : undefined
})
const withSeconds = computed(() => hasSeconds(shell.timeFormat.value))
// Части времени для полей окна: без времени в тексте - нули
const time = computed(() => {
  const m = moment.value
  return m?.hasTime ? {hours: m.date.getHours(), minutes: m.date.getMinutes(), seconds: m.date.getSeconds()} : {hours: 0, minutes: 0, seconds: 0}
})
const columns = computed(() => {
  const list: { part: 'hours' | 'minutes' | 'seconds'; label: string; max: number }[] = [
    {part: 'hours', label: t('timepicker.hours'), max: 23},
    {part: 'minutes', label: t('timepicker.minutes'), max: 59},
  ]
  if (withSeconds.value) list.push({part: 'seconds', label: t('timepicker.seconds'), max: 59})
  return list
})

const cursor = ref<Date>(today())

// Текст из момента: дата и время по форматам БД
function text(date: Date): string {
  return `${formatDate(date, shell.dateFormat.value)} ${formatTime(date, shell.timeFormat.value)}`
}

function openPopup(): void {
  if (locked.value) return
  cursor.value = selected.value ?? today()
  show()
}

function onArrow(): void {
  if (open.value) hide()
  else openPopup()
}

// Выбор дня сохраняет введенное время; без времени остается только дата
function pick(date: Date): void {
  set(moment.value?.hasTime ? text(new Date(date.getFullYear(), date.getMonth(), date.getDate(), time.value.hours, time.value.minutes, time.value.seconds)) : formatDate(date, shell.dateFormat.value))
  hide()
  inputEl.value?.focus()
}

function setPart(part: 'hours' | 'minutes' | 'seconds', max: number, e: Event): void {
  const raw = Number((e.target as HTMLInputElement).value)
  const value = Number.isFinite(raw) ? Math.min(Math.max(Math.trunc(raw), 0), max) : 0
  const base = selected.value ?? today()
  const p = {...time.value, [part]: value}
  set(text(new Date(base.getFullYear(), base.getMonth(), base.getDate(), p.hours, p.minutes, p.seconds)))
}

function now(): void {
  set(text(new Date()))
  hide()
  inputEl.value?.focus()
}

function clear(): void {
  set('')
  hide()
  inputEl.value?.focus()
}

// После ввода текст приводится к формату БД («20261231 1233» -> «2026-12-31 12:33:00»); нечитаемый остается как есть
function normalize(): void {
  const m = moment.value
  if (!m || !draft.value.trim()) return commit()
  set(m.hasTime ? text(m.date) : formatDate(m.date, shell.dateFormat.value))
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
    // закрывает только окно, но не диалог
    e.stopPropagation()
    hide()
  } else if (e.key === 'Tab') {
    hide()
  }
}

// Escape внутри окна (фокус на полях времени или кнопках)
function onPopupKeydown(e: KeyboardEvent): void {
  if (e.key !== 'Escape') return
  e.stopPropagation()
  hide()
  inputEl.value?.focus()
}

watch([() => shell.dateFormat.value, () => shell.timeFormat.value], hide)
</script>

<template>
  <div ref="root" class="date-input datetime-field" :class="{ invalid }">
    <input :id="id" ref="inputEl" v-model="draft" type="text" autocomplete="off" :placeholder="placeholder" :readonly="readonly" :disabled="disabled"
           :aria-label="ariaLabel" :aria-invalid="invalid || undefined" :aria-describedby="describedBy" :aria-expanded="open" aria-haspopup="dialog"
           :title="title" @input="onInput" @change="commit" @keydown="onKeydown" @blur="normalize">
    <button type="button" class="arrow" tabindex="-1" :aria-label="t('datepicker.open')" :title="t('datepicker.open')" :disabled="locked"
            @mousedown.prevent @click="onArrow">
      <svg viewBox="0 0 10 6" width="10" height="6" aria-hidden="true"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5"/></svg>
    </button>
    <Teleport to="body">
      <div v-if="open" ref="popupEl" class="date-popup" role="dialog" :aria-label="t('datepicker.title')" :style="style" @mousedown.self.prevent @keydown="onPopupKeydown">
        <CalendarGrid v-model:cursor="cursor" :selected="selected" @pick="pick"/>
        <div class="time-row">
          <label v-for="c in columns" :key="c.part" class="time-part">
            <span>{{ c.label }}</span>
            <input type="number" min="0" :max="c.max" :value="time[c.part]" :data-part="c.part" @change="setPart(c.part, c.max, $event)">
          </label>
        </div>
        <div class="foot">
          <button type="button" class="btn now-btn" @mousedown.prevent @click="now">{{ t('datepicker.now') }}</button>
          <button type="button" class="btn clear-btn" @mousedown.prevent @click="clear">{{ t('datepicker.clear') }}</button>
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

<style>
.date-popup .time-row { display: flex; gap: 6px; margin-top: 6px; }
.date-popup .time-part { display: flex; flex: 1; flex-direction: column; gap: 2px; min-width: 0; font-size: 12px; color: var(--text-disabled); }
.date-popup .time-part input { width: 100%; min-width: 0; box-sizing: border-box; padding: 2px 4px; }
</style>
