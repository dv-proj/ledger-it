<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onMounted, ref, watch} from 'vue'
import type {Unit} from '@/api/gen/unit'
import {usePick} from '@/catalog/usePick'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import FilterInput from '@/catalog/FilterInput.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import UnitEditDialog from './UnitEditDialog.vue'
import {useUnitList} from './unitList'

// pickMode - окно открыто для выбора записи (см. catalog/usePick.ts); выбранный id уходит в pick
const props = defineProps<{ pickMode?: boolean; asTab?: boolean }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const list = useUnitList()
const {rows, selectedId, selected} = list

// Редактор открыт: null - закрыт, {unit: undefined} - новая единица измерения
const editor = ref<{ unit?: Unit } | null>(null)

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'code', defaultWidth: 120, minWidth: 40},
  {key: 'name', defaultWidth: 280, minWidth: 40},
  {key: 'denom', defaultWidth: 110, minWidth: 40},
  {key: 'used', defaultWidth: 80, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('units', columns)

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
  if (selected.value) editor.value = {unit: selected.value}
}
const {picking, chooseSelected, activate} = usePick(() => props.pickMode, () => selectedId.value, (id) => emit('pick', id), openEdit)

async function onSaved(id: string): Promise<void> {
  editor.value = null
  await list.reload(id)
}

// Горячие клавиши окна: F2 - создать, F7 - изменить, F8 - удалить, F5 - обновить; Esc обрабатывает BaseDialog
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
  } else if (e.key === 'F5') {
    e.preventDefault()
    void list.reload()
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
  <CatalogFrame :title="t('dialog.units.title')" bounds-key="units" reference="units" :pick-mode="pickMode" :as-tab="asTab" :initial-focus="pickMode ? '.filter-input' : '.table-wrap'" default-width="min(620px, 70vw)" default-height="min(480px, 80vh)"
              @close="emit('close')" @keydown="onKeydown">
    <div class="units">
      <FilterInput v-model="list.filterText.value" :placeholder="t('dialog.filter.code_name')" @move="list.move" @enter="activate"/>
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('units.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('units.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable num">{{ t('units.column.denom') }}<span class="col-resizer" v-bind="resizerProps('denom')"/></th>
            <th class="resizable mark">{{ t('units.column.used') }}<span class="col-resizer" v-bind="resizerProps('used')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="u in rows" :key="u.id" :class="{selected: u.id === selectedId}" :aria-selected="u.id === selectedId"
              @click="list.select(u.id)" @dblclick="list.select(u.id); activate()">
            <td>{{ u.code }}</td>
            <td>{{ u.name }}</td>
            <td class="num">{{ u.denom }}</td>
            <td class="mark" :title="u.used ? t('units.used') : undefined" :aria-label="u.used ? t('units.used') : undefined">{{ u.used ? '✓' : '' }}</td>
          </tr>
          <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
            <td colspan="4">{{ t('units.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" @click="openNew">{{ t('units.button.new') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" :disabled="!selected" @click="openEdit">{{ t('units.button.edit') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_delete', 'F8')" :disabled="!selected" @click="removeSelected">{{ t('units.button.delete') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" :disabled="list.loading.value" @click="list.reload()">{{ t('units.button.refresh') }}</button>
      <button v-if="picking" type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t(picking ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <UnitEditDialog v-if="editor" :unit="editor.unit" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.units { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.mark { text-align: center; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
