<script setup lang="ts">
import {type Component, computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {PostedFilter} from '@/api/gen/batch'
import type {InventJournal} from '@/api/gen/invent'
import GlEntriesButton from '@/batches/GlEntriesButton.vue'
import BatchViolationsDialog from '@/batches/BatchViolationsDialog.vue'
import {useCommands} from '@/commands'
import DateTimeField from '@/components/DateTimeField.vue'
import DropdownPanel from '@/components/DropdownPanel.vue'
import NumberFilter from '@/components/NumberFilter.vue'
import OperationFilter from '@/components/OperationFilter.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {NUMBER_COLUMN} from '@/table/docColumns'
import {useColumnWidths} from '@/table/useColumnWidths'
import InventCorrectionEditDialog from './InventCorrectionEditDialog.vue'
import InventEditDialog from './InventEditDialog.vue'
import InventTransferEditDialog from './InventTransferEditDialog.vue'
import InventWriteoffEditDialog from './InventWriteoffEditDialog.vue'
import {useInventList} from './inventList'
import {inventNewRequest} from './newRequest'

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = useInventList()
const {filter, treeRows, selectedId, selected, violationsView, dateFromInvalid, dateToInvalid} = list
const cmd = useCommands()
// Команды создания документов - из общего реестра (те же, что у меню и панели инструментов)
const newCommands = [cmd['invent.new.income'], cmd['invent.new.transfer'], cmd['invent.new.writeoff'], cmd['invent.new.correction']]
const newMenu = ref<InstanceType<typeof DropdownPanel> | null>(null)
const INCOME = 'income'
const WRITEOFF = 'writeoff'
const TRANSFER = 'transfer'
const CORRECTION = 'correction'

// Редактор открыт: null - закрыт, {journal: undefined} - новый журнал операции operation; savedId - журнал, сохраненный в редакторе
const editor = ref<{ operation: string; journal?: InventJournal; savedId?: string } | null>(null)
// Редактор выбирается по операции: поступление, списание, перемещение или корректировка
const EDITORS: Record<string, Component> = {[WRITEOFF]: InventWriteoffEditDialog, [TRANSFER]: InventTransferEditDialog, [CORRECTION]: InventCorrectionEditDialog}
const editorComponent = computed(() => EDITORS[editor.value?.operation ?? ''] ?? InventEditDialog)

const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  NUMBER_COLUMN,
  {key: 'date_time', defaultWidth: 180, minWidth: 40},
  {key: 'operation', defaultWidth: 160, minWidth: 40},
  {key: 'counterparty', defaultWidth: 200, minWidth: 40},
  {key: 'location', defaultWidth: 160, minWidth: 40},
  {key: 'account', defaultWidth: 240, minWidth: 40},
  {key: 'amount', defaultWidth: 160, minWidth: 40},
  {key: 'status', defaultWidth: 130, minWidth: 40},
  {key: 'note', defaultWidth: 240, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('invent', columns)

const INDENT_PX = 16
const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

// Открыть можно любой журнал (разнесенный - только для просмотра); удалить и разнести - только неразнесенный, отменить разноску - только разнесенный
const canEdit = computed(() => !!selected.value)
const canDelete = computed(() => !!selected.value && !selected.value.posted)
const canPost = canDelete
const canUnpost = computed(() => !!selected.value?.posted)

const openNew = (operation: string): void => {
  editor.value = {operation}
}
const openEdit = (): void => {
  const j = selected.value
  if (j) editor.value = {operation: j.operation?.id || INCOME, journal: j}
}

// Команда создания (из меню, панели или кнопки вкладки) прислала запрос: редактор нужной операции открывается
watch(inventNewRequest, (req) => {
  if (!req) return
  inventNewRequest.value = null
  if (!editor.value) openNew(req.operation)
}, {immediate: true})

// Ввод текста: клавиша Delete там стирает символы, а не удаляет журнал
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
    void newMenu.value?.show()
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

// После закрытия редактора список перечитывается, выбирается последний сохраненный журнал, фокус возвращается к таблице
function closeEditor(): void {
  const id = editor.value?.savedId ?? editor.value?.journal?.id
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

// Справочники влияют на подписи: после закрытия их окон данные перечитываются
for (const open of [dialogs.currenciesOpen, dialogs.counterpartiesOpen, dialogs.locationsOpen, dialogs.itemsOpen]) {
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
  <div class="invent">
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
      <OperationFilter v-model="filter.operationIds" :operations="list.operations.value" data-test="operation-filter"/>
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
      <DropdownPanel ref="newMenu" :label="`${t('invent.button.new')} (Insert)`" data-test="new" :title="t('invent.button.new_menu')">
        <template #default="{close}">
          <button v-for="c in newCommands" :key="c.id" type="button" role="menuitem" class="menu-item" :data-test="c.id" :disabled="!c.enabled.value"
                  @click="close(); void c.run()">{{ t(c.labelKey) }}</button>
        </template>
      </DropdownPanel>
      <button type="button" class="btn" data-test="edit" :title="`${t('invent.button.edit')} (F2)`" :disabled="!canEdit" @click="openEdit">{{ t('invent.button.edit') }} (F2)</button>
      <button type="button" class="btn" data-test="delete" :title="`${t('invent.button.delete')} (Del)`" :disabled="!canDelete" @click="removeSelected">{{ t('invent.button.delete') }} (Del)</button>
      <button type="button" class="btn" data-test="duplicate" :title="t('doc.duplicate_hint')" :disabled="!canEdit" @click="duplicateSelected">{{ t('doc.duplicate') }}</button>
      <button type="button" class="btn" data-test="post" :title="`${t('invent.button.post')} (F9)`" :disabled="!canPost" @click="list.post()">{{ t('invent.button.post') }} (F9)</button>
      <button type="button" class="btn" data-test="unpost" :title="`${t('invent.button.unpost')} (Shift+F9)`" :disabled="!canUnpost" @click="list.unpost()">{{ t('invent.button.unpost') }} (Shift+F9)</button>
      <GlEntriesButton data-test="entries" :batch-id="selected?.ledger_batch_id ?? ''" :posted="canUnpost"/>
      <button type="button" class="btn" data-test="refresh" :disabled="list.loading.value" :title="`${t('invent.button.refresh')} (F5)`" @click="list.refresh()">{{ t('invent.button.refresh') }} (F5)</button>
    </div>

    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="resizerProps('number')"/></th>
          <th class="resizable">{{ t('invent.column.date_time') }}<span class="col-resizer" v-bind="resizerProps('date_time')"/></th>
          <th class="resizable">{{ t('invent.column.operation') }}<span class="col-resizer" v-bind="resizerProps('operation')"/></th>
          <th class="resizable">{{ t('invent.column.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
          <th class="resizable">{{ t('invent.column.location') }}<span class="col-resizer" v-bind="resizerProps('location')"/></th>
          <th class="resizable">{{ t('invent.column.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
          <th class="resizable num">{{ t('invent.column.amount') }}<span class="col-resizer" v-bind="resizerProps('amount')"/></th>
          <th class="resizable">{{ t('invent.column.status') }}<span class="col-resizer" v-bind="resizerProps('status')"/></th>
          <th class="resizable">{{ t('doc.note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
        </tr>
        </thead>
        <tbody>
        <template v-for="row in treeRows" :key="row.key">
          <tr v-if="row.kind === 'journal'" class="journal" :class="{selected: row.id === selectedId}" :aria-selected="row.id === selectedId"
              @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
            <td>{{ row.id }}</td>
            <td>
              <span class="code">
                <button v-if="row.expandable" type="button" class="toggle" tabindex="-1" data-test="toggle" :aria-expanded="!row.collapsed"
                        :aria-label="t(row.collapsed ? 'accounts.expand' : 'accounts.collapse')"
                        @click.stop="list.select(row.id); list.toggle(row.id)" @dblclick.stop>{{ row.collapsed ? '▸' : '▾' }}</button>
                <span v-else class="toggle"/>{{ row.dateTime }}
              </span>
            </td>
            <td>{{ row.operation }}</td>
            <td>{{ row.counterparty }}</td>
            <td>{{ row.location }}</td>
            <td>{{ row.account }}</td>
            <td class="num">{{ row.amount }}</td>
            <td>{{ row.posted ? t('invent.status.posted') : t('invent.status.not_posted') }}</td>
            <td>{{ row.note }}</td>
          </tr>
          <tr v-else class="line" @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
            <td/>
            <td><span :style="{paddingLeft: `${INDENT_PX}px`}">{{ row.item }}</span></td>
            <td class="num">{{ row.qty }}</td>
            <td/>
            <td/>
            <td>{{ row.account }}</td>
            <td class="num">{{ row.amount }}</td>
            <td/>
            <td/>
          </tr>
        </template>
        <tr v-if="treeRows.length === 0 && list.loaded.value" class="empty">
          <td :colspan="columns.length">{{ t('invent.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <component :is="editorComponent" v-if="editor" :journal="editor.journal" @close="closeEditor" @saved="onEditorSaved"/>
    <BatchViolationsDialog v-if="violationsView" :title="violationsView.title" :lines="violationsView.lines" @close="list.closeViolations()"/>
  </div>
</template>

<style scoped>
.invent { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; gap: 12px; }
.filter > label, .filter > .field { display: flex; flex-direction: column; gap: 2px; }
.filter input.invalid { border-color: var(--danger); }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; min-width: 100%; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.menu-item { padding: 3px 12px; color: inherit; font: inherit; text-align: left; background: transparent; border: none; white-space: nowrap; cursor: pointer; }
.menu-item:hover:not(:disabled), .menu-item:focus-visible { background: var(--hover); }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
