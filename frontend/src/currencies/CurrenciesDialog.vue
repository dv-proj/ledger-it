<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onMounted, ref, watch} from 'vue'
import type {CurrencyRow} from '@/api/gen/currency'
import {usePick} from '@/catalog/usePick'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import FilterInput from '@/catalog/FilterInput.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import CurrencyEditDialog from './CurrencyEditDialog.vue'
import {useCurrencyList} from './currencyList'

// pickMode - окно открыто для выбора записи (см. catalog/usePick.ts); выбранный id уходит в pick
const props = defineProps<{ pickMode?: boolean; asTab?: boolean }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const list = useCurrencyList()
const {rows, selectedId, selected, selectedRow} = list

// Редактор открыт: null - закрыт, {row: undefined} - новая валюта
const editor = ref<{ row?: CurrencyRow } | null>(null)

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'code', defaultWidth: 90, minWidth: 40},
  {key: 'symbol', defaultWidth: 90, minWidth: 40},
  {key: 'name', defaultWidth: 280, minWidth: 40},
  {key: 'denom', defaultWidth: 110, minWidth: 40},
  {key: 'used', defaultWidth: 80, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('currencies', columns)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

onMounted(() => void list.init())
watch(list.filterText, () => list.selectFirstMatch())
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
  if (selectedRow.value) editor.value = {row: selectedRow.value}
}
const {picking, chooseSelected, activate} = usePick(() => props.pickMode, () => selectedId.value, (id) => emit('pick', id), openEdit)

async function onSaved(id: string): Promise<void> {
  editor.value = null
  await list.reload(id)
}

// Горячие клавиши окна: F2 - создать, F7 - изменить, F8 - удалить; Esc обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (editor.value || dialogs.confirm.value || dialogs.message.value) return
  if (e.key === 'F8') {
    e.preventDefault()
    void removeSelected()
  } else if (e.key === 'F2') {
    e.preventDefault()
    openNew()
  } else if (e.key === 'F7') {
    e.preventDefault()
    openEdit()
  }
}

// Навигация и Enter работают, когда фокус на таблице
function onTableKeydown(e: KeyboardEvent): void {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    list.move(e.key === 'ArrowDown' ? 1 : -1)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    activate()
  }
}
</script>

<template>
  <CatalogFrame :title="t('dialog.currencies.title')" bounds-key="currencies" reference="currencies" :pick-mode="pickMode" :as-tab="asTab" :initial-focus="pickMode ? '.filter-input' : '.table-wrap'" default-width="min(760px, 70vw)" default-height="min(520px, 80vh)"
              @close="emit('close')" @keydown="onKeydown">
    <div class="currencies">
      <FilterInput v-model="list.filterText.value" :placeholder="t('dialog.filter.code_name')" @move="list.move" @enter="activate"/>
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('currencies.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('currencies.column.symbol') }}<span class="col-resizer" v-bind="resizerProps('symbol')"/></th>
            <th class="resizable">{{ t('currencies.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable">{{ t('currencies.column.precision') }}<span class="col-resizer" v-bind="resizerProps('denom')"/></th>
            <th class="resizable mark">{{ t('currencies.column.used') }}<span class="col-resizer" v-bind="resizerProps('used')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="row in rows" :key="row.id" :class="{ selected: row.id === selectedId }" :aria-selected="row.id === selectedId"
              @click="list.select(row.id)" @dblclick="list.select(row.id); activate()">
            <td>{{ row.id }}</td>
            <td>{{ row.symbol }}</td>
            <td>{{ row.name }}</td>
            <td>{{ row.precision }}</td>
            <td class="mark" :title="row.used ? t('currencies.used') : undefined" :aria-label="row.used ? t('currencies.used') : undefined">{{ row.used ? '✓' : '' }}</td>
          </tr>
          <tr v-if="rows.length === 0" class="empty">
            <td colspan="5">{{ t('currencies.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" @click="openNew">{{ t('currencies.button.new') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" :disabled="!selected" @click="openEdit">{{ t('currencies.button.edit') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_delete', 'F8')" :disabled="!selected" @click="removeSelected">{{ t('currencies.button.delete') }}</button>
      <button v-if="picking" type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t(picking ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <CurrencyEditDialog v-if="editor" :row="editor.row" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.currencies { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.mark { text-align: center; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
