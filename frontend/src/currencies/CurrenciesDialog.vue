<script setup lang="ts">
import {nextTick, onMounted, ref, watch} from 'vue'
import type {CurrencyRow} from '@/api/gen/ledger'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import CurrencyEditDialog from './CurrencyEditDialog.vue'
import {useCurrencyList} from './currencyList'

const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const list = useCurrencyList()
const {rows, selectedId, selected, selectedRow} = list

// Редактор открыт: null - закрыт, {row: undefined} - новая валюта
const editor = ref<{ row?: CurrencyRow } | null>(null)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

onMounted(() => void list.init())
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

async function onSaved(id: string): Promise<void> {
  editor.value = null
  await list.reload(id)
}

// Ввод текста: клавиша Delete там стирает символы, а не удаляет валюту
const isTextField = (el: EventTarget | null): boolean => el instanceof HTMLElement && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))

// Горячие клавиши окна: Insert - создать, F2 - изменить, Delete - удалить; Esc обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (editor.value || dialogs.confirm.value || dialogs.message.value) return
  if (e.key === 'Delete') {
    if (isTextField(e.target)) return
    e.preventDefault()
    void removeSelected()
  } else if (e.key === 'Insert') {
    e.preventDefault()
    openNew()
  } else if (e.key === 'F2') {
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
    openEdit()
  }
}
</script>

<template>
  <BaseDialog :title="t('dialog.currencies.title')" resizable bounds-key="currencies" initial-focus=".table-wrap" default-width="min(760px, 70vw)" default-height="min(520px, 80vh)"
              @close="emit('close')" @keydown="onKeydown">
    <div class="currencies">
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table>
          <thead>
          <tr>
            <th>{{ t('currencies.column.code') }}</th>
            <th>{{ t('currencies.column.symbol') }}</th>
            <th>{{ t('currencies.column.name') }}</th>
            <th>{{ t('currencies.column.precision') }}</th>
            <th class="mark">{{ t('currencies.column.used') }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="row in rows" :key="row.id" :class="{ selected: row.id === selectedId }" :aria-selected="row.id === selectedId"
              @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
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
      <button type="button" class="btn" :title="`${t('currencies.button.new')} (Insert)`" @click="openNew">{{ t('currencies.button.new') }} (Insert)</button>
      <button type="button" class="btn" :title="`${t('currencies.button.edit')} (F2)`" :disabled="!selected" @click="openEdit">{{ t('currencies.button.edit') }} (F2)</button>
      <button type="button" class="btn" :title="`${t('currencies.button.delete')} (Del)`" :disabled="!selected" @click="removeSelected">{{ t('currencies.button.delete') }} (Del)</button>
      <button type="button" class="btn" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
  <CurrencyEditDialog v-if="editor" :row="editor.row" @close="editor = null" @saved="onSaved"/>
</template>

<style scoped>
.currencies { flex: 1; min-height: 200px; display: flex; flex-direction: column; }
.table-wrap { flex: 1; min-height: 80px; overflow: auto; border: 1px solid var(--border); }
table { width: 100%; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.mark { text-align: center; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
