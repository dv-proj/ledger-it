import {formatScaled} from '@/format/scaled'

// Общие мелочи форм документов «шапка + строки» (закупки, продажи, складские журналы)

/** Показываемое значение ссылки из API: пустая/нулевая ссылка -> ''. */
export const refId = (r: {id: string} | undefined): string => (r && r.id !== '0' ? r.id : '')

/** Сумма/количество из API (минимальные единицы) -> текст для поля ввода; нулевое или без denom -> ''. */
export const minorText = (raw: string, denom: number | undefined, separator: string): string =>
  denom !== undefined && /[1-9]/.test(raw) ? formatScaled(raw, denom, separator) : ''
