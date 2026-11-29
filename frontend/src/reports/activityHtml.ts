import type {MessageKey} from '@/i18n'
import type {ActivityRow, ActivityTotalRow} from './accountActivity'

// HTML-документ отчета «Движение по счету»: самостоятельная страница без внешних ресурсов и скриптов.
// Показывается во вкладке (iframe), сохраняется в файл и печатается.

export type ActivityTheme = 'light' | 'dark'

export interface ActivityDocInput {
  t: (key: MessageKey) => string
  // готовые к показу тексты шапки
  account: string
  period: string
  settings: string
  rows: readonly ActivityRow[]
  totals: readonly ActivityTotalRow[]
}

export interface ActivityDocOptions {
  // тема для показа на экране; сохраненный и печатный документ - всегда светлый
  theme?: ActivityTheme
  // номера операций - ссылки (только на экране: вкладка открывает операцию по щелчку)
  links?: boolean
}

/** Экранирование текста для HTML (в тексте и в значениях атрибутов). */
export const escapeHtml = (s: string): string =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;')

// Столбцы строк отчета: заголовок, значение (с учетом неповторения полей операции), числовой ли
interface Column {
  label: MessageKey
  num?: boolean
  cls?: string
  cell: (r: ActivityRow, links: boolean) => string
}

const head = (r: ActivityRow, v: string): string => (r.batchHead ? escapeHtml(v) : '')

const COLUMNS: Column[] = [
  {label: 'activity.column.date_time', cls: 'nowrap', cell: (r) => head(r, r.dateTime)},
  {
    label: 'activity.column.batch_id', cls: 'nowrap',
    cell: (r, links) => (!r.batchHead ? '' : links ? `<a role="link" data-batch="${escapeHtml(r.batchId)}">${escapeHtml(r.batchId)}</a>` : escapeHtml(r.batchId)),
  },
  {label: 'activity.column.operation', cell: (r) => head(r, r.operation)},
  {label: 'activity.column.posted', cls: 'mark', cell: (r) => (r.batchHead && r.posted ? '✓' : '')},
  {label: 'activity.column.trans_id', cls: 'nowrap', cell: (r) => escapeHtml(r.transId)},
  {label: 'activity.column.account', cls: 'nowrap', cell: (r) => escapeHtml(r.account)},
  {label: 'activity.column.balance_before', num: true, cell: (r) => escapeHtml(r.balanceBefore)},
  {label: 'activity.column.debit', num: true, cell: (r) => escapeHtml(r.debit)},
  {label: 'activity.column.credit', num: true, cell: (r) => escapeHtml(r.credit)},
  {label: 'activity.column.balance_after', num: true, cell: (r) => escapeHtml(r.balanceAfter)},
  {label: 'activity.column.currency', cls: 'nowrap', cell: (r) => escapeHtml(r.currency)},
  {label: 'activity.column.counterparty', cell: (r) => escapeHtml(r.counterparty)},
  {label: 'activity.column.location', cell: (r) => escapeHtml(r.location)},
  {label: 'activity.column.item', cell: (r) => escapeHtml(r.item)},
  {label: 'activity.column.qty', num: true, cell: (r) => escapeHtml(r.qty)},
  {label: 'activity.column.unit', cls: 'nowrap', cell: (r) => escapeHtml(r.unit)},
  {label: 'activity.column.batch_notes', cell: (r) => head(r, r.batchNotes)},
  {label: 'activity.column.note', cell: (r) => escapeHtml(r.note)},
]

const PALETTE: Record<ActivityTheme, string> = {
  light: '--bg:#ffffff;--text:#1e1e1e;--border:#c8c8c8;--strong:#555555;--muted:#808080;--link:#2f6fdb;--hover:#eef3fb;',
  dark: '--bg:#1e1e1e;--text:#e4e4e4;--border:#484848;--strong:#9a9a9a;--muted:#8a8a8a;--link:#5b9bff;--hover:#2a3342;',
}

const style = (theme: ActivityTheme): string => `
:root{${PALETTE[theme]}color-scheme:${theme}}
body{margin:0;padding:16px 20px;background:var(--bg);color:var(--text);font:13px/1.4 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
h1{margin:0 0 6px;font-size:18px;font-weight:600}
.head p{margin:2px 0}
.caption{color:var(--muted)}
.muted{color:var(--muted);font-size:12px}
section{margin:12px 0}
table{border-collapse:collapse}
th,td{padding:3px 6px;text-align:left;vertical-align:top}
.num{text-align:right;white-space:nowrap;font-variant-numeric:tabular-nums}
.nowrap{white-space:nowrap}
.mark{text-align:center}
.balance th{font-weight:600;padding-left:0;min-width:160px}
.balance td.num{min-width:110px}
.balance .cur{color:var(--muted)}
.balance thead th{border-bottom:1px solid var(--border)}
table.lines{width:100%;border-top:1.5px solid var(--strong);border-bottom:1.5px solid var(--strong)}
.lines th{font-weight:600;border-bottom:1px solid var(--strong)}
.lines td{border-bottom:1px solid var(--border)}
.lines tr.cont td{border-top:none}
.lines tr.unposted td{color:var(--muted);font-style:italic}
.lines tr.empty td{text-align:center;color:var(--muted);font-style:italic}
a{color:var(--link);text-decoration:none;cursor:pointer}
a:hover{text-decoration:underline}
@media print{
  body{padding:0;font-size:11px}
  thead{display:table-header-group}
  tr{break-inside:avoid;page-break-inside:avoid}
  a{color:inherit}
}
`

// Блок остатков/оборотов: подпись в первой строке, затем по строке на валюту
function balanceTable(test: string, label: string, totals: readonly ActivityTotalRow[], value: (x: ActivityTotalRow) => string): string {
  const rows = totals.length === 0
    ? `<tr><th>${escapeHtml(label)}</th><td class="num">—</td><td class="cur"></td></tr>`
    : totals.map((x, i) => `<tr><th>${i === 0 ? escapeHtml(label) : ''}</th><td class="num">${escapeHtml(value(x))}</td><td class="cur">${escapeHtml(x.currency)}</td></tr>`).join('')
  return `<section><table class="balance" data-section="${test}"><tbody>${rows}</tbody></table></section>`
}

function turnoverTable(t: ActivityDocInput['t'], totals: readonly ActivityTotalRow[]): string {
  if (totals.length === 0) return ''
  const rows = totals.map((x) => `<tr><th></th><td class="num">${escapeHtml(x.debit)}</td><td class="num">${escapeHtml(x.credit)}</td><td class="cur">${escapeHtml(x.currency)}</td></tr>`).join('')
  return `<section><table class="balance" data-section="turnover"><thead><tr><th>${escapeHtml(t('activity.totals.turnover'))}</th>`
    + `<th class="num">${escapeHtml(t('activity.column.debit'))}</th><th class="num">${escapeHtml(t('activity.column.credit'))}</th><th></th></tr></thead>`
    + `<tbody>${rows}</tbody></table></section>`
}

// Тип сообщения, которым документ с ссылками сообщает окну о щелчке по номеру операции.
export const BATCH_LINK_MESSAGE = 'account-activity-batch'

// Скрипт документа с ссылками: щелчок по номеру операции отправляется родительскому окну сообщением. Обработчики
// родителя на документе в песочнице без скриптов WebKitGTK не вызывает, поэтому щелчок ловит сам документ.
const LINK_SCRIPT = `document.addEventListener('click',function(e){var n=e.target;if(n&&n.nodeType===3)n=n.parentNode;\
var a=n&&n.closest?n.closest('a[data-batch]'):null;if(!a)return;e.preventDefault();\
parent.postMessage({type:'${BATCH_LINK_MESSAGE}',batch:a.getAttribute('data-batch')},'*')})`

function linesTable(input: ActivityDocInput, links: boolean): string {
  const {t} = input
  const th = COLUMNS.map((c) => `<th${c.num ? ' class="num"' : c.cls ? ` class="${c.cls}"` : ''}>${escapeHtml(t(c.label))}</th>`).join('')
  const unposted = escapeHtml(t('activity.unposted'))
  const body = input.rows.length === 0
    ? `<tr class="empty"><td colspan="${COLUMNS.length}">${escapeHtml(t('activity.empty'))}</td></tr>`
    : input.rows.map((r) => {
      const cls = [r.batchHead ? '' : 'cont', r.posted ? '' : 'unposted'].filter(Boolean).join(' ')
      const attrs = `${cls ? ` class="${cls}"` : ''}${r.posted ? '' : ` title="${unposted}"`}`
      const tds = COLUMNS.map((c) => `<td${c.num ? ' class="num"' : c.cls ? ` class="${c.cls}"` : ''}>${c.cell(r, links)}</td>`).join('')
      return `<tr${attrs}>${tds}</tr>`
    }).join('\n')
  return `<section><table class="lines" data-section="lines"><thead><tr>${th}</tr></thead><tbody>\n${body}\n</tbody></table></section>`
}

/** Полный HTML-документ отчета по готовым к показу данным. */
export function activityHtml(input: ActivityDocInput, options: ActivityDocOptions = {}): string {
  const {t} = input
  const theme = options.theme ?? 'light'
  const title = escapeHtml(t('activity.title'))
  return `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>${title}${input.account ? ` — ${escapeHtml(input.account)}` : ''}</title>
<style>${style(theme)}</style>
</head>
<body>
<header class="head">
<h1>${title}</h1>
<p><span class="caption">${escapeHtml(t('activity.filter.account'))}:</span> ${escapeHtml(input.account)}</p>
<p><span class="caption">${escapeHtml(t('activity.header.period'))}:</span> ${escapeHtml(input.period)}</p>
<p class="muted">${escapeHtml(input.settings)}</p>
</header>
${balanceTable('opening', t('activity.totals.opening'), input.totals, (x) => x.opening)}
${linesTable(input, options.links ?? false)}
${turnoverTable(t, input.totals)}
${balanceTable('closing', t('activity.totals.closing'), input.totals, (x) => x.closing)}
${options.links ? `<script>${LINK_SCRIPT}</script>` : ''}
</body>
</html>
`
}

/** Имя файла по умолчанию: account-activity_<код счета>_<с>_<по>.html; пустые части пропускаются, недопустимые символы - "_". */
export function activityFileName(accountCode: string, dateFrom: string, dateTo: string): string {
  const safe = (s: string): string => s.trim().replace(/[\\/:*?"<>|\s]+/g, '_')
  return `${['account-activity', accountCode, dateFrom, dateTo].map(safe).filter(Boolean).join('_')}.html`
}
