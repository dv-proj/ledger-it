import {onBeforeUnmount, onMounted} from 'vue'

// Горячие клавиши вкладки: имя клавиши (event.key) → действие. Привязка действует, пока вкладка смонтирована
// (неактивные вкладки размонтируются). Не срабатывает, пока открыт любой диалог (.overlay), при Ctrl/Alt/Meta/Shift
// и в полях ввода (кроме F-клавиш); Enter — только вне кнопок и полей (на строке таблицы). F5 всегда глушит
// перезагрузку страницы WebView. Общий набор: Insert — создать, F2 — изменить, Enter — открыть/изменить,
// Delete — удалить, F5 — обновить, Пробел (' ') — раскрыть/свернуть строку (как Enter, не на кнопках); остальное — по вкладке.
export type Hotkeys = Record<string, () => void>

const inField = (el: EventTarget | null) => el instanceof HTMLElement && /^(INPUT|SELECT|TEXTAREA)$/.test(el.tagName)

export function useHotkeys(keys: Hotkeys) {
  function onKeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return
    const fn = keys[e.key]
    if (e.key === 'F5') e.preventDefault()
    if (!fn || document.querySelector('.overlay')) return
    const fkey = /^F\d+$/.test(e.key)
    if (!fkey && inField(e.target)) return
    if ((e.key === 'Enter' || e.key === ' ') && e.target instanceof HTMLElement && /^(BUTTON|A)$/.test(e.target.tagName)) return
    e.preventDefault()
    fn()
  }
  onMounted(() => window.addEventListener('keydown', onKeydown))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
}
