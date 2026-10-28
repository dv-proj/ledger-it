import {Messages} from '../wailsjs/go/desktop/App'

// Переводы хранятся в Go: internal/i18n/locales/<код>.json. Язык интерфейса меняется только перезапуском
// приложения (desktop.App.SetLanguage), поэтому словарь загружается один раз при старте.
let messages: Record<string, string> = {}

// Загружает словарь текущего языка; вызывается до монтирования приложения.
export async function initI18n() {
  messages = await Messages()
  document.documentElement.lang = messages['html.lang'] ?? ''
}

// Переводит key, подставляя params вместо {имя}. Если ключа нет, возвращает сам ключ.
export function t(key: string, params: Record<string, string | number> = {}): string {
  const s = messages[key] ?? key
  return s.replace(/\{(\w+)}/g, (m, name: string) => (name in params ? String(params[name]) : m))
}

// hasKey сообщает, есть ли перевод для key.
export function hasKey(key: string): boolean {
  return key in messages
}

// Код языка интерфейса для Intl (форматирование дат и чисел).
export function locale(): string {
  return messages['html.lang'] || 'ru-RU'
}
