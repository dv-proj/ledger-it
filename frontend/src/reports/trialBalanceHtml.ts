import type {MessageKey} from '@/i18n'
import {escapeHtml} from './activityHtml'
import {rowIndent, type TrialBalanceTotalRow, type TrialBalanceViewRow} from './trialBalance'

// HTML-документ отчета «Оборотно-сальдовая ведомость» для сохранения в файл и печати: самостоятельная светлая
// страница без внешних ресурсов и скриптов. Строки - те, что видны во вкладке (с учетом свертки и уровня).

export interface TrialBalanceDocInput {
  t: (key: MessageKey) => string
  // готовые к показу тексты шапки
  account: string
  period: string
  settings: string
  rows: readonly TrialBalanceViewRow[]
  totals: readonly TrialBalanceTotalRow[]
}

// Суммы строки по порядку столбцов
type Amounts = Pick<TrialBalanceViewRow, 'openingDebit' | 'openingCredit' | 'debit' | 'credit' | 'closingDebit' | 'closingCredit'>
const amounts = (x: Amounts): string[] => [x.openingDebit, x.openingCredit, x.debit, x.credit, x.closingDebit, x.closingCredit]
const numCells = (x: Amounts): string => amounts(x).map((v) => `<td class="num">${escapeHtml(v)}</td>`).join('')

const STYLE = `
:root{color-scheme:light}
body{margin:0;padding:16px 20px;background:#fff;color:#1e1e1e;font:13px/1.4 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
h1{margin:0 0 6px;font-size:18px;font-weight:600}
.head p{margin:2px 0}
.caption{color:#808080}
.muted{color:#808080;font-size:12px}
table{border-collapse:collapse;width:100%;margin-top:12px;border-top:1.5px solid #555;border-bottom:1.5px solid #555}
th,td{padding:3px 6px;text-align:left;vertical-align:top;border-bottom:1px solid #c8c8c8}
th{font-weight:600;border-bottom:1px solid #555}
th.group{text-align:center}
.num{text-align:right;white-space:nowrap;font-variant-numeric:tabular-nums}
.nowrap{white-space:nowrap}
tr.analytic td{color:#555;font-style:italic}
tr.top td{font-weight:600}
tfoot td{font-weight:600;border-top:1.5px solid #555}
tr.empty td{text-align:center;color:#808080;font-style:italic}
@media print{
  body{padding:0;font-size:11px}
  thead{display:table-header-group}
  tr{break-inside:avoid;page-break-inside:avoid}
}
`

function head(t: TrialBalanceDocInput['t']): string {
  const group = (key: MessageKey): string => `<th class="group" colspan="2">${escapeHtml(t(key))}</th>`
  const dtKt = `<th class="num">${escapeHtml(t('activity.column.debit'))}</th><th class="num">${escapeHtml(t('activity.column.credit'))}</th>`
  return `<thead><tr><th rowspan="2">${escapeHtml(t('report.trial_balance.column.account'))}</th><th rowspan="2">${escapeHtml(t('activity.column.currency'))}</th>`
    + `${group('report.trial_balance.column.opening')}${group('report.trial_balance.column.turnover')}${group('report.trial_balance.column.closing')}</tr>`
    + `<tr>${dtKt}${dtKt}${dtKt}</tr></thead>`
}

function body(input: TrialBalanceDocInput): string {
  if (input.rows.length === 0) return `<tbody><tr class="empty"><td colspan="8">${escapeHtml(input.t('report.trial_balance.empty'))}</td></tr></tbody>`
  const minLevel = Math.min(...input.rows.map((r) => r.level))
  const rows = input.rows.map((r) => {
    const cls = r.isAnalytic ? 'analytic' : r.level === minLevel ? 'top' : ''
    const pad = rowIndent(r, minLevel) * 16 + 6
    return `<tr${cls ? ` class="${cls}"` : ''}><td style="padding-left:${pad}px">${escapeHtml(r.label)}</td><td class="nowrap">${escapeHtml(r.currency)}</td>${numCells(r)}</tr>`
  })
  return `<tbody>\n${rows.join('\n')}\n</tbody>`
}

function foot(input: TrialBalanceDocInput): string {
  if (input.totals.length === 0) return ''
  const label = escapeHtml(input.t('report.trial_balance.total'))
  const rows = input.totals.map((x, i) => `<tr><td>${i === 0 ? label : ''}</td><td class="nowrap">${escapeHtml(x.currency)}</td>${numCells(x)}</tr>`)
  return `<tfoot>${rows.join('')}</tfoot>`
}

/** Полный HTML-документ отчета по готовым к показу данным. */
export function trialBalanceHtml(input: TrialBalanceDocInput): string {
  const {t} = input
  const title = escapeHtml(t('tabs.trial_balance'))
  return `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>${title}${input.account ? ` — ${escapeHtml(input.account)}` : ''}</title>
<style>${STYLE}</style>
</head>
<body>
<header class="head">
<h1>${title}</h1>
${input.account ? `<p><span class="caption">${escapeHtml(t('report.trial_balance.column.account'))}:</span> ${escapeHtml(input.account)}</p>\n` : ''}<p><span class="caption">${escapeHtml(t('activity.header.period'))}:</span> ${escapeHtml(input.period)}</p>
<p class="muted">${escapeHtml(input.settings)}</p>
</header>
<table class="sheet">${head(t)}${body(input)}${foot(input)}</table>
</body>
</html>
`
}

/** Имя файла по умолчанию: trial-balance_<код счета>_<с>_<по>.html; пустые части пропускаются, недопустимые символы - "_". */
export function trialBalanceFileName(accountCode: string, dateFrom: string, dateTo: string): string {
  const safe = (s: string): string => s.trim().replace(/[\\/:*?"<>|\s]+/g, '_')
  return `${['trial-balance', accountCode, dateFrom, dateTo].map(safe).filter(Boolean).join('_')}.html`
}
