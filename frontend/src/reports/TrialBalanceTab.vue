<script setup lang="ts">
import {computed, onMounted} from 'vue'
import {useBrowse} from '@/catalog/browse'
import DateTimeField from '@/components/DateTimeField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {PostedFilter} from '@/api/gen/batch'
import {saveHtmlReport} from '@/api/shell'
import {useShell} from '@/shell/store'
import {whileTabShown} from '@/tabs/active'
import {openAccountActivityTab} from './openTab'
import {canCollapse, rowIndent, trialBalanceDepth, type TrialBalanceFormed, trialBalanceRowsWithTurnover, type TrialBalanceViewRow, useTrialBalance, visibleTrialBalanceRows} from './trialBalance'
import {trialBalanceFileName, trialBalanceHtml, type TrialBalanceDocInput} from './trialBalanceHtml'

// Вкладка отчета «Оборотно-сальдовая ведомость» (только чтение): параметры, дерево счетов с остатками и оборотами, итоги
const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
// instanceId - экземпляр отчета: каждое открытие отчета - своя вкладка со своими параметрами
const props = defineProps<{instanceId: string}>()
const report = useTrialBalance(props.instanceId)
const {params, formed, collapsed, violations, accountInvalid, periodInvalid, dateFromInvalid, dateToInvalid} = report

// Тело отчета показывается после успешного формирования (без нарушений параметров). Строки, итоги и шапка
// сформированы по снимку настроек и не следят за изменениями до нового формирования; фильтры показа (только
// с оборотами, уровень, свертка) применяются к ним сразу
const hasReport = computed(() => formed.value !== null && violations.value.length === 0)

const allRows = computed(() => formed.value?.rows ?? [])
const totals = computed(() => formed.value?.totals ?? [])
const rows = computed(() => visibleTrialBalanceRows(params.onlyTurnover ? trialBalanceRowsWithTurnover(allRows.value) : allRows.value, collapsed.value, params.level))
const minLevel = computed(() => Math.min(...allRows.value.map((r) => r.level)))
// Уровни для выбора: сколько их в отчете (и сохраненный уровень, даже если он глубже)
const levels = computed(() => Array.from({length: Math.max(trialBalanceDepth(allRows.value), params.level)}, (_, i) => i + 1))

// Шапка отчета: счет, период и настройки, с которыми он сформирован (на языке формирования)
const accountText = computed(() => formed.value?.account ?? '')
const periodText = computed(() => formed.value?.period ?? '')
const settingsText = computed(() => {
  const f = formed.value
  if (!f) return ''
  // фильтр показа: как на экране сейчас (печать и файл берут видимые строки)
  return params.onlyTurnover ? `${f.settings} · ${f.fmt.t('report.trial_balance.filter.only_turnover')}` : f.settings
})

const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))

// Кнопка "...": окно справочника счетов в режиме выбора
const browse = useBrowse()
const browseAccount = (): Promise<void> => browse('accounts', report.loadAccounts, (id) => (params.accountId = id))

// Двойной щелчок или Enter по строке счета: движение по этому счету за тот же период и с тем же фильтром проведения
function openActivity(r: TrialBalanceViewRow): void {
  const p = formed.value?.shown
  if (r.isAnalytic || !p || r.accountId === '0') return
  openAccountActivityTab(r.accountId, {dateFrom: p.dateFrom, dateTo: p.dateTo, posted: p.posted, excludeSubaccounts: false})
}

// Документ для файла и печати: видимые строки (с учетом свертки и уровня)
// Документ - на языке, с которым отчет сформирован
const docInput = (f: TrialBalanceFormed): TrialBalanceDocInput => ({t: f.fmt.t, account: f.account, period: f.period, settings: settingsText.value, rows: rows.value, totals: f.totals})

// Печать: светлый документ в скрытом iframe
function print(): void {
  const f = formed.value
  if (!hasReport.value || !f) return
  const frame = document.createElement('iframe')
  frame.setAttribute('sandbox', 'allow-same-origin allow-modals')
  frame.style.cssText = 'position:fixed;width:0;height:0;border:0;visibility:hidden'
  frame.addEventListener('load', () => {
    try {
      frame.contentWindow?.print()
    } finally {
      setTimeout(() => frame.remove(), 1000)
    }
  })
  frame.srcdoc = trialBalanceHtml(docInput(f))
  document.body.appendChild(frame)
}

// Сохранение в HTML-файл через нативный диалог; отмена - пустой путь
async function save(): Promise<void> {
  const f = formed.value
  if (!hasReport.value || !f) return
  try {
    await saveHtmlReport(trialBalanceFileName(f.accountCode, f.shown.dateFrom, f.shown.dateTo), trialBalanceHtml(docInput(f)))
  } catch (err) {
    dialogs.showError(err)
  }
}

// F5 работает, пока вкладка показана и поверх нет диалогов
function onWindowKeydown(e: KeyboardEvent): void {
  if (e.key !== 'F5' || dialogs.anyOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  e.preventDefault()
  void report.run()
}

// Горячая клавиша действует, только пока вкладка показана
whileTabShown(() => window.addEventListener('keydown', onWindowKeydown), () => window.removeEventListener('keydown', onWindowKeydown))

// Вкладка сохраняется до закрытия (не пересоздается при переключении): параметры и счета читаются один раз при создании
onMounted(() => report.init())
</script>

<template>
  <div class="trial">
    <div class="filter">
      <label>
        <span>{{ t('activity.filter.date_from') }}</span>
        <DateTimeField v-model="params.dateFrom" :invalid="dateFromInvalid" :title="dateFromInvalid ? dateHint : undefined" data-test="date-from"/>
      </label>
      <label>
        <span>{{ t('activity.filter.date_to') }}</span>
        <DateTimeField v-model="params.dateTo" :invalid="dateToInvalid || periodInvalid" :title="dateToInvalid ? dateHint : undefined" data-test="date-to"/>
      </label>
      <label class="account">
        <span>{{ t('activity.filter.account') }}</span>
        <PickerSelect v-model="params.accountId" state-key="account" :options="report.accountChoices.value" :empty-label="t('filter.all.accounts')" browsable
                      :invalid="accountInvalid" data-test="account-filter" @browse="browseAccount"/>
      </label>
      <label>
        <span>{{ t('activity.filter.posted') }}</span>
        <select v-model.number="params.posted" data-test="posted-filter">
          <option :value="PostedFilter.POSTED_FILTER_UNSPECIFIED">{{ t('batches.filter.posted_any') }}</option>
          <option :value="PostedFilter.POSTED_FILTER_YES">{{ t('batches.filter.posted_yes') }}</option>
          <option :value="PostedFilter.POSTED_FILTER_NO">{{ t('batches.filter.posted_no') }}</option>
        </select>
      </label>
      <label class="check">
        <input v-model="params.byAnalytics" type="checkbox" data-test="by-analytics">
        <span>{{ t('report.trial_balance.filter.by_analytics') }}</span>
      </label>
      <label class="check">
        <input v-model="params.includeZero" type="checkbox" data-test="include-zero">
        <span>{{ t('report.trial_balance.filter.include_zero') }}</span>
      </label>
      <label class="check">
        <input v-model="params.onlyTurnover" type="checkbox" data-test="only-turnover">
        <span>{{ t('report.trial_balance.filter.only_turnover') }}</span>
      </label>
      <label>
        <span>{{ t('report.trial_balance.filter.level') }}</span>
        <select v-model.number="params.level" data-test="level">
          <option :value="0">{{ t('report.trial_balance.filter.level_all') }}</option>
          <option v-for="n in levels" :key="n" :value="n">{{ n }}</option>
        </select>
      </label>
      <button type="button" class="btn" data-test="run" :disabled="report.loading.value" :title="hotkeyHint(t, 'activity.hint.run', 'F5')" @click="report.run()">{{ t('activity.button.run') }}</button>
      <button type="button" class="btn" data-test="save-html" :disabled="!hasReport" @click="save()">{{ t('activity.button.save_html') }}</button>
      <button type="button" class="btn" data-test="print" :disabled="!hasReport" @click="print()">{{ t('activity.button.print') }}</button>
    </div>
    <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>
    <p v-for="(text, i) in violations" :key="i" class="filter-error" role="alert" data-test="violation">{{ text }}</p>

    <div v-if="hasReport" class="table-wrap" data-test="report">
      <p class="caption">{{ periodText }}<template v-if="accountText"> · {{ accountText }}</template> · {{ settingsText }}</p>
      <table :title="t('report.trial_balance.hint.open_activity')">
        <thead>
        <tr>
          <th rowspan="2" class="account-col">{{ t('report.trial_balance.column.account') }}</th>
          <th rowspan="2">{{ t('activity.column.currency') }}</th>
          <th colspan="2" class="group">{{ t('report.trial_balance.column.opening') }}</th>
          <th colspan="2" class="group">{{ t('report.trial_balance.column.turnover') }}</th>
          <th colspan="2" class="group">{{ t('report.trial_balance.column.closing') }}</th>
        </tr>
        <tr class="sub">
          <template v-for="g in 3" :key="g">
            <th class="num">{{ t('activity.column.debit') }}</th>
            <th class="num">{{ t('activity.column.credit') }}</th>
          </template>
        </tr>
        </thead>
        <tbody>
        <tr v-for="r in rows" :key="r.key" :class="{analytic: r.isAnalytic, top: !r.isAnalytic && r.level === minLevel}" :tabindex="r.isAnalytic ? undefined : 0"
            data-test="row" @dblclick="openActivity(r)" @keydown.enter.prevent="openActivity(r)">
          <td class="label" :style="{paddingLeft: `${rowIndent(r, minLevel) * 16 + 8}px`}">
            <button v-if="canCollapse(r)" type="button" class="toggle" data-test="toggle" :title="t(collapsed.has(r.accountId) ? 'report.trial_balance.expand' : 'report.trial_balance.collapse')"
                    @click.stop="report.toggle(r.accountId)" @dblclick.stop>{{ collapsed.has(r.accountId) ? '▸' : '▾' }}</button>
            <span v-else class="toggle-space"/>
            {{ r.label }}
          </td>
          <td>{{ r.currency }}</td>
          <td class="num">{{ r.openingDebit }}</td>
          <td class="num">{{ r.openingCredit }}</td>
          <td class="num">{{ r.debit }}</td>
          <td class="num">{{ r.credit }}</td>
          <td class="num">{{ r.closingDebit }}</td>
          <td class="num">{{ r.closingCredit }}</td>
        </tr>
        <tr v-if="rows.length === 0" class="empty">
          <td colspan="8">{{ t('report.trial_balance.empty') }}</td>
        </tr>
        </tbody>
        <tfoot v-if="totals.length > 0">
        <tr v-for="(x, i) in totals" :key="x.currency" data-test="total">
          <td>{{ i === 0 ? t('report.trial_balance.total') : '' }}</td>
          <td>{{ x.currency }}</td>
          <td class="num">{{ x.openingDebit }}</td>
          <td class="num">{{ x.openingCredit }}</td>
          <td class="num">{{ x.debit }}</td>
          <td class="num">{{ x.credit }}</td>
          <td class="num">{{ x.closingDebit }}</td>
          <td class="num">{{ x.closingCredit }}</td>
        </tr>
        </tfoot>
      </table>
    </div>
  </div>
</template>

<style scoped>
.trial { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter .account { min-width: 280px; }
.filter .check { flex-direction: row; align-items: center; gap: 4px; padding-bottom: 4px; }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
.caption { margin: 0 0 6px; font-size: 12px; color: var(--text-disabled); }
/* Таблица занимает оставшуюся высоту и прокручивается; заголовок и итоги закреплены */
.table-wrap { flex: 1; min-height: 0; overflow: auto; border: 1px solid var(--border); background: var(--content-bg); padding: 6px; }
table { border-collapse: collapse; width: 100%; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; border-bottom: 1px solid var(--border); }
thead th { position: sticky; top: 0; background: var(--chrome-bg); }
thead tr.sub th { top: 24px; }
th.group { text-align: center; }
.account-col { width: 40%; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr:focus { outline: 1px solid var(--accent, var(--border)); outline-offset: -1px; }
tbody tr.top td { font-weight: 600; }
tbody tr.analytic td { font-style: italic; color: var(--text-disabled); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
tfoot td { background: var(--chrome-bg); font-weight: 600; }
.toggle { width: 16px; padding: 0; margin-right: 2px; border: 0; background: none; color: inherit; cursor: pointer; font: inherit; }
.toggle-space { display: inline-block; width: 18px; }
</style>
