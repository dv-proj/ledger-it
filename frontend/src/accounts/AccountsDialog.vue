<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onMounted, ref, watch} from 'vue'
import {type Account} from '@/api/gen/account'
import {usePick} from '@/catalog/usePick'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import AccountEditDialog from './AccountEditDialog.vue'
import {defaultParentId} from './accountForm'
import {useAccountsList} from './accountsList'
import {accountCurrencyLabel} from './tree'

// Окно счетов учета в режиме выбора (кнопка "..." у полей выбора счета): Enter и двойной щелчок выбирают счет и закрывают окно.
// Здесь же можно создать (F2) и изменить (F7) счет, как во вкладке "Счета учета"; созданный счет выделяется для выбора.
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const list = useAccountsList()
const {rows, selectedId, isCollapsed} = list

const columns = [
  {key: 'code', defaultWidth: 220, minWidth: 40},
  {key: 'name', defaultWidth: 300, minWidth: 40},
  {key: 'currency', defaultWidth: 140, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('accounts_pick', columns)
const INDENT_PX = 16

// Редактор счета: null - закрыт; без account - новый счет (родитель, валюта и вид - как во вкладке "Счета учета")
const editor = ref<{ account?: Account; parentId?: string; currencyId?: string; kindId?: string } | null>(null)

function openNew(): void {
  const sel = list.selected.value
  const parentId = defaultParentId(sel)
  const basis = list.accounts.value.find((a) => a.id === parentId) ?? sel
  editor.value = {parentId, currencyId: basis?.currency?.id, kindId: basis?.kind_id}
}
function openEdit(): void {
  const a = list.selected.value
  if (a) editor.value = {account: a}
}
async function onSaved(id: string): Promise<void> {
  editor.value = null
  await list.reload(id)
}

const tableEl = ref<HTMLElement | null>(null)
const {chooseSelected, activate} = usePick(() => true, () => selectedId.value, (id) => emit('pick', id), () => undefined)

watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// После закрытия редактора фокус возвращается к таблице
watch(editor, (v) => {
  if (!v) void nextTick(() => tableEl.value?.focus())
})

watch(list.filterText, () => list.selectFirstMatch())

// Клавиши поля фильтра: стрелки вверх/вниз двигают выбор в списке, Enter выбирает счет; Tab уходит в список
function onFilterKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    list.onKey(e.key)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    activate()
  }
}

// Горячие клавиши окна (фокус в фильтре или в таблице): F2 - новый счет, F7 - изменить, F5 - обновить; при открытом редакторе не действуют
function onDialogKeydown(e: KeyboardEvent): void {
  if (editor.value || e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'F2') {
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

// Клавиши таблицы: Enter - выбрать, пробел - свернуть/развернуть, стрелки - перемещение и свертывание
function onKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    activate()
  } else if (list.onKey(e.key)) {
    e.preventDefault()
  }
}

onMounted(() => void list.reload())
</script>

<template>
  <BaseDialog :title="t('dialog.accounts.title')" resizable bounds-key="accounts_pick" initial-focus=".filter-input" default-width="min(720px, 70vw)" default-height="min(520px, 80vh)"
              @close="emit('close')" @keydown="onDialogKeydown">
    <div class="accounts-pick">
      <input v-model="list.filterText.value" type="text" class="filter-input" data-test="filter" autocomplete="off"
             :placeholder="t('dialog.accounts.filter')" :aria-label="t('dialog.accounts.filter')" @keydown="onFilterKeydown">
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('accounts.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('accounts.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable">{{ t('accounts.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="a in rows" :key="a.id" :class="{selected: a.id === selectedId}" :aria-selected="a.id === selectedId"
              @click="list.select(a.id)" @dblclick="list.select(a.id); activate()">
            <td>
              <span class="code" :style="{paddingLeft: `${a.level * INDENT_PX}px`}">
                <button v-if="a.has_children" type="button" class="toggle" tabindex="-1" :aria-expanded="!isCollapsed(a.id)"
                        :aria-label="t(isCollapsed(a.id) ? 'accounts.expand' : 'accounts.collapse')"
                        @click.stop="list.select(a.id); list.toggle(a.id)" @dblclick.stop>{{ isCollapsed(a.id) ? '▸' : '▾' }}</button>
                <span v-else class="toggle"/>{{ a.code }}
              </span>
            </td>
            <td>{{ a.name }}</td>
            <td>{{ accountCurrencyLabel(a.currency) }}</td>
          </tr>
          <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
            <td :colspan="columns.length">{{ t('accounts.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <AccountEditDialog v-if="editor" :account="editor.account" :accounts="list.accounts.value" :parent-id="editor.parentId"
                       :currency-id="editor.currencyId" :kind-id="editor.kindId" @close="editor = null" @saved="onSaved"/>
    <template #footer>
      <button type="button" class="btn" data-test="new" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" @click="openNew">{{ t('accounts.button.new') }}</button>
      <button type="button" class="btn" data-test="edit" :disabled="!list.selected.value" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" @click="openEdit">{{ t('accounts.button.edit') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" :disabled="list.loading.value" @click="list.reload()">{{ t('accounts.refresh') }}</button>
      <button type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.accounts-pick { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
</style>
