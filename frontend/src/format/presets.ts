// Типичные значения форматов БД: подсказки в выпадающих списках и значения по умолчанию.
// Допустимость значения проверяет backend; поля допускают и свободный ввод.
export const DATE_FORMATS = ['YYYY.MM.DD', 'DD.MM.YYYY', 'YYYY-MM-DD', 'MM/DD/YYYY', 'DD/MM/YYYY', 'DD.MM.YY'] as const
export const TIME_FORMATS = ['hh:mm:ss', 'hh:mm'] as const
export const DECIMAL_SEPARATORS = ['.', ','] as const

export const DEFAULT_DATE_FORMAT = 'YYYY-MM-DD'
export const DEFAULT_TIME_FORMAT = 'hh:mm:ss'
export const DEFAULT_DECIMAL_SEPARATOR = '.'
