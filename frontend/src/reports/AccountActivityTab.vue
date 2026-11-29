<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import BatchViewDialog from '@/batches/BatchViewDialog.vue'
import {useBrowse} from '@/catalog/browse'
import DateTimeField from '@/components/DateTimeField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {NUMBER_COLUMN} from '@/table/docColumns'
import {useColumnWidths} from '@/table/useColumnWidths'
import {activityRunRequest, takeActivityRunRequest, useAccountActivity} from './accountActivity'

// Вкладка отчета «Движение по счету» (только чтение): параметры, проводки за период, итоги по валютам
const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const report = useAccountActivity()
const {params, rows, totals, violations, accountInvalid, dateFromInvalid, dateToInvalid} = report

const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))

// Кнопка "...": окно справочника счетов в режиме выбора
const browse = useBrowse()
const browseAccount = (): Promise<void> => browse('accounts', report.loadAccounts, (id) => (params.accountId = id))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'date_time', defaultWidth: 150, minWidth: 40},
  NUMBER_COLUMN,
  {key: 'operation', defaultWidth: 160, minWidth: 40},
  {key: 'account', defaultWidth: 220, minWidth: 40},
  {key: 'counterparty', defaultWidth: 180, minWidth: 40},
  {key: 'notes', defaultWidth: 260, minWidth: 40},
  {key: 'debit', defaultWidth: 140, minWidth: 40},
  {key: 'credit', defaultWidth: 140, minWidth: 40},
  {key: 'currency', defaultWidth: 80, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('account_activity', columns)

// Выбранная строка (проводка); Enter и двойной клик открывают ее операцию для просмотра
const selectedKey = ref('')
const viewBatch = ref<string | null>(null)
const tableEl = ref<HTMLElement | null>(null)

const openSelected = (): void => {
  const row = rows.value.find((r) => r.key === selectedKey.value)
  if (row) viewBatch.value = row.batchId
}

function move(delta: number): void {
  const list = rows.value
  if (list.length === 0) return
  const index = list.findIndex((r) => r.key === selectedKey.value)
  const next = index < 0 ? (delta > 0 ? 0 : list.length - 1) : Math.min(Math.max(index + delta, 0), list.length - 1)
  selectedKey.value = list[next]!.key
}

function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  const actions: Record<string, () => void> = {Enter: openSelected, ArrowDown: () => move(1), ArrowUp: () => move(-1)}
  const action = actions[e.key]
  if (action) {
    e.preventDefault()
    action()
  }
}

// Выбранная строка прокручивается в видимую область
watch(selectedKey, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Новый отчет: выбор снимается, если такой строки больше нет
watch(rows, (list) => {
  if (!list.some((r) => r.key === selectedKey.value)) selectedKey.value = ''
})

// F5 работает, пока вкладка показана и поверх нет диалогов
const dialogOpen = (): boolean => viewBatch.value !== null || dialogs.anyOpen()
function onWindowKeydown(e: KeyboardEvent): void {
  if (e.key !== 'F5' || dialogOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  e.preventDefault()
  void report.run()
}

// Запрос сформировать отчет при уже показанной вкладке (кнопка окна счетов); до конца init его забирает init
let ready = false
watch(activityRunRequest, (n) => {
  if (n > 0 && ready && takeActivityRunRequest()) void report.run()
})

// Вкладка создается при каждой активации: параметры и последний отчет сохраняются, счета перечитываются
onMounted(async () => {
  window.addEventListener('keydown', onWindowKeydown)
  await report.init()
  ready = true
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="activity">
    <div class="filter">
      <label>
        <span>{{ t('activity.filter.date_from') }}</span>
        <DateTimeField v-model="params.dateFrom" :invalid="dateFromInvalid" :title="dateFromInvalid ? dateHint : undefined" data-test="date-from"/>
      </label>
      <label>
        <span>{{ t('activity.filter.date_to') }}</span>
        <DateTimeField v-model="params.dateTo" :invalid="dateToInvalid" :title="dateToInvalid ? dateHint : undefined" data-test="date-to"/>
      </label>
      <label class="account">
        <span>{{ t('activity.filter.account') }}</span>
        <PickerSelect v-model="params.accountId" state-key="account" :options="report.accountChoices.value" :placeholder="t('activity.filter.account_placeholder')" browsable
                      :invalid="accountInvalid" data-test="account-filter" @browse="browseAccount"/>
      </label>
      <label class="check">
        <input v-model="params.excludeSubaccounts" type="checkbox" data-test="exclude-subaccounts">
        <span>{{ t('activity.filter.exclude_subaccounts') }}</span>
      </label>
      <label class="check">
        <input v-model="params.includeUnposted" type="checkbox" data-test="include-unposted">
        <span>{{ t('activity.filter.include_unposted') }}</span>
      </label>
      <button type="button" class="btn" data-test="run" :disabled="report.loading.value" :title="hotkeyHint(t, 'activity.hint.run', 'F5')" @click="report.run()">{{ t('activity.button.run') }}</button>
    </div>
    <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>
    <p v-for="(text, i) in violations" :key="i" class="filter-error" role="alert" data-test="violation">{{ text }}</p>

    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('activity.column.date_time') }}<span class="col-resizer" v-bind="resizerProps('date_time')"/></th>
          <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="resizerProps('number')"/></th>
          <th class="resizable">{{ t('activity.column.operation') }}<span class="col-resizer" v-bind="resizerProps('operation')"/></th>
          <th class="resizable">{{ t('activity.column.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
          <th class="resizable">{{ t('activity.column.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
          <th class="resizable">{{ t('activity.column.notes') }}<span class="col-resizer" v-bind="resizerProps('notes')"/></th>
          <th class="resizable num">{{ t('activity.column.debit') }}<span class="col-resizer" v-bind="resizerProps('debit')"/></th>
          <th class="resizable num">{{ t('activity.column.credit') }}<span class="col-resizer" v-bind="resizerProps('credit')"/></th>
          <th class="resizable">{{ t('activity.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="r in rows" :key="r.key" :class="{selected: r.key === selectedKey, unposted: !r.posted}" :aria-selected="r.key === selectedKey"
            :title="r.posted ? undefined : t('activity.unposted')" @click="selectedKey = r.key" @dblclick="selectedKey = r.key; openSelected()">
          <td>{{ r.dateTime }}</td>
          <td>{{ r.batchId }}</td>
          <td>{{ r.operation }}</td>
          <td>{{ r.account }}</td>
          <td>{{ r.counterparty }}</td>
          <td>{{ r.notes }}</td>
          <td class="num">{{ r.debit }}</td>
          <td class="num">{{ r.credit }}</td>
          <td>{{ r.currency }}</td>
        </tr>
        <tr v-if="rows.length === 0 && report.report.value && violations.length === 0" class="empty">
          <td :colspan="columns.length">{{ t('activity.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <table v-if="totals.length > 0" class="totals" data-test="totals">
      <thead>
      <tr>
        <th>{{ t('activity.column.currency') }}</th>
        <th class="num">{{ t('activity.totals.opening') }}</th>
        <th class="num">{{ t('activity.totals.debit') }}</th>
        <th class="num">{{ t('activity.totals.credit') }}</th>
        <th class="num">{{ t('activity.totals.closing') }}</th>
      </tr>
      </thead>
      <tbody>
      <tr v-for="x in totals" :key="x.currency">
        <td>{{ x.currency }}</td>
        <td class="num">{{ x.opening }}</td>
        <td class="num">{{ x.debit }}</td>
        <td class="num">{{ x.credit }}</td>
        <td class="num">{{ x.closing }}</td>
      </tr>
      </tbody>
    </table>

    <BatchViewDialog v-if="viewBatch !== null" :batch-id="viewBatch" @close="viewBatch = null; tableEl?.focus()"/>
  </div>
</template>

<style scoped>
.activity { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter .account { min-width: 280px; }
.filter .check { flex-direction: row; align-items: center; gap: 4px; padding-bottom: 4px; }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
.table-wrap th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.unposted { color: var(--text-disabled); font-style: italic; }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.totals { table-layout: auto; align-self: flex-start; }
.totals th { background: var(--chrome-bg); }
.totals td.num, .totals th.num { min-width: 140px; }
</style>
