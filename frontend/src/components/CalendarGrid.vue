<script setup lang="ts">
import {computed} from 'vue'
import {monthGrid, monthNames, sameDay, shiftMonth, today, weekdayNames, withYearMonth} from '@/format/calendar'
import {useI18n} from '@/i18n'

// Сетка месяца для окон выбора даты (DateInput, DateTimeField): навигация по месяцам и годам и клики по дням.
// Курсор (v-model:cursor) задаёт показываемый месяц; клик по дню даёт событие pick.
const props = defineProps<{ selected?: Date }>()
const cursor = defineModel<Date>('cursor', {required: true})
const emit = defineEmits<{ pick: [date: Date] }>()

const {t, language} = useI18n()
const view = computed(() => ({year: cursor.value.getFullYear(), month: cursor.value.getMonth()}))
const cells = computed(() => monthGrid(view.value.year, view.value.month))
const weekdays = computed(() => weekdayNames(language.value))
const months = computed(() => monthNames(language.value))
const years = computed(() => {
  const y = view.value.year
  const from = Math.min(y, (props.selected ?? today()).getFullYear()) - 50
  return Array.from({length: 121}, (_, i) => from + i).filter((v) => v >= 1 && v <= 9999)
})

function onMonth(e: Event): void {
  cursor.value = withYearMonth(cursor.value, view.value.year, Number((e.target as HTMLSelectElement).value))
}

function onYear(e: Event): void {
  cursor.value = withYearMonth(cursor.value, Number((e.target as HTMLSelectElement).value), view.value.month)
}
</script>

<template>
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
          :aria-selected="selected ? sameDay(cell.date, selected) : false" @mousedown.prevent @click="emit('pick', cell.date)">{{ cell.date.getDate() }}</td>
    </tr>
    </tbody>
  </table>
</template>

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
.date-popup td.day.selected { background: var(--accent); color: var(--accent-text); font-weight: 600; }
.date-popup .foot { display: flex; justify-content: space-between; gap: 6px; margin-top: 4px; }
</style>
