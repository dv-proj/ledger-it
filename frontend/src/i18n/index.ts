import {computed, ref} from 'vue'
import type en from '@locales/en_US.json'

// Ключи типизируются по en_US.json
export type MessageKey = keyof typeof en
export type MessageParams = Record<string, string | number>
type Dictionary = Record<string, string>

export const FALLBACK_LANGUAGE = 'en_US'

// Каждый JSON в locales - отдельный язык; id языка = имя файла без расширения
const modules = import.meta.glob<Dictionary>('@locales/*.json', {eager: true, import: 'default'})

export const dictionaries: Record<string, Dictionary> = Object.fromEntries(
  Object.entries(modules).map(([path, dict]) => [path.replace(/^.*\//, '').replace(/\.json$/, ''), dict]),
)

// Встроенные языки; внешние добавляются addDictionaries до монтирования приложения
export const languages: string[] = Object.keys(dictionaries).sort()

// Накладывает внешние переводы: новый язык добавляется, ключи существующего заменяются.
// Массив languages меняется на месте, поэтому вызывать до монтирования приложения.
export function addDictionaries(ext: Record<string, Dictionary>): void {
  for (const [lang, dict] of Object.entries(ext)) {
    dictionaries[lang] = {...dictionaries[lang], ...dict}
    if (!languages.includes(lang)) languages.push(lang)
  }
  languages.sort()
}

// Название языка из его же локали (ключ language.name, без замены из английского); иначе код языка
export function languageName(lang: string): string {
  return dictionaries[lang]?.['language.name'] || lang.toUpperCase()
}

const current = ref(FALLBACK_LANGUAGE)

function syncHtmlLang(): void {
  if (typeof document !== 'undefined') document.documentElement.lang = current.value.replace('_', '-')
}

export function translate(lang: string, key: string, params?: MessageParams): string {
  const text = dictionaries[lang]?.[key] ?? dictionaries[FALLBACK_LANGUAGE]?.[key] ?? key
  if (!params) return text
  return text.replace(/\{(\w+)\}/g, (m, name: string) => (name in params ? String(params[name]) : m))
}

export function setLanguage(lang: string): void {
  if (!(lang in dictionaries)) throw new Error(`unknown language: ${lang}`)
  current.value = lang
  syncHtmlLang()
}

// Читает реактивный язык, поэтому t() внутри шаблонов и computed обновляется мгновенно
export function t(key: MessageKey, params?: MessageParams): string {
  return translate(current.value, key, params)
}

const language = computed(() => current.value)

export function useI18n() {
  return {language, languages, languageName, t, setLanguage}
}
