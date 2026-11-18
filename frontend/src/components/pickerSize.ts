import {getColumnWidths, saveColumnWidths} from '@/api/shell'

// Размер окна выбора, px
export interface PickerSize {
  width: number
  height: number
}

// Минимальный размер окна при изменении размера, px
export const PICKER_MIN_WIDTH = 260
export const PICKER_MIN_HEIGHT = 120
// Отступ от края окна приложения, px
export const PICKER_MARGIN = 8

// Хранилище размеров (state.json) использует тот же механизм, что и ширины колонок: таблица `picker.<сущность>`, записи width и height
export const pickerTable = (key: string): string => `picker.${key}`

// Размеры, уже прочитанные из хранилища: чтение выполняется лениво один раз на ключ, повторное открытие окна не ждёт оболочку
const cache = new Map<string, PickerSize | null>()
const pending = new Map<string, Promise<PickerSize | null>>()

/** Размер в пределах [минимум, максимум]; если максимум меньше минимума, остаётся минимум. */
export function clampSize(size: PickerSize, maxWidth: number, maxHeight: number): PickerSize {
  return {
    width: Math.max(PICKER_MIN_WIDTH, Math.min(size.width, maxWidth)),
    height: Math.max(PICKER_MIN_HEIGHT, Math.min(size.height, maxHeight)),
  }
}

/** Значение из кэша; undefined, если ключ ещё не читался. */
export const cachedPickerSize = (key: string): PickerSize | null | undefined => cache.get(key)

/** Читает сохранённый размер (один раз на ключ); null, если размера нет. */
export function loadPickerSize(key: string): Promise<PickerSize | null> {
  const known = cache.get(key)
  if (known !== undefined) return Promise.resolve(known)
  let p = pending.get(key)
  if (!p) {
    p = Promise.resolve(getColumnWidths(pickerTable(key)))
      .then((w) => {
        const width = w?.width
        const height = w?.height
        const size = typeof width === 'number' && width > 0 && typeof height === 'number' && height > 0 ? {width, height} : null
        // Если пользователь успел сохранить новый размер, пока шло чтение, он важнее
        if (!cache.has(key)) cache.set(key, size)
        return cache.get(key) ?? null
      })
      .finally(() => pending.delete(key))
    pending.set(key, p)
  }
  return p
}

/** Запоминает размер в кэше и сохраняет в хранилище. */
export function savePickerSize(key: string, size: PickerSize): void {
  const rounded = {width: Math.round(size.width), height: Math.round(size.height)}
  cache.set(key, rounded)
  void saveColumnWidths(pickerTable(key), rounded)
}

/** Сбрасывает кэш (для тестов). */
export function resetPickerSizeCache(): void {
  cache.clear()
  pending.clear()
}
