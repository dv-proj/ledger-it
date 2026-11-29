<script setup lang="ts">
import {onBeforeUnmount, onMounted} from 'vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useContractOperations} from './contractOperations'

// Отчет «Ближайшие операции договоров»: открытые договоры и ближайшая невыполненная дата по правилам напоминаний (порядок сервера - по дате)
const {t} = useI18n()
const dialogs = useDialogs()
const report = useContractOperations()
const {params, rows} = report

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'kind', defaultWidth: 140, minWidth: 40},
  {key: 'counterparty', defaultWidth: 240, minWidth: 40},
  {key: 'note', defaultWidth: 280, minWidth: 40},
  {key: 'date', defaultWidth: 170, minWidth: 40},
  {key: 'operation', defaultWidth: 200, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('contract_operations', columns)

// F5 работает, пока вкладка показана и поверх нет диалогов
function onWindowKeydown(e: KeyboardEvent): void {
  if (e.key !== 'F5' || dialogs.anyOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  e.preventDefault()
  void report.reload()
}

// Вкладка создается при каждой активации: данные загружаются заново
onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
  void report.init()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="contract-operations">
    <div class="filter">
      <label class="check">
        <input v-model="params.notifyOnly" type="checkbox" data-test="notify-only">
        <span>{{ t('report.contract_operations.notify_only') }}</span>
      </label>
    </div>

    <div class="bar">
      <button type="button" class="btn" :disabled="report.loading.value" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" data-test="refresh" @click="report.reload()">{{ t('report.contract_operations.button.refresh') }}</button>
    </div>

    <div class="table-wrap" tabindex="0">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('report.contract_operations.column.kind') }}<span class="col-resizer" v-bind="resizerProps('kind')"/></th>
          <th class="resizable">{{ t('report.contract_operations.column.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
          <th class="resizable">{{ t('report.contract_operations.column.note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
          <th class="resizable">{{ t('report.contract_operations.column.date') }}<span class="col-resizer" v-bind="resizerProps('date')"/></th>
          <th class="resizable">{{ t('report.contract_operations.column.operation') }}<span class="col-resizer" v-bind="resizerProps('operation')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="r in rows" :key="r.key" data-test="operation">
          <td>{{ r.kind }}</td>
          <td>{{ r.counterparty }}</td>
          <td>{{ r.note }}</td>
          <td class="date-notify" :class="{overdue: r.overdue}" data-test="date">{{ r.date }}</td>
          <td data-test="op-name">{{ r.operation }}</td>
        </tr>
        <tr v-if="rows.length === 0 && report.loaded.value" class="empty">
          <td :colspan="columns.length">{{ t('report.contract_operations.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.contract-operations { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px; }
.filter .check { display: flex; align-items: center; gap: 4px; }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
tbody tr { cursor: default; }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
