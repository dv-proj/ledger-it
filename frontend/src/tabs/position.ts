import {effectScope, type Ref, watch} from 'vue'
import {useShell} from '@/shell/store'

// Позиции в списках вкладок: ключ вкладки - id последней выбранной строки. Живут до закрытия приложения, чтобы заново
// созданная вкладка вернулась к той же записи; открытие другой БД сбрасывает все позиции
const positions = new Map<string, string>()

let resetWatched = false

export function resetTabPosition(key: string): void {
  positions.delete(key)
}

/**
 * Запоминает выбор selectedId списка вкладки key. Возвращает функцию «какую строку выбрать при загрузке»: текущий
 * выбор, а если его нет - запомненный ('' - нечего).
 */
export function useTabPosition(key: string, selectedId: Ref<string>): () => string {
  if (!resetWatched) {
    resetWatched = true
    // Область не нужна: подписка одна на всю жизнь приложения и не должна уйти вместе с первой вкладкой
    effectScope(true).run(() => watch(useShell().dbPath, () => positions.clear()))
  }
  watch(selectedId, (id) => void (id && positions.set(key, id)), {flush: 'sync'})
  return () => selectedId.value || (positions.get(key) ?? '')
}
