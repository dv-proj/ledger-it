<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onMounted, ref, watch} from 'vue'
import type {SalaryAccount} from '@/api/gen/contract_salary_account'
import {usePick} from '@/catalog/usePick'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import FilterInput from '@/catalog/FilterInput.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import {directionLabel} from './options'
import SalaryAccountEditDialog from './SalaryAccountEditDialog.vue'
import {useSalaryAccountList} from './salaryAccountList'

// Справочник «Начисления и удержания по зарплате»; pickMode - окно открыто для выбора записи (см. catalog/usePick.ts)
const props = defineProps<{ pickMode?: boolean; asTab?: boolean }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const shell = useShell()
const list = useSalaryAccountList()
const {rows, selectedId, selected} = list

// Редактор открыт: null - закрыт, {salaryAccount: undefined} - новый вид
const editor = ref<{ salaryAccount?: SalaryAccount } | null>(null)

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'name', defaultWidth: 240, minWidth: 40},
  {key: 'direction', defaultWidth: 130, minWidth: 40},
  {key: 'account', defaultWidth: 240, minWidth: 40},
  {key: 'counterparty', defaultWidth: 200, minWidth: 40},
  {key: 'currency', defaultWidth: 90, minWidth: 40},
  {key: 'used', defaultWidth: 80, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('salary_accounts', columns)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())
const counterpartyText = (s: SalaryAccount): string =>
  s.counterparty && s.counterparty.id !== '0' ? [s.counterparty.full_code.split('~').join(shell.codeSeparator.value), s.counterparty.name].filter(Boolean).join(' ') : ''
const accountText = (s: SalaryAccount): string =>
  s.account && s.account.id !== '0' ? [s.account.full_code.split('~').join(shell.codeSeparator.value), s.account.name].filter(Boolean).join(' ') : ''

onMounted(() => void list.init())
watch(list.filterText, () => list.selectFirstMatch())
// После закрытия редактора фокус возвращается к таблице
watch(editor, (v) => {
  if (!v) focusTable()
})

async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}

const openNew = (): void => {
  editor.value = {}
}
const openEdit = (): void => {
  if (selected.value) editor.value = {salaryAccount: selected.value}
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
  <CatalogFrame :title="t('dialog.salary_accounts.title')" bounds-key="salary_accounts" reference="salaryAccounts" :pick-mode="pickMode" :as-tab="asTab" :initial-focus="pickMode ? '.filter-input' : '.table-wrap'"
                default-width="min(860px, 85vw)" default-height="min(480px, 80vh)" @close="emit('close')" @keydown="onKeydown">
    <div class="salary-accounts">
      <FilterInput v-model="list.filterText.value" :placeholder="t('dialog.filter.name')" @move="list.move" @enter="activate"/>
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('salary.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable">{{ t('salary.column.direction') }}<span class="col-resizer" v-bind="resizerProps('direction')"/></th>
            <th class="resizable">{{ t('salary.column.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
            <th class="resizable">{{ t('salary.column.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
            <th class="resizable">{{ t('salary.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
            <th class="resizable mark">{{ t('salary.column.used') }}<span class="col-resizer" v-bind="resizerProps('used')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="s in rows" :key="s.id" data-test="row" :class="{selected: s.id === selectedId}" :aria-selected="s.id === selectedId"
              @click="list.select(s.id)" @dblclick="list.select(s.id); activate()">
            <td>{{ s.name }}</td>
            <td>{{ directionLabel(s.direction) }}</td>
            <td>{{ accountText(s) }}</td>
            <td>{{ counterpartyText(s) }}</td>
            <td>{{ s.currency?.id ?? '' }}</td>
            <td class="mark" :title="s.in_use ? t('salary.used') : undefined" :aria-label="s.in_use ? t('salary.used') : undefined">{{ s.in_use ? '✓' : '' }}</td>
          </tr>
          <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
            <td :colspan="columns.length">{{ t('salary.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" data-test="new" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" @click="openNew">{{ t('salary.button.new') }}</button>
      <button type="button" class="btn" data-test="edit" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" :disabled="!selected" @click="openEdit">{{ t('salary.button.edit') }}</button>
      <button type="button" class="btn" data-test="delete" :title="hotkeyHint(t, 'toolbar.hint.ref_delete', 'F8')" :disabled="!selected" @click="removeSelected">{{ t('salary.button.delete') }}</button>
      <button type="button" class="btn" data-test="refresh" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" :disabled="list.loading.value" @click="list.reload()">{{ t('salary.button.refresh') }}</button>
      <button v-if="picking" type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t(picking ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <SalaryAccountEditDialog v-if="editor" :salary-account="editor.salaryAccount" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.salary-accounts { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.mark { text-align: center; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
