import {reactive, watch} from 'vue'
import {useShell} from '@/shell/store'

/**
 * Позиция в окне «Номенклатура»: выбранные группа и строка номенклатуры. Живет до закрытия приложения, чтобы
 * повторно открытое окно (вкладка) вернулось к той же записи; открытие другой БД сбрасывает позицию.
 */
export const itemsPosition = reactive({groupId: '', itemId: ''})

let resetWatched = false

// Подписывает сброс позиции на смену БД (один раз за жизнь приложения)
export function watchItemsPositionReset(): void {
  if (resetWatched) return
  resetWatched = true
  watch(useShell().dbPath, () => {
    itemsPosition.groupId = ''
    itemsPosition.itemId = ''
  })
}
