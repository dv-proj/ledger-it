// Тема оформления: атрибут data-theme и color-scheme на <html>; значения переменных - в style.css
import * as api from '@/api/shell'

export const THEMES = ['system', 'light', 'dark'] as const
export type Theme = (typeof THEMES)[number]

export const isTheme = (value: string): value is Theme => (THEMES as readonly string[]).includes(value)

// Неизвестное значение трактуется как system
export function applyTheme(theme: string, root: HTMLElement = document.documentElement): void {
  const t: Theme = isTheme(theme) ? theme : 'system'
  if (t === 'system') root.removeAttribute('data-theme')
  else root.setAttribute('data-theme', t)
  root.style.colorScheme = t === 'system' ? 'light dark' : t
}

// Применяет сохранённую тему до монтирования интерфейса, чтобы не мелькала чужая; сбой не мешает запуску
export async function initTheme(): Promise<void> {
  try {
    applyTheme((await api.shellState()).theme)
  } catch {
    // остаётся тема по умолчанию (system)
  }
}
