// Форматы даты и времени: шаблоны хранятся в настройках БД (date_format, time_format), по умолчанию
// DD.MM.YYYY и HH:mm:ss. Язык шаблонов: YYYY YY MM M DD D HH H hh h mm m ss s A a; токены берутся от
// длинных к коротким, остальное — литералы. Проверка шаблона — на API (internal/domain/settings).
// Хранилище `formats` реактивное: показ дат в таблицах и полях ввода перерисовывается при смене шаблонов.
// API хранит дату числом YYYYMMDD (0 — пусто), момент — YYYYMMDDhhmmss.
import {reactive} from 'vue'
import {EventsOn} from '../wailsjs/runtime'
import {onSuccess, settingsApi} from './api'

export const defaultDateFormat = 'DD.MM.YYYY'
export const defaultTimeFormat = 'HH:mm:ss'

// Стандартные шаблоны для выпадающих списков настроек.
export const dateFormatPresets = ['DD.MM.YYYY', 'DD.MM.YY', 'D.M.YYYY', 'YYYY-MM-DD', 'DD/MM/YYYY', 'MM/DD/YYYY']
export const timeFormatPresets = ['HH:mm:ss', 'HH:mm', 'H:mm', 'hh:mm:ss A', 'hh:mm A']

// formats — шаблоны текущей БД (по умолчанию, пока БД не открыта).
export const formats = reactive({date: defaultDateFormat, time: defaultTimeFormat})

export function dateTimePattern(): string {
  return formats.date + ' ' + formats.time
}

// loadFormats читает шаблоны из настроек открытой БД.
export async function loadFormats() {
  try {
    const items = (await settingsApi.list()).items
    formats.date = items.find(x => x.key === 'date_format')?.value || defaultDateFormat
    formats.time = items.find(x => x.key === 'time_format')?.value || defaultTimeFormat
  } catch {
    // Показ дат остается со старыми шаблонами.
  }
}

function resetFormats() {
  formats.date = defaultDateFormat
  formats.time = defaultTimeFormat
}

// Событие db:changed (App.vue); payload — DBStatus (path пуст, если БД закрыта).
EventsOn('db:changed', (st: { path?: string } | null) => {
  if (st?.path) void loadFormats()
  else resetFormats()
})
onSuccess(method => {
  if (method === 'Settings.Set' || method === 'System.Init') void loadFormats()
})

// ---- движок шаблонов ----

type Field = 'y' | 'y2' | 'mo' | 'd' | 'h' | 'mi' | 's' | 'ampm'

interface Token {
  text: string
  field?: Field
  width: number // для числовых — максимум цифр
  pad: boolean // с ведущим нулем
  lower?: boolean // для A/a
}

const tokenDefs: Token[] = [
  {text: 'YYYY', field: 'y', width: 4, pad: true},
  {text: 'YY', field: 'y2', width: 2, pad: true},
  {text: 'MM', field: 'mo', width: 2, pad: true},
  {text: 'DD', field: 'd', width: 2, pad: true},
  {text: 'HH', field: 'h', width: 2, pad: true},
  {text: 'hh', field: 'h', width: 2, pad: true},
  {text: 'mm', field: 'mi', width: 2, pad: true},
  {text: 'ss', field: 's', width: 2, pad: true},
  {text: 'M', field: 'mo', width: 2, pad: false},
  {text: 'D', field: 'd', width: 2, pad: false},
  {text: 'H', field: 'h', width: 2, pad: false},
  {text: 'h', field: 'h', width: 2, pad: false},
  {text: 'm', field: 'mi', width: 2, pad: false},
  {text: 's', field: 's', width: 2, pad: false},
  {text: 'A', field: 'ampm', width: 2, pad: false},
  {text: 'a', field: 'ampm', width: 2, pad: false, lower: true},
]

function tokenize(pattern: string): Token[] {
  const res: Token[] = []
  let i = 0
  while (i < pattern.length) {
    const def = tokenDefs.find(t => pattern.startsWith(t.text, i))
    if (def) {
      res.push(def)
      i += def.text.length
    } else {
      res.push({text: pattern[i], width: 0, pad: false})
      i++
    }
  }
  return res
}

export interface Parts {
  y: number
  mo: number
  d: number
  h: number
  mi: number
  s: number
}

const p2 = (n: number) => String(n).padStart(2, '0')

// formatParts форматирует части по шаблону.
export function formatParts(pattern: string, p: Parts): string {
  const toks = tokenize(pattern)
  const h12 = toks.some(t => t.field === 'ampm')
  return toks.map(t => {
    switch (t.field) {
      case 'y': return String(p.y).padStart(4, '0')
      case 'y2': return p2(p.y % 100)
      case 'mo': return t.pad ? p2(p.mo) : String(p.mo)
      case 'd': return t.pad ? p2(p.d) : String(p.d)
      case 'h': {
        const h = h12 ? (p.h % 12 || 12) : p.h
        return t.pad ? p2(h) : String(h)
      }
      case 'mi': return t.pad ? p2(p.mi) : String(p.mi)
      case 's': return t.pad ? p2(p.s) : String(p.s)
      case 'ampm': {
        const s = p.h < 12 ? 'AM' : 'PM'
        return t.lower ? s.toLowerCase() : s
      }
      default: return t.text
    }
  }).join('')
}

export interface Span {
  field?: Field
  start: number
  end: number
}

interface Parsed {
  parts: Partial<Parts>
  spans: Span[]
}

// parseParts разбирает text по шаблону: нехватка ведущих нулей допустима, диапазоны и календарь — строго.
// Возвращает null, если текст не соответствует шаблону. Отсутствующие в шаблоне части не заполняются.
export function parseParts(pattern: string, text: string): Parsed | null {
  const toks = tokenize(pattern)
  const h12 = toks.some(t => t.field === 'ampm')
  const parts: Partial<Parts> = {}
  const spans: Span[] = []
  let ampm: 'AM' | 'PM' | null = null
  let hour = -1
  let pos = 0
  for (let k = 0; k < toks.length; k++) {
    const t = toks[k]
    const start = pos
    if (!t.field) {
      if (text[pos] !== t.text) return null
      pos++
      spans.push({start, end: pos})
      continue
    }
    if (t.field === 'ampm') {
      const w = text.slice(pos, pos + 2).toUpperCase()
      if (w !== 'AM' && w !== 'PM') return null
      ampm = w
      pos += 2
      spans.push({field: 'ampm', start, end: pos})
      continue
    }
    const next = toks[k + 1]
    const min = t.field === 'y' || t.field === 'y2' || (next?.field && next.field !== 'ampm') ? t.width : 1
    let end = pos
    while (end < text.length && end - pos < t.width && text[end] >= '0' && text[end] <= '9') end++
    if (end - pos < min) return null
    const v = Number(text.slice(pos, end))
    pos = end
    spans.push({field: t.field, start, end})
    switch (t.field) {
      case 'y': parts.y = v; break
      case 'y2': parts.y = 2000 + v; break
      case 'mo': parts.mo = v; break
      case 'd': parts.d = v; break
      case 'h': hour = v; break
      case 'mi': parts.mi = v; break
      case 's': parts.s = v; break
    }
  }
  if (pos !== text.length) return null
  if (hour >= 0) {
    if (h12) {
      if (hour < 1 || hour > 12 || !ampm) return null
      parts.h = (hour % 12) + (ampm === 'PM' ? 12 : 0)
    } else {
      if (hour > 23) return null
      parts.h = hour
    }
  }
  if (parts.mi !== undefined && parts.mi > 59) return null
  if (parts.s !== undefined && parts.s > 59) return null
  if (parts.y !== undefined || parts.mo !== undefined || parts.d !== undefined) {
    const {y, mo, d} = parts
    if (!y || !mo || !d || mo > 12 || d < 1) return null
    const dt = new Date(2000, mo - 1, d)
    dt.setFullYear(y)
    if (dt.getFullYear() !== y || dt.getMonth() !== mo - 1 || dt.getDate() !== d) return null
  }
  return {parts, spans}
}

// ---- числа API ↔ части ----

export function splitDate(n: number): Pick<Parts, 'y' | 'mo' | 'd'> {
  return {y: Math.floor(n / 10000), mo: Math.floor(n / 100) % 100, d: n % 100}
}

export function splitTime(n: number): Pick<Parts, 'h' | 'mi' | 's'> {
  return {h: Math.floor(n / 10000) % 100, mi: Math.floor(n / 100) % 100, s: n % 100}
}

export function splitDateTime(n: number): Parts {
  return {...splitDate(Math.floor(n / 1_000_000)), ...splitTime(n % 1_000_000)}
}

const dateNum = (p: Partial<Parts>) => (p.y ?? 0) * 10000 + (p.mo ?? 0) * 100 + (p.d ?? 0)
const timeNum = (p: Partial<Parts>) => (p.h ?? 0) * 10000 + (p.mi ?? 0) * 100 + (p.s ?? 0)

// formatPattern форматирует момент Date по произвольному шаблону (пример в настройках).
export function formatPattern(pattern: string, d: Date): string {
  return formatParts(pattern, {
    y: d.getFullYear(), mo: d.getMonth() + 1, d: d.getDate(), h: d.getHours(), mi: d.getMinutes(), s: d.getSeconds(),
  })
}

// Показ значений API по текущим шаблонам; 0 — пустая строка.
export function formatDateNum(n: number): string {
  return n ? formatParts(formats.date, {...splitDate(n), h: 0, mi: 0, s: 0}) : ''
}

export function formatTimeNum(n: number): string {
  return formatParts(formats.time, {y: 2000, mo: 1, d: 1, ...splitTime(n)})
}

export function formatDateTimeNum(n: number): string {
  return n ? formatParts(dateTimePattern(), splitDateTime(n)) : ''
}

// digitsToText расставляет литералы шаблона в строке из одних цифр нужной длины (все числовые токены
// считаются полной ширины: D, M, H, h, m, s — две цифры, YY — две, YYYY — четыре). null — если в тексте
// не только цифры, их не столько, сколько нужно, или в шаблоне есть A/a (его цифрами не набрать).
export function digitsToText(pattern: string, text: string): string | null {
  if (!/^\d+$/.test(text)) return null
  const toks = tokenize(pattern)
  if (toks.some(t => t.field === 'ampm')) return null
  const need = toks.reduce((n, t) => n + (t.field ? t.width : 0), 0)
  if (text.length !== need) return null
  let pos = 0
  return toks.map(t => {
    if (!t.field) return t.text
    pos += t.width
    return text.slice(pos - t.width, pos)
  }).join('')
}

// autoFormat приводит набираемый текст к шаблону: цифры раскладываются по токенам, разделители шаблона
// подставляются сами (в DD.MM.YYYY набор 21122026 дает 21.12.2026), введенный вручную разделитель на месте
// подставленного не дублируется, лишнее отбрасывается. Разделитель после заполненного токена добавляется,
// когда ввод на нем закончился. A/a набираются буквой a/p.
export function autoFormat(pattern: string, raw: string): string {
  const toks = tokenize(pattern)
  const isDigit = (c: string) => c >= '0' && c <= '9'
  const isSep = (c: string) => !isDigit(c) && !/[\p{L}]/u.test(c)
  let out = ''
  let i = 0
  for (let k = 0; k < toks.length && i < raw.length; k++) {
    const t = toks[k]
    if (!t.field) {
      out += t.text
      if (isSep(raw[i])) i++
      continue
    }
    if (t.field === 'ampm') {
      while (i < raw.length && !/[apAP]/.test(raw[i])) i++
      if (i >= raw.length) break
      const w = (raw[i].toLowerCase() === 'a' ? 'AM' : 'PM')
      out += t.lower ? w.toLowerCase() : w
      i++
      if (/[mM]/.test(raw[i] ?? '')) i++
      continue
    }
    while (i < raw.length && !isDigit(raw[i])) i++
    let digits = ''
    while (i < raw.length && isDigit(raw[i]) && digits.length < t.width) digits += raw[i++]
    out += digits
    if (digits.length === t.width && i >= raw.length) {
      for (let j = k + 1; j < toks.length && !toks[j].field; j++) out += toks[j].text
    } else if (digits.length < t.width && i >= raw.length) break
  }
  return out
}

// Разбор текста в число API по текущим шаблонам; 0 — пусто или не разобралось. Строка только из цифр
// нужной длины разбирается по позициям токенов, как если бы разделители были введены.
export function parseDateNum(text: string): number {
  const r = parseParts(formats.date, digitsToText(formats.date, text.trim()) ?? text.trim())
  return r ? dateNum(r.parts) : 0
}

export function parseTimeNum(text: string): number {
  const r = parseParts(formats.time, digitsToText(formats.time, text.trim()) ?? text.trim())
  return r ? timeNum(r.parts) : 0
}

export function parseDateTimeNum(text: string): number {
  const r = parseParts(dateTimePattern(), digitsToText(dateTimePattern(), text.trim()) ?? text.trim())
  return r ? dateNum(r.parts) * 1_000_000 + timeNum(r.parts) : 0
}

// stepAt сдвигает на dir (+1/-1) часть текста под кареткой caret; возвращает новый текст и выделение
// этой части либо null, если текст не разобрать. Пустой текст заменяется текущим моментом.
export function stepAt(pattern: string, text: string, caret: number, dir: number): { text: string, start: number, end: number } | null {
  let parsed: Parsed | null
  let p: Parts
  const now = new Date()
  const today: Parts = {
    y: now.getFullYear(), mo: now.getMonth() + 1, d: now.getDate(), h: now.getHours(), mi: now.getMinutes(), s: now.getSeconds(),
  }
  if (text.trim() === '') {
    p = today
    const out = formatParts(pattern, p)
    parsed = parseParts(pattern, out)
    const sp = parsed?.spans.find(s => s.field)
    return sp ? {text: out, start: sp.start, end: sp.end} : {text: out, start: 0, end: 0}
  }
  parsed = parseParts(pattern, text)
  if (!parsed) return null
  p = {...today, h: 0, mi: 0, s: 0, ...parsed.parts}
  let idx = parsed.spans.findIndex(s => s.field && s.start <= caret && caret <= s.end)
  if (idx < 0) idx = parsed.spans.findIndex(s => s.field && s.start >= caret)
  if (idx < 0) idx = parsed.spans.length - 1 - [...parsed.spans].reverse().findIndex(s => s.field)
  const field = parsed.spans[idx].field
  if (!field) return null
  const dt = new Date(2000, p.mo - 1, p.d, p.h, p.mi, p.s)
  dt.setFullYear(p.y)
  switch (field) {
    case 'y':
    case 'y2': {
      const day = dt.getDate()
      dt.setDate(1)
      dt.setFullYear(dt.getFullYear() + dir)
      dt.setDate(Math.min(day, new Date(dt.getFullYear(), dt.getMonth() + 1, 0).getDate()))
      break
    }
    case 'mo': {
      const day = dt.getDate()
      dt.setDate(1)
      dt.setMonth(dt.getMonth() + dir)
      dt.setDate(Math.min(day, new Date(dt.getFullYear(), dt.getMonth() + 1, 0).getDate()))
      break
    }
    case 'd': dt.setDate(dt.getDate() + dir); break
    case 'h': dt.setHours(dt.getHours() + dir); break
    case 'mi': dt.setMinutes(dt.getMinutes() + dir); break
    case 's': dt.setSeconds(dt.getSeconds() + dir); break
    case 'ampm': dt.setHours(dt.getHours() + 12 * dir); break
  }
  const out = formatPattern(pattern, dt)
  const sp = parseParts(pattern, out)?.spans[idx]
  return {text: out, start: sp?.start ?? 0, end: sp?.end ?? 0}
}

// Сегодняшняя дата для строки состояния.
export function formatToday(now: Date = new Date()): string {
  return formatPattern(formats.date, now)
}
