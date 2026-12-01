<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {ItemLot} from '@/api/gen/itemlot'
import {openBatch} from '@/batches/openTab'
import {useBrowse} from '@/catalog/browse'
import OperationFilter from '@/components/OperationFilter.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import ItemLotCreateDialog from './ItemLotCreateDialog.vue'
import ItemLotEntriesDialog from './ItemLotEntriesDialog.vue'
import {type ItemLotRow, useItemLotsList} from './itemLotsList'

// Партии FIFO-номенклатуры: фильтр по номенклатуре и типам операций-источников, проводки партии, переход к операции,
// создавшей партию, явное создание партии для непроведенной ручной операции и удаление неиспользованной партии
const {t} = useI18n()
const dialogs = useDialogs()
const list = useItemLotsList()
const {filter, rows, selected, selectedId} = list

// Окно проводок партии: null - закрыто
const entriesOf = ref<ItemLotRow | null>(null)
// Окно создания партии
const creating = ref(false)

// Кнопка "..." фильтра: окно справочника номенклатуры в режиме выбора
const browse = useBrowse()
const browseItem = (): Promise<void> => browse('items', list.loadItems, (id) => (filter.itemId = id))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'id', defaultWidth: 80, minWidth: 40},
  {key: 'date', defaultWidth: 150, minWidth: 40},
  {key: 'item', defaultWidth: 260, minWidth: 40},
  {key: 'operation', defaultWidth: 180, minWidth: 40},
  {key: 'batch', defaultWidth: 90, minWidth: 40},
  {key: 'batch_date', defaultWidth: 150, minWidth: 40},
  {key: 'notes', defaultWidth: 240, minWidth: 40},
  {key: 'posted', defaultWidth: 110, minWidth: 40},
  {key: 'qty', defaultWidth: 140, minWidth: 40},
  {key: 'amount', defaultWidth: 150, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('item_lots', columns)

const tableEl = ref<HTMLElement | null>(null)
const canOpen = computed(() => !!selected.value)
// Удалить можно партию непроведенной операции (используется ли она, проверяет backend)
const canDelete = computed(() => !!selected.value && !selected.value.posted)

async function onCreated(lot: ItemLot): Promise<void> {
  creating.value = false
  await list.refresh()
  list.select(lot.id)
  void nextTick(() => tableEl.value?.focus())
}

function closeCreate(): void {
  creating.value = false
  void nextTick(() => tableEl.value?.focus())
}

function openEntries(): void {
  if (selected.value) entriesOf.value = selected.value
}

function openSource(): void {
  if (selected.value) openBatch(selected.value.batchId)
}

function closeEntries(): void {
  entriesOf.value = null
  void nextTick(() => tableEl.value?.focus())
}

// F5 работает, пока вкладка показана и поверх нет диалогов
function onWindowKeydown(e: KeyboardEvent): void {
  if (entriesOf.value || creating.value || dialogs.anyOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'F5') {
    e.preventDefault()
    void list.refresh()
  }
}

// Enter по строке открывает проводки партии; стрелки, Home и End выбирают строку
function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    openEntries()
  } else if (list.onKey(e.key)) {
    e.preventDefault()
  }
}

// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Вкладка создается при каждой активации: данные загружаются заново
onMounted(async () => {
  window.addEventListener('keydown', onWindowKeydown)
  tableEl.value?.focus()
  await list.init()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="lots">
    <div class="filter">
      <label class="item">
        <span>{{ t('item_lots.filter.item') }}</span>
        <PickerSelect v-model="filter.itemId" state-key="item" :options="list.itemOptions.value" :empty-label="t('filter.all.items')" browsable
                      data-test="item-filter" @browse="browseItem"/>
      </label>
      <OperationFilter v-model="filter.operationIds" :operations="list.operations.value" data-test="operation-filter"/>
    </div>

    <div class="bar">
      <button type="button" class="btn" data-test="entries" :title="t('item_lots.entries_hint')" :disabled="!canOpen" @click="openEntries">{{ t('doc.entries') }}</button>
      <button type="button" class="btn" data-test="source" :title="t('item_lots.button.source_hint')" :disabled="!canOpen" @click="openSource">{{ t('item_lots.button.source') }}</button>
      <button type="button" class="btn" data-test="create" :title="t('item_lots.button.create_hint')" @click="creating = true">{{ t('item_lots.button.create') }}</button>
      <button type="button" class="btn" data-test="delete" :title="t('item_lots.button.delete_hint')" :disabled="!canDelete" @click="list.removeSelected()">{{ t('item_lots.button.delete') }}</button>
      <button type="button" class="btn" data-test="refresh" :disabled="list.loading.value" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" @click="list.refresh()">{{ t('item_lots.button.refresh') }}</button>
    </div>

    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable num">{{ t('item_lots.column.id') }}<span class="col-resizer" v-bind="resizerProps('id')"/></th>
          <th class="resizable">{{ t('item_lots.column.date') }}<span class="col-resizer" v-bind="resizerProps('date')"/></th>
          <th class="resizable">{{ t('item_lots.column.item') }}<span class="col-resizer" v-bind="resizerProps('item')"/></th>
          <th class="resizable">{{ t('item_lots.column.operation') }}<span class="col-resizer" v-bind="resizerProps('operation')"/></th>
          <th class="resizable num">{{ t('item_lots.column.batch') }}<span class="col-resizer" v-bind="resizerProps('batch')"/></th>
          <th class="resizable">{{ t('item_lots.column.batch_date') }}<span class="col-resizer" v-bind="resizerProps('batch_date')"/></th>
          <th class="resizable">{{ t('item_lots.column.notes') }}<span class="col-resizer" v-bind="resizerProps('notes')"/></th>
          <th class="resizable">{{ t('item_lots.column.posted') }}<span class="col-resizer" v-bind="resizerProps('posted')"/></th>
          <th class="resizable num">{{ t('item_lots.column.qty') }}<span class="col-resizer" v-bind="resizerProps('qty')"/></th>
          <th class="resizable num">{{ t('item_lots.column.amount') }}<span class="col-resizer" v-bind="resizerProps('amount')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="r in rows" :key="r.id" :class="{selected: r.id === selectedId}" :aria-selected="r.id === selectedId"
            @click="list.select(r.id)" @dblclick="list.select(r.id); openEntries()">
          <td class="num">{{ r.id }}</td>
          <td>{{ r.date }}</td>
          <td>{{ r.item }}</td>
          <td>{{ r.operation }}</td>
          <td class="num">{{ r.batchId }}</td>
          <td>{{ r.batchDate }}</td>
          <td>{{ r.batchNotes }}</td>
          <td>{{ t(r.posted ? 'batches.posted' : 'batches.not_posted') }}</td>
          <td class="num">{{ r.quantity }}</td>
          <td class="num">{{ r.amount }}</td>
        </tr>
        <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
          <td :colspan="columns.length">{{ t('item_lots.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <ItemLotCreateDialog v-if="creating" :items="list.fifoItemOptions.value" :item-id="filter.itemId" @created="onCreated" @close="closeCreate"/>
    <ItemLotEntriesDialog v-if="entriesOf" :lot-id="entriesOf.id" :unit="entriesOf.unit" @close="closeEntries"/>
  </div>
</template>

<style scoped>
.lots { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; gap: 12px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter .item { min-width: 320px; }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
