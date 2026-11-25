<script setup lang="ts">
import {computed, nextTick, onMounted, ref, watch} from 'vue'
import type {ExchangeRate} from '@/api/gen/exchangerate'
import {useBrowse} from '@/catalog/browse'
import PickerSelect from '@/components/PickerSelect.vue'
import DateInput from '@/components/DateInput.vue'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import RateEditDialog from './RateEditDialog.vue'
import {useRatesList} from './ratesList'

// asTab - список показан во вкладке, а не в диалоге (см. catalog/references.ts)
defineProps<{ asTab?: boolean }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = useRatesList()
const {filter, rows, currencies, selectedId, selected, dateFromInvalid, dateToInvalid} = list

// Редактор открыт: null - закрыт, {rate: undefined} - новый курс
const editor = ref<{ rate?: ExchangeRate } | null>(null)
const currencyOptions = computed(() => currencies.value.map((c) => ({value: c.id, label: c.id, detail: c.name})))
// Кнопка "..." фильтра: окно справочника валют в режиме выбора
const browse = useBrowse()
const browseCurrency = (): Promise<void> => browse('currencies', list.loadCurrencies, (id) => (filter.currency = id))
const dateHint = computed(() => t('rates.filter.date_invalid', {format: shell.dateFormat.value}))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'date_time', defaultWidth: 160, minWidth: 40},
  {key: 'from', defaultWidth: 180, minWidth: 40},
  {key: 'to', defaultWidth: 180, minWidth: 40},
  {key: 'from_amount', defaultWidth: 120, minWidth: 40},
  {key: 'to_amount', defaultWidth: 120, minWidth: 40},
  {key: 'text', defaultWidth: 240, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('rates', columns)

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
  <CatalogFrame :title="t('dialog.rates.title')" bounds-key="rates" reference="rates" :as-tab="asTab" initial-focus=".table-wrap" default-width="min(1100px, 76vw)" default-height="min(560px, 80vh)"
              @close="emit('close')" @keydown="onKeydown">
    <div class="rates">
      <div class="filter">
        <label>
          <span>{{ t('rates.filter.date_from') }}</span>
          <DateInput v-model="filter.dateFrom" clearable :invalid="dateFromInvalid" :title="dateFromInvalid ? dateHint : undefined"/>
        </label>
        <label>
          <span>{{ t('rates.filter.date_to') }}</span>
          <DateInput v-model="filter.dateTo" clearable :invalid="dateToInvalid" :title="dateToInvalid ? dateHint : undefined"/>
        </label>
        <label>
          <span>{{ t('rates.filter.currency') }}</span>
          <PickerSelect v-model="filter.currency" state-key="currency" :options="currencyOptions" :empty-label="t('rates.filter.currency_any')" browsable data-test="currency-filter" @browse="browseCurrency"/>
        </label>
      </div>
      <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>

      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('rates.column.date_time') }}<span class="col-resizer" v-bind="resizerProps('date_time')"/></th>
            <th class="resizable">{{ t('rates.column.from_currency') }}<span class="col-resizer" v-bind="resizerProps('from')"/></th>
            <th class="resizable">{{ t('rates.column.to_currency') }}<span class="col-resizer" v-bind="resizerProps('to')"/></th>
            <th class="resizable num">{{ t('rates.column.from_amount') }}<span class="col-resizer" v-bind="resizerProps('from_amount')"/></th>
            <th class="resizable num">{{ t('rates.column.to_amount') }}<span class="col-resizer" v-bind="resizerProps('to_amount')"/></th>
            <th class="resizable">{{ t('rates.column.rate') }}<span class="col-resizer" v-bind="resizerProps('text')"/></th>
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
  </CatalogFrame>
  <RateEditDialog v-if="editor" :rate="editor.rate" :currencies="currencies" :reload-currencies="list.loadCurrencies" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.rates { flex: 1; min-height: 200px; display: flex; flex-direction: column; }
.filter { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 8px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter input.invalid { border-color: var(--danger); }
.filter-error { margin: 0 0 6px; font-size: 12px; color: var(--danger); }
table { table-layout: fixed; min-width: 100%; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
