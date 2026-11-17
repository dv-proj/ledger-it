import type {DOMWrapper} from '@vue/test-utils'

// Тексты вариантов списка ComboBox для тестов. Список выводится в body (не внутри поля), поэтому
// его нужно открыть заранее (кнопка-стрелка), а читать - по aria-controls поля.
export function optionsOf(combo: DOMWrapper<Element>, selector = ''): string[] {
  const id = combo.find('input[role=combobox]').attributes('aria-controls')
  const list = id ? document.getElementById(id) : null
  const items = list?.querySelectorAll(`li[role=option]${selector ? ' ' + selector : ''}`) ?? []
  return [...items].map((e) => (e.textContent ?? '').trim())
}
