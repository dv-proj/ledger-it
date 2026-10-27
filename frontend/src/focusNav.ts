// focusNext переводит фокус с поля from на следующее (или предыдущее при back) доступное поле внутри
// ближайшего диалога или окна, по кругу. Возвращает false, если перейти некуда.
export function focusNext(from: HTMLElement, back: boolean): boolean {
  const focusable = 'input, select, textarea, button, [tabindex]:not([tabindex="-1"])'
  const root = from.closest('.dialog') ?? document
  const items = Array.from(root.querySelectorAll<HTMLElement>(focusable)).filter(el =>
      !(el as HTMLInputElement).disabled && el.tabIndex >= 0 && el.offsetParent !== null)
  const i = items.indexOf(from)
  if (i < 0 || items.length < 2) return false
  items[(i + (back ? -1 : 1) + items.length) % items.length].focus()
  return true
}
