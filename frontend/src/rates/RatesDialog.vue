<script setup lang="ts">
import {computed, nextTick, onMounted, ref, watch} from 'vue'
import type {ExchangeRate} from '@/api/gen/ledger'
import ComboBox from '@/components/ComboBox.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import RateEditDialog from './RateEditDialog.vue'
import {useRatesList} from './ratesList'

const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = useRatesList()
const {filter, rows, currencies, selectedId, selected, dateFromInvalid, dateToInvalid} = list

// Редактор открыт: null - закрыт, {rate: undefined} - новый курс
const editor = ref<{ rate?: ExchangeRate } | null>(null)
const currencyOptions = computed(() => currencies.value.map((c) => ({value: c.id, label: c.name})))
const dateHint = computed(() => t('rates.filter.date_invalid', {format: shell.dateFormat.value}))

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

onMounted(() => void list.init())
// После закрытия редактора фокус возвращается к таблице
watch(editor, (v) => {
  if (!v) focusTable()
})

// Удаление (с подтверждением): после него фокус снова на таблице
async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}

const openNew = (): void => {
  editor.value = {}
}
const openEdit = (): void => {
  if (selected.value) editor.value = {rate: selected.value}
}

async function onSaved(rate: ExchangeRate): Promise<void> {
  editor.value = null
  await list.reload(rate.id)
}

// Ввод текста: клавиша Delete там стирает символы, а не удаляет курс
const isTextField = (el: EventTarget | null): boolean => el instanceof HTMLElement && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))

// Горячие клавиши окна: Insert - создать, F2 - изменить, Delete - удалить; Esc обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'Delete') {
    // не в полях ввода и не поверх другого диалога
    if (isTextField(e.target) || editor.value || dialogs.confirm.value || dialogs.message.value) return
    e.preventDefault()
    void removeSelected()
  } else if (e.key === 'Insert') {
    e.preventDefault()
    openNew()
  } else if (e.key === 'F2') {
    e.preventDefault()
    openEdit()
  }
}

// Навигация и Enter работают, когда фокус на таблице (в полях фильтра Enter ничего не открывает)
function onTableKeydown(e: KeyboardEvent): void {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    list.move(e.key === 'ArrowDown' ? 1 : -1)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    openEdit()
  }
}
</script>

<template>
  <BaseDialog :title="t('dialog.rates.title')" resizable bounds-key="rates" initial-focus=".table-wrap" default-width="min(1100px, 76vw)" default-height="min(560px, 80vh)"
              @close="emit('close')" @keydown="onKeydown">
    <div class="rates">
      <div class="filter">
        <label>
          <span>{{ t('rates.filter.date_from') }}</span>
          <input v-model="filter.dateFrom" type="text" :placeholder="shell.dateFormat.value" :aria-invalid="dateFromInvalid || undefined"
                 :title="dateFromInvalid ? dateHint : undefined" :class="{ invalid: dateFromInvalid }">
        </label>
        <label>
          <span>{{ t('rates.filter.date_to') }}</span>
          <input v-model="filter.dateTo" type="text" :placeholder="shell.dateFormat.value" :aria-invalid="dateToInvalid || undefined"
                 :title="dateToInvalid ? dateHint : undefined" :class="{ invalid: dateToInvalid }">
        </label>
        <label>
          <span>{{ t('rates.filter.currency') }}</span>
          <ComboBox v-model="filter.currency" :options="currencyOptions" :maxlength="10"/>
        </label>
      </div>
      <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>

      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table>
          <thead>
          <tr>
            <th>{{ t('rates.column.date_time') }}</th>
            <th>{{ t('rates.column.from_currency') }}</th>
            <th>{{ t('rates.column.to_currency') }}</th>
            <th class="num">{{ t('rates.column.from_amount') }}</th>
            <th class="num">{{ t('rates.column.to_amount') }}</th>
            <th>{{ t('rates.column.rate') }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="row in rows" :key="row.id" :class="{ selected: row.id === selectedId }" :aria-selected="row.id === selectedId"
              @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
            <td>{{ row.dateTime }}</td>
            <td>{{ row.fromCurrency }}</td>
            <td>{{ row.toCurrency }}</td>
            <td class="num">{{ row.fromAmount }}</td>
            <td class="num">{{ row.toAmount }}</td>
            <td>{{ row.rate }}</td>
          </tr>
          <tr v-if="rows.length === 0" class="empty">
            <td colspan="6">{{ t('rates.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="`${t('rates.button.new')} (Insert)`" @click="openNew">{{ t('rates.button.new') }} (Insert)</button>
      <button type="button" class="btn" :title="`${t('rates.button.edit')} (F2)`" :disabled="!selected" @click="openEdit">{{ t('rates.button.edit') }} (F2)</button>
      <button type="button" class="btn" :title="`${t('rates.button.delete')} (Del)`" :disabled="!selected" @click="removeSelected">{{ t('rates.button.delete') }} (Del)</button>
      <button type="button" class="btn" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
  <RateEditDialog v-if="editor" :rate="editor.rate" :currencies="currencies" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.rates { flex: 1; min-height: 200px; display: flex; flex-direction: column; }
.filter { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 8px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter input.invalid { border-color: var(--danger); }
.filter-error { margin: 0 0 6px; font-size: 12px; color: var(--danger); }
.table-wrap { flex: 1; min-height: 80px; overflow: auto; border: 1px solid var(--border); }
table { width: 100%; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
