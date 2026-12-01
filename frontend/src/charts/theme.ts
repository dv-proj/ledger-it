import {onBeforeUnmount, ref, type Ref} from 'vue'

// Цвета диаграмм: категориальная палитра в постоянном порядке и цвета оформления из переменных CSS темы приложения.
// Текст диаграмм никогда не берет цвета рядов.
export interface ChartTheme {
  dark: boolean
  // категориальная палитра: слот i - цвет i-й категории (по кругу)
  palette: readonly string[]
  // цвет «Прочее»
  other: string
  text: string
  muted: string
  background: string
  border: string
}

export const LIGHT_PALETTE = ['#2a78d6', '#eb6834', '#1baf7a', '#eda100', '#e87ba4', '#008300', '#6250d6', '#e34948'] as const
export const DARK_PALETTE = ['#3987e5', '#d95926', '#199e70', '#c98500', '#d55181', '#0ca30c', '#9085e9', '#e66767'] as const
export const LIGHT_OTHER = '#b5b4ae'
export const DARK_OTHER = '#6b6a65'

// Значения по умолчанию, если переменные CSS недоступны (тесты); совпадают с style.css
const FALLBACK = {
  light: {text: '#1e1e1e', muted: '#9a9a9a', background: '#ffffff', border: '#c8c8c8'},
  dark: {text: '#e4e4e4', muted: '#777777', background: '#1e1e1e', border: '#484848'},
}

/** Тема диаграмм без чтения CSS (для расчетов и тестов). */
export function chartTheme(dark: boolean, css: Partial<Pick<ChartTheme, 'text' | 'muted' | 'background' | 'border'>> = {}): ChartTheme {
  const base = dark ? FALLBACK.dark : FALLBACK.light
  return {
    dark,
    palette: dark ? DARK_PALETTE : LIGHT_PALETTE,
    other: dark ? DARK_OTHER : LIGHT_OTHER,
    text: css.text || base.text,
    muted: css.muted || base.muted,
    background: css.background || base.background,
    border: css.border || base.border,
  }
}

const DARK_QUERY = '(prefers-color-scheme: dark)'

/** Темная ли тема сейчас: явный выбор data-theme на <html>, иначе - настройка ОС. */
export function isDarkTheme(root: HTMLElement = document.documentElement): boolean {
  const attr = root.getAttribute('data-theme')
  if (attr === 'dark') return true
  if (attr === 'light') return false
  return typeof window.matchMedia === 'function' && window.matchMedia(DARK_QUERY).matches
}

function readTheme(): ChartTheme {
  const root = document.documentElement
  const style = getComputedStyle(root)
  const v = (name: string): string => style.getPropertyValue(name).trim()
  return chartTheme(isDarkTheme(root), {text: v('--text'), muted: v('--text-disabled'), background: v('--content-bg'), border: v('--border')})
}

/** Тема диаграмм, следящая за сменой темы приложения (атрибут data-theme и настройка ОС). */
export function useChartTheme(): Ref<ChartTheme> {
  const theme = ref<ChartTheme>(readTheme())
  const update = (): void => {
    theme.value = readTheme()
  }
  const observer = new MutationObserver(update)
  observer.observe(document.documentElement, {attributes: true, attributeFilter: ['data-theme', 'style']})
  const media = typeof window.matchMedia === 'function' ? window.matchMedia(DARK_QUERY) : undefined
  media?.addEventListener?.('change', update)
  onBeforeUnmount(() => {
    observer.disconnect()
    media?.removeEventListener?.('change', update)
  })
  return theme
}
