// Суммы курсов: перевод между целыми минимальными единицами валюты (строка, int64) и текстом в целых единицах.
// Вся арифметика - на строках и BigInt, без чисел с плавающей точкой. Допустимость суммы проверяет backend.

/** Число знаков дроби по denom: число цифр denom - 1 (1 -> 0, 100 -> 2, 1000 -> 3, 60 -> 2). */
export function fractionDigits(denom: number): number {
  return denom > 1 ? String(Math.trunc(denom) - 1).length : 0
}

interface Parts {
  whole: string
  fraction: string
  hasSeparator: boolean
}

// Оставляет в тексте только цифры и первый разделитель дроби; лишние знаки дроби отбрасываются.
// Точка и запятая считаются разделителем всегда (удобно при вводе с цифровой клавиатуры).
// Текст обрезается по первому разделителю: при digits = 0 дробная часть отбрасывается целиком ("1,5" -> "1").
function split(text: string, digits: number, separator: string): Parts {
  let whole = ''
  let fraction = ''
  let hasSeparator = false
  for (const ch of text) {
    if (ch >= '0' && ch <= '9') {
      if (!hasSeparator) whole += ch
      else if (fraction.length < digits) fraction += ch
    } else if (!hasSeparator && (ch === '.' || ch === ',' || ch === separator)) {
      hasSeparator = true
    }
  }
  return {whole, fraction, hasSeparator}
}

/** Ограничение ввода: цифры, не более digits знаков после разделителя, разделитель БД. */
export function limitAmountInput(text: string, digits: number, separator: string): string {
  const {whole, fraction, hasSeparator} = split(text, digits, separator)
  return hasSeparator && digits > 0 ? `${whole}${separator || '.'}${fraction}` : whole
}

/** Текст суммы в целых единицах -> минимальные единицы (строка); пустой или нечисловой текст даёт "0". */
export function parseMinor(text: string, digits: number, separator: string): string {
  const {whole, fraction} = split(text, digits, separator)
  return (BigInt(`${whole}${fraction.padEnd(digits, '0')}` || '0')).toString()
}

/** Минимальные единицы (строка) -> текст в целых единицах с разделителем БД и знаками дроби по валюте. */
export function formatMinor(minor: string, digits: number, separator: string): string {
  if (!/^-?\d+$/.test(minor)) return ''
  const value = BigInt(minor)
  const negative = value < 0n
  const digitsText = (negative ? -value : value).toString().padStart(digits + 1, '0')
  const whole = digitsText.slice(0, digitsText.length - digits)
  const fraction = digitsText.slice(digitsText.length - digits)
  return `${negative ? '-' : ''}${whole}${digits > 0 ? (separator || '.') + fraction : ''}`
}
