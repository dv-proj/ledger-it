<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onMounted, ref, watch} from 'vue'
import type {Analytic} from '@/api/gen/analytic'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import FilterInput from '@/catalog/FilterInput.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import AnalyticEditDialog from './AnalyticEditDialog.vue'
import {useAnalyticList} from './analyticList'

// Окно аналитик: список в порядке приоритета; создание, изменение, удаление, перемещение выше/ниже
defineProps<{ asTab?: boolean }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const list = useAnalyticList()
const {rows, selectedId, selected} = list

// Редактор открыт: null - закрыт, {analytic: undefined} - новая аналитика
const editor = ref<{ analytic?: Analytic } | null>(null)

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'code', defaultWidth: 160, minWidth: 40},
  {key: 'name', defaultWidth: 320, minWidth: 40},
  {key: 'check_hierarchy', defaultWidth: 140, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('analytics', columns)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

onMounted(() => void list.init())
watch(list.filterText, () => list.selectFirstMatch())
watch(editor, (v) => {
  if (!v) focusTable()
})

async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}

async function moveSelected(up: boolean): Promise<void> {
  if (!list.canMove(up)) return
  await list.moveSelected(up)
  focusTable()
}

const openNew = (): void => {
  editor.value = {}
}
const openEdit = (): void => {
  if (selected.value) editor.value = {analytic: selected.value}
}

async function onSaved(id: string): Promise<void> {
  editor.value = null
  await list.reload(id)
}

// Горячие клавиши окна: F2 - создать, F7 - изменить, F8 - удалить, F5 - обновить, Ctrl+Вверх/Вниз - переместить; Esc обрабатывает BaseDialog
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
  } else if (e.ctrlKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
    e.preventDefault()
    void moveSelected(e.key === 'ArrowUp')
  }
}

// Навигация и Enter работают, когда фокус на таблице
function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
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
  <CatalogFrame :title="t('dialog.analytics.title')" bounds-key="analytics" reference="analytics" :as-tab="asTab" initial-focus=".table-wrap" default-width="min(620px, 70vw)" default-height="min(480px, 80vh)"
                @close="emit('close')" @keydown="onKeydown">
    <div class="analytics">
      <FilterInput v-model="list.filterText.value" :placeholder="t('dialog.filter.code_name')" @move="list.move" @enter="openEdit"/>
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('analytics.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('analytics.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable mark" :title="t('analytics.hint.check_hierarchy')">{{ t('analytics.field.check_hierarchy') }}<span class="col-resizer" v-bind="resizerProps('check_hierarchy')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="a in rows" :key="a.id" :class="{selected: a.id === selectedId}" :aria-selected="a.id === selectedId"
              @click="list.select(a.id)" @dblclick="list.select(a.id); openEdit()">
            <td>{{ a.code }}</td>
            <td>{{ a.name }}</td>
            <td class="mark" data-test="check-hierarchy" :aria-label="a.check_hierarchy ? t('analytics.field.check_hierarchy') : undefined">{{ a.check_hierarchy ? '✓' : '' }}</td>
          </tr>
          <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
            <td colspan="3">{{ t('analytics.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" @click="openNew">{{ t('analytics.button.new') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" :disabled="!selected" @click="openEdit">{{ t('analytics.button.edit') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_delete', 'F8')" :disabled="!selected" @click="removeSelected">{{ t('analytics.button.delete') }}</button>
      <button type="button" class="btn" data-test="move-up" :title="hotkeyHint(t, 'analytics.hint.move_up', 'Ctrl+↑')" :disabled="!list.canMove(true)" @click="moveSelected(true)">{{ t('analytics.button.move_up') }}</button>
      <button type="button" class="btn" data-test="move-down" :title="hotkeyHint(t, 'analytics.hint.move_down', 'Ctrl+↓')" :disabled="!list.canMove(false)" @click="moveSelected(false)">{{ t('analytics.button.move_down') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" :disabled="list.loading.value" @click="list.reload()">{{ t('analytics.button.refresh') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <AnalyticEditDialog v-if="editor" :analytic="editor.analytic" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.analytics { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
.mark { text-align: center; }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
