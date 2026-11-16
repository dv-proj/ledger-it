// Чистая арифметика ширин столбцов таблицы (без DOM и обращений к оболочке)

export interface ColumnDef {
  key: string
  // Ширина по умолчанию, px; без неё используется FALLBACK_WIDTH
  defaultWidth?: number
  minWidth: number
}

export type Widths = Record<string, number>

export const FALLBACK_WIDTH = 120

// Ширина не меньше минимальной; нечисловое значение превращается в минимум
export function clampWidth(width: number, min: number): number {
  if (!Number.isFinite(width)) return min
  return Math.max(min, Math.round(width))
}

export const defaultWidth = (c: ColumnDef): number => clampWidth(c.defaultWidth ?? FALLBACK_WIDTH, c.minWidth)

// Ширины по умолчанию для всех столбцов
export function defaultWidths(columns: ColumnDef[]): Widths {
  return Object.fromEntries(columns.map((c) => [c.key, defaultWidth(c)]))
}

// Накладывает сохранённые ширины на значения по умолчанию: неизвестные ключи и неположительные значения игнорируются
export function applyWidths(columns: ColumnDef[], saved: Widths | undefined | null): Widths {
  const result = defaultWidths(columns)
  if (!saved) return result
  for (const c of columns) {
    const w = saved[c.key]
    if (typeof w === 'number' && Number.isFinite(w) && w > 0) result[c.key] = clampWidth(w, c.minWidth)
  }
  return result
}

// Новая ширина при перетаскивании: начальная ширина + смещение указателя
export const resizedWidth = (startWidth: number, delta: number, min: number): number => clampWidth(startWidth + delta, min)

// Только положительные целые - то, что принимает хранилище
export function toSaveWidths(widths: Widths): Widths {
  const out: Widths = {}
  for (const [k, w] of Object.entries(widths)) {
    if (k !== '' && Number.isInteger(w) && w > 0) out[k] = w
  }
  return out
}

export const totalWidth = (columns: ColumnDef[], widths: Widths): number => columns.reduce((s, c) => s + (widths[c.key] ?? defaultWidth(c)), 0)
