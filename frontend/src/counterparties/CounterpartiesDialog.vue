<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onMounted, ref, watch} from 'vue'
import type {Counterparty} from '@/api/gen/counterparty'
import {defaultParentId} from '@/accounts/accountForm'
import {usePick} from '@/catalog/usePick'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import FilterInput from '@/catalog/FilterInput.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import CounterpartyEditDialog from './CounterpartyEditDialog.vue'
import {useCounterpartyList} from './counterpartyList'

// pickMode - окно открыто для выбора записи (см. catalog/usePick.ts); выбранный id уходит в pick
const props = defineProps<{ pickMode?: boolean; asTab?: boolean }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const list = useCounterpartyList()
const {rows, selectedId, selected, isCollapsed} = list

// Редактор открыт: null - закрыт; без counterparty - новый контрагент с родителем по умолчанию
const editor = ref<{ counterparty?: Counterparty; parentId?: string } | null>(null)

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'code', defaultWidth: 240, minWidth: 40},
  {key: 'name', defaultWidth: 360, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('counterparties', columns)
const INDENT_PX = 16

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

onMounted(() => void list.init())
watch(list.filterText, () => list.selectFirstMatch())
// После закрытия редактора фокус возвращается к таблице
watch(editor, (v) => {
  if (!v) focusTable()
})
// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Удаление (с подтверждением): после него фокус снова на таблице
async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}

// Родитель нового контрагента - тот же, что у выбранного; меняется в диалоге
const openNew = (): void => {
  editor.value = {parentId: defaultParentId(selected.value)}
}
const openEdit = (): void => {
  if (selected.value) editor.value = {counterparty: selected.value}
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

// Навигация, свертывание и Enter работают, когда фокус на таблице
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
  <CatalogFrame :title="t('dialog.counterparties.title')" bounds-key="counterparties" reference="counterparties" :pick-mode="pickMode" :as-tab="asTab" :initial-focus="pickMode ? '.filter-input' : '.table-wrap'" default-width="min(720px, 70vw)" default-height="min(520px, 80vh)"
              @close="emit('close')" @keydown="onKeydown">
    <div class="counterparties">
      <FilterInput v-model="list.filterText.value" :placeholder="t('dialog.filter.code_name')" @move="(step) => list.onKey(step > 0 ? 'ArrowDown' : 'ArrowUp')" @enter="activate"/>
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('counterparties.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('counterparties.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="c in rows" :key="c.id" :class="{selected: c.id === selectedId}" :aria-selected="c.id === selectedId"
              @click="list.select(c.id)" @dblclick="list.select(c.id); activate()">
            <td>
              <span class="code" :style="{paddingLeft: `${c.level * INDENT_PX}px`}">
                <button v-if="c.has_children" type="button" class="toggle" tabindex="-1" :aria-expanded="!isCollapsed(c.id)"
                        :aria-label="t(isCollapsed(c.id) ? 'accounts.expand' : 'accounts.collapse')"
                        @click.stop="list.select(c.id); list.toggle(c.id)" @dblclick.stop>{{ isCollapsed(c.id) ? '▸' : '▾' }}</button>
                <span v-else class="toggle"/>{{ c.code }}
              </span>
            </td>
            <td>{{ c.name }}</td>
          </tr>
          <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
            <td colspan="2">{{ t('counterparties.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" @click="openNew">{{ t('counterparties.button.new') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" :disabled="!selected" @click="openEdit">{{ t('counterparties.button.edit') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.ref_delete', 'F8')" :disabled="!selected" @click="removeSelected">{{ t('counterparties.button.delete') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" :disabled="list.loading.value" @click="list.reload()">{{ t('counterparties.button.refresh') }}</button>
      <button v-if="picking" type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t(picking ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <CounterpartyEditDialog v-if="editor" :counterparty="editor.counterparty" :items="list.items.value" :parent-id="editor.parentId" :reload-items="() => list.reload()" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.counterparties { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
</style>
