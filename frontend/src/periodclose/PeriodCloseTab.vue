<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {PeriodClose} from '@/api/gen/period_close'
import {accountService, periodCloseService} from '@/api/rpc'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import BatchViewDialog from '@/batches/BatchViewDialog.vue'
import BatchViolationsDialog from '@/batches/BatchViolationsDialog.vue'
import {violationText} from '@/batches/violationText'
import {bumpRevision} from '@/catalog/revisions'
import {apiDateText} from '@/contract/dates'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useTabPosition} from '@/tabs/position'
import {useColumnWidths} from '@/table/useColumnWidths'
import PeriodCloseDialog from './PeriodCloseDialog.vue'
import {closePeriodRange, periodCloseRows} from './rows'
import {openTrialBalanceTab} from '@/reports/openTab'

// Вкладка «Закрытие периода»: список закрытий (новые сверху), дата действующего запрета, закрытие и отмена последнего
const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()

const items = ref<PeriodClose[]>([])
const closedThrough = ref('0')
const selectedId = ref('')
const wantedId = useTabPosition('period_close', selectedId)
const loading = ref(false)
const loaded = ref(false)
const editor = ref(false)
// Просматриваемая операция главной книги закрытия
const viewBatch = ref<string | null>(null)
const violationsView = ref<ViolationsView | null>(null)
// Счета - только для перевода сумм в параметрах нарушений
const accounts = ref<Account[]>([])
const violationContext = useViolationContext(() => accounts.value)
let loadSeq = 0

const columns = [
  {key: 'date', defaultWidth: 110, minWidth: 40},
  {key: 'income', defaultWidth: 160, minWidth: 40},
  {key: 'expense', defaultWidth: 160, minWidth: 40},
  {key: 'result', defaultWidth: 160, minWidth: 40},
  {key: 'note', defaultWidth: 260, minWidth: 40},
  {key: 'batch', defaultWidth: 110, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('period_close', columns)

const rows = computed(() => periodCloseRows(items.value, {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateFormat: shell.dateFormat.value}))
const selected = computed(() => items.value.find((x) => x.id === selectedId.value))
const status = computed(() => {
  const date = apiDateText(closedThrough.value, shell.dateFormat.value)
  return date ? t('period_close.closed_through', {date}) : t('period_close.none')
})
const canOpen = computed(() => !!selected.value && selected.value.ledger_batch_id !== '0')
const canReopen = computed(() => items.value.length > 0)

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

// Загружает закрытия; выбор сохраняется, если строка осталась, иначе выбирается последнее закрытие
async function reload(): Promise<void> {
  const seq = ++loadSeq
  loading.value = true
  try {
    const res = await periodCloseService.listPeriodCloses({})
    if (seq !== loadSeq) return
    items.value = res.period_closes
    closedThrough.value = res.closed_through
    loaded.value = true
    const want = wantedId()
    selectedId.value = res.period_closes.some((x) => x.id === want) ? want : (res.period_closes[0]?.id ?? '')
  } catch (err) {
    if (seq === loadSeq) dialogs.showError(err)
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

async function loadAccounts(): Promise<void> {
  try {
    accounts.value = (await accountService.listAccounts({})).accounts
  } catch (err) {
    dialogs.showError(err)
  }
}

const openNew = (): void => {
  editor.value = true
}
const openBatch = (): void => {
  if (canOpen.value) viewBatch.value = selected.value!.ledger_batch_id
}
// ОСВ за период выделенного закрытия: со дня после предыдущего закрытия по его дату
const openTrialBalance = (): void => {
  const range = closePeriodRange(items.value, selectedId.value, shell.dateFormat.value)
  if (range) openTrialBalanceTab(range)
}

// Отменяет последнее закрытие после подтверждения; нарушения - в общем окне, как при удалении из списков
async function reopenLast(): Promise<void> {
  const last = items.value[0]
  if (!last) return
  const ok = await dialogs.askConfirm(t('period_close.reopen.title'), t('period_close.reopen.text', {date: apiDateText(last.close_date, shell.dateFormat.value)}), t('period_close.button.reopen'))
  if (!ok) return
  try {
    const res = await periodCloseService.reopenLastPeriod({})
    if (res.violations.length > 0) {
      if (accounts.value.length === 0) await loadAccounts()
      const ctx = violationContext()
      violationsView.value = {title: 'period_close.reopen.violations_title', lines: res.violations.map((v) => violationText(v, ctx))}
      return
    }
  } catch (err) {
    dialogs.showError(err)
    return
  }
  bumpRevision('accounts')
  selectedId.value = ''
  await reload()
  focusTable()
}

// Горячие клавиши работают, пока вкладка показана и поверх нет диалогов
const dialogOpen = (): boolean => editor.value || viewBatch.value !== null || !!violationsView.value || dialogs.anyOpen()

function onWindowKeydown(e: KeyboardEvent): void {
  if (dialogOpen() || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
  const actions: Record<string, () => void> = {F2: openNew, F7: openBatch, F8: () => void reopenLast(), F5: () => void reload()}
  const action = actions[e.key]
  if (action) {
    e.preventDefault()
    action()
  }
}

function move(delta: number): void {
  const list = items.value
  if (list.length === 0) return
  const index = list.findIndex((x) => x.id === selectedId.value)
  const next = index < 0 ? 0 : Math.min(Math.max(index + delta, 0), list.length - 1)
  selectedId.value = list[next]!.id
}

// Навигация и Enter (просмотр операции) работают, когда фокус на таблице
function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  const keys: Record<string, () => void> = {
    Enter: openBatch,
    ArrowDown: () => move(1),
    ArrowUp: () => move(-1),
    Home: () => move(-items.value.length),
    End: () => move(items.value.length),
  }
  const action = keys[e.key]
  if (action) {
    e.preventDefault()
    action()
  }
}

function closeEditor(): void {
  editor.value = false
  focusTable()
}

// После закрытия периода выбирается новое (последнее) закрытие
async function onClosed(): Promise<void> {
  selectedId.value = ''
  await reload()
}

watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Вкладка создается при каждой активации: данные загружаются заново
onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
  tableEl.value?.focus()
  void reload()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="period-close">
    <p class="status" data-test="status">{{ status }}</p>

    <div class="bar">
      <button type="button" class="btn" data-test="new" :title="hotkeyHint(t, 'period_close.hint.new', 'F2')" @click="openNew">{{ t('period_close.button.close') }}</button>
      <button type="button" class="btn" data-test="open" :title="hotkeyHint(t, 'period_close.hint.open', 'F7')" :disabled="!canOpen" @click="openBatch">{{ t('period_close.button.open') }}</button>
      <button type="button" class="btn" data-test="reopen" :title="hotkeyHint(t, 'period_close.hint.reopen', 'F8')" :disabled="!canReopen" @click="reopenLast">{{ t('period_close.button.reopen') }}</button>
      <button type="button" class="btn" data-test="trial-balance" :title="t('period_close.hint.trial_balance')" :disabled="!selected" @click="openTrialBalance">{{ t('period_close.button.trial_balance') }}</button>
      <button type="button" class="btn" data-test="refresh" :disabled="loading" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" @click="reload">{{ t('period_close.button.refresh') }}</button>
    </div>

    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('period_close.column.date') }}<span class="col-resizer" v-bind="resizerProps('date')"/></th>
          <th class="resizable num">{{ t('period_close.column.income') }}<span class="col-resizer" v-bind="resizerProps('income')"/></th>
          <th class="resizable num">{{ t('period_close.column.expense') }}<span class="col-resizer" v-bind="resizerProps('expense')"/></th>
          <th class="resizable num">{{ t('period_close.column.result') }}<span class="col-resizer" v-bind="resizerProps('result')"/></th>
          <th class="resizable">{{ t('doc.note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
          <th class="resizable">{{ t('period_close.column.batch') }}<span class="col-resizer" v-bind="resizerProps('batch')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="row in rows" :key="row.id" class="doc-row" :class="{selected: row.id === selectedId}" :aria-selected="row.id === selectedId"
            @click="selectedId = row.id" @dblclick="selectedId = row.id; openBatch()">
          <td>{{ row.date }}</td>
          <td class="num"><div v-for="(x, i) in row.income" :key="i">{{ x }}</div></td>
          <td class="num"><div v-for="(x, i) in row.expense" :key="i">{{ x }}</div></td>
          <td class="num"><div v-for="(x, i) in row.result" :key="i">{{ x }}</div></td>
          <td>{{ row.note }}</td>
          <td>{{ row.batchId }}</td>
        </tr>
        <tr v-if="rows.length === 0 && loaded" class="empty">
          <td :colspan="columns.length">{{ t('period_close.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <PeriodCloseDialog v-if="editor" @close="closeEditor" @closed="onClosed"/>
    <BatchViewDialog v-if="viewBatch !== null" :batch-id="viewBatch" @close="viewBatch = null; focusTable()"/>
    <BatchViolationsDialog v-if="violationsView" :title="violationsView.title" :lines="violationsView.lines" @close="violationsView = null"/>
  </div>
</template>

<style scoped>
.period-close { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.status { margin: 0; }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; vertical-align: top; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
