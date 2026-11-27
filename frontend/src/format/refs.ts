// Общие подписи элементов справочников в списках и полях

/** Валюта для подписи: код (id) и название. */
export interface CurrencyRef {
  id: string
  name?: string
}

/** Подпись валюты для полей и выбора: «код название». В колонках таблиц — только код (currencyCode). */
export const currencyLabel = (c: CurrencyRef | undefined): string => (c ? [c.id, c.name].filter(Boolean).join(' ') : '')

/** Код валюты для колонок таблиц. */
export const currencyCode = (c: CurrencyRef | undefined): string => c?.id ?? ''

/** Подпись склада (места хранения) в списках: «код название»; пустая ссылка (id '0') — пустая строка. */
export const locationLabel = (l: {id: string; code: string; name?: string} | undefined): string =>
  l && l.id !== '0' ? [l.code, l.name].filter(Boolean).join(' ') : ''

/** Вариант валюты для PickerSelect: код в подписи, название в подсказке. */
export const currencyOption = (c: CurrencyRef): {value: string; label: string; detail: string} => ({value: c.id, label: c.id, detail: c.name ?? ''})
