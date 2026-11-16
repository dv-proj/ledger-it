<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {addDays, dayOf, monthGrid, monthNames, sameDay, shiftMonth, weekdayNames, withYearMonth} from '@/format/calendar'
import {formatDate, parseDate} from '@/format/datetime'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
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
}>()
const model = defineModel<string>({required: true})

const {t, language} = useI18n()
const shell = useShell()
const root = ref<HTMLElement | null>(null)
const popupEl = ref<HTMLElement | null>(null)
const {open, style, show, hide} = usePopup(root, popupEl)

const locked = computed(() => !!props.disabled || !!props.readonly)
const today = (): Date => {
  const n = new Date()
  return dayOf(n.getFullYear(), n.getMonth(), n.getDate())
}
const selected = computed(() => parseDate(model.value, shell.dateFormat.value))

// Курсор календаря (выбранный день с клавиатуры); показываемый месяц следует за ним
const cursor = ref<Date>(today())
const view = computed(() => ({year: cursor.value.getFullYear(), month: cursor.value.getMonth()}))
const cells = computed(() => monthGrid(view.value.year, view.value.month))
const weekdays = computed(() => weekdayNames(language.value))
const months = computed(() => monthNames(language.value))
const years = computed(() => {
  const y = view.value.year
  const from = Math.min(y, (selected.value ?? today()).getFullYear()) - 50
  return Array.from({length: 121}, (_, i) => from + i).filter((v) => v >= 1 && v <= 9999)
})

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
  model.value = formatDate(date, shell.dateFormat.value)
  hide()
  inputEl.value?.focus()
}

function clear(): void {
  model.value = ''
  hide()
  inputEl.value?.focus()
}

const inputEl = ref<HTMLInputElement | null>(null)

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'ArrowDown' && e.altKey) {
    e.preventDefault()
    openPopup()
    return
  }
  if (!open.value) return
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

function onMonth(e: Event): void {
  cursor.value = withYearMonth(cursor.value, view.value.year, Number((e.target as HTMLSelectElement).value))
}

function onYear(e: Event): void {
  cursor.value = withYearMonth(cursor.value, Number((e.target as HTMLSelectElement).value), view.value.month)
}

// При смене языка/формата окно закрывается, чтобы не показывать устаревшее
watch(() => shell.dateFormat.value, hide)
</script>

<template>
  <div ref="root" class="date-input" :class="{ invalid }">
    <input :id="id" ref="inputEl" v-model="model" type="text" autocomplete="off" :placeholder="shell.dateFormat.value" :readonly="readonly" :disabled="disabled"
           :aria-label="ariaLabel" :aria-invalid="invalid || undefined" :aria-describedby="describedBy" :aria-expanded="open" aria-haspopup="dialog"
           :title="title" @keydown="onKeydown">
    <button type="button" class="arrow" tabindex="-1" :aria-label="t('datepicker.open')" :title="t('datepicker.open')" :disabled="locked"
            @mousedown.prevent @click="onArrow">
      <svg viewBox="0 0 10 6" width="10" height="6" aria-hidden="true"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5"/></svg>
    </button>
    <Teleport to="body">
      <div v-if="open" ref="popupEl" class="date-popup" role="dialog" :aria-label="t('datepicker.title')" :style="style" @mousedown.prevent.self @keydown="onPopupKeydown">
        <div class="bar">
          <button type="button" class="nav" :title="t('datepicker.prev_month')" :aria-label="t('datepicker.prev_month')" @mousedown.prevent
                  @click="cursor = shiftMonth(cursor, -1)">&lsaquo;</button>
          <select class="month" :value="view.month" :aria-label="t('datepicker.month')" @change="onMonth">
            <option v-for="(m, i) in months" :key="i" :value="i">{{ m }}</option>
          </select>
          <select class="year" :value="view.year" :aria-label="t('datepicker.year')" @change="onYear">
            <option v-for="y in years" :key="y" :value="y">{{ y }}</option>
          </select>
          <button type="button" class="nav" :title="t('datepicker.next_month')" :aria-label="t('datepicker.next_month')" @mousedown.prevent
                  @click="cursor = shiftMonth(cursor, 1)">&rsaquo;</button>
        </div>
        <table class="grid" role="grid">
          <thead>
          <tr><th v-for="(w, i) in weekdays" :key="i" scope="col">{{ w }}</th></tr>
          </thead>
          <tbody>
          <tr v-for="week in 6" :key="week">
            <td v-for="cell in cells.slice((week - 1) * 7, week * 7)" :key="cell.date.getTime()" class="day"
                :class="{ other: !cell.inMonth, selected: selected && sameDay(cell.date, selected), today: sameDay(cell.date, today()), cursor: sameDay(cell.date, cursor) }"
                :aria-selected="selected ? sameDay(cell.date, selected) : false" @mousedown.prevent @click="pick(cell.date)">{{ cell.date.getDate() }}</td>
          </tr>
          </tbody>
        </table>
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

<style>
.date-popup { position: fixed; z-index: 300; box-sizing: border-box; width: 248px; padding: 6px; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 4px 12px var(--shadow); user-select: none; }
.date-popup .bar { display: flex; gap: 4px; margin-bottom: 4px; }
.date-popup .bar select { width: auto; flex: 1; min-width: 0; padding: 2px 4px; }
.date-popup .bar .year { flex: 0 0 72px; }
.date-popup .nav { width: 24px; padding: 0; color: inherit; font: inherit; background: var(--chrome-bg); border: 1px solid var(--border); border-radius: 3px; }
.date-popup .nav:hover { background: var(--hover); }
.date-popup table { width: 100%; border-collapse: collapse; table-layout: fixed; }
.date-popup th { padding: 2px 0; font-weight: 600; font-size: 12px; color: var(--text-disabled); text-align: center; }
.date-popup td.day { width: 30px; height: 26px; padding: 0; text-align: center; border: 1px solid transparent; cursor: default; }
.date-popup td.day:hover { background: var(--hover); }
.date-popup td.day.other { color: var(--text-disabled); }
.date-popup td.day.today { border-color: var(--accent); }
.date-popup td.day.cursor { background: var(--hover); }
.date-popup td.day.selected { background: var(--accent); color: var(--accent-text, #fff); font-weight: 600; }
.date-popup .foot { display: flex; justify-content: space-between; gap: 6px; margin-top: 4px; }
</style>
