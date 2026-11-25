<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {PostedFilter} from '@/api/gen/batch'
import type {PurchTable} from '@/api/gen/purch'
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
import {purchNewRequest} from './newRequest'
import {usePurchList} from './purchList'
import PurchEditDialog from './PurchEditDialog.vue'

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = usePurchList()
const {filter, treeRows, selectedId, selected, violationsView, dateFromInvalid, dateToInvalid} = list
const cmd = useCommands()
const browse = useBrowse()

// Редактор открыт: null - закрыт, {purch: undefined} - новая закупка; savedId - закупка, сохраненная в редакторе
const editor = ref<{ purch?: PurchTable; savedId?: string } | null>(null)

const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))
const anyLabel = computed(() => t('purch.filter.any'))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  NUMBER_COLUMN,
  {key: 'date_time', defaultWidth: 180, minWidth: 40},
  {key: 'counterparty', defaultWidth: 200, minWidth: 40},
  {key: 'location', defaultWidth: 160, minWidth: 40},
  {key: 'account', defaultWidth: 240, minWidth: 40},
  {key: 'amount', defaultWidth: 160, minWidth: 40},
  {key: 'status', defaultWidth: 130, minWidth: 40},
  {key: 'note', defaultWidth: 240, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('purch', columns)

const INDENT_PX = 16
const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

// Открыть можно любую закупку (разнесенную - только для просмотра); удалить и разнести - только неразнесенную, отменить разноску - только разнесенную
const canEdit = computed(() => !!selected.value)
const canDelete = computed(() => !!selected.value && !selected.value.posted)
const canPost = canDelete
const canUnpost = computed(() => !!selected.value?.posted)

const openNew = (): void => {
  editor.value = {}
}
const openEdit = (): void => {
  const p = selected.value
  if (p) editor.value = {purch: p}
}

// Команда создания (из меню, панели или кнопки вкладки) прислала запрос: редактор открывается
watch(purchNewRequest, (req) => {
  if (!req) return
  purchNewRequest.value = null
  if (!editor.value) openNew()
}, {immediate: true})

// Ввод текста: клавиша Delete там стирает символы, а не удаляет закупку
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
    void cmd['purch.new'].run()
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

// После закрытия редактора список перечитывается, выбирается последняя сохраненная закупка, фокус возвращается к таблице
function closeEditor(): void {
  const id = editor.value?.savedId ?? editor.value?.purch?.id
  editor.value = null
  void list.refresh(id)
  focusTable()
}

// Кнопки "..." у фильтров: окно справочника в режиме выбора
const browseCounterparty = (): Promise<void> => browse('counterparties', list.loadReferences, (id) => (filter.counterparty = id))
const browseLocation = (): Promise<void> => browse('locations', list.loadReferences, (id) => (filter.location = id))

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
  <div class="purch">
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
        <span>{{ t('purch.filter.counterparty') }}</span>
        <PickerSelect v-model="filter.counterparty" state-key="counterparty" :options="list.counterpartyChoices.value" :empty-label="anyLabel" browsable
                      :aria-label="t('purch.filter.counterparty')" data-test="counterparty-filter" @browse="browseCounterparty"/>
      </div>
      <div class="field">
        <span>{{ t('purch.filter.location') }}</span>
        <PickerSelect v-model="filter.location" state-key="location" :options="list.locationChoices.value" :empty-label="anyLabel" browsable
                      :aria-label="t('purch.filter.location')" data-test="location-filter" @browse="browseLocation"/>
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
      <button type="button" class="btn" data-test="new" :disabled="!cmd['purch.new'].enabled.value" :title="`${t('purch.button.new')} (Insert)`" @click="cmd['purch.new'].run()">{{ t('purch.button.new') }} (Insert)</button>
      <button type="button" class="btn" data-test="edit" :title="`${t('purch.button.edit')} (F2)`" :disabled="!canEdit" @click="openEdit">{{ t('purch.button.edit') }} (F2)</button>
      <button type="button" class="btn" data-test="delete" :title="`${t('purch.button.delete')} (Del)`" :disabled="!canDelete" @click="removeSelected">{{ t('purch.button.delete') }} (Del)</button>
      <button type="button" class="btn" data-test="duplicate" :title="t('doc.duplicate_hint')" :disabled="!canEdit" @click="duplicateSelected">{{ t('doc.duplicate') }}</button>
      <button type="button" class="btn" data-test="post" :title="`${t('purch.button.post')} (F9)`" :disabled="!canPost" @click="list.post()">{{ t('purch.button.post') }} (F9)</button>
      <button type="button" class="btn" data-test="unpost" :title="`${t('purch.button.unpost')} (Shift+F9)`" :disabled="!canUnpost" @click="list.unpost()">{{ t('purch.button.unpost') }} (Shift+F9)</button>
      <GlEntriesButton data-test="entries" :batch-id="selected?.ledger_batch_id ?? ''" :posted="canUnpost"/>
      <button type="button" class="btn" data-test="refresh" :disabled="list.loading.value" :title="`${t('purch.button.refresh')} (F5)`" @click="list.refresh()">{{ t('purch.button.refresh') }} (F5)</button>
    </div>

    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="resizerProps('number')"/></th>
          <th class="resizable">{{ t('purch.column.date_time') }}<span class="col-resizer" v-bind="resizerProps('date_time')"/></th>
          <th class="resizable">{{ t('purch.column.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
          <th class="resizable">{{ t('purch.column.location') }}<span class="col-resizer" v-bind="resizerProps('location')"/></th>
          <th class="resizable">{{ t('purch.column.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
          <th class="resizable num">{{ t('purch.column.amount') }}<span class="col-resizer" v-bind="resizerProps('amount')"/></th>
          <th class="resizable">{{ t('purch.column.status') }}<span class="col-resizer" v-bind="resizerProps('status')"/></th>
          <th class="resizable">{{ t('doc.note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
        </tr>
        </thead>
        <tbody>
        <template v-for="row in treeRows" :key="row.key">
          <tr v-if="row.kind === 'purch'" class="purch-row" :class="{selected: row.id === selectedId}" :aria-selected="row.id === selectedId"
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
            <td>{{ row.counterparty }}</td>
            <td>{{ row.location }}</td>
            <td>{{ row.account }}</td>
            <td class="num">{{ row.amount }}</td>
            <td>{{ row.posted ? t('purch.status.posted') : t('purch.status.not_posted') }}</td>
            <td>{{ row.note }}</td>
          </tr>
          <tr v-else class="line" @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
            <td/>
            <td><span :style="{paddingLeft: `${INDENT_PX}px`}">{{ row.item }}</span></td>
            <td class="num">{{ row.qty }}</td>
            <td/>
            <td>{{ row.account }}</td>
            <td class="num">{{ row.amount }}</td>
            <td/>
            <td/>
          </tr>
        </template>
        <tr v-if="treeRows.length === 0 && list.loaded.value" class="empty">
          <td :colspan="columns.length">{{ t('purch.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <PurchEditDialog v-if="editor" :purch="editor.purch" @close="closeEditor" @saved="onEditorSaved"/>
    <BatchViolationsDialog v-if="violationsView" :title="violationsView.title" :lines="violationsView.lines" @close="list.closeViolations()"/>
  </div>
</template>

<style scoped>
.purch { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; gap: 12px; }
.filter > label, .filter > .field { display: flex; flex-direction: column; gap: 2px; }
.filter > .field { min-width: 200px; }
.filter input.invalid { border-color: var(--danger); }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; min-width: 100%; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
