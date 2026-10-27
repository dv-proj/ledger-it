import {ru} from './locales/ru'

// Интерфейс только русский (docs/DECISIONS.md): единый словарь locales/ru.ts.
const messages: Record<string, string> = ru

// Переводит key, подставляя params вместо {имя}. Если ключа нет, возвращает сам ключ.
export function t(key: string, params: Record<string, string | number> = {}): string {
  const s = messages[key] ?? key
  return s.replace(/\{(\w+)}/g, (m, name: string) => (name in params ? String(params[name]) : m))
}

// hasKey сообщает, есть ли перевод для key.
export function hasKey(key: string): boolean {
  return key in messages
}

// Код языка интерфейса для Intl.
export function locale(): string {
  return 'ru'
}
