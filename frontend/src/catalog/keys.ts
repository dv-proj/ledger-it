/** Поле ввода: клавиша Delete там стирает символы, а не удаляет запись. */
export const isTextField = (el: EventTarget | null): boolean =>
  el instanceof HTMLElement && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))
