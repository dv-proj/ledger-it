<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {Exchange} from '@/api/gen/exchange'
import BatchViolationsDialog from '@/batches/BatchViolationsDialog.vue'
import GlEntriesButton from '@/batches/GlEntriesButton.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import NumberFilter from '@/components/NumberFilter.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {NUMBER_COLUMN} from '@/table/docColumns'
import {useColumnWidths} from '@/table/useColumnWidths'
import ExchangeEditDialog from './ExchangeEditDialog.vue'
import {useExchangesList} from './exchangesList'

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = useExchangesList()
const {filter, rows, selectedId, selected, violationsView, dateFromInvalid, dateToInvalid} = list

// Редактор открыт: null - закрыт, {exchange: undefined} - новый обмен; savedId - обмен, сохраненный в редакторе
const editor = ref<{ exchange?: Exchange; savedId?: string } | null>(null)
const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  NUMBER_COLUMN,
  {key: 'date_time', defaultWidth: 180, minWidth: 40},
  {key: 'counterparty', defaultWidth: 200, minWidth: 40},
  {key: 'from_account', defaultWidth: 240, minWidth: 40},
  {key: 'from_amount', defaultWidth: 140, minWidth: 40},
  {key: 'to_account', defaultWidth: 240, minWidth: 40},
  {key: 'to_amount', defaultWidth: 140, minWidth: 40},
  {key: 'note', defaultWidth: 240, minWidth: 40},
  {key: 'status', defaultWidth: 130, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('exchanges', columns)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

// Изменить и удалить можно только неразнесенный обмен; разносится только неразнесенный, разноска отменяется только у разнесенного
const canEdit = computed(() => !!selected.value && !selected.value.posted)
const canDelete = canEdit
// Копию можно сделать с любого обмена, в том числе разнесенного
const canDuplicate = computed(() => !!selected.value)
const canPost = canEdit
const canUnpost = computed(() => !!selected.value?.posted)

const openNew = (): void => {
  editor.value = {}
}
const openEdit = (): void => {
  if (selected.value && !selected.value.posted) editor.value = {exchange: selected.value}
}

// Ввод текста: клавиша Delete там стирает символы, а не удаляет обмен
const isTextField = (el: EventTarget | null): boolean => el instanceof HTMLElement && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))

// Горячие клавиши работают, пока вкладка показана и поверх нет диалогов
const dialogOpen = (): boolean => !!editor.value || !!violationsView.value || dialogs.anyOpen()

async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}

async function duplicateSelected(): Promise<void> {
  await list.duplicateSelected()
  focusTable()
}

function onWindowKeydown(e: KeyboardEvent): void {
  if (dialogOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Delete') {
    if (isTextField(e.target)) return
    e.preventDefault()
    void removeSelected()
  } else if (e.key === 'Insert') {
    e.preventDefault()
    openNew()
  } else if (e.key === 'F2') {
    e.preventDefault()
    openEdit()
  } else if (e.key === 'F9') {
    e.preventDefault()
    void (e.shiftKey ? list.unpost() : list.post())
  } else if (e.key === 'F5') {
    e.preventDefault()
    void list.refresh()
  }
}

// Навигация и Enter работают, когда фокус на таблице (в полях фильтра Enter ничего не открывает)
function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    openEdit()
  } else if (list.onKey(e.key)) {
    e.preventDefault()
  }
}

function onEditorSaved(id: string): void {
  if (editor.value) editor.value.savedId = id
}

// После закрытия редактора список перечитывается, выбирается последний сохраненный обмен, фокус возвращается к таблице
function closeEditor(): void {
  const id = editor.value?.savedId ?? editor.value?.exchange?.id
  editor.value = null
  void list.refresh(id)
  focusTable()
}

// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Валюты и контрагенты влияют на подписи и выбор: после закрытия их окон данные перечитываются
for (const open of [dialogs.ratesOpen, dialogs.currenciesOpen, dialogs.counterpartiesOpen]) {
  watch(open, (isOpen) => {
    if (!isOpen) void list.refresh()
  })
}

// Вкладка создается при каждой активации: данные загружаются заново
onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
  tableEl.value?.focus()
  void list.init()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="exchanges">
    <div class="filter">
      <NumberFilter v-model="filter.number"/>
      <label>
        <span>{{ t('batches.filter.date_from') }}</span>
        <DateTimeField v-model="filter.dateFrom" :invalid="dateFromInvalid" :title="dateFromInvalid ? dateHint : undefined"/>
      </label>
      <label>
        <span>{{ t('batches.filter.date_to') }}</span>
        <DateTimeField v-model="filter.dateTo" :invalid="dateToInvalid" :title="dateToInvalid ? dateHint : undefined"/>
      </label>
    </div>
    <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>

    <div class="bar">
      <button type="button" class="btn" data-test="new" :title="`${t('exchanges.button.new')} (Insert)`" @click="openNew">{{ t('exchanges.button.new') }} (Insert)</button>
      <button type="button" class="btn" data-test="edit" :title="`${t('exchanges.button.edit')} (F2)`" :disabled="!canEdit" @click="openEdit">{{ t('exchanges.button.edit') }} (F2)</button>
      <button type="button" class="btn" data-test="delete" :title="`${t('exchanges.button.delete')} (Del)`" :disabled="!canDelete" @click="removeSelected">{{ t('exchanges.button.delete') }} (Del)</button>
      <button type="button" class="btn" data-test="duplicate" :title="t('doc.duplicate_hint')" :disabled="!canDuplicate" @click="duplicateSelected">{{ t('doc.duplicate') }}</button>
      <button type="button" class="btn" data-test="post" :title="`${t('exchanges.button.post')} (F9)`" :disabled="!canPost" @click="list.post()">{{ t('exchanges.button.post') }} (F9)</button>
      <button type="button" class="btn" data-test="unpost" :title="`${t('exchanges.button.unpost')} (Shift+F9)`" :disabled="!canUnpost" @click="list.unpost()">{{ t('exchanges.button.unpost') }} (Shift+F9)</button>
      <GlEntriesButton data-test="entries" :batch-id="selected?.ledger_batch_id ?? ''" :posted="canUnpost"/>
      <button type="button" class="btn" data-test="refresh" :disabled="list.loading.value" :title="`${t('exchanges.button.refresh')} (F5)`" @click="list.refresh()">{{ t('exchanges.button.refresh') }} (F5)</button>
    </div>

    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="resizerProps('number')"/></th>
          <th class="resizable">{{ t('exchanges.column.date_time') }}<span class="col-resizer" v-bind="resizerProps('date_time')"/></th>
          <th class="resizable">{{ t('exchanges.column.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
          <th class="resizable">{{ t('exchanges.column.from_account') }}<span class="col-resizer" v-bind="resizerProps('from_account')"/></th>
          <th class="resizable num">{{ t('exchanges.column.from_amount') }}<span class="col-resizer" v-bind="resizerProps('from_amount')"/></th>
          <th class="resizable">{{ t('exchanges.column.to_account') }}<span class="col-resizer" v-bind="resizerProps('to_account')"/></th>
          <th class="resizable num">{{ t('exchanges.column.to_amount') }}<span class="col-resizer" v-bind="resizerProps('to_amount')"/></th>
          <th class="resizable">{{ t('exchanges.column.note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
          <th class="resizable">{{ t('exchanges.column.status') }}<span class="col-resizer" v-bind="resizerProps('status')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="row in rows" :key="row.id" :class="{selected: row.id === selectedId}" :aria-selected="row.id === selectedId"
            @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
          <td>{{ row.id }}</td>
          <td>{{ row.dateTime }}</td>
          <td>{{ row.counterparty }}</td>
          <td>{{ row.fromAccount }}</td>
          <td class="num">{{ row.fromAmount }}</td>
          <td>{{ row.toAccount }}</td>
          <td class="num">{{ row.toAmount }}</td>
          <td>{{ row.note }}</td>
          <td>{{ row.posted ? t('exchanges.status.posted') : t('exchanges.status.not_posted') }}</td>
        </tr>
        <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
          <td :colspan="columns.length">{{ t('exchanges.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <ExchangeEditDialog v-if="editor" :exchange="editor.exchange" :accounts="list.accounts.value" :counterparties="list.counterparties.value"
                        :reload-counterparties="list.loadCounterparties" :reload-accounts="list.loadAccounts" @close="closeEditor" @saved="onEditorSaved"/>
    <BatchViolationsDialog v-if="violationsView" :title="violationsView.title" :lines="violationsView.lines" @close="list.closeViolations()"/>
  </div>
</template>

<style scoped>
.exchanges { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; gap: 12px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter input.invalid { border-color: var(--danger); }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; min-width: 100%; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
