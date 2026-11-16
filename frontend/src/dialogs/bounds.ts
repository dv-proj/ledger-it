// Геометрия перемещаемых диалогов: чистые функции без обращения к DOM

export interface Rect {
  x: number
  y: number
  width: number
  height: number
}

export interface Size {
  width: number
  height: number
}

// Грань или угол, за который тянут рамку: n/s - верх/низ, w/e - лево/право, из двух букв - угол
export type Edge = 'n' | 's' | 'w' | 'e' | 'nw' | 'ne' | 'sw' | 'se'

export const MIN_SIZE: Size = {width: 320, height: 160}

/** Границы пригодны для сохранения и восстановления: конечные числа и положительные размеры. */
export function isValidRect(r: Rect): boolean {
  return [r.x, r.y, r.width, r.height].every(Number.isFinite) && r.width > 0 && r.height > 0
}

/** Прямоугольник целиком внутри окна просмотра: размер не меньше min (но не больше окна), позиция не выходит за края. */
export function clampRect(r: Rect, viewport: Size, min: Size = MIN_SIZE): Rect {
  const width = Math.round(Math.min(Math.max(r.width, Math.min(min.width, viewport.width)), viewport.width))
  const height = Math.round(Math.min(Math.max(r.height, Math.min(min.height, viewport.height)), viewport.height))
  return {
    x: Math.round(Math.min(Math.max(r.x, 0), viewport.width - width)),
    y: Math.round(Math.min(Math.max(r.y, 0), viewport.height - height)),
    width,
    height,
  }
}

/** Перемещение на (dx, dy) от начального положения; заголовок остаётся в пределах окна. */
export function moveRect(start: Rect, dx: number, dy: number, viewport: Size, min: Size = MIN_SIZE): Rect {
  return clampRect({...start, x: start.x + dx, y: start.y + dy}, viewport, min)
}

/** Изменение размера за грань edge на (dx, dy): противоположная грань неподвижна, размер не меньше min и не выходит за окно. */
export function resizeRect(start: Rect, edge: Edge, dx: number, dy: number, viewport: Size, min: Size = MIN_SIZE): Rect {
  const base = clampRect(start, viewport, min)
  const minW = Math.min(min.width, viewport.width)
  const minH = Math.min(min.height, viewport.height)
  let left = base.x
  let top = base.y
  let right = base.x + base.width
  let bottom = base.y + base.height
  if (edge.includes('w')) left = Math.min(Math.max(left + dx, 0), right - minW)
  if (edge.includes('e')) right = Math.max(Math.min(right + dx, viewport.width), left + minW)
  if (edge.includes('n')) top = Math.min(Math.max(top + dy, 0), bottom - minH)
  if (edge.includes('s')) bottom = Math.max(Math.min(bottom + dy, viewport.height), top + minH)
  return {x: Math.round(left), y: Math.round(top), width: Math.round(right - left), height: Math.round(bottom - top)}
}

/** Сохранённые границы для текущего окна: недопустимые отбрасываются (undefined), остальные вписываются в окно. */
export function restoreRect(saved: Rect | undefined, viewport: Size, min: Size = MIN_SIZE): Rect | undefined {
  return saved && isValidRect(saved) ? clampRect(saved, viewport, min) : undefined
}
