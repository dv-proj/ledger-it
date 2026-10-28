// Даты в UI: API хранит YYYYMMDD (число, 0 — пусто); показ и ввод — по фиксированному шаблону DD.MM.YYYY
// (настроек формата дат в БД нет, frontend/AGENTS.md). Реальную проверку даты делает API; здесь разбор нужен
// лишь чтобы превратить введённый текст в число YYYYMMDD.

export const datePattern = 'DD.MM.YYYY'

const pad = (n: number, len = 2) => String(n).padStart(len, '0')

// YYYYMMDD → «ДД.ММ.ГГГГ»; 0 → пустая строка.
export function formatDateNum(n: number): string {
  if (!n) return ''
  const s = pad(n, 8)
  return `${s.slice(6, 8)}.${s.slice(4, 6)}.${s.slice(0, 4)}`
}

// Текст → YYYYMMDD; 0, если текст не разбирается в существующую дату. Принимает «ДД.ММ.ГГГГ» и 8 цифр.
export function parseDateNum(text: string): number {
  const s = text.trim()
  const m = /^(\d{1,2})[.](\d{1,2})[.](\d{4})$/.exec(s) ?? /^(\d{2})(\d{2})(\d{4})$/.exec(s)
  if (!m) return 0
  const d = Number(m[1]), mo = Number(m[2]), y = Number(m[3])
  const dt = new Date(y, mo - 1, d)
  if (y < 1 || dt.getFullYear() !== y || dt.getMonth() !== mo - 1 || dt.getDate() !== d) return 0
  return y * 10000 + mo * 100 + d
}

// Раскладывает набранные цифры по шаблону, подставляя точки: «21122026» → «21.12.2026».
export function autoFormat(raw: string): string {
  const digits = raw.replace(/\D/g, '').slice(0, 8)
  const parts = [digits.slice(0, 2), digits.slice(2, 4), digits.slice(4, 8)].filter(Boolean)
  return parts.join('.') + (digits.length === 2 || digits.length === 4 ? '.' : '')
}

// stepAt меняет на delta (±1) часть даты под кареткой (день, месяц или год); пустой или неразобранный текст
// заменяется сегодняшней датой. Возвращает новый текст и границы изменённой части для выделения.
export function stepAt(text: string, caret: number, delta: number): { text: string, start: number, end: number } {
  let n = parseDateNum(text)
  if (!n) {
    const now = new Date()
    n = now.getFullYear() * 10000 + (now.getMonth() + 1) * 100 + now.getDate()
  }
  let y = Math.floor(n / 10000), mo = Math.floor(n / 100) % 100, d = n % 100
  const part = caret <= 2 ? 0 : caret <= 5 ? 1 : 2
  if (part === 0) {
    const dt = new Date(y, mo - 1, d + delta)
    y = dt.getFullYear(); mo = dt.getMonth() + 1; d = dt.getDate()
  } else {
    const total = part === 1 ? y * 12 + (mo - 1) + delta : (y + delta) * 12 + (mo - 1)
    y = Math.floor(total / 12); mo = (total % 12) + 1
    d = Math.min(d, new Date(y, mo, 0).getDate())
  }
  const bounds = [[0, 2], [3, 5], [6, 10]][part]
  return {text: formatDateNum(y * 10000 + mo * 100 + d), start: bounds[0], end: bounds[1]}
}

// Сегодняшняя дата для строки состояния.
export function formatToday(now: Date = new Date()): string {
  return `${pad(now.getDate())}.${pad(now.getMonth() + 1)}.${pad(now.getFullYear(), 4)}`
}
