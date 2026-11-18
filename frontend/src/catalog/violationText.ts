import type {Violation} from '@/api/gen/ledger'
import {translate, useI18n} from '@/i18n'

/** Текст нарушения на текущем языке; неизвестный ключ - исходное сообщение backend. */
export function violationText(v: Violation): string {
  const text = translate(useI18n().language.value, v.key, v.params)
  return text === v.key ? v.message : text
}
