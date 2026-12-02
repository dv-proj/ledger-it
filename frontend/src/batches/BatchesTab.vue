<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {Batch} from '@/api/gen/batch'
import {useBrowse} from '@/catalog/browse'
import NumberFilter from '@/components/NumberFilter.vue'
import OperationFilter from '@/components/OperationFilter.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import DocSplit from '@/docform/DocSplit.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {NUMBER_COLUMN} from '@/table/docColumns'
import {useColumnWidths} from '@/table/useColumnWidths'
import {PostedFilter} from '@/api/gen/batch'
import {analyticSetChoices} from '@/analytics/setOptions'
import BatchEditDialog from './BatchEditDialog.vue'
import BatchViolationsDialog from './BatchViolationsDialog.vue'
import {takeBatchFocusRequest, batchFocusRequest} from './focusRequest'
import {useBatchesList} from './batchesList'

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = useBatchesList()
const {filter, rows, lines, selectedId, selected, violationsView, dateFromInvalid, dateToInvalid, accountInvalid, analyticSetInvalid} = list

// Редактор открыт: null - закрыт, {batch: undefined} - новая операция; savedId - операция, сохраненная в редакторе
const editor = ref<{ batch?: Batch; savedId?: string } | null>(null)
const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))
// Счета фильтра: значение - полный код счета (как в фильтре списка); виртуальные тоже - по ним есть проводки
const accountFilterOptions = computed(() => list.options.value.map((o) => ({value: o.code, level: o.level, label: o.code, detail: o.name})))
const analyticSetFilterOptions = computed(() => analyticSetChoices(list.analyticSetOpts.value))
// Кнопка "..." фильтра: окно справочника наборов аналитик в режиме выбора
const browse = useBrowse()
const browseAnalyticSet = (): Promise<void> =>
  browse('analyticSets', list.loadAnalyticSets, (id) => (filter.analyticSet = list.analyticSetOpts.value.find((o) => o.id === id)?.code ?? ''))
const browseAccount = (): Promise<void> =>
  browse('accounts', list.loadAccounts, (id) => (filter.account = list.options.value.find((o) => o.id === id)?.code ?? ''))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  NUMBER_COLUMN,
  {key: 'date_time', defaultWidth: 180, minWidth: 40},
  {key: 'operation', defaultWidth: 220, minWidth: 40},
  {key: 'debit', defaultWidth: 160, minWidth: 40},
  {key: 'credit', defaultWidth: 160, minWidth: 40},
  {key: 'status', defaultWidth: 130, minWidth: 40},
  {key: 'notes', defaultWidth: 320, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('batches', columns)

// Столбцы таблицы проводок выбранной операции
const lineColumns = [
  {key: 'account', defaultWidth: 320, minWidth: 40},
  {key: 'currency', defaultWidth: 90, minWidth: 40},
  {key: 'debit', defaultWidth: 160, minWidth: 40},
  {key: 'credit', defaultWidth: 160, minWidth: 40},
  {key: 'analyticSet', defaultWidth: 180, minWidth: 40},
  {key: 'location', defaultWidth: 180, minWidth: 40},
  {key: 'item', defaultWidth: 200, minWidth: 40},
  {key: 'qty', defaultWidth: 130, minWidth: 40},
  {key: 'lot', defaultWidth: 90, minWidth: 40},
  {key: 'notes', defaultWidth: 240, minWidth: 40},
]
const lineCols = useColumnWidths('batches_lines', lineColumns)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

const canOpen = computed(() => !!selected.value)
// Автоматические операции (is_auto) нельзя менять, проводить, снимать с проведения и удалять: они открываются только для просмотра
const canDelete = computed(() => !!selected.value && !selected.value.posted && !selected.value.is_auto)
const canPost = canDelete
const canUnpost = computed(() => !!selected.value?.posted && !selected.value.is_auto)

const openNew = (): void => {
  editor.value = {}
}
const openEdit = (): void => {
  if (selected.value) editor.value = {batch: selected.value}
}

// Горячие клавиши работают, пока вкладка показана и поверх нет диалогов
const dialogOpen = (): boolean =>
  !!editor.value || !!violationsView.value || dialogs.anyOpen()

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
  if (e.key === 'F8') {
    e.preventDefault()
    void removeSelected()
  } else if (e.key === 'F6') {
    e.preventDefault()
    if (!canOpen.value) return
    void duplicateSelected()
  } else if (e.key === 'F2') {
    e.preventDefault()
    openNew()
  } else if (e.key === 'F7') {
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

// После закрытия редактора список перечитывается, выбирается последняя сохраненная операция, фокус возвращается к таблице
function closeEditor(): void {
  const id = editor.value?.savedId ?? editor.value?.batch?.id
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

// Курсы и валюты влияют на проведение и символы: после закрытия их окон данные перечитываются
for (const open of [dialogs.ratesOpen, dialogs.currenciesOpen, dialogs.analyticSetsOpen]) {
  watch(open, (isOpen) => {
    if (!isOpen) void list.refresh()
  })
}

// Запрос из другой вкладки (кнопка "Перейти" документа): операция выбирается, а если ее скрывает фильтр - фильтр сбрасывается.
// Пока вкладка загружается, запрос ждет конца init
let ready = false
async function applyFocusRequest(): Promise<void> {
  const id = takeBatchFocusRequest()
  if (id === undefined) return
  await list.focusBatch(id)
  focusTable()
}
watch(batchFocusRequest, (req) => {
  if (req && ready) void applyFocusRequest()
})

// Вкладка создается при каждой активации: данные загружаются заново
onMounted(async () => {
  window.addEventListener('keydown', onWindowKeydown)
  tableEl.value?.focus()
  await list.init()
  ready = true
  await applyFocusRequest()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="doc-list batches">
    <DocSplit table="batches.split" :selected-id="selected?.id ?? ''">
      <template #top>
        <div class="filter">
          <NumberFilter v-model="filter.number"/>
          <label>
            <span>{{ t('batches.filter.date_from') }}</span>
            <DateTimeField deferred v-model="filter.dateFrom" :invalid="dateFromInvalid" :title="dateFromInvalid ? dateHint : undefined"/>
          </label>
          <label>
            <span>{{ t('batches.filter.date_to') }}</span>
            <DateTimeField deferred v-model="filter.dateTo" :invalid="dateToInvalid" :title="dateToInvalid ? dateHint : undefined"/>
          </label>
          <label class="account">
            <span>{{ t('batches.filter.account') }}</span>
            <PickerSelect v-model="filter.account" state-key="account" :options="accountFilterOptions" :empty-label="t('filter.all.accounts')" browsable :invalid="accountInvalid"
                          data-test="account-filter" @browse="browseAccount"/>
          </label>
          <label class="analyticSet">
            <span>{{ t('batches.filter.analytic_set') }}</span>
            <PickerSelect v-model="filter.analyticSet" state-key="analyticSet" :options="analyticSetFilterOptions" :empty-label="t('filter.all.analytic_sets')" browsable :invalid="analyticSetInvalid"
                          data-test="analytic-set-filter" @browse="browseAnalyticSet"/>
          </label>
          <OperationFilter v-model="filter.operationIds" :operations="list.operations.value" data-test="operation-filter"/>
          <label class="posted">
            <span>{{ t('batches.filter.posted') }}</span>
            <select v-model.number="filter.posted" data-test="posted-filter">
              <option :value="PostedFilter.POSTED_FILTER_UNSPECIFIED">{{ t('batches.filter.posted_any') }}</option>
              <option :value="PostedFilter.POSTED_FILTER_YES">{{ t('batches.filter.posted_yes') }}</option>
              <option :value="PostedFilter.POSTED_FILTER_NO">{{ t('batches.filter.posted_no') }}</option>
            </select>
          </label>
        </div>
        <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>
        <p v-else-if="accountInvalid" class="filter-error" role="alert">{{ t('batches.filter.account_invalid') }}</p>

        <p v-if="analyticSetInvalid" class="filter-error" role="alert">{{ t('batches.filter.analytic_set_invalid') }}</p>

        <div class="bar">
          <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.gl_new', 'F2')" @click="openNew">{{ t('batches.button.new') }}</button>
          <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.gl_edit', 'F7')" :disabled="!canOpen" @click="openEdit">{{ t('batches.button.open') }}</button>
          <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.gl_delete', 'F8')" :disabled="!canDelete" @click="removeSelected">{{ t('batches.button.delete') }}</button>
          <button type="button" class="btn" data-test="duplicate" :title="hotkeyHint(t, 'toolbar.hint.duplicate', 'F6')" :disabled="!canOpen" @click="duplicateSelected">{{ t('doc.duplicate') }}</button>
          <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.post', 'F9')" :disabled="!canPost" @click="list.post()">{{ t('batches.button.post') }}</button>
          <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.unpost', 'Shift+F9')" :disabled="!canUnpost" @click="list.unpost()">{{ t('batches.button.unpost') }}</button>
          <button type="button" class="btn" :disabled="list.loading.value" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" @click="list.refresh()">{{ t('batches.button.refresh') }}</button>
        </div>

        <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
          <table :style="tableStyle">
            <colgroup>
              <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
            </colgroup>
            <thead>
            <tr>
              <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="resizerProps('number')"/></th>
              <th class="resizable">{{ t('batches.column.date_time') }}<span class="col-resizer" v-bind="resizerProps('date_time')"/></th>
              <th class="resizable">{{ t('batches.column.operation') }}<span class="col-resizer" v-bind="resizerProps('operation')"/></th>
              <th class="resizable num">{{ t('batches.column.debit') }}<span class="col-resizer" v-bind="resizerProps('debit')"/></th>
              <th class="resizable num">{{ t('batches.column.credit') }}<span class="col-resizer" v-bind="resizerProps('credit')"/></th>
              <th class="resizable">{{ t('batches.column.status') }}<span class="col-resizer" v-bind="resizerProps('status')"/></th>
              <th class="resizable">{{ t('batches.column.notes') }}<span class="col-resizer" v-bind="resizerProps('notes')"/></th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="row in rows" :key="row.id" class="batch" :class="{selected: row.id === selectedId}" :aria-selected="row.id === selectedId"
                @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
              <td>{{ row.id }}</td>
              <td>{{ row.dateTime }}</td>
              <td>{{ row.operation }}</td>
              <td class="num">{{ row.debit }}</td>
              <td class="num">{{ row.credit }}</td>
              <td>{{ t(row.posted ? 'batches.posted' : 'batches.not_posted') }}</td>
              <td>{{ row.notes }}</td>
            </tr>
            <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
              <td :colspan="columns.length">{{ t('batches.empty') }}</td>
            </tr>
            </tbody>
          </table>
        </div>
      </template>

      <template #lines>
        <div class="table-wrap" tabindex="0" data-test="lines-table" @keydown.enter.exact.prevent="openEdit">
          <table :style="lineCols.tableStyle.value">
            <colgroup>
              <col v-for="c in lineColumns" :key="c.key" :style="lineCols.colStyle(c.key)">
            </colgroup>
            <thead>
            <tr>
              <th class="resizable">{{ t('batches.column.account') }}<span class="col-resizer" v-bind="lineCols.resizerProps('account')"/></th>
              <th class="resizable">{{ t('batches.column.currency') }}<span class="col-resizer" v-bind="lineCols.resizerProps('currency')"/></th>
              <th class="resizable num">{{ t('batches.column.debit') }}<span class="col-resizer" v-bind="lineCols.resizerProps('debit')"/></th>
              <th class="resizable num">{{ t('batches.column.credit') }}<span class="col-resizer" v-bind="lineCols.resizerProps('credit')"/></th>
              <th class="resizable">{{ t('batches.column.analytic_set') }}<span class="col-resizer" v-bind="lineCols.resizerProps('analyticSet')"/></th>
              <th class="resizable">{{ t('batches.column.location') }}<span class="col-resizer" v-bind="lineCols.resizerProps('location')"/></th>
              <th class="resizable">{{ t('batches.column.item') }}<span class="col-resizer" v-bind="lineCols.resizerProps('item')"/></th>
              <th class="resizable num">{{ t('batches.column.qty') }}<span class="col-resizer" v-bind="lineCols.resizerProps('qty')"/></th>
              <th class="resizable">{{ t('batches.column.lot') }}<span class="col-resizer" v-bind="lineCols.resizerProps('lot')"/></th>
              <th class="resizable">{{ t('batches.column.notes') }}<span class="col-resizer" v-bind="lineCols.resizerProps('notes')"/></th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="line in lines" :key="line.key" class="line" @dblclick="openEdit">
              <td>{{ line.account }}</td>
              <td>{{ line.currency }}</td>
              <td class="num">{{ line.debit }}</td>
              <td class="num">{{ line.credit }}</td>
              <td>{{ line.analyticSet }}</td>
              <td>{{ line.location }}</td>
              <td>{{ line.item }}</td>
              <td class="num">{{ line.qty }}</td>
              <td data-test="lot">{{ line.lot }}</td>
              <td>{{ line.note }}</td>
            </tr>
            <tr v-if="lines.length === 0" class="empty">
              <td :colspan="lineColumns.length">{{ t('doc.lines.empty') }}</td>
            </tr>
            </tbody>
          </table>
        </div>
      </template>
    </DocSplit>

    <BatchEditDialog v-if="editor" :batch="editor.batch" :accounts="list.accounts.value" :analyticSets="list.analyticSets.value" :reload-analytic-sets="list.loadAnalyticSets" :reload-accounts="list.loadAccounts" @close="closeEditor" @saved="onEditorSaved"/>
    <BatchViolationsDialog v-if="violationsView" :title="violationsView.title" :lines="violationsView.lines" @close="list.closeViolations()"/>
  </div>
</template>

<style scoped src="../docform/docList.css"></style>

<style scoped>
.filter .account { min-width: 280px; }
.filter .analyticSet { min-width: 240px; }
</style>
