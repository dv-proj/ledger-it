<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {AccountMovement} from '@/api/gen/account_movement'
import {PostedFilter} from '@/api/gen/batch'
import BatchViolationsDialog from '@/batches/BatchViolationsDialog.vue'
import GlEntriesButton from '@/batches/GlEntriesButton.vue'
import {useBrowse} from '@/catalog/browse'
import {useCommands} from '@/commands'
import DateTimeField from '@/components/DateTimeField.vue'
import NumberFilter from '@/components/NumberFilter.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {NUMBER_COLUMN} from '@/table/docColumns'
import {useColumnWidths} from '@/table/useColumnWidths'
import AccountMovementEditDialog from './AccountMovementEditDialog.vue'
import {type MovementCopy, useMovementList} from './movementList'
import {movementNewRequest} from './newRequest'

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = useMovementList()
const {filter, rows, selectedId, selected, violationsView, dateFromInvalid, dateToInvalid} = list
const cmd = useCommands()
const browse = useBrowse()

// Редактор открыт: null - закрыт, {} - новый документ, copy - новый документ-копия; savedId - документ, сохраненный в редакторе
const editor = ref<{ doc?: AccountMovement; copy?: MovementCopy; savedId?: string } | null>(null)

const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))
const anyLabel = computed(() => t('account_movement.filter.any'))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  NUMBER_COLUMN,
  {key: 'date_time', defaultWidth: 160, minWidth: 40},
  {key: 'account', defaultWidth: 240, minWidth: 40},
  {key: 'currency', defaultWidth: 70, minWidth: 40},
  {key: 'expense', defaultWidth: 140, minWidth: 40},
  {key: 'income', defaultWidth: 140, minWidth: 40},
  {key: 'saldo', defaultWidth: 140, minWidth: 40},
  {key: 'status', defaultWidth: 120, minWidth: 40},
  {key: 'note', defaultWidth: 240, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('account_movement', columns)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

// Открыть можно любой документ (разнесенный - только для просмотра); удалить и разнести - только неразнесенный, отменить разноску - только разнесенный
const canEdit = computed(() => !!selected.value)
const canDelete = computed(() => !!selected.value && !selected.value.posted)
const canPost = canDelete
const canUnpost = computed(() => !!selected.value?.posted)

const openNew = (): void => {
  editor.value = {}
}
const openEdit = (): void => {
  const d = selected.value
  if (d) editor.value = {doc: d}
}
// «Дублировать»: диалог создания, заполненный полями выбранного документа, с текущим моментом; сохраняет пользователь
const openDuplicate = (): void => {
  const copy = list.duplicateSource()
  if (copy) editor.value = {copy}
}

// Команда создания (из меню, панели или кнопки вкладки) прислала запрос: редактор открывается
watch(movementNewRequest, (req) => {
  if (!req) return
  movementNewRequest.value = null
  if (!editor.value) openNew()
}, {immediate: true})

// Горячие клавиши работают, пока вкладка показана и поверх нет диалогов
const dialogOpen = (): boolean => !!editor.value || !!violationsView.value || dialogs.anyOpen()

async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}

function onWindowKeydown(e: KeyboardEvent): void {
  if (dialogOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'F8') {
    e.preventDefault()
    void removeSelected()
  } else if (e.key === 'F6') {
    e.preventDefault()
    openDuplicate()
  } else if (e.key === 'F2') {
    e.preventDefault()
    void cmd['accountMovement.new'].run()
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

// После закрытия редактора список перечитывается, выбирается последний сохраненный документ, фокус возвращается к таблице
function closeEditor(): void {
  const id = editor.value?.savedId ?? editor.value?.doc?.id
  editor.value = null
  void list.refresh(id)
  focusTable()
}

// Кнопка "..." у фильтра счета: окно справочника в режиме выбора
const browseAccount = (): Promise<void> => browse('accounts', list.loadReferences, (id) => (filter.account = id))

// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Справочники влияют на подписи: после закрытия их окон данные перечитываются
for (const open of [dialogs.currenciesOpen, dialogs.counterpartiesOpen]) {
  watch(open, (isOpen) => {
    if (!isOpen) {
      void list.refresh()
      void list.loadReferences()
    }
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
  <div class="movement">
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
      <div class="field">
        <span>{{ t('account_movement.filter.account') }}</span>
        <PickerSelect v-model="filter.account" state-key="account" :options="list.accountChoices.value" :empty-label="anyLabel" browsable
                      :aria-label="t('account_movement.filter.account')" data-test="account-filter" @browse="browseAccount"/>
      </div>
      <label>
        <span>{{ t('batches.filter.posted') }}</span>
        <select v-model.number="filter.posted" data-test="posted-filter">
          <option :value="PostedFilter.POSTED_FILTER_UNSPECIFIED">{{ t('batches.filter.posted_any') }}</option>
          <option :value="PostedFilter.POSTED_FILTER_YES">{{ t('batches.filter.posted_yes') }}</option>
          <option :value="PostedFilter.POSTED_FILTER_NO">{{ t('batches.filter.posted_no') }}</option>
        </select>
      </label>
    </div>
    <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>

    <div class="bar">
      <button type="button" class="btn" data-test="new" :disabled="!cmd['accountMovement.new'].enabled.value" :title="`${t('account_movement.button.new')} (F2)`"
              @click="cmd['accountMovement.new'].run()">{{ t('account_movement.button.new') }} (F2)</button>
      <button type="button" class="btn" data-test="edit" :title="`${t('account_movement.button.edit')} (F7)`" :disabled="!canEdit" @click="openEdit">{{ t('account_movement.button.edit') }} (F7)</button>
      <button type="button" class="btn" data-test="delete" :title="`${t('account_movement.button.delete')} (F8)`" :disabled="!canDelete" @click="removeSelected">{{ t('account_movement.button.delete') }} (F8)</button>
      <button type="button" class="btn" data-test="duplicate" :title="`${t('account_movement.button.duplicate_hint')} (F6)`" :disabled="!canEdit" @click="openDuplicate">{{ t('doc.duplicate') }}</button>
      <button type="button" class="btn" data-test="post" :title="`${t('account_movement.button.post')} (F9)`" :disabled="!canPost" @click="list.post()">{{ t('account_movement.button.post') }} (F9)</button>
      <button type="button" class="btn" data-test="unpost" :title="`${t('account_movement.button.unpost')} (Shift+F9)`" :disabled="!canUnpost" @click="list.unpost()">{{ t('account_movement.button.unpost') }} (Shift+F9)</button>
      <GlEntriesButton data-test="entries" :batch-id="selected?.ledger_batch_id ?? ''" :posted="canUnpost"/>
      <button type="button" class="btn" data-test="refresh" :disabled="list.loading.value" :title="`${t('account_movement.button.refresh')} (F5)`" @click="list.refresh()">{{ t('account_movement.button.refresh') }} (F5)</button>
    </div>

    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="resizerProps('number')"/></th>
          <th class="resizable">{{ t('account_movement.column.date_time') }}<span class="col-resizer" v-bind="resizerProps('date_time')"/></th>
          <th class="resizable">{{ t('account_movement.column.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
          <th class="resizable">{{ t('account_movement.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
          <th class="resizable num">{{ t('account_movement.column.expense') }}<span class="col-resizer" v-bind="resizerProps('expense')"/></th>
          <th class="resizable num">{{ t('account_movement.column.income') }}<span class="col-resizer" v-bind="resizerProps('income')"/></th>
          <th class="resizable num">{{ t('account_movement.column.saldo') }}<span class="col-resizer" v-bind="resizerProps('saldo')"/></th>
          <th class="resizable">{{ t('account_movement.column.status') }}<span class="col-resizer" v-bind="resizerProps('status')"/></th>
          <th class="resizable">{{ t('doc.note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="row in rows" :key="row.id" class="doc-row" :class="{selected: row.id === selectedId}" :aria-selected="row.id === selectedId"
            @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
          <td>{{ row.id }}</td>
          <td>{{ row.dateTime }}</td>
          <td>{{ row.account }}</td>
          <td>{{ row.currency }}</td>
          <td class="num">{{ row.expense }}</td>
          <td class="num">{{ row.income }}</td>
          <td class="num">{{ row.saldo }}</td>
          <td>{{ row.posted ? t('account_movement.status.posted') : t('account_movement.status.not_posted') }}</td>
          <td>{{ row.note }}</td>
        </tr>
        <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
          <td :colspan="columns.length">{{ t('account_movement.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <AccountMovementEditDialog v-if="editor" :doc="editor.doc" :copy="editor.copy" @close="closeEditor" @saved="onEditorSaved"/>
    <BatchViolationsDialog v-if="violationsView" :title="violationsView.title" :lines="violationsView.lines" @close="list.closeViolations()"/>
  </div>
</template>

<style scoped>
.movement { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; gap: 12px; }
.filter > label, .filter > .field { display: flex; flex-direction: column; gap: 2px; }
.filter > .field { min-width: 240px; }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
