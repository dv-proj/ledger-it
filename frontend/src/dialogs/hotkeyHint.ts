import type {MessageKey} from '@/i18n'

// Подсказка кнопки диалога: что делает кнопка и ее сочетание клавиш - единый формат «Описание (Клавиши)».
// Подпись самой кнопки сочетание не содержит.
export function hotkeyHint<K extends string = MessageKey>(tr: (key: K) => string, key: K, hotkey: string): string {
  return `${tr(key)} (${hotkey})`
}
