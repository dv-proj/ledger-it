<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, nextTick, onMounted, ref, useId, watch} from 'vue'
import type {AnalyticValue} from '@/api/gen/analytic'
import {defaultParentId} from '@/accounts/accountForm'
import {usePick} from '@/catalog/usePick'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import FilterInput from '@/catalog/FilterInput.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import AnalyticValueEditDialog from './AnalyticValueEditDialog.vue'
import {useAnalyticData} from './analyticData'
import {useAnalyticValueList} from './analyticValueList'
import {analyticChoices} from './options'

// Окно значений аналитики: дерево значений аналитики, выбранной вверху окна.
// pickMode - окно открыто для выбора значения (см. catalog/usePick.ts); analyticId - аналитика (в режиме выбора не меняется)
const props = defineProps<{ pickMode?: boolean; asTab?: boolean; analyticId?: string }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const data = useAnalyticData()
const currentAnalyticId = ref(props.analyticId ?? '')
const currentAnalytic = computed(() => data.analytics.value.find((a) => a.id === currentAnalyticId.value))
const analyticOptions = computed(() => analyticChoices(data.analytics.value))
const analyticFieldId = useId()

const list = useAnalyticValueList(currentAnalyticId)
const {rows, selectedId, selected, isCollapsed} = list

// Редактор открыт: null - закрыт; без value - новое значение с родителем по умолчанию
const editor = ref<{ value?: AnalyticValue; parentId?: string } | null>(null)

const columns = [
  {key: 'code', defaultWidth: 240, minWidth: 40},
  {key: 'name', defaultWidth: 360, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('analytic_values', columns)
const INDENT_PX = 16

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

// Аналитика по умолчанию (и после удаления выбранной) - первая по приоритету; в режиме выбора аналитика не меняется
const ensureAnalytic = (): void => {
  if (!props.pickMode && !currentAnalytic.value) currentAnalyticId.value = data.analytics.value[0]?.id ?? ''
}
let mounted = false
onMounted(async () => {
  const initial = currentAnalyticId.value
  await data.reload()
  ensureAnalytic()
  mounted = true
  // Смена аналитики сама перечитывает дерево
  if (currentAnalyticId.value === initial) await list.reload()
})
watch(currentAnalyticId, () => {
  list.filterText.value = ''
  void list.reload('')
})
watch(data.analytics, () => {
  if (mounted) ensureAnalytic()
})
watch(list.filterText, () => list.selectFirstMatch())
watch(editor, (v) => {
  if (!v) focusTable()
})
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}

const openNew = (): void => {
  if (currentAnalytic.value) editor.value = {parentId: defaultParentId(selected.value)}
}
const openEdit = (): void => {
  if (selected.value && currentAnalytic.value) editor.value = {value: selected.value}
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

function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    activate()
  } else if (list.onKey(e.key)) {
    e.preventDefault()
  }
}
</script>

<template>
  <CatalogFrame :title="t('dialog.analytic_values.title')" bounds-key="analytic_values" reference="analyticValues" :pick-mode="pickMode" :as-tab="asTab"
                :initial-focus="pickMode ? '.filter-input' : '.table-wrap'" default-width="min(720px, 70vw)" default-height="min(520px, 80vh)"
                @close="emit('close')" @keydown="onKeydown">
    <div class="analytic-values">
      <div class="analytic-row">
        <label :for="analyticFieldId">{{ t('analytic_values.field.analytic') }}</label>
        <div class="analytic-picker">
          <PickerSelect :id="analyticFieldId" v-model="currentAnalyticId" state-key="analytic" :options="analyticOptions" :disabled="pickMode" data-test="analytic"/>
        </div>
      </div>
      <FilterInput v-model="list.filterText.value" :placeholder="t('dialog.filter.code_name')" @move="(step) => list.onKey(step > 0 ? 'ArrowDown' : 'ArrowUp')" @enter="activate"/>
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('analytic_values.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('analytic_values.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="v in rows" :key="v.id" :class="{selected: v.id === selectedId}" :aria-selected="v.id === selectedId"
              @click="list.select(v.id)" @dblclick="list.select(v.id); activate()">
            <td>
              <span class="code" :style="{paddingLeft: `${v.level * INDENT_PX}px`}">
                <button v-if="v.has_children" type="button" class="toggle" tabindex="-1" :aria-expanded="!isCollapsed(v.id)"
                        :aria-label="t(isCollapsed(v.id) ? 'accounts.expand' : 'accounts.collapse')"
                        @click.stop="list.select(v.id); list.toggle(v.id)" @dblclick.stop>{{ isCollapsed(v.id) ? '▸' : '▾' }}</button>
                <span v-else class="toggle"/>{{ v.code }}
              </span>
            </td>
            <td>{{ v.name }}</td>
          </tr>
          <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
            <td colspan="2">{{ t(currentAnalytic ? 'analytic_values.empty' : 'analytic_values.no_analytic') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" :disabled="!currentAnalytic" @click="openNew">{{ t('analytic_values.button.new') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" :disabled="!selected" @click="openEdit">{{ t('analytic_values.button.edit') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_delete', 'F8')" :disabled="!selected" @click="removeSelected">{{ t('analytic_values.button.delete') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" :disabled="list.loading.value" @click="list.reload()">{{ t('analytic_values.button.refresh') }}</button>
      <button v-if="picking" type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t(picking ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <AnalyticValueEditDialog v-if="editor && currentAnalytic" :analytic="currentAnalytic" :value="editor.value" :items="list.items.value" :parent-id="editor.parentId"
                           :reload-items="() => list.reload()" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.analytic-values { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
.analytic-row { display: flex; align-items: center; gap: 8px; }
.analytic-picker { flex: 1; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
</style>
